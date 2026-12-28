package tui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Runtimes screen (PRIV-227, matrix rows 61-63, 66): list from listRuntimes,
// detail (getRuntime + usage + rate limits), edit (updateRuntime: custom
// name, visibility, max concurrent), delete (strict DELETE, then
// unbind-agents-and-delete on a 409). Mirrors projects.go.

type RuntimesFunc func(ctx context.Context) ([]api.Runtime, error)
type RuntimeFunc func(ctx context.Context, id string) (api.Runtime, error)
type UpdateRuntimeFunc func(ctx context.Context, id string, req api.UpdateRuntimeRequest) (api.Runtime, error)
type DeleteRuntimeFunc func(ctx context.Context, id string) error
type UnbindRuntimeFunc func(ctx context.Context, id string, expectedActiveAgentIDs []string) (api.DeleteRuntimeResult, error)
type RuntimeUsageFunc func(ctx context.Context, id string, days int) ([]api.RuntimeUsage, error)
type RuntimeRateLimitsFunc func(ctx context.Context, id string) (*api.RuntimeRateLimits, error)
type RuntimeUsageByAgentFunc func(ctx context.Context, id string, days int) ([]api.RuntimeUsage, error)

func (m Model) WithRuntimes(list RuntimesFunc, get RuntimeFunc, update UpdateRuntimeFunc, del DeleteRuntimeFunc, unbind UnbindRuntimeFunc, usage RuntimeUsageFunc, byAgent RuntimeUsageByAgentFunc, limits RuntimeRateLimitsFunc) Model {
	m.rtListFn, m.rtGetFn, m.rtUpdateFn, m.rtDeleteFn, m.rtUnbindFn = list, get, update, del, unbind
	m.rtUsageFn, m.rtUsageByAgentFn, m.rtLimitsFn = usage, byAgent, limits
	return m
}

const (
	wsRuntimeDetail wsMode = 220 + iota
	wsRuntimeForm
	wsRuntimeConfirm
	wsRuntimeConnect
	wsRuntimeProfiles
	wsRuntimePricing
	wsRuntimeGuide
)

type RuntimeProfilesFunc func(ctx context.Context) ([]api.RuntimeProfile, error)

type rtProfilesMsg struct {
	profiles []api.RuntimeProfile
	err      error
}

type rtLoadedMsg struct {
	runtimes []api.Runtime
	err      error
}
type rtDetailMsg struct {
	runtime      api.Runtime
	usage        []api.RuntimeUsage
	usageByAgent []api.RuntimeUsage
	limits       *api.RuntimeRateLimits
	usageErr     error
	limitsErr    error
	err          error
}
type rtActionMsg struct {
	err           error
	notice        string
	toList        bool
	refresh       bool
	conflictIDs   []string
	conflictNames []string
}

func (m Model) wsFilteredRuntimes() []api.Runtime {
	if m.wsSearch == "" {
		return m.wsRuntimes
	}
	q := strings.ToLower(m.wsSearch)
	var out []api.Runtime
	for _, r := range m.wsRuntimes {
		if strings.Contains(strings.ToLower(r.DisplayName()), q) || strings.Contains(strings.ToLower(r.Provider), q) || strings.Contains(strings.ToLower(r.DeviceInfo), q) {
			out = append(out, r)
		}
	}
	return out
}

func (m Model) rtListCmd() tea.Cmd {
	f := m.rtListFn
	return func() tea.Msg {
		if f == nil {
			return rtLoadedMsg{err: fmt.Errorf("no runtimes function")}
		}
		r, err := f(context.Background())
		return rtLoadedMsg{runtimes: r, err: err}
	}
}

func (m Model) WithRuntimeProfiles(list RuntimeProfilesFunc) Model {
	m.rtProfilesFn = list
	return m
}

func (m Model) rtProfilesCmd() tea.Cmd {
	f := m.rtProfilesFn
	return func() tea.Msg {
		if f == nil {
			return rtProfilesMsg{err: fmt.Errorf("no runtime profiles function")}
		}
		p, err := f(context.Background())
		return rtProfilesMsg{profiles: p, err: err}
	}
}

func (m Model) applyRtProfilesMsg(msg rtProfilesMsg) (Model, tea.Cmd) {
	m.rtProfiles, m.rtProfilesErr, m.rtProfileCursor = msg.profiles, msg.err, 0
	if m.rtProfiles == nil {
		m.rtProfiles = []api.RuntimeProfile{}
	}
	return m, nil
}

func (m Model) rtOpen(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsRuntimeDetail, id, 0, 0, true
	get, usage, byAgent, limits := m.rtGetFn, m.rtUsageFn, m.rtUsageByAgentFn, m.rtLimitsFn
	return m, func() tea.Msg {
		var msg rtDetailMsg
		if get == nil {
			msg.err = fmt.Errorf("no runtime function")
			return msg
		}
		msg.runtime, msg.err = get(context.Background(), id)
		if msg.err != nil {
			return msg
		}
		if usage != nil {
			msg.usage, msg.usageErr = usage(context.Background(), id, 30)
		}
		if byAgent != nil {
			msg.usageByAgent, _ = byAgent(context.Background(), id, 30)
		}
		if limits != nil {
			msg.limits, msg.limitsErr = limits(context.Background(), id)
		}
		return msg
	}
}

func (m Model) applyRtLoaded(msg rtLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	if msg.err != nil {
		m.wsErr, m.wsErrScreen = msg.err, m.currentScreen
		return m, nil
	}
	m.wsFetched = true
	if m.wsErrScreen == m.currentScreen {
		m.wsErr = nil
	}
	m.wsRuntimes = msg.runtimes
	if m.wsRuntimes == nil {
		m.wsRuntimes = []api.Runtime{}
	}
	m.clampWSList()
	return m, nil
}

func (m Model) applyRtDetailMsg(msg rtDetailMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	m.wsRuntime, m.rtUsage, m.rtUsageByAgent, m.rtLimits, m.rtUsageErr, m.rtLimitsErr = msg.runtime, msg.usage, msg.usageByAgent, msg.limits, msg.usageErr, msg.limitsErr
	return m, nil
}

func (m Model) applyRtAction(msg rtActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		if len(msg.conflictIDs) > 0 {
			m.wsMode, m.rtConfirm, m.rtConflictIDs, m.rtConflictNames = wsRuntimeConfirm, "unbind", msg.conflictIDs, msg.conflictNames
			m.rtSaving = false
			return m, nil
		}
		m.rtFormErr, m.rtSaving = msg.err, false
		return m, nil
	}
	m.wsNotice, m.rtSaving = msg.notice, false
	if msg.toList {
		m.wsMode, m.wsDetailErr = wsList, nil
		return m, m.rtListCmd()
	}
	if msg.refresh {
		return m.rtOpen(m.wsDetailID)
	}
	return m, m.rtListCmd()
}

func (m Model) rtCursor() (api.Runtime, bool) {
	if m.wsMode == wsRuntimeDetail || m.wsMode == wsRuntimeForm || m.wsMode == wsRuntimeConfirm {
		return m.wsRuntime, m.wsRuntime.ID != ""
	}
	f := m.wsFilteredRuntimes()
	if m.wsCursor < len(f) {
		return f[m.wsCursor], true
	}
	return api.Runtime{}, false
}

func (m Model) rtFormCmd(r api.Runtime) Model {
	m.wsMode, m.rtFormID, m.rtFormFocus, m.rtFormErr = wsRuntimeForm, r.ID, 0, nil
	m.rtVisibility = r.Visibility
	if m.rtVisibility == "" {
		m.rtVisibility = "private"
	}
	nt := textarea.New()
	nt.Placeholder = "Custom name (empty clears it)"
	if r.CustomName != nil {
		nt.SetValue(*r.CustomName)
	}
	mt := textarea.New()
	mt.Placeholder = "Max concurrent tasks (empty clears cap)"
	if r.MaxConcurrentTask != nil {
		mt.SetValue(strconv.Itoa(*r.MaxConcurrentTask))
	}
	m.rtName, m.rtMax = &nt, &mt
	m.rtName.Focus()
	return m
}

func (m Model) rtSubmit() (Model, tea.Cmd) {
	m.rtSaving = true
	update, id := m.rtUpdateFn, m.rtFormID
	name, maxRaw, vis := strings.TrimSpace(m.rtName.Value()), strings.TrimSpace(m.rtMax.Value()), m.rtVisibility
	return m, func() tea.Msg {
		req := api.UpdateRuntimeRequest{CustomName: api.StrPtr(name), Visibility: api.StrPtr(vis)}
		if maxRaw == "" {
			req.ClearMaxConcurrent = true
		} else if n, err := strconv.Atoi(maxRaw); err == nil && n > 0 {
			req.MaxConcurrentTask = &n
		} else {
			return rtActionMsg{err: fmt.Errorf("max concurrent must be a positive number or empty")}
		}
		if update == nil {
			return rtActionMsg{err: fmt.Errorf("no update function")}
		}
		if _, err := update(context.Background(), id, req); err != nil {
			return rtActionMsg{err: err}
		}
		return rtActionMsg{notice: "Runtime updated", refresh: true}
	}
}

func (m Model) rtConfirmCmd(action string) (Model, tea.Cmd) {
	m.wsMode, m.rtConfirm, m.rtConflictIDs, m.rtConflictNames = wsRuntimeConfirm, action, nil, nil
	return m, nil
}

func (m Model) rtDoConfirm() (Model, tea.Cmd) {
	action, id, ids := m.rtConfirm, m.wsDetailID, m.rtConflictIDs
	del, unbind := m.rtDeleteFn, m.rtUnbindFn
	return m, func() tea.Msg {
		switch action {
		case "delete":
			if del == nil {
				return rtActionMsg{err: fmt.Errorf("no delete function")}
			}
			if err := del(context.Background(), id); err != nil {
				if _, cids, names, ok := api.ActiveAgentsConflict(err); ok {
					return rtActionMsg{err: err, conflictIDs: cids, conflictNames: names}
				}
				return rtActionMsg{err: err}
			}
			return rtActionMsg{notice: "Runtime deleted", toList: true}
		case "unbind":
			if unbind == nil {
				return rtActionMsg{err: fmt.Errorf("no unbind function")}
			}
			res, err := unbind(context.Background(), id, ids)
			if err != nil {
				if _, cids, names, ok := api.ActiveAgentsConflict(err); ok {
					return rtActionMsg{err: err, conflictIDs: cids, conflictNames: names}
				}
				return rtActionMsg{err: err}
			}
			return rtActionMsg{notice: fmt.Sprintf("Runtime deleted · %d agents unbound · %d tasks cancelled", res.AgentsUnbound, res.TasksCancelled), toList: true}
		}
		return rtActionMsg{err: fmt.Errorf("unknown action %q", action)}
	}
}

func (m Model) rtConnectCmd() Model {
	m.wsMode = wsRuntimeConnect
	return m
}

func (m Model) handleRuntimeKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.wsMode == wsRuntimeConnect {
		if key == "r" || key == "esc" {
			m.wsMode = wsList
			return m, m.wsListCmd(ScreenRuntimes), true
		}
		return m, nil, true
	}
	if m.wsMode == wsRuntimeProfiles || m.wsMode == wsRuntimePricing || m.wsMode == wsRuntimeGuide {
		switch key {
		case "esc", "r":
			m2, c := m.rtOpen(m.wsDetailID)
			return m2, c, true
		case "j", "down":
			if m.wsMode == wsRuntimeProfiles && m.rtProfileCursor+1 < len(m.rtProfiles) {
				m.rtProfileCursor++
			}
			return m, nil, true
		case "k", "up":
			if m.wsMode == wsRuntimeProfiles && m.rtProfileCursor > 0 {
				m.rtProfileCursor--
			}
			return m, nil, true
		}
		return m, nil, true
	}
	switch m.wsMode {
	case wsRuntimeForm:
		if m.rtSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			if m.rtFormFocus == 0 {
				m.rtName.Blur()
				m.rtMax.Focus()
				m.rtFormFocus = 1
			} else {
				m.rtMax.Blur()
				m.rtName.Focus()
				m.rtFormFocus = 0
			}
			return m, nil, true
		case "ctrl+s":
			m2, c := m.rtSubmit()
			return m2, c, true
		case "V":
			m.rtVisibility = cycle(api.RuntimeVisibilities, m.rtVisibility, 1)
			return m, nil, true
		case "esc":
			if m.wsRuntime.ID != "" {
				m2, c := m.rtOpen(m.wsRuntime.ID)
				return m2, c, true
			}
			m.wsMode = wsList
			return m, nil, true
		}
		if m.rtFormFocus == 0 {
			var cmd tea.Cmd
			m.rtName, cmd = updTA(m.rtName, msg)
			return m, cmd, true
		}
		var cmd tea.Cmd
		m.rtMax, cmd = updTA(m.rtMax, msg)
		return m, cmd, true
	case wsRuntimeConfirm:
		switch key {
		case "y":
			m2, c := m.rtDoConfirm()
			return m2, c, true
		case "n", "esc":
			if m.wsRuntime.ID != "" {
				m2, c := m.rtOpen(m.wsRuntime.ID)
				return m2, c, true
			}
			m.wsMode = wsList
		}
		return m, nil, true
	}
	cur := m.rtCursor
	switch key {
	case "n":
		if m.wsMode == wsList || m.wsMode == wsRuntimeDetail {
			return m.rtConnectCmd(), nil, true
		}
	case "r":
		if m.wsMode == wsRuntimeDetail {
			m2, c := m.rtOpen(m.wsDetailID)
			return m2, c, true
		}
	case "p":
		if m.wsMode == wsRuntimeDetail {
			m.wsMode = wsRuntimeProfiles
			return m, m.rtProfilesCmd(), true
		}
	case "P":
		if m.wsMode == wsRuntimeDetail {
			m.wsMode = wsRuntimePricing
			return m, nil, true
		}
	case "g":
		if m.wsMode == wsRuntimeDetail {
			m.wsMode = wsRuntimeGuide
			return m, nil, true
		}
	case "e":
		if r, ok := cur(); ok {
			if m.wsMode != wsRuntimeDetail {
				m.wsDetailID, m.wsRuntime = r.ID, r
			}
			return m.rtFormCmd(r), nil, true
		}
	case "d":
		if r, ok := cur(); ok {
			m.wsDetailID, m.wsRuntime = r.ID, r
			m2, c := m.rtConfirmCmd("delete")
			return m2, c, true
		}
	}
	return m, nil, false
}

func (m Model) wsRuntimeRow(r api.Runtime, width int) string {
	glyph := "○"
	if r.Online() {
		glyph = "●"
	}
	line := glyph + " " + r.DisplayName() + fmt.Sprintf(" · [%s]", r.Status)
	var segs []string
	if r.Provider != "" {
		segs = append(segs, r.Provider)
	}
	if r.RuntimeMode != "" {
		segs = append(segs, r.RuntimeMode)
	}
	if r.DeviceInfo != "" {
		segs = append(segs, r.DeviceInfo)
	}
	if r.MaxConcurrentTask != nil {
		segs = append(segs, fmt.Sprintf("max %d", *r.MaxConcurrentTask))
	}
	if len(segs) > 0 {
		line += " · " + strings.Join(segs, " / ")
	}
	return truncateRunes(line, width-2)
}

func (m Model) wsRuntimeDetailLines(width, height int) []string {
	r := m.wsRuntime
	lines := []string{r.DisplayName()}
	var meta []string
	if r.Provider != "" {
		meta = append(meta, "provider: "+r.Provider)
	}
	if r.RuntimeMode != "" {
		meta = append(meta, "mode: "+r.RuntimeMode)
	}
	meta = append(meta, "status: "+r.Status)
	if r.Visibility != "" {
		meta = append(meta, "visibility: "+r.Visibility)
	}
	if len(r.SharedWith) > 0 {
		meta = append(meta, fmt.Sprintf("shared with %d", len(r.SharedWith)))
	}
	if r.MaxConcurrentTask != nil {
		meta = append(meta, fmt.Sprintf("max concurrent: %d", *r.MaxConcurrentTask))
	}
	if r.LaunchHeader != "" {
		meta = append(meta, "launch: "+r.LaunchHeader)
	}
	if r.DeviceInfo != "" {
		meta = append(meta, "device: "+r.DeviceInfo)
	}
	if r.LastSeenAt != nil && *r.LastSeenAt != "" {
		meta = append(meta, "last seen: "+formatUpdated(*r.LastSeenAt))
	}
	if width > 2 {
		lines = append(lines, truncateRunes(strings.Join(meta, " · "), width-2))
	} else {
		lines = append(lines, strings.Join(meta, " · "))
	}
	if m.rtUsageErr != nil {
		lines = append(lines, "Usage (30 days): error: "+m.rtUsageErr.Error())
	} else if len(m.rtUsage) > 0 {
		var in, out, cache int
		for _, u := range m.rtUsage {
			in += u.InputTokens
			out += u.OutputTokens
			cache += u.CacheReadTokens + u.CacheWriteTokens
		}
		lines = append(lines, fmt.Sprintf("Usage (30 days): %d input · %d output · %d cache tokens across %d buckets", in, out, cache, len(m.rtUsage)))
	} else {
		lines = append(lines, "Usage (30 days): no data.")
	}
	if len(m.rtUsageByAgent) > 0 {
		tasks := 0
		for _, u := range m.rtUsageByAgent {
			tasks += u.TaskCount
		}
		lines = append(lines, fmt.Sprintf("By agent: %d agent(s) · %d tasks (30 days)", len(m.rtUsageByAgent), tasks))
	}
	if m.rtLimitsErr != nil {
		lines = append(lines, "Rate limits: error: "+m.rtLimitsErr.Error())
	} else if m.rtLimits != nil {
		if m.rtLimits.PlanType != "" {
			lines = append(lines, "Rate limits ("+m.rtLimits.PlanType+"):")
		} else {
			lines = append(lines, "Rate limits:")
		}
		if len(m.rtLimits.Windows) == 0 {
			lines = append(lines, "  no windows reported")
		}
		for _, w := range m.rtLimits.Windows {
			label := w.Kind
			if w.Label != nil && *w.Label != "" {
				label = *w.Label
			}
			line := "  " + label
			if w.UsedPercent != nil {
				line += fmt.Sprintf(" %.0f%% used", *w.UsedPercent)
			}
			if w.Status != "" {
				line += " [" + w.Status + "]"
			}
			if w.ResetsAt != nil && *w.ResetsAt != "" {
				line += " · resets " + formatUpdated(*w.ResetsAt)
			}
			lines = append(lines, line)
		}
	} else {
		lines = append(lines, "Rate limits: not reported yet.")
	}
	lines = append(lines, "", "e edit · d delete · n connect · p profiles · P pricing · g restart guide · r refresh · esc back")
	lines = append(lines, rtUsageHeatmap(m.rtUsage, width)...)
	lines = append(lines, rtUsageCostChart(m.rtUsage, width)...)
	return lines
}

// rtUsageHeatmap renders a text heatmap: one bar per day (tasks), so
// usage is scannable without a chart library. Bar width scales to the
// terminal so narrow views do not overflow.
func rtUsageHeatmap(usage []api.RuntimeUsage, width int) []string {
	byDay := map[string]int{}
	for _, u := range usage {
		if u.Date != "" {
			byDay[u.Date] += u.TaskCount
		}
	}
	if len(byDay) == 0 {
		return nil
	}
	days := make([]string, 0, len(byDay))
	for d := range byDay {
		days = append(days, d)
	}
	sort.Strings(days)
	max := 1
	for _, d := range days {
		if byDay[d] > max {
			max = byDay[d]
		}
	}
	maxBar := 20
	if width > 0 {
		if w := width - 14; w < maxBar {
			maxBar = w
		}
	}
	if maxBar < 1 {
		maxBar = 1
	}
	lines := []string{"Usage heatmap (tasks/day, 30 days):"}
	for _, d := range days {
		n := int(float64(byDay[d]) / float64(max) * float64(maxBar))
		if n == 0 && byDay[d] > 0 {
			n = 1
		}
		lines = append(lines, truncateRunes(fmt.Sprintf("  %s %s %d", d, strings.Repeat("█", n), byDay[d]), maxInt(width-2, 1)))
	}
	return lines
}

// rtUsageCostChart renders daily cost ($) as text bars from cost_usd_ticks.
func rtUsageCostChart(usage []api.RuntimeUsage, width int) []string {
	byDay := map[string]float64{}
	for _, u := range usage {
		if u.Date != "" && u.CostUSD() > 0 {
			byDay[u.Date] += u.CostUSD()
		}
	}
	if len(byDay) == 0 {
		return nil
	}
	days := make([]string, 0, len(byDay))
	for d := range byDay {
		days = append(days, d)
	}
	sort.Strings(days)
	max := 0.0
	for _, d := range days {
		if byDay[d] > max {
			max = byDay[d]
		}
	}
	maxBar := 20
	if width > 0 {
		if w := width - 18; w < maxBar {
			maxBar = w
		}
	}
	if maxBar < 1 {
		maxBar = 1
	}
	lines := []string{"Daily cost (USD, 30 days):"}
	for _, d := range days {
		n := int(byDay[d] / max * float64(maxBar))
		if n == 0 {
			n = 1
		}
		lines = append(lines, truncateRunes(fmt.Sprintf("  %s %s $%.4f", d, strings.Repeat("█", n), byDay[d]), maxInt(width-2, 1)))
	}
	return lines
}

func maxInt(a, b int) int {
	if a < b {
		return b
	}
	return a
}

func (m Model) wsRuntimeProfilesLines(width int) []string {
	lines := []string{"Runtime profiles"}
	if m.rtProfilesErr != nil {
		lines = append(lines, "error: "+m.rtProfilesErr.Error())
	} else if len(m.rtProfiles) == 0 {
		lines = append(lines, "No custom profiles. Built-in targets:")
	} else {
		for i, p := range m.rtProfiles {
			marker := "  "
			if i == m.rtProfileCursor {
				marker = "> "
			}
			state := "enabled"
			if !p.Enabled {
				state = "disabled"
			}
			lines = append(lines, truncateRunes(marker+p.DisplayName+" · "+p.Type()+" · "+state+" · "+p.Visibility, width))
		}
		if m.rtProfileCursor < len(m.rtProfiles) {
			p := m.rtProfiles[m.rtProfileCursor]
			lines = append(lines, "", "command: "+p.CommandLine())
			if p.Description != nil && *p.Description != "" {
				lines = append(lines, "description: "+*p.Description)
			}
			if p.DaemonID != nil && *p.DaemonID != "" {
				lines = append(lines, "daemon: "+*p.DaemonID)
			}
			if p.UpdatedAt != "" {
				lines = append(lines, "updated: "+formatUpdated(p.UpdatedAt))
			}
		}
	}
	lines = append(lines, "", "Built-in targets (read-only): "+strings.Join(api.RuntimeProfileTypes, ", "))
	lines = append(lines, "j/k: select · r/esc: back to detail")
	return lines
}

func (m Model) wsRuntimePricingLines(width int) []string {
	type agg struct {
		key                  string
		in, out, cache, cost float64
		tasks                int
	}
	byModel := map[string]*agg{}
	var order []string
	var total float64
	for _, u := range m.rtUsage {
		key := u.Provider
		if u.Model != "" {
			key += "/" + u.Model
		}
		if key == "" {
			key = "(unknown)"
		}
		a, ok := byModel[key]
		if !ok {
			a = &agg{key: key}
			byModel[key] = a
			order = append(order, key)
		}
		a.in += float64(u.InputTokens)
		a.out += float64(u.OutputTokens)
		a.cache += float64(u.CacheReadTokens + u.CacheWriteTokens)
		a.cost += u.CostUSD()
		a.tasks += u.TaskCount
		total += u.CostUSD()
	}
	sort.Strings(order)
	lines := []string{"Pricing (30 days, from server cost_usd_ticks)"}
	if len(order) == 0 {
		lines = append(lines, "No usage data to price.")
		return lines
	}
	for _, key := range order {
		a := byModel[key]
		lines = append(lines, truncateRunes(fmt.Sprintf("  %s · in %.0f · out %.0f · cache %.0f · %d tasks · $%.4f", a.key, a.in, a.out, a.cache, a.tasks, a.cost), width))
	}
	lines = append(lines, fmt.Sprintf("Total: $%.4f", total))
	lines = append(lines, "Custom per-model rates (upstream local store) are not server data; server ticks win when reported.")
	lines = append(lines, "r/esc: back to detail")
	return lines
}

func (m Model) wsRuntimeGuideLines(width int) []string {
	profile := ""
	if m.wsRuntime.ProfileID != nil {
		profile = *m.wsRuntime.ProfileID
	}
	args := ""
	if profile != "" {
		args = " --profile " + profile
	}
	lines := []string{"Restart guide — " + m.wsRuntime.DisplayName()}
	if profile != "" {
		lines = append(lines, "profile: "+profile)
	} else {
		lines = append(lines, "profile: default (none set on this runtime)")
	}
	lines = append(lines, "", "On the machine running the daemon:")
	lines = append(lines, "  1. Check status")
	lines = append(lines, "     multica daemon status"+args+" --output json")
	lines = append(lines, "  2. Restart (keeps the original launch profile)")
	lines = append(lines, "     multica daemon restart"+args)
	lines = append(lines, "  3. Verify")
	lines = append(lines, "     multica daemon status"+args+" --output json")
	lines = append(lines, "", "Profile names must match [a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127};")
	lines = append(lines, "never interpolate untrusted names into these commands.")
	lines = append(lines, "r/esc: back to detail")
	return lines
}

func (m Model) wsRuntimeConnectLines() []string {
	return []string{
		"Connect a remote machine",
		"Runtimes register themselves when the Multica daemon starts —",
		"there is no create POST. On the remote machine run:",
		"",
		"  1. Install the CLI (see release notes)",
		"  2. multica daemon start",
		"  3. multica daemon status --output json",
		"  4. multica daemon logs -f   (troubleshooting)",
		"",
		"Then press r to refresh the list; the new runtime appears online.",
		"Existing runtime offline?  multica daemon restart",
		"",
		"esc back",
	}
}

func (m Model) wsRuntimeFormLines() []string {
	lines := []string{"Edit runtime"}
	if m.rtFormFocus == 0 {
		lines = append(lines, "> custom name: "+m.rtName.Value())
	} else {
		lines = append(lines, "  custom name: "+m.rtName.Value())
	}
	if m.rtFormFocus == 1 {
		lines = append(lines, "> max concurrent: "+m.rtMax.Value())
	} else {
		lines = append(lines, "  max concurrent: "+m.rtMax.Value())
	}
	lines = append(lines, fmt.Sprintf("  visibility: %s (V to cycle)", m.rtVisibility))
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.rtFormErr != nil {
		lines = append(lines, "  "+m.rtFormErr.Error())
	}
	return lines
}

func (m Model) wsRuntimeConfirmLines() []string {
	if m.rtConfirm == "unbind" {
		lines := []string{fmt.Sprintf("Delete runtime %q and unbind %d active agent(s)?", m.wsRuntime.DisplayName(), len(m.rtConflictIDs))}
		for _, n := range m.rtConflictNames {
			lines = append(lines, "  · "+n)
		}
		lines = append(lines, "Agents keep their config and history; they need a new runtime to run.")
		lines = append(lines, "y: delete · n/esc: cancel")
		return lines
	}
	return []string{
		fmt.Sprintf("Delete runtime %q? (y/n)", m.wsRuntime.DisplayName()),
		"y: yes · n/esc: cancel",
	}
}

package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Usage screen (PRIV-232, matrix row #83): dashboard usage by day,
// agent and squad, plus storage and app-call usage. Upstream
// /[workspace]/usage: getDashboardUsageDaily/ByAgent/BySquad,
// getStorageUsage, getAppCallUsage.

type UsageFunc func(ctx context.Context, days int) (daily []api.UsageDaily, byAgent []api.UsageByAgent, bySquad []api.UsageBySquad, storage api.StorageUsage, appCalls api.AppCallUsage, err error)

func (m Model) WithUsage(f UsageFunc) Model { m.usageFn = f; return m }

const (
	usageTabDaily = iota
	usageTabAgents
	usageTabSquads
	usageTabStorage
)

var usageTabs = []string{"Daily", "Agents", "Squads", "Storage & app calls"}
var usageDaysCycle = []int{7, 30, 90}

type usageLoadedMsg struct {
	seq      int
	daily    []api.UsageDaily
	byAgent  []api.UsageByAgent
	bySquad  []api.UsageBySquad
	storage  api.StorageUsage
	appCalls api.AppCallUsage
	err      error
}

// usageCmd returns the model with usageSeq incremented and a cmd whose
// message carries that seq, so applyUsageLoaded can drop stale replies.
func (m Model) usageCmd() (Model, tea.Cmd) {
	f, days := m.usageFn, m.usageDays
	m.usageSeq++
	seq := m.usageSeq
	return m, func() tea.Msg {
		if f == nil {
			return usageLoadedMsg{seq: seq, err: fmt.Errorf("no usage function")}
		}
		d, a, s, st, ac, err := f(context.Background(), days)
		return usageLoadedMsg{seq: seq, daily: d, byAgent: a, bySquad: s, storage: st, appCalls: ac, err: err}
	}
}

func (m Model) applyUsageLoaded(msg usageLoadedMsg) (Model, tea.Cmd) {
	if msg.seq < m.usageSeq {
		return m, nil // stale: a newer period request is in flight
	}
	m.usageLoading = false
	if msg.err != nil {
		m.usageErr = msg.err
		return m, nil
	}
	m.usageDaily, m.usageByAgent, m.usageBySquad = msg.daily, msg.byAgent, msg.bySquad
	m.usageStorage, m.usageAppCalls, m.usageErr, m.usageFetched = msg.storage, msg.appCalls, nil, true
	return m, nil
}

func (m Model) handleUsageKey(key string) (Model, tea.Cmd, bool) {
	switch key {
	case "h", "left":
		m.usageTab = (m.usageTab + len(usageTabs) - 1) % len(usageTabs)
		return m, nil, true
	case "l", "right":
		m.usageTab = (m.usageTab + 1) % len(usageTabs)
		return m, nil, true
	case "r":
		if m.usageLoading {
			return m, nil, true
		}
		m.usageLoading = true
		m, cmd := m.usageCmd()
		return m, cmd, true
	case "+", "=":
		m.usageDays, m.usageLoading = cycleDays(m.usageDays, 1), true
		m, cmd := m.usageCmd()
		return m, cmd, true
	case "-":
		m.usageDays, m.usageLoading = cycleDays(m.usageDays, -1), true
		m, cmd := m.usageCmd()
		return m, cmd, true
	}
	return m, nil, false
}

// cycleDays steps through usageDaysCycle; an unknown period (0 = unset)
// is treated as the default 30, so + goes to 90 and - to 7.
func cycleDays(cur, dir int) int {
	i := 1 // default 30
	for j, d := range usageDaysCycle {
		if d == cur {
			i = j
			break
		}
	}
	return usageDaysCycle[(i+dir+len(usageDaysCycle))%len(usageDaysCycle)]
}

func usageTokens(in, out, cr, cw int64) int64 { return in + out + cr + cw }

func fmtUsageCost(v *int64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf(" · $%.2f", float64(*v)*1e-10)
}

func fmtBytes(b *int64) string {
	if b == nil {
		return "—"
	}
	v := *b
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	f := float64(v)
	for _, u := range units {
		if f < 1024 || u == "TiB" {
			if u == "B" {
				return fmt.Sprintf("%d B", v)
			}
			return fmt.Sprintf("%.1f %s", f, u)
		}
		f /= 1024
	}
	return fmt.Sprintf("%d B", v)
}

func shortID(id string) string {
	r := []rune(id)
	if len(r) > 8 {
		return string(r[:8])
	}
	return id
}

func (m Model) usageBodyLines(width, height int) []string {
	var tabs []string
	for i, name := range usageTabs {
		prefix := "  "
		if i == m.usageTab {
			prefix = "> "
		}
		tabs = append(tabs, prefix+name)
	}
	lines := []string{"> Usage · last " + fmt.Sprint(m.usageDays) + " days", strings.Join(tabs, "   "), ""}
	if m.usageLoading && !m.usageFetched {
		lines = append(lines, "Loading…")
		return lines
	}
	if m.usageErr != nil && !m.usageFetched {
		lines = append(lines, "Error: "+m.usageErr.Error(), "Press r to retry.")
		return lines
	}
	if m.usageErr != nil {
		lines = append(lines, "Refresh failed: "+m.usageErr.Error())
	}
	switch m.usageTab {
	case usageTabDaily:
		lines = append(lines, m.usageDailyLines()...)
	case usageTabAgents:
		lines = append(lines, m.usageAgentLines()...)
	case usageTabSquads:
		lines = append(lines, m.usageSquadLines()...)
	case usageTabStorage:
		lines = append(lines, m.usageStorageLines()...)
	}
	lines = append(lines, "", "h/l tabs · r reload · +/− period")
	for i := range lines {
		lines[i] = truncateRunes(lines[i], width)
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) usageDailyLines() []string {
	if len(m.usageDaily) == 0 {
		return []string{"No usage in this period."}
	}
	rows := append([]api.UsageDaily(nil), m.usageDaily...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	var totalIn, totalOut, totalTasks int64
	for _, r := range rows {
		totalIn += r.InputTokens
		totalOut += r.OutputTokens
		totalTasks += r.TaskCount
	}
	lines := []string{fmt.Sprintf("Totals: %d input · %d output tokens · %d tasks", totalIn, totalOut, totalTasks), ""}
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf(" %s  %s/%s  in %d · out %d · cache %d/%d · %d tasks%s",
			r.Date, dash(r.Provider), dash(r.Model), r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens, r.TaskCount, fmtUsageCost(r.CostUSDTicks)))
	}
	return lines
}

func (m Model) usageAgentLines() []string {
	if len(m.usageByAgent) == 0 {
		return []string{"No agent usage in this period."}
	}
	rows := append([]api.UsageByAgent(nil), m.usageByAgent...)
	sort.Slice(rows, func(i, j int) bool {
		return usageTokens(rows[i].InputTokens, rows[i].OutputTokens, rows[i].CacheReadTokens, rows[i].CacheWriteTokens) >
			usageTokens(rows[j].InputTokens, rows[j].OutputTokens, rows[j].CacheReadTokens, rows[j].CacheWriteTokens)
	})
	lines := []string{fmt.Sprintf("%d agents", len(rows)), ""}
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf(" %s  %s/%s  %d tokens · %d tasks%s",
			shortID(r.AgentID), dash(r.Provider), dash(r.Model),
			usageTokens(r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens), r.TaskCount, fmtUsageCost(r.CostUSDTicks)))
	}
	return lines
}

func (m Model) usageSquadLines() []string {
	if len(m.usageBySquad) == 0 {
		return []string{"No squad usage in this period."}
	}
	rows := append([]api.UsageBySquad(nil), m.usageBySquad...)
	sort.Slice(rows, func(i, j int) bool {
		return usageTokens(rows[i].InputTokens, rows[i].OutputTokens, rows[i].CacheReadTokens, rows[i].CacheWriteTokens) >
			usageTokens(rows[j].InputTokens, rows[j].OutputTokens, rows[j].CacheReadTokens, rows[j].CacheWriteTokens)
	})
	lines := []string{fmt.Sprintf("%d squad/agent rows", len(rows)), ""}
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf(" squad %s · agent %s  %s/%s  %d tokens · %d tasks%s",
			shortID(r.SquadID), shortID(r.AgentID), dash(r.Provider), dash(r.Model),
			usageTokens(r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens), r.TaskCount, fmtUsageCost(r.CostUSDTicks)))
	}
	return lines
}

func (m Model) usageStorageLines() []string {
	st := m.usageStorage
	lines := []string{"Storage", fmt.Sprintf(" action: %s", dash(st.Action)), fmt.Sprintf(" used: %s · limit: %s", fmtBytes(st.UsedBytes), fmtBytes(st.LimitBytes))}
	if st.Reached != nil {
		lines = append(lines, fmt.Sprintf(" limit reached: %v", *st.Reached))
	}
	if st.UsedBytes != nil && st.LimitBytes != nil && *st.LimitBytes > 0 {
		lines = append(lines, fmt.Sprintf(" %.1f%% of limit", 100*float64(*st.UsedBytes)/float64(*st.LimitBytes)))
	}
	ac := m.usageAppCalls
	lines = append(lines, "", "App calls", fmt.Sprintf(" action: %s", dash(ac.Action)))
	if ac.Used != nil && ac.Limit != nil {
		lines = append(lines, fmt.Sprintf(" used: %d · limit: %d", *ac.Used, *ac.Limit))
	} else {
		lines = append(lines, " used: — · limit: —")
	}
	if ac.Reached != nil {
		lines = append(lines, fmt.Sprintf(" limit reached: %v", *ac.Reached))
	}
	if ac.ResetAt != nil && *ac.ResetAt != "" {
		lines = append(lines, " reset: "+*ac.ResetAt)
	}
	if len(ac.Members) > 0 {
		members := append([]api.AppCallMember(nil), ac.Members...)
		sort.Slice(members, func(i, j int) bool { return members[i].Calls > members[j].Calls })
		lines = append(lines, "", " Top members:")
		for _, mb := range members {
			id := "—"
			if mb.UserID != nil && *mb.UserID != "" {
				id = shortID(*mb.UserID)
			}
			lines = append(lines, fmt.Sprintf("  %s · %d calls", id, mb.Calls))
		}
	}
	return lines
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

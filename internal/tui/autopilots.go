package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Autopilots screen (PRIV-217, matrix rows 67, 68, 70): list/details,
// CRUD with a webhook trigger, runs and workspace system wakeups.
// Reuses the workspace list machinery, with dedicated modes.

type AutopilotsFunc func(ctx context.Context, status string) ([]api.Autopilot, error)
type AutopilotFunc func(ctx context.Context, id string) (api.Autopilot, []api.AutopilotTrigger, error)
type CreateAutopilotFunc func(ctx context.Context, req api.CreateAutopilotRequest) (api.Autopilot, error)
type UpdateAutopilotFunc func(ctx context.Context, id string, req api.UpdateAutopilotRequest) (api.Autopilot, error)
type DeleteAutopilotFunc func(ctx context.Context, id string) error
type CreateTriggerFunc func(ctx context.Context, autopilotID string, req api.CreateAutopilotTriggerRequest) (api.AutopilotTrigger, error)
type DeleteTriggerFunc func(ctx context.Context, autopilotID, triggerID string) error
type AutopilotRunsFunc func(ctx context.Context, id string, limit int) ([]api.AutopilotRun, error)
type AutopilotRunFunc func(ctx context.Context, autopilotID, runID string) (api.AutopilotRun, error)
type TriggerAutopilotFunc func(ctx context.Context, id string) (api.AutopilotRun, error)
type SystemWakeupsFunc func(ctx context.Context) ([]api.WorkspaceSystemWakeup, error)
type AutopilotDeliveriesFunc func(ctx context.Context, id string, limit int) ([]api.WebhookDelivery, error)

func (m Model) WithAutopilotDeliveries(f AutopilotDeliveriesFunc) Model {
	m.autoDeliveriesFn = f
	return m
}

func (m Model) WithAutopilots(list AutopilotsFunc, get AutopilotFunc, create CreateAutopilotFunc, update UpdateAutopilotFunc, del DeleteAutopilotFunc, createTrig CreateTriggerFunc, delTrig DeleteTriggerFunc, runs AutopilotRunsFunc, run AutopilotRunFunc, trigger TriggerAutopilotFunc, wakeups SystemWakeupsFunc) Model {
	m.autoListFn, m.autoGetFn, m.autoCreateFn, m.autoUpdateFn, m.autoDeleteFn = list, get, create, update, del
	m.autoCreateTrigFn, m.autoDeleteTrigFn, m.autoRunsFn, m.autoRunFn, m.autoTriggerFn, m.autoWakeupsFn = createTrig, delTrig, runs, run, trigger, wakeups
	return m
}

const (
	wsAutoDetail wsMode = 210 + iota
	wsAutoForm
	wsAutoConfirm
	wsAutoWebhook
	wsAutoSchedule
	wsAutoRun
	wsAutoTemplates
	wsAutoDeliveries
	wsAutoSubscribers
)

type autoDeliveriesMsg struct {
	deliveries []api.WebhookDelivery
	err        error
}

type autoDetailMsg struct {
	auto     api.Autopilot
	triggers []api.AutopilotTrigger
	runs     []api.AutopilotRun
	wakeups  []api.WorkspaceSystemWakeup
	err      error
}
type autoRunMsg struct {
	run api.AutopilotRun
	err error
}
type autoActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool
}

func (m Model) wsFilteredAutopilots() []api.Autopilot {
	var out []api.Autopilot
	for _, a := range m.wsAutopilots {
		if m.wsStatusFilter != "" && a.Status != m.wsStatusFilter {
			continue
		}
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(a.Title), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (m Model) autoOpen(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsCursor, m.wsScroll, m.wsDetailLoading, m.autoTriggerCursor = wsAutoDetail, id, 0, 0, true, 0
	get, runs, wakeups := m.autoGetFn, m.autoRunsFn, m.autoWakeupsFn
	return m, func() tea.Msg {
		var msg autoDetailMsg
		if get == nil {
			msg.err = fmt.Errorf("no autopilot function")
			return msg
		}
		msg.auto, msg.triggers, msg.err = get(context.Background(), id)
		if msg.err == nil && runs != nil {
			msg.runs, msg.err = runs(context.Background(), id, api.DefaultIssueLimit)
		}
		if msg.err == nil && wakeups != nil {
			msg.wakeups, _ = wakeups(context.Background())
		}
		if msg.triggers == nil {
			msg.triggers = []api.AutopilotTrigger{}
		}
		if msg.runs == nil {
			msg.runs = []api.AutopilotRun{}
		}
		return msg
	}
}

func (m Model) applyAutoDetail(msg autoDetailMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	m.wsAuto, m.wsAutoTriggers, m.wsAutoRuns, m.wsWakeups = msg.auto, msg.triggers, msg.runs, msg.wakeups
	m.wsCursor, m.autoTriggerCursor = 0, 0
	return m, nil
}

func (m Model) applyAutoDeliveries(msg autoDeliveriesMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.autoDeliveriesErr, m.wsAutoDeliveries, m.wsScroll = msg.err, []api.WebhookDelivery{}, 0
		return m, nil
	}
	m.autoDeliveriesErr, m.wsAutoDeliveries, m.wsScroll = nil, msg.deliveries, 0
	if m.wsAutoDeliveries == nil {
		m.wsAutoDeliveries = []api.WebhookDelivery{}
	}
	return m, nil
}

func (m Model) applyAutoRun(msg autoRunMsg) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailLoading = wsAutoRun, false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	m.wsAutoRun = msg.run
	return m, nil
}

func (m Model) applyAutoAction(msg autoActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		if m.wsMode == wsAutoSubscribers {
			m.autoSubsErr, m.wsDetailLoading, m.wsDetailErr = msg.err, false, nil
			return m, nil
		}
		m.autoFormErr, m.autoSaving = msg.err, false
		m.wsDetailLoading, m.wsDetailErr = false, msg.err
		return m, nil
	}
	m.wsNotice, m.autoSaving = msg.notice, false
	if msg.toList {
		m.wsMode, m.wsDetailErr = wsList, nil
		return m, m.wsListCmd(ScreenAutopilots)
	}
	if msg.refresh {
		return m.autoOpen(m.wsDetailID)
	}
	return m, m.wsListCmd(ScreenAutopilots)
}

func (m Model) autoFormCmd(edit bool, a api.Autopilot) Model {
	m.wsMode, m.autoFormEdit, m.autoFormID, m.autoFormFocus, m.autoFormErr, m.autoTemplate = wsAutoForm, edit, a.ID, 0, nil, nil
	m.autoExecMode, m.autoStatus = "create_issue", "active"
	if edit {
		m.autoExecMode, m.autoStatus = a.ExecutionMode, a.Status
		if m.autoExecMode == "" {
			m.autoExecMode = "create_issue"
		}
		if m.autoStatus == "" {
			m.autoStatus = "active"
		}
	}
	nt := textarea.New()
	nt.Placeholder = "Autopilot title"
	nt.SetValue(a.Title)
	nd := textarea.New()
	nd.Placeholder = "Description (optional)"
	if a.Description != nil {
		nd.SetValue(*a.Description)
	}
	na := textarea.New()
	na.Placeholder = "Assignee ID (agent or squad)"
	na.SetValue(a.AssigneeID)
	m.autoTitle, m.autoDesc, m.autoAssignee = &nt, &nd, &na
	m.autoTitle.Focus()
	return m
}

func (m Model) autoSubmit() (Model, tea.Cmd) {
	title := strings.TrimSpace(m.autoTitle.Value())
	assignee := strings.TrimSpace(m.autoAssignee.Value())
	if title == "" {
		m.autoFormErr = fmt.Errorf("title is required")
		return m, nil
	}
	if assignee == "" {
		m.autoFormErr = fmt.Errorf("assignee ID is required")
		return m, nil
	}
	m.autoSaving = true
	create, update, edit, id := m.autoCreateFn, m.autoUpdateFn, m.autoFormEdit, m.autoFormID
	createTrig, tpl := m.autoCreateTrigFn, m.autoTemplate
	m.autoTemplate = nil
	desc, mode, status := strings.TrimSpace(m.autoDesc.Value()), m.autoExecMode, m.autoStatus
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return autoActionMsg{err: fmt.Errorf("no update function")}
			}
			if _, err := update(context.Background(), id, api.UpdateAutopilotRequest{
				Title: api.StrPtr(title), Description: api.StrPtr(desc),
				AssigneeID: api.StrPtr(assignee), Status: api.StrPtr(status),
				ExecutionMode: api.StrPtr(mode),
			}); err != nil {
				return autoActionMsg{err: err}
			}
			return autoActionMsg{notice: "Autopilot updated", refresh: true}
		}
		if create == nil {
			return autoActionMsg{err: fmt.Errorf("no create function")}
		}
		created, err := create(context.Background(), api.CreateAutopilotRequest{
			Title: title, Description: desc, AssigneeID: assignee, AssigneeType: "agent", ExecutionMode: mode,
		})
		if err != nil {
			return autoActionMsg{err: err}
		}
		// A template's schedule is added as a trigger after creation,
		// mirroring upstream's initialSchedule on the create dialog.
		if tpl != nil && createTrig != nil {
			if _, err := createTrig(context.Background(), created.ID, api.CreateAutopilotTriggerRequest{Kind: "schedule", CronExpression: tpl.Cron, Label: tpl.Title}); err != nil {
				return autoActionMsg{err: err}
			}
		}
		return autoActionMsg{notice: "Autopilot created", toList: true}
	}
}

func (m Model) autoConfirmCmd(action, triggerID string) (Model, tea.Cmd) {
	m.wsMode, m.autoConfirm, m.autoConfirmTriggerID = wsAutoConfirm, action, triggerID
	return m, nil
}

func (m Model) autoDoConfirm() (Model, tea.Cmd) {
	action, id, trigID := m.autoConfirm, m.wsDetailID, m.autoConfirmTriggerID
	del, delTrig := m.autoDeleteFn, m.autoDeleteTrigFn
	return m, func() tea.Msg {
		var err error
		switch action {
		case "delete":
			if del != nil {
				err = del(context.Background(), id)
			}
			if err != nil {
				return autoActionMsg{err: err}
			}
			return autoActionMsg{notice: "Autopilot deleted", toList: true}
		case "delete-trigger":
			if delTrig != nil {
				err = delTrig(context.Background(), id, trigID)
			}
			if err != nil {
				return autoActionMsg{err: err}
			}
			return autoActionMsg{notice: "Trigger deleted", refresh: true}
		}
		return autoActionMsg{notice: "Done", refresh: true}
	}
}

func (m Model) autoOpenWebhook() (Model, tea.Cmd) {
	m.wsMode, m.autoWebhookErr = wsAutoWebhook, nil
	m.autoWebhookLabel = newTA()
	m.autoWebhookLabel.Placeholder = "Webhook label (optional)"
	m.autoWebhookLabel.Focus()
	return m, nil
}

func (m Model) autoSubmitWebhook() (Model, tea.Cmd) {
	f, id := m.autoCreateTrigFn, m.wsDetailID
	label := strings.TrimSpace(m.autoWebhookLabel.Value())
	return m, func() tea.Msg {
		if f == nil {
			return autoActionMsg{err: fmt.Errorf("no create-trigger function")}
		}
		if _, err := f(context.Background(), id, api.CreateAutopilotTriggerRequest{Kind: "webhook", Label: label}); err != nil {
			return autoActionMsg{err: err}
		}
		return autoActionMsg{notice: "Webhook trigger added", refresh: true}
	}
}

func (m Model) autoOpenSchedule() (Model, tea.Cmd) {
	m.wsMode, m.autoScheduleErr = wsAutoSchedule, nil
	m.autoCron, m.autoTimezone, m.autoScheduleLabel = newTA(), newTA(), newTA()
	m.autoCron.Placeholder = "Cron expression (e.g. 0 9 * * *)"
	m.autoTimezone.Placeholder = "Timezone (e.g. Europe/Warsaw, optional)"
	m.autoScheduleLabel.Placeholder = "Schedule label (optional)"
	m.autoCron.Focus()
	return m, nil
}

func (m Model) autoSubmitSchedule() (Model, tea.Cmd) {
	f, id := m.autoCreateTrigFn, m.wsDetailID
	cron := strings.TrimSpace(m.autoCron.Value())
	if cron == "" {
		m.autoScheduleErr = fmt.Errorf("cron expression is required")
		return m, nil
	}
	tz, label := strings.TrimSpace(m.autoTimezone.Value()), strings.TrimSpace(m.autoScheduleLabel.Value())
	return m, func() tea.Msg {
		if f == nil {
			return autoActionMsg{err: fmt.Errorf("no create-trigger function")}
		}
		if _, err := f(context.Background(), id, api.CreateAutopilotTriggerRequest{Kind: "schedule", CronExpression: cron, Timezone: tz, Label: label}); err != nil {
			return autoActionMsg{err: err}
		}
		return autoActionMsg{notice: "Schedule trigger added", refresh: true}
	}
}

func (m Model) autoTogglePause() (Model, tea.Cmd) {
	next := "paused"
	if m.wsAuto.Status == "paused" {
		next = "active"
	}
	f, id := m.autoUpdateFn, m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return autoActionMsg{err: fmt.Errorf("no update function")}
		}
		if _, err := f(context.Background(), id, api.UpdateAutopilotRequest{Status: api.StrPtr(next)}); err != nil {
			return autoActionMsg{err: err}
		}
		return autoActionMsg{notice: "Autopilot " + next, refresh: true}
	}
}

func (m Model) autoOpenRun(runID string) (Model, tea.Cmd) {
	m.wsMode, m.wsScroll, m.wsDetailLoading = wsAutoRun, 0, true
	f := m.autoRunFn
	return m, func() tea.Msg {
		if f == nil {
			return autoRunMsg{err: fmt.Errorf("no autopilot run function")}
		}
		r, err := f(context.Background(), m.wsDetailID, runID)
		return autoRunMsg{run: r, err: err}
	}
}

func (m Model) autoTriggerNow() (Model, tea.Cmd) {
	m.wsDetailLoading, m.wsNotice = true, ""
	f, id := m.autoTriggerFn, m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return autoActionMsg{err: fmt.Errorf("no trigger function")}
		}
		r, err := f(context.Background(), id)
		if err != nil {
			return autoActionMsg{err: err}
		}
		return autoRunMsg{run: r, err: nil} // land on the new run
	}
}

func (m Model) autoOpenTemplates() (Model, tea.Cmd) {
	m.wsMode, m.autoTemplateCursor = wsAutoTemplates, 0
	return m, nil
}

func (m Model) autoApplyTemplate() (Model, tea.Cmd) {
	tpls := api.AutopilotTemplates()
	if m.autoTemplateCursor < 0 || m.autoTemplateCursor >= len(tpls) {
		return m, nil
	}
	tpl := tpls[m.autoTemplateCursor]
	m = m.autoFormCmd(false, api.Autopilot{Title: tpl.Title})
	m.autoDesc.SetValue(tpl.Prompt)
	t := tpl
	m.autoTemplate = &t
	return m, nil
}

func (m Model) autoOpenDeliveries() (Model, tea.Cmd) {
	m.wsMode, m.wsDetailLoading, m.wsScroll, m.autoDeliveriesErr = wsAutoDeliveries, true, 0, nil
	f, id := m.autoDeliveriesFn, m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return autoDeliveriesMsg{err: fmt.Errorf("no deliveries function")}
		}
		d, err := f(context.Background(), id, api.DefaultIssueLimit)
		return autoDeliveriesMsg{deliveries: d, err: err}
	}
}

func (m Model) autoOpenSubscribers() (Model, tea.Cmd) {
	var ids []string
	for _, s := range m.wsAuto.Subscribers {
		ids = append(ids, s.UserID)
	}
	m.wsMode, m.autoSubsErr = wsAutoSubscribers, nil
	m.autoSubscribers = newTA()
	m.autoSubscribers.Placeholder = "Member user IDs, comma-separated (empty clears)"
	m.autoSubscribers.SetValue(strings.Join(ids, ", "))
	m.autoSubscribers.Focus()
	return m, nil
}

func (m Model) autoSubmitSubscribers() (Model, tea.Cmd) {
	// Preserve the user_type of IDs already on the autopilot; new IDs
	// default to "member" (upstream's only subscriber type).
	types := map[string]string{}
	for _, s := range m.wsAuto.Subscribers {
		types[s.UserID] = s.UserType
	}
	seen := map[string]bool{}
	var subs []api.AutopilotSubscriberInput
	for _, part := range strings.FieldsFunc(m.autoSubscribers.Value(), func(r rune) bool {
		return r == ',' || r == ' ' || r == '	' || r == '\n'
	}) {
		if part == "" || seen[part] {
			continue
		}
		seen[part] = true
		typ := types[part]
		if typ == "" {
			typ = "member"
		}
		subs = append(subs, api.AutopilotSubscriberInput{UserType: typ, UserID: part})
	}
	if subs == nil {
		subs = []api.AutopilotSubscriberInput{}
	}
	f, id := m.autoUpdateFn, m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return autoActionMsg{err: fmt.Errorf("no update function")}
		}
		if _, err := f(context.Background(), id, api.UpdateAutopilotRequest{Subscribers: &subs}); err != nil {
			return autoActionMsg{err: err}
		}
		return autoActionMsg{notice: "Subscribers updated", refresh: true}
	}
}

func (m Model) handleAutoKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsAutoForm:
		if m.autoSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			dir := 1
			if key == "shift+tab" {
				dir = -1
			}
			m.autoFormFocus = (m.autoFormFocus + dir + 3) % 3
			m.autoTitle.Blur()
			m.autoDesc.Blur()
			m.autoAssignee.Blur()
			switch m.autoFormFocus {
			case 0:
				m.autoTitle.Focus()
			case 1:
				m.autoDesc.Focus()
			case 2:
				m.autoAssignee.Focus()
			}
			return m, nil, true
		case "ctrl+s", "ctrl+enter":
			m2, c := m.autoSubmit()
			return m2, c, true
		case "E":
			if m.autoFormFocus == 0 {
				m.autoExecMode = cycle(api.AutopilotExecutionModes, m.autoExecMode, 1)
				return m, nil, true
			}
		case "S":
			if m.autoFormFocus == 0 && m.autoFormEdit {
				m.autoStatus = cycle(api.AutopilotStatuses, m.autoStatus, 1)
				return m, nil, true
			}
		case "esc":
			if m.autoFormEdit {
				m2, c := m.autoOpen(m.autoFormID)
				return m2, c, true
			}
			m.wsMode = wsList
			return m, nil, true
		}
		switch m.autoFormFocus {
		case 0:
			var cmd tea.Cmd
			m.autoTitle, cmd = updTA(m.autoTitle, msg)
			return m, cmd, true
		case 1:
			var cmd tea.Cmd
			m.autoDesc, cmd = updTA(m.autoDesc, msg)
			return m, cmd, true
		default:
			var cmd tea.Cmd
			m.autoAssignee, cmd = updTA(m.autoAssignee, msg)
			return m, cmd, true
		}
	case wsAutoConfirm:
		switch key {
		case "y":
			m2, c := m.autoDoConfirm()
			return m2, c, true
		case "n", "esc":
			m2, c := m.autoOpen(m.wsDetailID)
			return m2, c, true
		}
		return m, nil, true
	case wsAutoWebhook:
		switch key {
		case "ctrl+s", "ctrl+enter", "enter":
			m2, c := m.autoSubmitWebhook()
			return m2, c, true
		case "esc":
			m2, c := m.autoOpen(m.wsDetailID)
			return m2, c, true
		}
		var cmd tea.Cmd
		m.autoWebhookLabel, cmd = updTA(m.autoWebhookLabel, msg)
		return m, cmd, true
	case wsAutoSchedule:
		fields := []*textarea.Model{m.autoCron, m.autoTimezone, m.autoScheduleLabel}
		switch key {
		case "tab", "shift+tab":
			dir := 1
			if key == "shift+tab" {
				dir = -1
			}
			cur := 0
			for i, f := range fields {
				if f.Focused() {
					cur = i
					break
				}
			}
			fields[cur].Blur()
			fields[(cur+dir+len(fields))%len(fields)].Focus()
			return m, nil, true
		case "ctrl+s", "ctrl+enter", "enter":
			m2, c := m.autoSubmitSchedule()
			return m2, c, true
		case "esc":
			m2, c := m.autoOpen(m.wsDetailID)
			return m2, c, true
		}
		for i, f := range fields {
			if f.Focused() {
				var cmd tea.Cmd
				fields[i], cmd = updTA(fields[i], msg)
				return m, cmd, true
			}
		}
		var cmd tea.Cmd
		m.autoCron, cmd = updTA(m.autoCron, msg)
		return m, cmd, true
	case wsAutoTemplates:
		switch key {
		case "up", "k":
			m.autoTemplateCursor = clampCursor(m.autoTemplateCursor-1, len(api.AutopilotTemplates()))
			return m, nil, true
		case "down", "j":
			m.autoTemplateCursor = clampCursor(m.autoTemplateCursor+1, len(api.AutopilotTemplates()))
			return m, nil, true
		case "enter":
			m2, c := m.autoApplyTemplate()
			return m2, c, true
		case "esc", "q":
			m.wsMode = wsList
			return m, nil, true
		}
		return m, nil, true
	case wsAutoDeliveries:
		switch key {
		case "esc", "b":
			m2, c := m.autoOpen(m.wsDetailID)
			return m2, c, true
		case "up", "k":
			if m.wsScroll > 0 {
				m.wsScroll--
			}
			return m, nil, true
		case "down", "j":
			if m.wsScroll < len(m.wsAutoDeliveries) {
				m.wsScroll++
			}
			return m, nil, true
		}
		return m, nil, true
	case wsAutoSubscribers:
		switch key {
		case "ctrl+s", "ctrl+enter", "enter":
			m2, c := m.autoSubmitSubscribers()
			return m2, c, true
		case "esc":
			m2, c := m.autoOpen(m.wsDetailID)
			return m2, c, true
		}
		var cmd tea.Cmd
		m.autoSubscribers, cmd = updTA(m.autoSubscribers, msg)
		return m, cmd, true
	case wsAutoRun:
		if key == "esc" || key == "b" {
			m2, c := m.autoOpen(m.wsDetailID)
			return m2, c, true
		}
		return m, nil, true
	}
	// List / detail actions; other keys fall through to generic handling.
	cur := func() (api.Autopilot, bool) {
		if m.wsMode == wsAutoDetail {
			return m.wsAuto, m.wsAuto.ID != ""
		}
		f := m.wsFilteredAutopilots()
		if m.wsCursor < len(f) {
			return f[m.wsCursor], true
		}
		return api.Autopilot{}, false
	}
	switch key {
	case "G":
		if m.wsMode == wsList {
			m2, c := m.autoOpenTemplates()
			return m2, c, true
		}
	case "v":
		if m.wsMode == wsAutoDetail && m.wsAuto.ID != "" {
			m2, c := m.autoOpenDeliveries()
			return m2, c, true
		}
	case "u":
		if m.wsMode == wsAutoDetail && m.wsAuto.ID != "" {
			m2, c := m.autoOpenSubscribers()
			return m2, c, true
		}
	case "n":
		if m.wsMode == wsList {
			return m.autoFormCmd(false, api.Autopilot{}), nil, true
		}
	case "e":
		if a, ok := cur(); ok {
			return m.autoFormCmd(true, a), nil, true
		}
	case "d":
		if a, ok := cur(); ok {
			m.wsDetailID = a.ID
			m2, c := m.autoConfirmCmd("delete", "")
			return m2, c, true
		}
	case "w":
		if m.wsMode == wsAutoDetail && m.wsAuto.ID != "" {
			m2, c := m.autoOpenWebhook()
			return m2, c, true
		}
	case "s":
		if m.wsMode == wsAutoDetail && m.wsAuto.ID != "" {
			m2, c := m.autoOpenSchedule()
			return m2, c, true
		}
	case "p":
		if m.wsMode == wsAutoDetail && m.wsAuto.ID != "" {
			m2, c := m.autoTogglePause()
			return m2, c, true
		}
	case "T":
		if m.wsMode == wsAutoDetail && m.wsAuto.ID != "" {
			m2, c := m.autoTriggerNow()
			return m2, c, true
		}
	case "x":
		if m.wsMode == wsAutoDetail && m.autoTriggerCursor < len(m.wsAutoTriggers) {
			m2, c := m.autoConfirmCmd("delete-trigger", m.wsAutoTriggers[m.autoTriggerCursor].ID)
			return m2, c, true
		}
	}
	return m, nil, false
}

func (m Model) wsAutoRow(a api.Autopilot, width int) string {
	line := a.Title
	if line == "" {
		line = a.ID
	}
	line += fmt.Sprintf(" · [%s]", a.Status)
	if len(a.TriggerKinds) > 0 {
		line += " · " + strings.Join(a.TriggerKinds, ",")
	}
	if a.NextRunAt != nil && *a.NextRunAt != "" {
		line += " · next " + formatUpdated(*a.NextRunAt)
	}
	if width >= 100 && a.UpdatedAt != "" {
		line += " · " + formatUpdated(a.UpdatedAt)
	}
	return line
}

func (m Model) wsAutoLines(width, height int) []string {
	a := m.wsAuto
	var lines []string
	lines = append(lines, a.Title)
	if a.Description != nil && *a.Description != "" {
		lines = append(lines, *a.Description)
	}
	lines = append(lines, fmt.Sprintf("status: %s · %s: %s · mode: %s", a.Status, orDefault(a.AssigneeType, "agent"), a.AssigneeID, a.ExecutionMode))
	if a.LastRunAt != nil && *a.LastRunAt != "" {
		lines = append(lines, "last run: "+formatUpdated(*a.LastRunAt))
	}
	lines = append(lines, "", "Triggers (↑/↓, x delete, w add webhook):")
	if len(m.wsAutoTriggers) == 0 {
		lines = append(lines, "  No triggers yet. Press w to add a webhook trigger.")
	}
	for _, t := range m.wsAutoTriggers {
		loc := ""
		if t.WebhookURL != nil && *t.WebhookURL != "" {
			loc = *t.WebhookURL
		} else if t.WebhookPath != nil && *t.WebhookPath != "" {
			loc = *t.WebhookPath
		} else if t.CronExpression != nil && *t.CronExpression != "" {
			loc = *t.CronExpression
		}
		label := ""
		if t.Label != nil {
			label = *t.Label
		}
		lines = append(lines, fmt.Sprintf("  %s %s %s%s", t.Kind, label, loc, map[bool]string{true: " (disabled)", false: ""}[!t.Enabled]))
	}
	lines = append(lines, "", "Runs (Enter opens):")
	if len(m.wsAutoRuns) == 0 {
		lines = append(lines, "  No runs yet. Press T to run now.")
	}
	for _, r := range m.wsAutoRuns {
		lines = append(lines, fmt.Sprintf("  %s %s · %s", r.Status, r.Source, formatUpdated(r.TriggeredAt)))
	}
	if len(m.wsWakeups) > 0 {
		lines = append(lines, "", "Workspace system wakeups:")
		for _, w := range m.wsWakeups {
			lines = append(lines, fmt.Sprintf("  %s enabled=%v · customized=%d", w.Rule, w.Enabled, w.Customized))
		}
	}
	lines = append(lines, "", "Subscribers (u to edit):")
	if len(a.Subscribers) == 0 {
		lines = append(lines, "  No subscribers.")
	}
	for _, s := range a.Subscribers {
		lines = append(lines, fmt.Sprintf("  %s %s", s.UserType, s.UserID))
	}
	if m.autoFormErr != nil {
		lines = append(lines, "error: "+m.autoFormErr.Error())
	}
	lines = append(lines, "", "n new · G templates · e edit · d delete · w webhook trigger · s schedule trigger · p pause/resume · T run now · v deliveries · u subscribers · esc back")
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) wsAutoFormLines() []string {
	verb := "New autopilot"
	if m.autoFormEdit {
		verb = "Edit autopilot"
	}
	fields := []struct {
		label, value string
	}{{"title", m.autoTitle.Value()}, {"description", m.autoDesc.Value()}, {"assignee ID", m.autoAssignee.Value()}}
	lines := []string{verb}
	for i, f := range fields {
		prefix := "  "
		if i == m.autoFormFocus {
			prefix = "> "
		}
		lines = append(lines, prefix+f.label+": "+f.value)
	}
	lines = append(lines, fmt.Sprintf("  execution mode: %s (E to cycle)", m.autoExecMode))
	if m.autoTemplate != nil {
		lines = append(lines, fmt.Sprintf("  template: %s · schedule %s (added on save)", m.autoTemplate.Title, m.autoTemplate.Schedule))
	}
	if m.autoFormEdit {
		lines = append(lines, fmt.Sprintf("  status: %s (S to cycle)", m.autoStatus))
	}
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.autoFormErr != nil {
		lines = append(lines, "  "+m.autoFormErr.Error())
	}
	return lines
}

func (m Model) wsAutoConfirmLines() []string {
	if m.autoConfirm == "delete-trigger" {
		return []string{"Confirm delete trigger " + m.autoConfirmTriggerID + "? (y/n)", "y: yes · n/esc: cancel"}
	}
	return []string{fmt.Sprintf("Confirm delete autopilot %q? (y/n)", m.wsDetailID), "y: yes · n/esc: cancel"}
}

func (m Model) wsAutoWebhookLines() []string {
	return []string{
		"New webhook trigger",
		"> label: " + m.autoWebhookLabel.Value(),
		"enter/ctrl+s: create · esc: cancel",
	}
}

func (m Model) wsAutoScheduleLines() []string {
	focus := func(f *textarea.Model, label string) string {
		prefix := "  "
		if f.Focused() {
			prefix = "> "
		}
		return prefix + label + ": " + f.Value()
	}
	lines := []string{"New schedule trigger",
		focus(m.autoCron, "cron"), focus(m.autoTimezone, "timezone"), focus(m.autoScheduleLabel, "label"),
		"tab: switch field · enter/ctrl+s: create · esc: cancel"}
	if m.autoScheduleErr != nil {
		lines = append(lines, "  "+m.autoScheduleErr.Error())
	}
	return lines
}

func (m Model) wsAutoRunLines(width, height int) []string {
	r := m.wsAutoRun
	lines := []string{fmt.Sprintf("Run %s · %s", r.ID, r.Status)}
	lines = append(lines, fmt.Sprintf("source: %s · triggered %s", r.Source, formatUpdated(r.TriggeredAt)))
	if r.CompletedAt != nil && *r.CompletedAt != "" {
		lines = append(lines, "completed: "+formatUpdated(*r.CompletedAt))
	}
	if r.FailureReason != nil && *r.FailureReason != "" {
		lines = append(lines, "failure: "+*r.FailureReason)
	}
	if r.IssueID != nil && *r.IssueID != "" {
		lines = append(lines, "issue: "+*r.IssueID)
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) wsAutoTemplateLines(width, height int) []string {
	lines := []string{"Autopilot templates (Enter applies, esc back)"}
	for i, tpl := range api.AutopilotTemplates() {
		prefix := "  "
		if i == m.autoTemplateCursor {
			prefix = "> "
		}
		lines = append(lines, truncateRunes(prefix+tpl.Title+" · "+tpl.Schedule+" · "+tpl.Summary, width))
	}
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) wsAutoDeliveryLines(width, height int) []string {
	lines := []string{fmt.Sprintf("Webhook deliveries for %s (↑/↓ scroll, esc back)", m.wsDetailID)}
	if m.wsDetailLoading {
		lines = append(lines, "  Loading…")
		return lines
	}
	if len(m.wsAutoDeliveries) == 0 {
		lines = append(lines, "  No deliveries yet.")
	}
	if m.autoDeliveriesErr != nil {
		lines = append(lines, "error: "+m.autoDeliveriesErr.Error())
	}
	for _, d := range m.wsAutoDeliveries {
		loc := d.Status
		if d.Event != "" {
			loc += " " + d.Event
		}
		loc += " · " + d.Provider
		if d.ResponseStatus != nil {
			loc += fmt.Sprintf(" · HTTP %d", *d.ResponseStatus)
		}
		if d.Error != nil && *d.Error != "" {
			loc += " · error: " + *d.Error
		} else if d.ReasonCode != nil && *d.ReasonCode != "" {
			loc += " · " + *d.ReasonCode
		}
		lines = append(lines, fmt.Sprintf("  %s %s · %s", d.ID, loc, formatUpdated(d.ReceivedAt)))
	}
	if m.wsScroll > 0 && m.wsScroll < len(lines) {
		lines = lines[m.wsScroll:]
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) wsAutoSubscribersLines() []string {
	lines := []string{"Subscribers — member user IDs, comma-separated (empty clears)"}
	lines = append(lines, "> "+m.autoSubscribers.Value())
	lines = append(lines, "enter/ctrl+s: save · esc: cancel")
	if m.autoSubsErr != nil {
		lines = append(lines, "  "+m.autoSubsErr.Error())
	}
	return lines
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func clampCursor(cur, n int) int {
	if cur < 0 {
		return 0
	}
	if cur >= n {
		return n - 1
	}
	return cur
}

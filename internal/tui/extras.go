package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// P2 extras (PRIV-238, matrix rows 60, 64, 65, 74, 75, 76):
// squad export/import, Qoder connection, local skills, chat wakeups,
// pinned chat agents, pending chat tasks. Entry keys: squad detail
// e/i, chat list w, runtimes list q/s. Esc leaves.

type SquadExportFunc func(ctx context.Context, id string) (string, []byte, error)
type SquadImportFunc func(ctx context.Context, req api.ImportSquadRequest) (api.Issue, error)
type QoderGetFunc func(ctx context.Context, wsID string) (api.QoderConnection, error)
type QoderSaveFunc func(ctx context.Context, wsID string, in api.QoderInput) (api.QoderConnection, error)
type QoderResumeFunc func(ctx context.Context, wsID string, in api.QoderInput) (api.QoderConnection, error)
type QoderCheckFunc func(ctx context.Context, wsID string, in api.QoderInput) error
type QoderStopFunc func(ctx context.Context, wsID string) (api.QoderConnection, error)
type QoderDisconnectFunc func(ctx context.Context, wsID string, ids []string) (api.QoderConnection, error)
type QoderEnvsFunc func(ctx context.Context, wsID, token, baseURL string) ([]map[string]any, error)
type SkillListFunc func(ctx context.Context, runtimeID string) ([]api.RuntimeLocalSkillSummary, error)
type SkillImportFunc func(ctx context.Context, runtimeID, skillKey string) (string, error)
type ChatWakeupsFunc func(ctx context.Context, sessionID string) ([]api.ChatWakeup, error)
type MyChatWakeupsFunc func(ctx context.Context) ([]api.ChatWakeup, error)
type ChatWakeupActionFunc func(ctx context.Context, sessionID, wakeupID, action string) error
type ChatPinnedListFunc func(ctx context.Context) ([]api.ChatPinnedAgent, error)
type ChatPinFunc func(ctx context.Context, agentID string) error
type ChatUnpinFunc func(ctx context.Context, agentID string) error
type PendingTasksFunc func(ctx context.Context) ([]api.PendingChatTaskItem, error)
type ClearPendingFunc func(ctx context.Context, sessionID string) error

func (m Model) WithExtras(export SquadExportFunc, imp SquadImportFunc,
	qGet QoderGetFunc, qSave QoderSaveFunc, qResume QoderResumeFunc, qCheck QoderCheckFunc,
	qStop QoderStopFunc, qDisc QoderDisconnectFunc, qEnv QoderEnvsFunc,
	skillList SkillListFunc, skillImp SkillImportFunc,
	wake ChatWakeupsFunc, myWake MyChatWakeupsFunc, wakeAct ChatWakeupActionFunc,
	pinList ChatPinnedListFunc, pin ChatPinFunc, unpin ChatUnpinFunc,
	pend PendingTasksFunc, pendClear ClearPendingFunc, wsID string) Model {
	m.exExportFn, m.exImportFn = export, imp
	m.exQGetFn, m.exQSaveFn, m.exQResumeFn, m.exQCheckFn = qGet, qSave, qResume, qCheck
	m.exQStopFn, m.exQDiscFn, m.exQEnvFn = qStop, qDisc, qEnv
	m.exSkillListFn, m.exSkillImpFn = skillList, skillImp
	m.exWakeFn, m.exMyWakeFn, m.exWakeActFn = wake, myWake, wakeAct
	m.exPinListFn, m.exPinFn, m.exUnpinFn = pinList, pin, unpin
	m.exPendFn, m.exPendClearFn, m.exWorkspaceID = pend, pendClear, wsID
	for i := range m.exQForm {
		m.exQForm[i] = newExTA()
	}
	for i := range m.exImp {
		m.exImp[i] = newExTA()
	}
	return m
}

func newExTA() textarea.Model {
	ta := textarea.New()
	ta.Placeholder = ""
	ta.SetHeight(1)
	ta.ShowLineNumbers = false
	ta.Focus()
	return ta
}

type exLoadedMsg struct{ err error }
type exQoderMsg struct {
	q   api.QoderConnection
	err error
}
type exSkillsMsg struct {
	skills []api.RuntimeLocalSkillSummary
	err    error
}
type exChatMsg struct {
	wakeups []api.ChatWakeup
	pinned  []api.ChatPinnedAgent
	pending []api.PendingChatTaskItem
	err     error
}
type exActionMsg struct {
	notice string
	err    error
}
type exEnvsMsg struct{ envs []map[string]any }

type exImportMsg struct {
	issue api.Issue
	err   error
}

func (m Model) exOpen(view string) (Model, tea.Cmd) {
	m.exView, m.exCursor, m.exErr, m.exNotice, m.exLoading = view, 0, nil, "", true
	switch view {
	case "qoder":
		m.exQEdit = true
		for i := range m.exQForm {
			m.exQForm[i].SetWidth(48)
		}
		m.exQForm[0].Focus()
		f := m.exQGetFn
		return m, func() tea.Msg {
			if f == nil {
				return exQoderMsg{err: fmt.Errorf("no qoder function")}
			}
			q, err := f(context.Background(), m.exWorkspaceID)
			return exQoderMsg{q: q, err: err}
		}
	case "skills":
		m.exRuntimeID = ""
		for _, a := range m.wsAgents {
			if a.RuntimeID != "" {
				m.exRuntimeID = a.RuntimeID
				break
			}
		}
		if m.exRuntimeID == "" {
			m.exLoading = false
			m.exErr = fmt.Errorf("no runtime: open Agents first")
			return m, nil
		}
		return m, m.exSkillsCmd()
	case "chat":
		return m, m.exChatCmd()
	case "import":
		for i := range m.exImp {
			m.exImp[i].Blur()
		}
		if m.exImpFocus < len(m.exImp) {
			m.exImp[m.exImpFocus].Focus()
		}
		return m, nil
	}
	return m, nil
}

func (m Model) exSkillsCmd() tea.Cmd {
	f := m.exSkillListFn
	id := m.exRuntimeID
	return func() tea.Msg {
		if f == nil {
			return exSkillsMsg{err: fmt.Errorf("no skill list function")}
		}
		skills, err := f(context.Background(), id)
		return exSkillsMsg{skills: skills, err: err}
	}
}

func (m Model) exChatCmd() tea.Cmd {
	myWake, pinList, pend := m.exMyWakeFn, m.exPinListFn, m.exPendFn
	return func() tea.Msg {
		msg := exChatMsg{}
		if myWake != nil {
			msg.wakeups, msg.err = myWake(context.Background())
		}
		if pinList != nil {
			msg.pinned, msg.err = pinList(context.Background())
		}
		if pend != nil {
			msg.pending, msg.err = pend(context.Background())
		}
		return msg
	}
}

func (m Model) exQoderInput() api.QoderInput {
	atoi := func(s, def string) int {
		if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && v > 0 {
			return v
		}
		if v, err := strconv.Atoi(def); err == nil {
			return v
		}
		return 3
	}
	return api.QoderInput{
		Name: m.exQForm[0].Value(), BaseURL: m.exQForm[1].Value(),
		EnvironmentID: m.exQForm[2].Value(), QoderToken: m.exQForm[3].Value(),
		MaxConcurrency: atoi(m.exQForm[4].Value(), "3"), RunTimeoutMinutes: atoi(m.exQForm[5].Value(), "60"),
	}
}

func (m Model) exExportCmd(id string) tea.Cmd {
	f := m.exExportFn
	return func() tea.Msg {
		if f == nil {
			return exActionMsg{err: fmt.Errorf("no export function")}
		}
		name, blob, err := f(context.Background(), id)
		if err != nil {
			return exActionMsg{err: err}
		}
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".multica", "exports")
		_ = os.MkdirAll(dir, 0o755)
		path := filepath.Join(dir, filepath.Base(name))
		if filepath.Base(name) == "." || filepath.Base(name) == "/" {
			path = filepath.Join(dir, "squad.squad")
		}
		if err := os.WriteFile(path, blob, 0o644); err != nil {
			return exActionMsg{err: fmt.Errorf("write export: %w", err)}
		}
		return exActionMsg{notice: "Exported to " + path}
	}
}

func (m Model) exApply(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case exQoderMsg:
		m.exLoading = false
		if msg.err != nil {
			m.exErr = msg.err
		} else {
			m.exQoder = msg.q
			m.exQForm[0].SetValue(msg.q.Name)
			m.exQForm[1].SetValue(msg.q.BaseURL)
			m.exQForm[2].SetValue(msg.q.EnvironmentID)
			if msg.q.MaxConcurrency > 0 {
				m.exQForm[4].SetValue(strconv.Itoa(msg.q.MaxConcurrency))
			}
			if msg.q.RunTimeoutMinutes > 0 {
				m.exQForm[5].SetValue(strconv.Itoa(msg.q.RunTimeoutMinutes))
			}
		}
	case exSkillsMsg:
		m.exLoading = false
		if msg.err != nil {
			m.exErr = msg.err
		} else {
			m.exSkills, m.exCursor = msg.skills, 0
		}
	case exChatMsg:
		m.exLoading = false
		if msg.err != nil {
			m.exErr = msg.err
		} else {
			m.exWakeups, m.exPinned, m.exPending, m.exCursor = msg.wakeups, msg.pinned, msg.pending, 0
		}
	case exActionMsg:
		m.exLoading = false
		if msg.err != nil {
			m.exErr = msg.err
		} else {
			m.exNotice = msg.notice
		}
	case exEnvsMsg:
		m.exLoading = false
		m.exQEnvs = msg.envs
		m.exNotice = fmt.Sprintf("%d environments", len(msg.envs))
	case exImportMsg:
		m.exLoading = false
		if msg.err != nil {
			m.exErr = msg.err
		} else {
			m.exNotice = "Created import issue " + msg.issue.ID
		}
	}
	return m, nil
}

func (m Model) exPinnedIDs() map[string]bool {
	out := map[string]bool{}
	for _, p := range m.exPinned {
		out[p.AgentID] = true
	}
	return out
}

func (m Model) handleExtrasKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "esc" || key == "ctrl+c" {
		m.exView = ""
		return m, nil
	}
	switch m.exView {
	case "qoder":
		return m.exQoderKey(msg)
	case "skills":
		return m.exSkillsKey(msg)
	case "chat":
		return m.exChatKey(msg)
	case "import":
		return m.exImportKey(msg)
	}
	return m, nil
}

func (m Model) exQoderKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.exQEdit {
		if key == "enter" {
			m.exQEdit = false
			m.exQForm[m.exQFocus].Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.exQForm[m.exQFocus], cmd = m.exQForm[m.exQFocus].Update(msg)
		return m, cmd
	}
	switch key {
	case "enter":
		m.exQEdit = true
		m.exQForm[m.exQFocus].Focus()
		return m, nil
	case "tab":
		m.exQForm[m.exQFocus].Blur()
		m.exQFocus = (m.exQFocus + 1) % len(m.exQForm)
		m.exQForm[m.exQFocus].Focus()
		return m, nil
	case "s":
		f := m.exQSaveFn
		in := m.exQoderInput()
		ws := m.exWorkspaceID
		m.exLoading = true
		return m, func() tea.Msg { q, err := f(context.Background(), ws, in); return exQoderMsg{q: q, err: err} }
	case "u":
		f := m.exQResumeFn
		in := m.exQoderInput()
		ws := m.exWorkspaceID
		m.exLoading = true
		return m, func() tea.Msg { q, err := f(context.Background(), ws, in); return exQoderMsg{q: q, err: err} }
	case "x":
		f := m.exQStopFn
		ws := m.exWorkspaceID
		m.exLoading = true
		return m, func() tea.Msg { q, err := f(context.Background(), ws); return exQoderMsg{q: q, err: err} }
	case "d":
		f := m.exQDiscFn
		ws := m.exWorkspaceID
		m.exLoading = true
		ids := make([]string, 0, len(m.wsAgents))
		for _, a := range m.wsAgents {
			ids = append(ids, a.ID)
		}
		return m, func() tea.Msg { q, err := f(context.Background(), ws, ids); return exQoderMsg{q: q, err: err} }
	case "t":
		f := m.exQCheckFn
		in := m.exQoderInput()
		ws := m.exWorkspaceID
		m.exLoading = true
		return m, func() tea.Msg {
			return exActionMsg{notice: "Qoder connection OK", err: f(context.Background(), ws, in)}
		}
	case "e":
		f := m.exQEnvFn
		ws := m.exWorkspaceID
		m.exLoading = true
		m2 := m
		return m, func() tea.Msg {
			envs, err := f(context.Background(), ws, m.exQForm[3].Value(), m.exQForm[1].Value())
			if err != nil {
				return exActionMsg{err: err}
			}
			_ = m2
			return exEnvsMsg{envs: envs}
		}
	case "r":
		return m.exOpen("qoder")
	}
	var cmd tea.Cmd
	m.exQForm[m.exQFocus], cmd = m.exQForm[m.exQFocus].Update(msg)
	return m, cmd
}

func (m Model) exSkillsKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.exCursor > 0 {
			m.exCursor--
		}
	case "down", "j":
		if m.exCursor < len(m.exSkills)-1 {
			m.exCursor++
		}
	case "r":
		m.exLoading = true
		return m, m.exSkillsCmd()
	case "enter":
		if m.exCursor >= len(m.exSkills) {
			return m, nil
		}
		f := m.exSkillImpFn
		id, sk := m.exRuntimeID, m.exSkills[m.exCursor].Key
		m.exLoading = true
		return m, func() tea.Msg {
			st, err := f(context.Background(), id, sk)
			return exActionMsg{notice: "Imported skill " + sk + ": " + st, err: err}
		}
	}
	return m, nil
}

func (m Model) exChatKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "a":
		m.exChatTab = (m.exChatTab + 1) % 3
		m.exCursor = 0
		return m, nil
	case "r":
		m.exLoading = true
		return m, m.exChatCmd()
	case "up", "k":
		if m.exCursor > 0 {
			m.exCursor--
		}
		return m, nil
	case "down", "j":
		if m.exCursor < m.exChatCount()-1 {
			m.exCursor++
		}
		return m, nil
	}
	switch m.exChatTab {
	case 0:
		if m.exCursor >= len(m.exWakeups) {
			return m, nil
		}
		w := m.exWakeups[m.exCursor]
		act := map[string]string{"c": "cancel", "o": "restore", "t": "retry", "f": "fire"}[key]
		if act != "" {
			f := m.exWakeActFn
			m.exLoading = true
			return m, func() tea.Msg {
				return exActionMsg{notice: act + " wakeup " + w.ID, err: f(context.Background(), w.ChatSessionID, w.ID, act)}
			}
		}
		if key == "]" { // reschedule: +15 min interval
			f := m.exWakeActFn
			m.exLoading = true
			return m, func() tea.Msg {
				return exActionMsg{notice: "rescheduled wakeup " + w.ID, err: f(context.Background(), w.ChatSessionID, w.ID, "reschedule:900")}
			}
		}
	case 1:
		if m.exCursor >= len(m.wsAgents) {
			return m, nil
		}
		a := m.wsAgents[m.exCursor]
		if key != "p" {
			return m, nil
		}
		if m.exPinnedIDs()[a.ID] {
			f := m.exUnpinFn
			return m, func() tea.Msg { return exActionMsg{notice: "unpinned " + a.Name, err: f(context.Background(), a.ID)} }
		}
		f := m.exPinFn
		return m, func() tea.Msg { return exActionMsg{notice: "pinned " + a.Name, err: f(context.Background(), a.ID)} }
	case 2:
		if m.exCursor >= len(m.exPending) {
			return m, nil
		}
		if key != "x" {
			return m, nil
		}
		f := m.exPendClearFn
		sid := m.exPending[m.exCursor].ChatSessionID
		return m, func() tea.Msg {
			return exActionMsg{notice: "cleared queue for " + sid, err: f(context.Background(), sid)}
		}
	}
	return m, nil
}

func (m Model) exChatCount() int {
	switch m.exChatTab {
	case 0:
		return len(m.exWakeups)
	case 1:
		return len(m.wsAgents)
	default:
		return len(m.exPending)
	}
}

func (m Model) exImportKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "tab":
		m.exImp[m.exImpFocus].Blur()
		m.exImpFocus = (m.exImpFocus + 1) % (len(m.exImp) + 1)
		if m.exImpFocus < len(m.exImp) {
			m.exImp[m.exImpFocus].Focus()
		}
		return m, nil
	case "up", "down":
		if m.exImpFocus == len(m.exImp) && len(m.wsAgents) > 0 { // agent picker
			if key == "down" {
				m.exImpAgent = (m.exImpAgent + 1) % len(m.wsAgents)
			} else if m.exImpAgent > 0 {
				m.exImpAgent--
			}
		}
		return m, nil
	case "enter":
		if len(m.wsAgents) == 0 {
			m.exErr = fmt.Errorf("no agents to assign")
			return m, nil
		}
		f := m.exImportFn
		req := api.ImportSquadRequest{
			FilePath: m.exImp[0].Value(), GitHubURL: m.exImp[1].Value(),
			SquadName: m.exImp[2].Value(), Customization: m.exImp[3].Value(),
			AssigneeID: m.wsAgents[m.exImpAgent].ID,
		}
		m.exLoading = true
		return m, func() tea.Msg { iss, err := f(context.Background(), req); return exImportMsg{issue: iss, err: err} }
	}
	if m.exImpFocus < len(m.exImp) {
		var cmd tea.Cmd
		m.exImp[m.exImpFocus], cmd = m.exImp[m.exImpFocus].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) extrasLines(width, height int) []string {
	var lines []string
	head := map[string]string{"qoder": "QODER", "skills": "LOCAL SKILLS", "chat": "CHAT EXTRAS", "import": "IMPORT SQUAD"}[m.exView]
	lines = append(lines, truncateRunes(head, width))
	if m.exLoading {
		lines = append(lines, "Loading…")
	}
	if m.exErr != nil {
		lines = append(lines, truncateRunes("Error: "+m.exErr.Error(), width))
	}
	if m.exNotice != "" {
		lines = append(lines, truncateRunes(m.exNotice, width))
	}
	switch m.exView {
	case "qoder":
		labels := []string{"name", "base_url", "environment_id", "qoder_token", "max_concurrency", "run_timeout_minutes"}
		if m.exQoder.Configured || m.exQoder.Available {
			lines = append(lines, fmt.Sprintf("configured=%v available=%v enabled=%v status=%s active=%d queued=%d", m.exQoder.Configured, m.exQoder.Available, m.exQoder.Enabled, m.exQoder.Status, m.exQoder.ActiveRuns, m.exQoder.QueuedRuns))
			if m.exQoder.LastError != "" {
				lines = append(lines, "last_error: "+m.exQoder.LastError)
			}
		}
		for i, l := range labels {
			marker := "  "
			if m.exQFocus == i {
				marker = "> "
			}
			lines = append(lines, marker+l+": "+m.exQForm[i].Value())
		}
		if len(m.exQEnvs) > 0 {
			lines = append(lines, "environments:")
			for _, e := range m.exQEnvs {
				lines = append(lines, truncateRunes(fmt.Sprintf("  %v", e), width))
			}
		}
		if m.exQEdit {
			lines = append(lines, "edit mode: type in field · enter = action mode · esc back")
		} else {
			lines = append(lines, "action mode: s save · u resume · x stop · d disconnect · t test · e environments · r refresh · enter = edit · esc back")
		}
	case "skills":
		lines = append(lines, "runtime: "+m.exRuntimeID)
		if len(m.exSkills) == 0 && !m.exLoading {
			lines = append(lines, "No local skills — press r to refresh.")
		}
		for i, s := range m.exSkills {
			marker := "  "
			if i == m.exCursor {
				marker = "> "
			}
			lines = append(lines, truncateRunes(marker+s.Name+" ("+s.Key+") "+s.Provider+" · "+s.SourcePath, width))
		}
		lines = append(lines, "j/k select · enter import · r refresh · esc back")
	case "chat":
		tabs := []string{"wakeups", "pinned agents", "pending tasks"}
		lines = append(lines, "tab: "+tabs[m.exChatTab]+" (a to switch)")
		switch m.exChatTab {
		case 0:
			if len(m.exWakeups) == 0 && !m.exLoading {
				lines = append(lines, "No chat wakeups.")
			}
			for i, w := range m.exWakeups {
				marker := "  "
				if i == m.exCursor {
					marker = "> "
				}
				title := w.Title
				if title == "" {
					title = w.ID
				}
				lines = append(lines, truncateRunes(fmt.Sprintf("%s%s [%s] %s · next %s", marker, title, w.Status, w.Kind, w.NextEvalAt), width))
			}
			lines = append(lines, "c cancel · o restore · t retry · f fire · ] reschedule +15m · r refresh · esc back")
		case 1:
			pinned := m.exPinnedIDs()
			for i, a := range m.wsAgents {
				marker := "  "
				if i == m.exCursor {
					marker = "> "
				}
				pin := ""
				if pinned[a.ID] {
					pin = " [pinned]"
				}
				lines = append(lines, truncateRunes(marker+a.Name+pin, width))
			}
			lines = append(lines, "p pin/unpin selected agent · r refresh · esc back")
		case 2:
			if len(m.exPending) == 0 && !m.exLoading {
				lines = append(lines, "No pending chat tasks.")
			}
			for i, p := range m.exPending {
				marker := "  "
				if i == m.exCursor {
					marker = "> "
				}
				lines = append(lines, truncateRunes(fmt.Sprintf("%s%s [%s] session %s", marker, p.TaskID, p.Status, p.ChatSessionID), width))
			}
			lines = append(lines, "x clear queue for session · r refresh · esc back")
		}
	case "import":
		labels := []string{"file path (.squad/.zip)", "github url", "squad name", "customization"}
		for i, l := range labels {
			marker := "  "
			if m.exImpFocus == i {
				marker = "> "
			}
			lines = append(lines, marker+l+": "+m.exImp[i].Value())
		}
		marker := "  "
		if m.exImpFocus == len(m.exImp) {
			marker = "> "
		}
		agent := ""
		if len(m.wsAgents) > 0 && m.exImpAgent < len(m.wsAgents) {
			agent = m.wsAgents[m.exImpAgent].Name
		}
		lines = append(lines, marker+"assignee agent: "+agent)
		lines = append(lines, "tab field · up/down agent · enter import (creates issue) · esc back")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

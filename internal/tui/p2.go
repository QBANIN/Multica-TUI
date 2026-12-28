package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// PRIV-288 (P2): issue PR chips, squad leader/handoff + activity,
// agent-template catalog + builder conversation, run-detail live tick,
// chat quote / project context. API calls are injected (WithP2).

type AgentTemplatesFunc func(ctx context.Context) ([]api.AgentTemplate, error)
type BuilderSendFunc func(ctx context.Context, sessionID, body string) (api.ChatMessage, error)
type BuilderMsgsFunc func(ctx context.Context, sessionID string) ([]api.ChatMessage, error)
type ChatSendCtxFunc func(ctx context.Context, sessionID, body, quoteID, projectID string) error
type SquadActivityFunc func(ctx context.Context, squadID string) ([]api.ActivityEntry, error)

func (m Model) WithP2(templates AgentTemplatesFunc, builderSend BuilderSendFunc, builderMsgs BuilderMsgsFunc, chatCtx ChatSendCtxFunc, squadActivity SquadActivityFunc) Model {
	m.agTemplateFn, m.agBuilderSendFn, m.agBuilderMsgsFn, m.wsChatCtxFn, m.sqActivityFn = templates, builderSend, builderMsgs, chatCtx, squadActivity
	return m
}

// ---- issue PR chips ----

func (m Model) prChipsLine() string {
	if m.detailPullErr {
		return "PRs: unavailable"
	}
	if len(m.detailPulls) == 0 {
		return ""
	}
	chips := make([]string, 0, len(m.detailPulls))
	for _, pr := range m.detailPulls {
		label := fmt.Sprintf("#%d", pr.Number)
		if pr.Title != "" {
			label += " " + pr.Title
		}
		if pr.State != "" {
			label += " (" + pr.State + ")"
		}
		chips = append(chips, label)
	}
	return "PRs: " + strings.Join(chips, " · ")
}

// ---- squads: activity, leader / handoff cycle in detail ----

type sqActivityMsg struct {
	activity []api.ActivityEntry
	err      error
}

func (m Model) applySqActivity(msg sqActivityMsg) (Model, tea.Cmd) {
	if msg.err == nil {
		m.sqActivity = msg.activity
	}
	return m, nil
}

type sqCycleMsg struct {
	err         error
	prevLeader  string
	prevHandoff string
}

func (m Model) sqCycleCmd(req api.UpdateSquadRequest, prevLeader, prevHandoff string) tea.Cmd {
	f, id := m.sqUpdateFn, m.wsDetailID
	return func() tea.Msg {
		if f == nil {
			return sqCycleMsg{err: fmt.Errorf("no squad update function"), prevLeader: prevLeader, prevHandoff: prevHandoff}
		}
		_, err := f(context.Background(), id, req)
		return sqCycleMsg{err: err, prevLeader: prevLeader, prevHandoff: prevHandoff}
	}
}

// sqCycleLeader advances the squad leader to the next member (wrapping).
func (m Model) sqCycleLeader() (Model, tea.Cmd) {
	if len(m.wsMembers) == 0 || m.sqUpdateFn == nil {
		return m, nil
	}
	next := m.wsMembers[0].MemberID
	for i, mb := range m.wsMembers {
		if mb.MemberID == m.wsSquad.LeaderID && i+1 < len(m.wsMembers) {
			next = m.wsMembers[i+1].MemberID
			break
		}
	}
	prev := m.wsSquad.LeaderID
	m.wsSquad.LeaderID = next
	return m, m.sqCycleCmd(api.UpdateSquadRequest{LeaderID: &next}, prev, m.wsSquad.HandoffMode)
}

func (m Model) sqCycleHandoff() (Model, tea.Cmd) {
	next := cycle(api.SquadHandoffModes, m.wsSquad.HandoffMode, 1)
	prev := m.wsSquad.HandoffMode
	m.wsSquad.HandoffMode = next
	return m, m.sqCycleCmd(api.UpdateSquadRequest{HandoffMode: &next}, m.wsSquad.LeaderID, prev)
}

// ---- agent templates: fetched catalog, hardcoded fallback ----

type agTemplatesMsg struct {
	templates []api.AgentTemplate
	err       error
}

func (m Model) agTemplatesCmd() tea.Cmd {
	f := m.agTemplateFn
	return func() tea.Msg {
		if f == nil {
			return agTemplatesMsg{}
		}
		t, err := f(context.Background())
		return agTemplatesMsg{templates: t, err: err}
	}
}

func (m Model) agTemplateList() []api.AgentTemplate {
	if len(m.agTemplates) > 0 {
		return m.agTemplates
	}
	out := make([]api.AgentTemplate, len(agentTemplates))
	for i, t := range agentTemplates {
		out[i] = api.AgentTemplate{Key: t.key, Name: t.name, Description: t.desc, Instructions: t.instr}
	}
	return out
}

func (m Model) agFormTemplateByIdx(idx int) Model {
	list := m.agTemplateList()
	if idx < 0 || idx >= len(list) {
		return m
	}
	t := list[idx]
	m.agTemplate = t.Key
	m.agName.SetValue(t.Name)
	m.agDesc.SetValue(t.Description)
	m.agInstr.SetValue(t.Instructions)
	return m
}

// ---- builder conversation ----

type agBuilderMsgsMsg struct {
	msgs []api.ChatMessage
	err  error
}
type agBuilderSentMsg struct{ err error }

func (m Model) agBuilderLoadCmd() tea.Cmd {
	f, id := m.agBuilderMsgsFn, m.agBuilderSession.SessionID
	return func() tea.Msg {
		if f == nil || id == "" {
			return agBuilderMsgsMsg{}
		}
		msgs, err := f(context.Background(), id)
		return agBuilderMsgsMsg{msgs: msgs, err: err}
	}
}

func (m Model) agBuilderSendCmd() tea.Cmd {
	f, id, body := m.agBuilderSendFn, m.agBuilderSession.SessionID, m.agBuilderComposer.Value()
	return func() tea.Msg {
		if f == nil {
			return agBuilderSentMsg{err: fmt.Errorf("no builder send function")}
		}
		_, err := f(context.Background(), id, body)
		return agBuilderSentMsg{err: err}
	}
}

func (m Model) handleAgentBuilderKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.agBuilderEditing {
		switch key {
		case "ctrl+enter":
			if strings.TrimSpace(m.agBuilderComposer.Value()) == "" {
				return m, nil, true
			}
			cmd := m.agBuilderSendCmd()
			m.agBuilderComposer.SetValue("")
			m.agBuilderEditing = false
			m.agBuilderComposer.Blur()
			return m, cmd, true
		case "esc":
			m.agBuilderEditing = false
			m.agBuilderComposer.Blur()
			return m, nil, true
		}
		var cmd tea.Cmd
		m.agBuilderComposer, cmd = updTA(m.agBuilderComposer, msg)
		return m, cmd, true
	}
	switch key {
	case "c":
		if m.agBuilderComposer == nil {
			ta := textarea.New()
			ta.Placeholder = "Describe the agent you want…"
			m.agBuilderComposer = &ta
		}
		m.agBuilderEditing = true
		m.agBuilderComposer.Focus()
		return m, nil, true
	case "r":
		return m, m.agBuilderLoadCmd(), true
	case "e":
		if m.agBuilderSession.BuilderAgentID != "" {
			m2, c := m.wsOpenAgent(m.agBuilderSession.BuilderAgentID)
			return m2, c, true
		}
	case "esc":
		m.wsMode = wsList
	}
	return m, nil, true
}

// ---- run detail live tick ----

type runDetailTickMsg struct{}

func runDetailTickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return runDetailTickMsg{} })
}

func runIsActive(r api.Run) bool {
	switch r.Status {
	case "queued", "dispatched", "running", "waiting_local_directory":
		return true
	}
	return false
}

func (m Model) applyRunDetailTick() (Model, tea.Cmd) {
	if m.wsMode != wsRunDetail || !runIsActive(m.wsRun) {
		return m, nil
	}
	m.wsRunTickAt = time.Now()
	return m.wsOpenRun(m.wsRunID) // re-fetches run + log; tick re-armed there
}

// runLiveElapsed is the ticking elapsed time for an active run.
func runLiveElapsed(r api.Run, now time.Time) string {
	if !runIsActive(r) || r.StartedAt == nil {
		return ""
	}
	s := parseTime(*r.StartedAt)
	if s.IsZero() || now.Before(s) {
		return ""
	}
	d := now.Sub(s).Round(time.Second)
	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
}

// ---- chat quote / project context ----

func (m *Model) chatSetQuote() {
	if last := m.wsLatestAssistant(); last != nil {
		m.chatQuoteID, m.chatQuoteText = last.ID, firstLine(last.Content)
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (m *Model) chatCycleProject() {
	if len(m.wsProjects) == 0 {
		return
	}
	next := m.wsProjects[0].ID
	for i, p := range m.wsProjects {
		if p.ID == m.chatProjectID && i+1 < len(m.wsProjects) {
			next = m.wsProjects[i+1].ID
			break
		}
	}
	m.chatProjectID = next
}

func (m Model) chatContextLine() string {
	var segs []string
	if m.chatQuoteText != "" {
		segs = append(segs, "quoting: "+truncateRunes(m.chatQuoteText, 40))
	}
	if m.chatProjectID != "" {
		segs = append(segs, "project: "+m.chatProjectID)
	}
	if len(segs) == 0 {
		return ""
	}
	return "Context: " + strings.Join(segs, " · ")
}

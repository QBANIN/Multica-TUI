package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Chat session CRUD (PRIV-218, matrix row 72): create (agent pick +
// title), delete, rename, pin, archive/unarchive. Reuses the workspace
// list machinery; modes live in the 200+ range like projects (100+).

type CreateChatSessionFunc func(ctx context.Context, agentID, title string) (api.ChatSession, error)
type DeleteChatSessionFunc func(ctx context.Context, id string) error
type UpdateChatSessionFunc func(ctx context.Context, id, title string) (api.ChatSession, error)
type SetChatPinnedFunc func(ctx context.Context, id string, pinned bool) (api.ChatSession, error)
type SetChatArchivedFunc func(ctx context.Context, id string, archived bool) (api.ChatSession, error)

const (
	wsChatPickAgent wsMode = 200 + iota
	wsChatForm
	wsChatDelete
)

type chatPickMsg struct {
	agents []api.Agent
	err    error
}

type chatActionMsg struct {
	session api.ChatSession
	err     error
	notice  string
	open    bool // open the created session's history
}

func (m Model) WithChat(create CreateChatSessionFunc, del DeleteChatSessionFunc, update UpdateChatSessionFunc, pin SetChatPinnedFunc, archive SetChatArchivedFunc) Model {
	m.chatCreateFn, m.chatDeleteFn, m.chatUpdateFn, m.chatPinFn, m.chatArchiveFn = create, del, update, pin, archive
	return m
}

func (m Model) applyChatPick(msg chatPickMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.chatPickErr = msg.err
		return m, nil
	}
	m.chatPickErr = nil
	m.chatPickAgents = msg.agents
	return m, nil
}

func (m Model) applyChatAction(msg chatActionMsg) (Model, tea.Cmd) {
	m.chatSaving = false
	if msg.err != nil {
		m.chatErr = msg.err
		return m, nil
	}
	m.chatErr, m.wsNotice = nil, msg.notice
	if msg.open && msg.session.ID != "" {
		m.wsMode = wsList
		m.wsWasAtBottom = true
		return m.wsOpenChat(msg.session.ID)
	}
	return m, m.wsListCmd(ScreenChat)
}

// chatOpenPick starts creation: pick an agent, then a title. Reuses the
// agents already loaded for other screens when available.
func (m Model) chatOpenPick() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.chatPickAgents, m.chatPickErr = wsChatPickAgent, 0, m.wsAgents, nil
	if len(m.wsAgents) > 0 {
		return m, nil
	}
	f := m.wsAgentsFn
	return m, func() tea.Msg {
		if f == nil {
			return chatPickMsg{err: fmt.Errorf("no agents function")}
		}
		a, err := f(context.Background())
		return chatPickMsg{agents: a, err: err}
	}
}

func (m Model) chatOpenForm(edit bool, s api.ChatSession) Model {
	m.wsMode, m.chatFormEdit, m.chatFormID, m.chatFormAgent, m.chatSaving, m.chatErr = wsChatForm, edit, s.ID, s.AgentID, false, nil
	nt := textarea.New()
	nt.Placeholder = "Session title (optional)"
	nt.SetValue(s.Title)
	nt.Focus()
	m.chatForm = nt
	return m
}

func (m Model) chatSubmit() (Model, tea.Cmd) {
	if m.chatSaving {
		return m, nil
	}
	title, edit, id, agentID := strings.TrimSpace(m.chatForm.Value()), m.chatFormEdit, m.chatFormID, m.chatFormAgent
	if edit && title == "" {
		m.chatErr = fmt.Errorf("title is required")
		return m, nil
	}
	m.chatSaving = true
	create, update := m.chatCreateFn, m.chatUpdateFn
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return chatActionMsg{err: fmt.Errorf("no update function")}
			}
			s, err := update(context.Background(), id, title)
			return chatActionMsg{session: s, err: err, notice: "Session renamed"}
		}
		if create == nil {
			return chatActionMsg{err: fmt.Errorf("no create function")}
		}
		s, err := create(context.Background(), agentID, title)
		return chatActionMsg{session: s, err: err, notice: "Session created", open: true}
	}
}

func (m Model) chatToggle(action string) (Model, tea.Cmd) {
	s := m.chatSelected()
	if s == nil {
		return m, nil
	}
	m.chatSaving = true
	pin, arch := m.chatPinFn, m.chatArchiveFn
	return m, func() tea.Msg {
		switch action {
		case "pin":
			if pin == nil {
				return chatActionMsg{err: fmt.Errorf("no pin function")}
			}
			ns, err := pin(context.Background(), s.ID, !s.Pinned)
			verb := "unpinned"
			if !s.Pinned {
				verb = "pinned"
			}
			return chatActionMsg{session: ns, err: err, notice: "Session " + verb}
		case "archive":
			if arch == nil {
				return chatActionMsg{err: fmt.Errorf("no archive function")}
			}
			archived := s.Status != "archived"
			ns, err := arch(context.Background(), s.ID, archived)
			verb := "unarchived"
			if archived {
				verb = "archived"
			}
			return chatActionMsg{session: ns, err: err, notice: "Session " + verb}
		}
		return chatActionMsg{err: fmt.Errorf("unknown chat action")}
	}
}

func (m Model) chatDelete() (Model, tea.Cmd) {
	s := m.chatSelected()
	if s == nil {
		return m, nil
	}
	m.wsMode, m.chatDeleteID = wsChatDelete, s.ID
	return m, nil
}

func (m Model) chatDoDelete() (Model, tea.Cmd) {
	id, del := m.chatDeleteID, m.chatDeleteFn
	m.chatSaving = true
	return m, func() tea.Msg {
		if del == nil {
			return chatActionMsg{err: fmt.Errorf("no delete function")}
		}
		return chatActionMsg{err: del(context.Background(), id), notice: "Session deleted"}
	}
}

func (m Model) chatSelected() *api.ChatSession {
	if m.wsMode == wsChatHistory {
		return m.wsSession()
	}
	if f := m.wsFilteredSessions(); len(f) > 0 && m.wsCursor < len(f) {
		return &f[m.wsCursor]
	}
	return nil
}

// handleChatKey handles chat CRUD modes and list/history actions.
// Returns ok=false when the key is not a chat action.
func (m Model) handleChatKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsChatPickAgent:
		switch {
		case key == "esc" || key == "b":
			m.wsMode = wsList
		case matches(Keys.Up, key):
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case matches(Keys.Down, key):
			if m.wsCursor < len(m.chatPickAgents)-1 {
				m.wsCursor++
			}
		case matches(Keys.Enter, key):
			if len(m.chatPickAgents) > 0 && m.wsCursor < len(m.chatPickAgents) {
				return m.chatOpenForm(false, api.ChatSession{AgentID: m.chatPickAgents[m.wsCursor].ID}), nil, true
			}
		}
		return m, nil, true
	case wsChatForm:
		switch {
		case matches(Keys.Send, key) || key == "ctrl+enter":
			m2, cmd := m.chatSubmit()
			return m2, cmd, true
		case matches(Keys.Close, key) || matches(Keys.Back, key):
			if m.chatFormEdit {
				m.wsMode = wsList
			} else {
				m.wsMode = wsChatPickAgent
			}
		default:
			var cmd tea.Cmd
			m.chatForm, cmd = m.chatForm.Update(msg)
			return m, cmd, true
		}
		return m, nil, true
	case wsChatDelete:
		switch key {
		case "y":
			m2, cmd := m.chatDoDelete()
			return m2, cmd, true
		case "n", "esc", "b":
			m.wsMode = wsList
		}
		return m, nil, true
	}
	if m.currentScreen != ScreenChat {
		return m, nil, false
	}
	switch m.wsMode {
	case wsList:
		switch key {
		case "n":
			if len(m.wsSessions) == 0 && m.chatCreateFn == nil {
				return m, nil, true
			}
			m2, cmd := m.chatOpenPick()
			return m2, cmd, true
		case "e":
			if s := m.chatSelected(); s != nil {
				return m.chatOpenForm(true, *s), nil, true
			}
		case "p":
			m2, cmd := m.chatToggle("pin")
			return m2, cmd, true
		case "a":
			m2, cmd := m.chatToggle("archive")
			return m2, cmd, true
		case "d":
			m2, cmd := m.chatDelete()
			return m2, cmd, true
		}
	case wsChatHistory:
		switch key {
		case "e":
			if s := m.chatSelected(); s != nil {
				return m.chatOpenForm(true, *s), nil, true
			}
		case "p":
			m2, cmd := m.chatToggle("pin")
			return m2, cmd, true
		case "a":
			m2, cmd := m.chatToggle("archive")
			return m2, cmd, true
		case "d":
			m2, cmd := m.chatDelete()
			return m2, cmd, true
		}
	}
	return m, nil, false
}

func (m Model) chatPickLines() []string {
	if m.chatPickErr != nil {
		return []string{"Agents unavailable — press r to retry.", m.chatPickErr.Error()}
	}
	if len(m.chatPickAgents) == 0 {
		return []string{"Loading agents…"}
	}
	lines := []string{"New chat session — pick an agent:"}
	for i, a := range m.chatPickAgents {
		name := a.Name
		if name == "" {
			name = a.ID
		}
		prefix := "  "
		if i == m.wsCursor {
			prefix = "> "
		}
		lines = append(lines, prefix+name)
	}
	return lines
}

func (m Model) chatFormLines() []string {
	title := "New chat session"
	if m.chatFormEdit {
		title = "Rename session"
	}
	lines := []string{title}
	lines = append(lines, m.chatForm.View())
	if m.chatErr != nil {
		lines = append(lines, "! "+m.chatErr.Error())
	}
	if m.chatSaving {
		lines = append(lines, "Saving…")
	}
	return lines
}

func (m Model) chatDeleteLines() []string {
	return []string{"Delete this session? y/n"}
}

func (m Model) chatFooter(width int) string {
	switch m.wsMode {
	case wsChatPickAgent:
		return "↑/↓ j/k move · Enter pick · Esc back · q quit"
	case wsChatForm:
		if m.chatSaving {
			return "Saving…"
		}
		return sendLabel() + " save · Esc cancel"
	case wsChatDelete:
		return "y delete · n cancel"
	}
	if m.currentScreen != ScreenChat {
		return ""
	}
	if m.wsMode == wsList {
		return "n new · e edit · p pin · a archive · d delete · ↑/↓ j/k move · Enter open · / search · r refresh · ? help · q"
	}
	if m.wsMode == wsChatHistory {
		return "e edit · p pin · a archive · d delete · c write · r refresh · Esc back · ? help · q"
	}
	return ""
}

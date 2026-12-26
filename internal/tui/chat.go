package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// PRIV-228: chat quick actions, voice dictation and session restart.
// Send already existed (wsSendChat); these reuse the composer/confirm
// flow so a quick action or a dictated draft is reviewed before it
// enqueues a run, exactly like typed text.

// Injected funcs, wired in run.go (nil = feature reports an error).
type RegenerateQuickActionsFunc func(ctx context.Context, sessionID, messageID string) error
type RestartChatSessionFunc func(ctx context.Context, agentID string) (api.ChatSession, error)
type VoiceTranscribeFunc func(ctx context.Context) (string, error)

const wsChatRestartConfirm wsMode = 203

type wsQuickMsg struct{ err error }
type wsRestartMsg struct {
	session api.ChatSession
	err     error
}
type wsVoiceMsg struct {
	text string
	err  error
}

// wsQuickTickMsg re-polls history after a quick-actions regenerate:
// upstream runs the daemon suggestion pass asynchronously, so the
// first reload usually still shows the old pills.
type wsQuickTickMsg struct{}

// wsQuickTick is tea.Tick, a var so tests poll without waiting.
var wsQuickTick = func(d time.Duration) tea.Cmd { return tea.Tick(d, func(time.Time) tea.Msg { return wsQuickTickMsg{} }) }

// WithChatExtras wires the PRIV-228 funcs (pattern: WithProjects).
func (m Model) WithChatExtras(regen RegenerateQuickActionsFunc, create RestartChatSessionFunc, voice VoiceTranscribeFunc) Model {
	m.wsRegenFn, m.wsCreateSessionFn, m.wsVoiceFn = regen, create, voice
	return m
}

// VoiceCommand is the dictation helper: MULTICATUI_VOICE_CMD, a command
// whose stdout is the transcribed text (e.g. a record+Whisper pipeline).
// Upstream voice is desktop-only on-device SenseVoice with no server
// endpoint, so the TUI delegates transcription to a local command.
func VoiceCommand() []string {
	if cmd := strings.TrimSpace(os.Getenv("MULTICATUI_VOICE_CMD")); cmd != "" {
		if f := splitVoiceCommand(cmd); len(f) > 0 {
			return f
		}
	}
	return nil
}

// splitVoiceCommand splits like a shell: single/double quotes keep
// spaces (so `sh -c '…'` works), backslash escapes outside quotes.
func splitVoiceCommand(cmd string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(cmd); i++ {
		c := rune(cmd[i])
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote == 0 && c == '\\' && i+1 < len(cmd):
			i++
			cur.WriteRune(rune(cmd[i]))
		case quote == 0 && (c == ' ' || c == '\t'):
			flush()
		default:
			cur.WriteRune(c)
		}
	}
	flush()
	return out
}

// TranscribeVoice runs VoiceCommand and returns its trimmed stdout.
func TranscribeVoice(ctx context.Context) (string, error) {
	cmd := VoiceCommand()
	if cmd == nil {
		return "", fmt.Errorf("voice unavailable — set MULTICATUI_VOICE_CMD to a dictation command")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
	}
	out, err := exec.CommandContext(ctx, cmd[0], cmd[1:]...).Output()
	if err != nil {
		return "", fmt.Errorf("voice command: %w", err)
	}
	if strings.TrimSpace(string(out)) == "" {
		return "", fmt.Errorf("voice command produced no text")
	}
	return strings.TrimSpace(string(out)), nil
}

// wsLatestAssistant returns the newest assistant message, or nil.
func (m Model) wsLatestAssistant() *api.ChatMessage {
	for i := len(m.wsMessages) - 1; i >= 0; i-- {
		if m.wsMessages[i].Role == "assistant" {
			return &m.wsMessages[i]
		}
	}
	return nil
}

func (m Model) wsQuickActions() []api.ChatQuickAction {
	if last := m.wsLatestAssistant(); last != nil {
		return last.QuickActions
	}
	return nil
}

// wsRegenerateQuickActions refreshes the latest turn's suggestions, then
// reloads history (upstream delivers pills over realtime; the reload
// picks them up once the background pass lands).
func (m Model) wsRegenerateQuickActions() (Model, tea.Cmd) {
	last := m.wsLatestAssistant()
	if last == nil {
		m.wsChatErr = fmt.Errorf("no assistant reply yet")
		return m, nil
	}
	f, id, mid := m.wsRegenFn, m.wsChatID, last.ID
	return m, func() tea.Msg {
		if f == nil {
			return wsQuickMsg{err: fmt.Errorf("no quick-actions function")}
		}
		return wsQuickMsg{err: f(context.Background(), id, mid)}
	}
}

func (m Model) wsQuickSignature() string {
	var b strings.Builder
	for _, a := range m.wsQuickActions() {
		b.WriteString(a.Label + "\x00" + a.Prompt + "\x01")
	}
	return b.String()
}

func (m Model) applyWSQuick(msg wsQuickMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.wsChatErr = msg.err
		return m, nil
	}
	m.wsChatErr = nil
	m.wsQuickBase, m.wsQuickPoll = m.wsQuickSignature(), 3
	m.wsWasAtBottom = true
	open, cmd := m.wsOpenChat(m.wsChatID)
	return open, tea.Batch(cmd, wsQuickTick(500*time.Millisecond))
}

// wsQuickTick reloads history; applyWSDetail stops polling once the
// quick actions changed (or the budget in wsQuickPoll ran out).
func (m Model) wsQuickTick() (Model, tea.Cmd) {
	if m.wsQuickPoll <= 0 || m.wsMode != wsChatHistory {
		m.wsQuickPoll = 0
		return m, nil
	}
	m.wsQuickPoll--
	if m.wsQuickPoll == 0 {
		m.wsWasAtBottom = true
		return m.wsOpenChat(m.wsChatID)
	}
	m.wsWasAtBottom = true
	open, cmd := m.wsOpenChat(m.wsChatID)
	return open, tea.Batch(cmd, wsQuickTick(500*time.Millisecond))
}

// wsPickQuickAction prefills the composer with the action's prompt;
// Ctrl+S still asks "Send and start a run?" as for typed text.
func (m Model) wsPickQuickAction(i int) (Model, tea.Cmd) {
	actions := m.wsQuickActions()
	if i < 0 || i >= len(actions) {
		return m, nil
	}
	m.wsComposer.SetValue(actions[i].Prompt)
	m.wsSendErr, m.wsChatErr = nil, nil
	m.wsComposer.Focus()
	m.wsMode = wsChatComposer
	return m, nil
}

// wsRestartChat starts a fresh session for the current session's agent
// (upstream has no restart endpoint) and opens it.
func (m Model) wsRestartChat() (Model, tea.Cmd) {
	s := m.wsSession()
	if s == nil || s.AgentID == "" {
		m.wsChatErr = fmt.Errorf("session has no agent to restart with")
		return m, nil
	}
	f, agentID := m.wsCreateSessionFn, s.AgentID
	return m, func() tea.Msg {
		if f == nil {
			return wsRestartMsg{err: fmt.Errorf("no create-session function")}
		}
		sess, err := f(context.Background(), agentID)
		return wsRestartMsg{session: sess, err: err}
	}
}

func (m Model) applyWSRestart(msg wsRestartMsg) (Model, tea.Cmd) {
	if msg.err != nil || msg.session.ID == "" {
		if msg.err == nil {
			msg.err = fmt.Errorf("restart returned no session")
		}
		m.wsChatErr = msg.err
		return m, nil
	}
	m.wsChatErr = nil
	m.wsSessions = append([]api.ChatSession{msg.session}, m.wsSessions...)
	m.wsWasAtBottom = true
	return m.wsOpenChat(msg.session.ID)
}

func (m Model) wsDictate() (Model, tea.Cmd) {
	f := m.wsVoiceFn
	return m, func() tea.Msg {
		if f == nil {
			return wsVoiceMsg{err: fmt.Errorf("no voice function")}
		}
		text, err := f(context.Background())
		return wsVoiceMsg{text: text, err: err}
	}
}

func (m Model) applyWSVoice(msg wsVoiceMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.wsChatErr = msg.err
		return m, nil
	}
	if strings.TrimSpace(msg.text) == "" {
		m.wsChatErr = fmt.Errorf("voice produced no text")
		return m, nil
	}
	// Dictation goes to the composer, not straight to send: review first.
	m.wsComposer.SetValue(msg.text)
	m.wsSendErr, m.wsChatErr = nil, nil
	m.wsComposer.Focus()
	m.wsMode = wsChatComposer
	return m, nil
}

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
	m.chatForm = &nt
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
			m.chatForm, cmd = updTA(m.chatForm, msg)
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

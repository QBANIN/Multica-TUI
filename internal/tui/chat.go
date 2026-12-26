package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// PRIV-228: chat quick actions, voice dictation and session restart.
// Send already existed (wsSendChat); these reuse the composer/confirm
// flow so a quick action or a dictated draft is reviewed before it
// enqueues a run, exactly like typed text.

// Injected funcs, wired in run.go (nil = feature reports an error).
type RegenerateQuickActionsFunc func(ctx context.Context, sessionID, messageID string) error
type CreateChatSessionFunc func(ctx context.Context, agentID string) (api.ChatSession, error)
type VoiceTranscribeFunc func(ctx context.Context) (string, error)

const wsChatRestartConfirm wsMode = 200 + iota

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
func (m Model) WithChatExtras(regen RegenerateQuickActionsFunc, create CreateChatSessionFunc, voice VoiceTranscribeFunc) Model {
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

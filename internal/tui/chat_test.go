package tui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

// chatExtrasModel opens chat session c1 (agent a1) with an assistant
// reply carrying two quick actions, then wires PRIV-228 funcs.
func chatExtrasModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	m.wsMessagesFn = func(context.Context, string) ([]api.ChatMessage, error) {
		return []api.ChatMessage{
			{ID: "m1", Role: "user", Content: "hi", CreatedAt: "2026-12-23T09:00:00Z"},
			{ID: "m2", Role: "assistant", Content: "done", CreatedAt: "2026-12-23T09:01:00Z",
				QuickActions: []api.ChatQuickAction{
					{Label: "Follow up", Prompt: "follow up please", Primary: true},
					{Label: "Explain", Prompt: "explain that"},
				}},
		}, nil
	}
	m = m.WithChatExtras(
		func(context.Context, string, string) error { return nil },
		func(context.Context, string) (api.ChatSession, error) {
			return api.ChatSession{ID: "c9", Title: "Fresh", AgentID: "a1"}, nil
		},
		func(context.Context) (string, error) { return "dictated words", nil },
	)
	m = wsGo(t, m, "4")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsChatHistory {
		t.Fatalf("open chat: mode=%v", m.wsMode)
	}
	return m
}

func TestChatQuickActionPick(t *testing.T) {
	m := chatExtrasModel(t)
	if !strings.Contains(m.View(), "1. Follow up") {
		t.Errorf("quick actions not rendered:\n%s", m.View())
	}
	m = wsGo(t, m, "2")
	if m.wsMode != wsChatComposer || m.wsComposer.Value() != "explain that" {
		t.Fatalf("pick 2: mode=%v draft=%q", m.wsMode, m.wsComposer.Value())
	}
}

func TestChatQuickActionRegenAndVoice(t *testing.T) {
	var regenID, regenMsg string
	m := chatExtrasModel(t)
	m.wsRegenFn = func(_ context.Context, id, mid string) error { regenID, regenMsg = id, mid; return nil }
	m = wsGo(t, m, "g")
	if regenID != "c1" || regenMsg != "m2" {
		t.Fatalf("regen args = %q %q", regenID, regenMsg)
	}
	m = wsGo(t, m, "v")
	if m.wsMode != wsChatComposer || m.wsComposer.Value() != "dictated words" {
		t.Fatalf("voice: mode=%v draft=%q err=%v", m.wsMode, m.wsComposer.Value(), m.wsChatErr)
	}
}

func TestChatRestart(t *testing.T) {
	m := chatExtrasModel(t)
	m = wsGo(t, m, "n")
	if m.wsMode != wsChatRestartConfirm {
		t.Fatalf("n -> restart confirm, mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsChatHistory || m.wsChatID != "c1" {
		t.Fatalf("restart cancel: mode=%v id=%q", m.wsMode, m.wsChatID)
	}
	m = wsGo(t, m, "n")
	m = wsGo(t, m, "y")
	if m.wsChatID != "c9" || m.wsMode != wsChatHistory {
		t.Fatalf("restart: id=%q mode=%v err=%v", m.wsChatID, m.wsMode, m.wsChatErr)
	}
}

func TestChatVoiceNoCommand(t *testing.T) {
	t.Setenv("MULTICATUI_VOICE_CMD", "")
	if _, err := TranscribeVoice(context.Background()); err == nil {
		t.Fatal("no voice command should error")
	}
	t.Setenv("MULTICATUI_VOICE_CMD", "printf hello")
	text, err := TranscribeVoice(context.Background())
	if err != nil || text != "hello" {
		t.Fatalf("transcribe = %q err=%v", text, err)
	}
}

func TestChatQuickActionRegenPollsUntilChanged(t *testing.T) {
	old := wsQuickTick
	wsQuickTick = func(time.Duration) tea.Cmd {
		return func() tea.Msg { return wsQuickTickMsg{} }
	}
	defer func() { wsQuickTick = old }()

	m := wsModel(t, 120)
	calls := 0
	m.wsMessagesFn = func(context.Context, string) ([]api.ChatMessage, error) {
		calls++
		label := "Old"
		if calls >= 3 { // daemon pass "lands" on the 2nd poll
			label = "New"
		}
		return []api.ChatMessage{{ID: "m2", Role: "assistant", Content: "done",
			QuickActions: []api.ChatQuickAction{{Label: label, Prompt: "p-" + label}}}}, nil
	}
	m = m.WithChatExtras(func(context.Context, string, string) error { return nil }, nil, nil)
	m = wsGo(t, m, "4")
	m = wsGo(t, m, "enter") // call 1
	// drain follows BatchMsg fully (wsGo only drains the first element),
	// so the fake tick fires: reload 2 (old), poll 3 (new) -> stop.
	m2, cmd := send(t, m, "g")
	m = drainAll(t, m2, cmd)
	if calls != 3 {
		t.Fatalf("message fetches = %d, want 3 (initial + reload + poll)", calls)
	}
	if !strings.Contains(m.View(), "1. New") || m.wsQuickPoll != 0 {
		t.Errorf("poll should stop on changed actions: poll=%d\n%s", m.wsQuickPoll, m.View())
	}
}

// drainAll follows every element of a BatchMsg, unlike drain.
func drainAll(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c != nil {
				m = drainAll(t, m, c)
			}
		}
		return m
	}
	if msg == nil {
		return m
	}
	m2, cmd2 := m.Update(msg)
	return drainAll(t, m2.(Model), cmd2)
}

func TestChatDigitWithoutQuickActionsStays(t *testing.T) {
	m := chatExtrasModel(t)
	m.wsMessages = []api.ChatMessage{{ID: "m1", Role: "user", Content: "hi"}}
	m = wsGo(t, m, "1")
	if m.currentScreen != ScreenChat || m.wsMode != wsChatHistory {
		t.Fatalf("digit without actions: screen=%q mode=%v", m.currentScreen, m.wsMode)
	}
}

func TestTranscribeVoiceQuotesAndTimeout(t *testing.T) {
	t.Setenv("MULTICATUI_VOICE_CMD", `sh -c 'echo "a b"'`)
	text, err := TranscribeVoice(context.Background())
	if err != nil || text != "a b" {
		t.Fatalf("quoted cmd = %q err=%v", text, err)
	}
	t.Setenv("MULTICATUI_VOICE_CMD", "sleep 2")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := TranscribeVoice(ctx); err == nil {
		t.Fatal("sleep 2 with 100ms deadline should error")
	}
}

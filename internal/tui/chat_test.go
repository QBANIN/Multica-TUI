package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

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
	for m.anim.kind != animNone { // PRIV-363 chat slide: final frame
		m, _ = m.stepAnim()
	}
	if !strings.Contains(m.renderString(), "1. Follow up") {
		t.Errorf("quick actions not rendered:\n%s", m.renderString())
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
	if !strings.Contains(m.renderString(), "1. New") || m.wsQuickPoll != 0 {
		t.Errorf("poll should stop on changed actions: poll=%d\n%s", m.wsQuickPoll, m.renderString())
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

func chatModel(t *testing.T) (Model, *[]string) {
	t.Helper()
	var calls []string
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil,
		func(ctx context.Context) ([]api.Agent, error) {
			return []api.Agent{{ID: "a1", Name: "Ada"}}, nil
		},
		nil, nil, nil, nil, nil,
		func(ctx context.Context) ([]api.ChatSession, error) {
			return []api.ChatSession{{ID: "s1", AgentID: "a1", Title: "Old", Status: "active"}}, nil
		},
		nil, nil, "https://api.multica.ai")
	m = m.WithChat(
		func(ctx context.Context, agentID, title string) (api.ChatSession, error) {
			calls = append(calls, "create:"+agentID+":"+title)
			return api.ChatSession{ID: "s2", AgentID: agentID, Title: title, Status: "active"}, nil
		},
		func(ctx context.Context, id string) error { calls = append(calls, "delete:"+id); return nil },
		func(ctx context.Context, id, title string) (api.ChatSession, error) {
			calls = append(calls, "update:"+id+":"+title)
			return api.ChatSession{ID: id, Title: title}, nil
		},
		func(ctx context.Context, id string, pinned bool) (api.ChatSession, error) {
			calls = append(calls, "pin:"+id)
			return api.ChatSession{ID: id, Pinned: pinned}, nil
		},
		func(ctx context.Context, id string, archived bool) (api.ChatSession, error) {
			calls = append(calls, "archive:"+id)
			return api.ChatSession{ID: id, Status: "archived"}, nil
		})
	m.currentScreen, m.view = ScreenChat, viewList
	m.wsSessions = []api.ChatSession{{ID: "s1", AgentID: "a1", Title: "Old", Status: "active"}}
	m.wsFetched = true
	return m, &calls
}

func key(m Model, s string) (Model, tea.Cmd) {
	m2, cmd := m.Update(keyMsg{s: s, text: s})
	return m2.(Model), cmd
}
func update(m Model, msg tea.Msg) (Model, tea.Cmd) {
	m2, cmd := m.Update(msg)
	return m2.(Model), cmd
}

func TestChatCreatePickForm(t *testing.T) {
	m, calls := chatModel(t)
	m2, cmd := key(m, "n")
	if m2.wsMode != wsChatPickAgent {
		t.Fatalf("mode = %v", m2.wsMode)
	}
	if cmd != nil {
		if msg := cmd(); msg != nil {
			m2, _ = update(m2, msg)
		}
	}
	m3, _ := update(m2, keyMsg{s: "enter"}) // pick agent -> form
	if m3.wsMode != wsChatForm {
		t.Fatalf("mode = %v", m3.wsMode)
	}
	m3.chatForm.SetValue("Hello")
	_, cmd2 := update(m3, keyMsg{s: "ctrl+s"})
	msg := cmd2()
	am, ok := msg.(chatActionMsg)
	if !ok || am.session.ID != "s2" || am.err != nil {
		t.Fatalf("msg = %+v", msg)
	}
	if got := (*calls)[len(*calls)-1]; got != "create:a1:Hello" {
		t.Fatalf("calls = %v", *calls)
	}
}

func TestChatRenamePinArchiveDelete(t *testing.T) {
	m, calls := chatModel(t)
	// rename
	m2, _ := key(m, "e")
	if m2.wsMode != wsChatForm || !m2.chatFormEdit {
		t.Fatalf("mode = %v edit=%v", m2.wsMode, m2.chatFormEdit)
	}
	m2.chatForm.SetValue("New")
	_, cmd := update(m2, keyMsg{s: "ctrl+s"})
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("rename msg = %+v", msg)
	}
	// pin
	_, cmd = key(m, "p")
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("pin msg = %+v", msg)
	}
	// archive
	_, cmd = key(m, "a")
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("archive msg = %+v", msg)
	}
	// delete: confirm first
	m3, _ := key(m, "d")
	if m3.wsMode != wsChatDelete {
		t.Fatalf("mode = %v", m3.wsMode)
	}
	_, cmd = key(m3, "y")
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("delete msg = %+v", msg)
	}
	want := []string{"update:s1:New", "pin:s1", "archive:s1", "delete:s1"}
	if len(*calls) != len(want) {
		t.Fatalf("calls = %v", *calls)
	}
	for i := range want {
		if (*calls)[i] != want[i] {
			t.Fatalf("call %d = %s want %s", i, (*calls)[i], want[i])
		}
	}
}

func TestChatDeleteCancel(t *testing.T) {
	m, calls := chatModel(t)
	m2, _ := key(m, "d")
	m3, cmd := key(m2, "n")
	if m3.wsMode != wsList || cmd != nil || len(*calls) != 0 {
		t.Fatalf("mode=%v cmd=%v calls=%v", m3.wsMode, cmd, *calls)
	}
}

func TestChatCreateError(t *testing.T) {
	m, _ := chatModel(t)
	m.chatCreateFn = func(ctx context.Context, agentID, title string) (api.ChatSession, error) {
		return api.ChatSession{}, errors.New("boom")
	}
	m2, cmd := key(m, "n")
	m2, _ = update(m2, cmd())
	m2, _ = update(m2, keyMsg{s: "enter"})
	m2.chatForm.SetValue("X")
	_, cmd2 := update(m2, keyMsg{s: "ctrl+s"})
	m3, _ := update(m2, cmd2())
	if m3.chatErr == nil || m3.wsMode != wsChatForm {
		t.Fatalf("err=%v mode=%v", m3.chatErr, m3.wsMode)
	}
}

func TestChatRowMarkers(t *testing.T) {
	m, _ := chatModel(t)
	row := m.wsSessionRow(api.ChatSession{ID: "s", Title: "Pinned", Pinned: true, Status: "archived"}, 80)
	if !strings.HasPrefix(row, "★ ") || !strings.Contains(row, "(archived)") {
		t.Fatalf("row = %q", row)
	}
}

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func strp(s string) *string { return &s }

func wsFakes() (AgentsFunc, AgentRunsFunc, SquadsFunc, SquadMembersFunc, RunsFunc, RunMessagesFunc, ChatSessionsFunc, ChatMessagesFunc, SendChatFunc) {
	agents := []api.Agent{
		{ID: "a1", Name: "Alpha", Status: "idle", RuntimeAvailability: "online", RuntimeID: "rt-1", Model: "claude", CreatedAt: "2026-12-01T00:00:00Z"},
		{ID: "a2", Name: "Beta", Status: "idle", RuntimeAvailability: "offline", RuntimeID: "rt-2", Model: "codex"},
	}
	runs := []api.Run{
		{ID: "r1", AgentID: "a1", IssueID: "i1", IssueIdentifier: "PRIV-1", Status: "running", StartedAt: strp("2026-12-23T10:00:00Z"), SquadID: "s1"},
		{ID: "r2", AgentID: "a1", IssueID: "i2", IssueIdentifier: "PRIV-2", Status: "failed", StartedAt: strp("2026-12-23T09:00:00Z"), CompletedAt: strp("2026-12-23T09:01:30Z"), FailureReason: "boom", SquadID: "s1"},
	}
	return func(context.Context) ([]api.Agent, error) { return agents, nil },
		func(ctx context.Context, id string) ([]api.Run, error) {
			var out []api.Run
			for _, r := range runs {
				if r.AgentID == id {
					out = append(out, r)
				}
			}
			return out, nil
		},
		func(context.Context) ([]api.Squad, error) {
			return []api.Squad{{ID: "s1", Name: "Squad One", Description: "desc", LeaderID: "a1", MemberCount: 1}}, nil
		},
		func(context.Context, string) ([]api.SquadMember, error) {
			return []api.SquadMember{{ID: "m1", MemberType: "agent", MemberID: "a1", Role: "lead"}}, nil
		},
		func(context.Context) ([]api.Run, error) { return runs, nil },
		func(context.Context, string) ([]api.RunMessage, error) {
			return []api.RunMessage{{Seq: 1, Type: "log", Content: "hello run"}}, nil
		},
		func(context.Context) ([]api.ChatSession, error) {
			return []api.ChatSession{
				{ID: "c1", Title: "Run chat", AgentID: "a1", UpdatedAt: "2026-12-23T10:00:00Z"},
				{ID: "c2", Title: "Plain chat", AgentID: "a2", UpdatedAt: "2026-12-23T09:00:00Z"},
			}, nil
		},
		func(context.Context, string) ([]api.ChatMessage, error) {
			return []api.ChatMessage{{ID: "m1", Role: "user", Content: "hi there", CreatedAt: "2026-12-23T09:00:00Z"}}, nil
		},
		func(context.Context, string, string) error { return nil }
}

func wsModel(t *testing.T, width int) Model {
	t.Helper()
	a, ar, sq, mem, rn, rm, cs, cm, send := wsFakes()
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil, a, ar, sq, mem, rn, rm, cs, cm, send, "https://api.multica.ai")
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: 24})
	return m
}

// drain runs a cmd and applies its message.
func drain(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	// Some cmds block on a timer (textarea cursor BlinkCmd ~530ms,
	// tea.Tick 5s). Run in a goroutine and skip if not done in 50ms:
	// the timer goroutine finishes on its own and is harmless.
	type res struct{ msg tea.Msg }
	done := make(chan res, 1)
	go func() { done <- res{cmd()} }()
	var msg tea.Msg
	select {
	case r := <-done:
		msg = r.msg
	case <-time.After(50 * time.Millisecond):
		return m
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		// Batch from wsEnterScreen(Runs): [list fetch, 5s tick]. Only
		// drain the first: calling the tick cmd would block 5s.
		if len(batch) > 0 && batch[0] != nil {
			m = drain(t, m, batch[0])
		}
		return m
	}
	if msg == nil {
		return m
	}
	m2, cmd2 := m.Update(msg)
	if cmd2 != nil {
		return drain(t, m2.(Model), cmd2)
	}
	return m2.(Model)
}

func wsGo(t *testing.T, m Model, key string) Model {
	t.Helper()
	m2, cmd := send(t, m, key)
	return drain(t, m2, cmd)
}

func TestAgentsListAndDetail(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	if m.currentScreen != ScreenAgents || len(m.wsAgents) != 2 {
		t.Fatalf("agents: screen=%q n=%d err=%v", m.currentScreen, len(m.wsAgents), m.wsErr)
	}
	v := m.renderString()
	for _, want := range []string{"Alpha", "[online]", "[offline]", "Loading agents…"} {
		if want == "Loading agents…" {
			continue
		}
		if !strings.Contains(v, want) {
			t.Errorf("agents view missing %q:\n%s", want, v)
		}
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAgentDetail || m.wsAgent.Name != "Alpha" {
		t.Fatalf("agent detail: mode=%v agent=%+v", m.wsMode, m.wsAgent)
	}
	if !strings.Contains(m.renderString(), "General") {
		t.Errorf("agent detail view:\n%s", m.renderString())
	}
	m, _ = send(t, m, "a")
	if m.wsTab != 1 || !strings.Contains(m.renderString(), "Instructions") {
		t.Errorf("agent instructions tab: tab=%d view:\n%s", m.wsTab, m.renderString())
	}
	for range agentTabs[2:10] { // tabs 2..9: Activity (Channels/Access added after it)
		m, _ = send(t, m, "a")
	}
	if m.wsTab != 9 || !strings.Contains(m.renderString(), "Activity") || !strings.Contains(m.renderString(), "[running]") {
		t.Errorf("agent activity tab: tab=%d view:\n%s", m.wsTab, m.renderString())
	}
	m, _ = send(t, m, "j") // move detail cursor
	m, _ = send(t, m, "esc")
	if m.wsMode != wsList || m.wsCursor != 0 {
		t.Errorf("esc back restores list cursor: mode=%v cursor=%d", m.wsMode, m.wsCursor)
	}
}

func TestAgentsFilterAndSearch(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "down") // online
	m, _ = send(t, m, "enter")
	if len(m.wsFilteredAgents()) != 1 || m.wsFilteredAgents()[0].Name != "Alpha" {
		t.Fatalf("status filter = %+v", m.wsFilteredAgents())
	}
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "/")
	m, _ = send(t, m, "b")
	m, _ = send(t, m, "e")
	m, _ = send(t, m, "t")
	m, _ = send(t, m, "a")
	m, _ = send(t, m, "enter")
	if len(m.wsFilteredAgents()) != 1 || m.wsFilteredAgents()[0].Name != "Beta" {
		t.Fatalf("search should reset status filter via c? got %+v search=%q filter=%q", m.wsFilteredAgents(), m.wsSearch, m.wsStatusFilter)
	}
}

func TestSquadsDetailLeaderAndRuns(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "6")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsSquadDetail || m.wsSquad.Name != "Squad One" {
		t.Fatalf("squad detail: mode=%v %+v", m.wsMode, m.wsSquad)
	}
	if !strings.Contains(m.renderString(), "[leader]") {
		t.Errorf("leader marker missing:\n%s", m.renderString())
	}
	m, _ = send(t, m, "a")
	if len(m.wsSquadRuns()) != 2 || !strings.Contains(m.renderString(), "Runs") {
		t.Errorf("squad runs: %+v view:\n%s", m.wsSquadRuns(), m.renderString())
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsRunDetail || m.wsRun.ID != "r1" {
		t.Fatalf("squad run open: mode=%v run=%+v", m.wsMode, m.wsRun)
	}
}

func TestRunsListFilterAndDetail(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "7")
	if m.currentScreen != ScreenRuns || len(m.wsRuns) != 2 {
		t.Fatalf("runs: %q %d", m.currentScreen, len(m.wsRuns))
	}
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "down") // queued
	m, _ = send(t, m, "down") // dispatched
	m, _ = send(t, m, "down") // running
	m, _ = send(t, m, "enter")
	if len(m.wsFilteredRuns()) != 1 || m.wsFilteredRuns()[0].ID != "r1" {
		t.Fatalf("run filter = %+v", m.wsFilteredRuns())
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsRunDetail || !strings.Contains(m.renderString(), "hello run") {
		t.Fatalf("run detail: mode=%v view:\n%s", m.wsMode, m.renderString())
	}
	// failed run shows error block only on r2
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "G")
	m = wsGo(t, m, "enter")
	if !strings.Contains(m.renderString(), "boom") {
		t.Errorf("failed run error missing:\n%s", m.renderString())
	}
}

func TestChatHistoryComposerConfirm(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "4")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsChatHistory || len(m.wsMessages) != 1 {
		t.Fatalf("chat history: mode=%v msgs=%v", m.wsMode, m.wsMessages)
	}
	m, _ = send(t, m, "c")
	m.wsComposer.SetValue("hello")
	m, _ = send(t, m, "ctrl+s")
	if m.wsMode != wsChatConfirm {
		t.Fatalf("run thread should confirm, mode=%v", m.wsMode)
	}
	m, _ = send(t, m, "n")
	if m.wsMode != wsChatComposer {
		t.Fatalf("n should return to composer, mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "ctrl+s")
	m = wsGo(t, m, "y")
	if m.wsMode != wsChatHistory || m.wsComposer.Value() != "" {
		t.Fatalf("after send: mode=%v draft=%q", m.wsMode, m.wsComposer.Value())
	}
	// Plain thread sends immediately.
	m, _ = send(t, m, "esc")
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	m, _ = send(t, m, "j")
	m = wsGo(t, m, "enter")
	m, _ = send(t, m, "c")
	m.wsComposer.SetValue("plain")
	m, _ = send(t, m, "ctrl+s")
	if m.wsMode != wsChatConfirm {
		t.Fatalf("plain thread also confirms (every send enqueues a run), mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsChatHistory || m.wsComposer.Value() != "" {
		t.Fatalf("plain send: mode=%v draft=%q", m.wsMode, m.wsComposer.Value())
	}
}

func TestChatEmptyAndNarrow(t *testing.T) {
	m := wsGo(t, wsModel(t, 40), "4")
	if !strings.Contains(m.renderString(), "Run chat") {
		t.Errorf("40-col chat list:\n%s", m.renderString())
	}
	m = wsGo(t, m, "enter")
	if !strings.Contains(m.renderString(), "hi there") {
		t.Errorf("40-col history:\n%s", m.renderString())
	}
	// Empty sends show a message and do not send.
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "ctrl+s")
	if m.wsSendErr == nil || m.wsMode != wsChatComposer {
		t.Errorf("empty send: err=%v mode=%v", m.wsSendErr, m.wsMode)
	}
}

func TestChatDiscardDirty(t *testing.T) {
	m := wsGo(t, wsModel(t, 80), "4")
	m = wsGo(t, m, "enter")
	m, _ = send(t, m, "c")
	m.wsComposer.SetValue("draft")
	m, _ = send(t, m, "esc")
	if m.wsMode != wsChatDiscard {
		t.Fatalf("dirty esc -> discard, mode=%v", m.wsMode)
	}
	m, _ = send(t, m, "y")
	if m.wsMode != wsChatHistory || m.wsComposer.Value() != "" {
		t.Fatalf("discard y: mode=%v draft=%q", m.wsMode, m.wsComposer.Value())
	}
}

func TestWorkspaceErrorAndEmpty(t *testing.T) {
	m := wsModel(t, 120)
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) { return nil, errors.New("boom") }
	m = wsGo(t, m, "5")
	if !strings.Contains(m.renderString(), "agents unavailable — press r to retry.") {
		t.Errorf("error view:\n%s", m.renderString())
	}
	m = wsModel(t, 120)
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) { return []api.Agent{}, nil }
	m.wsRunsFn = func(context.Context) ([]api.Run, error) { return []api.Run{}, nil }
	m = wsGo(t, m, "5")
	if !strings.Contains(m.renderString(), "No agents yet.") {
		t.Errorf("empty view:\n%s", m.renderString())
	}
}

func TestWorkspaceHelpSections(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "7")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 60})
	m, _ = send(t, m, "?")
	v := m.renderString()
	for _, want := range []string{"Workspace:", "7 Runs"} {
		if !strings.Contains(v, want) {
			t.Errorf("help missing %q:\n%s", want, v)
		}
	}
}

func TestWorkspaceTabCyclesToRuns(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "2")
	// Tab cycles window focus (body->header->tabbar) and the tabbar
	// Tab switches screens (3 Tabs), on Issues and workspace lists alike.
	for _, want := range []ScreenID{ScreenIssueDetail, ScreenMyIssues, ScreenInbox, ScreenChat, ScreenAgents, ScreenSquads, ScreenRuns} {
		m = wsGo(t, m, "tab")
		m = wsGo(t, m, "tab")
		m = wsGo(t, m, "tab")
		if m.currentScreen != want {
			t.Fatalf("tab -> %q, want %q", m.currentScreen, want)
		}
	}
}

func TestChatOpensAtBottom(t *testing.T) {
	m := wsModel(t, 120)
	m.wsMessagesFn = func(context.Context, string) ([]api.ChatMessage, error) {
		var out []api.ChatMessage
		for i := 0; i < 30; i++ {
			out = append(out, api.ChatMessage{ID: fmt.Sprint(i), Role: "user", Content: "message " + fmt.Sprint(i), CreatedAt: "2026-12-23T09:00:00Z"})
		}
		return out, nil
	}
	m = wsGo(t, m, "4")
	m = wsGo(t, m, "enter")
	if m.wsMaxScroll() == 0 || m.wsScroll != m.wsMaxScroll() {
		t.Fatalf("chat open: scroll=%d max=%d", m.wsScroll, m.wsMaxScroll())
	}
}

func TestAgentDetailDoesNotClobberSnapshot(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	m = wsGo(t, m, "enter") // agent detail
	if len(m.wsRuns) != 2 {
		t.Fatalf("global snapshot clobbered: %d runs", len(m.wsRuns))
	}
	m, _ = send(t, m, "esc")
	if len(m.wsRuns) != 2 {
		t.Fatalf("snapshot after back: %d", len(m.wsRuns))
	}
}

func TestCursorRestoreNonzero(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	m, _ = send(t, m, "j")
	m = wsGo(t, m, "enter")
	m, _ = send(t, m, "esc")
	if m.wsCursor != 1 {
		t.Fatalf("cursor restored = %d, want 1", m.wsCursor)
	}
}

func TestWorkspaceNOColor(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	m.dumb = true
	v := m.renderString()
	for _, want := range []string{"Alpha", "[online]"} {
		if !strings.Contains(v, want) {
			t.Errorf("NO_COLOR view missing %q:\n%s", want, v)
		}
	}
}

// TestAgentsErrorFetchedOncePerMenuPass (PRIV-350): a failing agents
// fetch must fire once per screen entry, not on every navigation.
// Re-entering Agents after leaving must not refetch until `r`.
func TestAgentsErrorFetchedOncePerMenuPass(t *testing.T) {
	m := wsModel(t, 120)
	calls := 0
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) {
		calls++
		return nil, errors.New("multica: 400: workspace_id or workspace_slug is required")
	}
	m = wsGo(t, m, "5") // Agents: fetch, error
	if calls != 1 || m.wsErr == nil {
		t.Fatalf("first entry: calls=%d err=%v", calls, m.wsErr)
	}
	m = wsGo(t, m, "6") // Squads (ok; may fetch agents for leaders)
	base := calls
	m = wsGo(t, m, "5") // Agents again: cached error, no fetch
	if calls != base {
		t.Fatalf("re-entry refetched: calls=%d, want %d", calls, base)
	}
	m = wsGo(t, m, "r") // explicit retry
	if calls != base+1 {
		t.Fatalf("retry: calls=%d, want %d", calls, base+1)
	}
}

// TestAgentsSuccessFetchedOnceAcrossScreens: success also dedups
// per screen, even after visiting another screen in between.
func TestAgentsSuccessFetchedOnceAcrossScreens(t *testing.T) {
	m := wsModel(t, 120)
	calls := 0
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) {
		calls++
		return []api.Agent{{ID: "a1", Name: "Alpha"}}, nil
	}
	m = wsGo(t, m, "5") // Agents
	m = wsGo(t, m, "6") // Squads (changes wsListScreen; may fetch agents)
	base := calls
	m = wsGo(t, m, "5") // Agents again
	if calls != base {
		t.Fatalf("agents calls=%d, want %d (no re-entry fetch)", calls, base)
	}
}

// TestAgentsInFlightEntryDedup: entering Agents twice before the
// first fetch returns must dispatch only one fetch.
func TestAgentsInFlightEntryDedup(t *testing.T) {
	m := wsModel(t, 120)
	calls := 0
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) {
		calls++
		return []api.Agent{}, nil
	}
	m2, cmd := m.enterScreen(ScreenAgents)
	if cmd == nil {
		t.Fatal("first entry: no fetch cmd")
	}
	m3, cmd2 := m2.enterScreen(ScreenAgents)
	if cmd2 != nil {
		t.Fatal("second entry while loading: duplicate fetch cmd")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("fetch cmd returned nil msg")
	} else if _, ok := msg.(wsLoadedMsg); !ok {
		t.Fatalf("fetch msg = %T, want wsLoadedMsg", msg)
	}
	if calls != 1 {
		t.Fatalf("agents calls=%d, want 1", calls)
	}
	_ = m3
}

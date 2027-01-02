package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/QBANIN/multicatui/internal/api"
)

// drainAll executes every cmd in a BatchMsg (except the 5s runs tick,
// which would block) and applies the resulting messages.
func drain304(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c == nil {
				continue
			}
			m = drain304(t, m, c)
		}
		return m
	}
	if msg == nil {
		return m
	}
	m2, cmd2 := m.Update(msg)
	if cmd2 != nil {
		if _, isTick := msg.(spinner.TickMsg); isTick {
			return m2.(Model)
		}
		switch msg.(type) {
		case pulseTickMsg, animTickMsg:
			return m2.(Model) // timed ticks would drain forever
		}
		return drain304(t, m2.(Model), cmd2)
	}
	return m2.(Model)
}

// PRIV-304: startup must issue the Home agents/runs fetches exactly once.
// Before the fix Run discarded applyClient's cmd and Init only fetched
// issues, so Home showed "Agents: loading…" forever.
func TestPriv304InitFetchesAgentsOnHome(t *testing.T) {
	m := wsModel(t, 120) // currentScreen = Home, wsAgentsFn set
	if m.currentScreen != ScreenHome {
		t.Fatalf("wsModel screen=%q, want home", m.currentScreen)
	}
	m = drain304(t, m, m.Init())
	if len(m.wsAgents) != 2 || !strings.Contains(m.renderString(), "Alpha") {
		t.Fatalf("Init did not load agents: n=%d view:\n%s", len(m.wsAgents), m.renderString())
	}
	if strings.Contains(m.renderString(), "Agents: loading…") {
		t.Errorf("home stuck on loading after Init:\n%s", m.renderString())
	}
}

// PRIV-304: down arrows while the Agents fetch is in flight, then the
// success result, must clear loading and show the list.
func TestPriv304DownArrowsDuringAgentsFetchSuccess(t *testing.T) {
	m := wsModel(t, 60) // narrow: no rail, Down moves the list cursor
	m2, cmd := send(t, m, "5")
	if cmd == nil || m2.wsLoading != true {
		t.Fatalf("entering Agents: cmd=%v wsLoading=%v", cmd, m2.wsLoading)
	}
	for i := 0; i < 5; i++ {
		m2, _ = send(t, m2, "down")
	}
	m2 = drain304(t, m2, cmd)
	if m2.wsLoading || m2.wsFetched != true {
		t.Fatalf("after fetch: wsLoading=%v wsFetched=%v", m2.wsLoading, m2.wsFetched)
	}
	if strings.Contains(m2.renderString(), "Loading agents") || !strings.Contains(m2.renderString(), "Alpha") {
		t.Errorf("agents view after downs+fetch:\n%s", m2.renderString())
	}
	for i := 0; i < 5; i++ {
		m2, _ = send(t, m2, "down")
	}
	if m2.wsCursor != 1 {
		t.Errorf("cursor after downs = %d, want 1 (clamped)", m2.wsCursor)
	}
}

// PRIV-304: agents fetch error (e.g. no workspace selected) must not
// leave Home on "Agents: loading…" — the fetch finished, it failed.
func TestPriv304AgentsErrorDoesNotStickHomeLoading(t *testing.T) {
	m := wsModel(t, 120)
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) { return nil, errors.New("no workspace") }
	m, _ = send(t, m, "2") // Issues
	m2, cmd := send(t, m, "1")
	if cmd == nil {
		t.Fatal("homeEnter returned no cmd")
	}
	m2 = drain304(t, m2, cmd)
	if strings.Contains(m2.renderString(), "Agents: loading…") {
		t.Errorf("home stuck on loading after agents error:\n%s", m2.renderString())
	}
	if !strings.Contains(m2.renderString(), "Błąd wczytywania agentów") {
		t.Errorf("home should show agents unavailable:\n%s", m2.renderString())
	}
	if m2.wsFetched != true {
		t.Errorf("wsFetched=%v after completed (failed) fetch", m2.wsFetched)
	}
}

// PRIV-304: re-entering Agents after an error must refetch, even when a
// Runs fetch succeeded in between (global wsFetched was true).
func TestPriv304ReenterAgentsAfterErrorRefetches(t *testing.T) {
	m := wsModel(t, 120)
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) { return nil, errors.New("no workspace") }
	m, cmd := send(t, m, "5")
	m = drain304(t, m, cmd)
	// Go Home: homeEnter Batch (agents err + runs ok) sets wsFetched.
	m2, cmd := send(t, m, "1")
	if cmd == nil {
		t.Fatal("homeEnter returned no cmd")
	}
	m2 = drain304(t, m2, cmd)
	if m2.wsFetched != true {
		t.Fatalf("setup: wsFetched=%v", m2.wsFetched)
	}
	m3, cmd3 := send(t, m2, "5")
	if cmd3 == nil {
		t.Fatalf("re-entering Agents after error returned nil cmd (cache pinned error view)")
	}
	m3 = drain304(t, m3, cmd3)
	if !strings.Contains(m3.renderString(), "agents unavailable") {
		t.Errorf("agents error view:\n%s", m3.renderString())
	}
}

// PRIV-304: no selected workspace (agents func nil) still clears loading.
func TestPriv304NoAgentsFuncClearsLoading(t *testing.T) {
	m := wsModel(t, 60)
	m.wsAgentsFn = nil
	m2, cmd := send(t, m, "5")
	for i := 0; i < 3; i++ {
		m2, _ = send(t, m2, "down")
	}
	m2 = drain304(t, m2, cmd)
	if m2.wsLoading {
		t.Errorf("wsLoading stuck with nil agents func")
	}
	if strings.Contains(m2.renderString(), "Loading agents") {
		t.Errorf("agents view stuck on loading with nil func:\n%s", m2.renderString())
	}
}

// PRIV-304 (Reviewer #3): Init must not double-fetch while a Home
// fetch is in flight (wsLoading set by applyClient/homeEnter).
func TestPriv304InitSkipsAgentsFetchWhileLoading(t *testing.T) {
	m := wsModel(t, 120)
	m.wsLoading = true
	calls := 0
	orig := m.wsAgentsFn
	m.wsAgentsFn = func(ctx context.Context) ([]api.Agent, error) {
		calls++
		return orig(ctx)
	}
	_ = drain304(t, m, m.Init())
	if calls != 0 {
		t.Fatalf("agents fetched %d times while wsLoading", calls)
	}
}

// PRIV-304 (Reviewer #3): homeEnter twice in a row issues the fetch once.
func TestPriv304HomeEnterOnceWhileLoading(t *testing.T) {
	m := wsModel(t, 120)
	m2, cmd := m.homeEnter()
	if cmd == nil || !m2.wsLoading {
		t.Fatalf("first homeEnter: cmd=%v wsLoading=%v", cmd, m2.wsLoading)
	}
	_, cmd2 := m2.homeEnter()
	if cmd2 != nil {
		t.Fatal("second homeEnter while loading returned a cmd (double fetch)")
	}
}

// PRIV-304 (Reviewer #4/#6): Down in the rail switches screens; a
// stale Agents error must not pin Squads/Runs re-entry.
func TestPriv304RailDownDuringAgentsFetch(t *testing.T) {
	m := wsModel(t, 120)
	m2, cmd := send(t, m, "5")
	for i := 0; i < 3; i++ {
		m2, _ = send(t, m2, "down") // switchRail: Agents -> Squads -> Runs -> Projects
	}
	if m2.currentScreen != ScreenProjects {
		t.Fatalf("rail downs screen=%q, want projects", m2.currentScreen)
	}
	m2 = drain304(t, m2, cmd) // Agents fetch result still lands cleanly
	if m2.wsLoading || len(m2.wsAgents) != 2 {
		t.Fatalf("after agents msg: loading=%v agents=%d", m2.wsLoading, len(m2.wsAgents))
	}
}

package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/QBANIN/multicatui/internal/api"
)

// drainAll executes every cmd in a BatchMsg (except the 5s runs tick,
// which would block) and applies the resulting messages.
func drainAll(t *testing.T, m Model, cmd tea.Cmd) Model {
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
			m = drainAll(t, m, c)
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
		return drainAll(t, m2.(Model), cmd2)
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
	m = drainAll(t, m, m.Init())
	if len(m.wsAgents) != 2 || !strings.Contains(m.View(), "Alpha") {
		t.Fatalf("Init did not load agents: n=%d view:\n%s", len(m.wsAgents), m.View())
	}
	if strings.Contains(m.View(), "Agents: loading…") {
		t.Errorf("home stuck on loading after Init:\n%s", m.View())
	}
}

// PRIV-304: down arrows while the Agents fetch is in flight, then the
// success result, must clear loading and show the list.
func TestPriv304DownArrowsDuringAgentsFetchSuccess(t *testing.T) {
	m := wsModel(t, 120)
	m2, cmd := send(t, m, "5")
	if cmd == nil || m2.wsLoading != true {
		t.Fatalf("entering Agents: cmd=%v wsLoading=%v", cmd, m2.wsLoading)
	}
	for i := 0; i < 5; i++ {
		m2, _ = send(t, m2, "down")
	}
	m2 = drainAll(t, m2, cmd)
	if m2.wsLoading || m2.wsFetched != true {
		t.Fatalf("after fetch: wsLoading=%v wsFetched=%v", m2.wsLoading, m2.wsFetched)
	}
	if strings.Contains(m2.View(), "Loading agents") || !strings.Contains(m2.View(), "Alpha") {
		t.Errorf("agents view after downs+fetch:\n%s", m2.View())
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
	m2 = drainAll(t, m2, cmd)
	if strings.Contains(m2.View(), "Agents: loading…") {
		t.Errorf("home stuck on loading after agents error:\n%s", m2.View())
	}
	if !strings.Contains(m2.View(), "Agents unavailable") {
		t.Errorf("home should show agents unavailable:\n%s", m2.View())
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
	m = drainAll(t, m, cmd)
	// Go Home: homeEnter Batch (agents err + runs ok) sets wsFetched.
	m2, cmd := send(t, m, "1")
	if cmd == nil {
		t.Fatal("homeEnter returned no cmd")
	}
	m2 = drainAll(t, m2, cmd)
	if m2.wsFetched != true {
		t.Fatalf("setup: wsFetched=%v", m2.wsFetched)
	}
	m3, cmd3 := send(t, m2, "5")
	if cmd3 == nil {
		t.Fatalf("re-entering Agents after error returned nil cmd (cache pinned error view)")
	}
	m3 = drainAll(t, m3, cmd3)
	if !strings.Contains(m3.View(), "agents unavailable") {
		t.Errorf("agents error view:\n%s", m3.View())
	}
}

// PRIV-304: no selected workspace (agents func nil) still clears loading.
func TestPriv304NoAgentsFuncClearsLoading(t *testing.T) {
	m := wsModel(t, 120)
	m.wsAgentsFn = nil
	m2, cmd := send(t, m, "5")
	for i := 0; i < 3; i++ {
		m2, _ = send(t, m2, "down")
	}
	m2 = drainAll(t, m2, cmd)
	if m2.wsLoading {
		t.Errorf("wsLoading stuck with nil agents func")
	}
	if strings.Contains(m2.View(), "Loading agents") {
		t.Errorf("agents view stuck on loading with nil func:\n%s", m2.View())
	}
}

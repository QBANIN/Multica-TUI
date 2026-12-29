package tui

import (
	"fmt"
	"time"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestPriv306AgentsViewScale(t *testing.T) {
	agents := make([]api.Agent, 200)
	for i := range agents {
		agents[i] = api.Agent{ID: "a" + fmt.Sprint(i), Name: "Agent", Status: "idle", RuntimeAvailability: "online"}
	}
	runs := make([]api.Run, 100000)
	for i := range runs {
		runs[i] = api.Run{ID: "r" + fmt.Sprint(i), AgentID: "a" + fmt.Sprint(i%200), Status: "running", StartedAt: strp("2026-12-23T10:00:00Z")}
	}
	m := wsModel(t, 79)
	m.currentScreen, m.view, m.wsMode = ScreenAgents, viewList, wsList
	// Feed through applyWSLoaded: the returned Model keeps the
	// aggregates, so timed renders don't rebuild them per View copy.
	m, _ = m.applyWSLoaded(wsLoadedMsg{screen: ScreenAgents, agents: agents, runs: runs})
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = m2.(Model)
	_ = m.View() // warm
	start := time.Now()
	for i := 0; i < 3; i++ {
		_ = m.View()
	}
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("Agents View too slow: %v for 3 renders (200 agents x 100000 runs); per-row O(len(runs)) scans regressed", d)
	}
}

func TestPriv306RunAggregatesCorrect(t *testing.T) {
	m := wsModel(t, 79)
	runs := []api.Run{
		{ID: "r1", AgentID: "a1", SquadID: "s1", Status: "running", StartedAt: strp("2026-12-23T10:00:00Z"), CreatedAt: "2026-12-23T09:00:00Z"},
		{ID: "r2", AgentID: "a1", SquadID: "s1", Status: "queued", CreatedAt: "2026-12-23T11:00:00Z"},
		{ID: "r3", AgentID: "a1", SquadID: "s2", Status: "dispatched", StartedAt: strp("2026-12-23T08:00:00Z"), CreatedAt: "2026-12-23T12:00:00Z"},
		{ID: "r4", AgentID: "a2", SquadID: "s1", Status: "waiting_local_directory", StartedAt: strp("2026-12-23T13:00:00Z"), CreatedAt: "2026-12-23T07:00:00Z"},
		{ID: "r5", AgentID: "a2", SquadID: "s2", Status: "completed", StartedAt: strp("2026-12-23T14:00:00Z"), CreatedAt: "2026-12-23T06:00:00Z"},
	}
	m, _ = m.applyWSLoaded(wsLoadedMsg{screen: ScreenAgents, runs: runs})
	if got := m.wsActiveRunsForAgent("a1"); got != 2 {
		t.Errorf("wsActiveRunsForAgent(a1) = %d, want 2 (running+queued only)", got)
	}
	if got := m.wsActiveRunsForAgent("a2"); got != 0 {
		t.Errorf("wsActiveRunsForAgent(a2) = %d, want 0", got)
	}
	if got := m.wsActiveRunsForSquad("s1"); got != 3 {
		t.Errorf("wsActiveRunsForSquad(s1) = %d, want 3 (incl dispatched/waiting)", got)
	}
	if got := m.wsActiveRunsForSquad("s2"); got != 1 {
		t.Errorf("wsActiveRunsForSquad(s2) = %d, want 1 (dispatched only)", got)
	}
	// a1: per-run max(StartedAt, CreatedAt), latest overall = r3 CreatedAt 12:00.
	if got := m.wsLastActivity("a1"); got != formatUpdated("2026-12-23T12:00:00Z") {
		t.Errorf("wsLastActivity(a1) = %q, want %q", got, formatUpdated("2026-12-23T12:00:00Z"))
	}
	// a2: r5 StartedAt 14:00 is latest (beats r4 13:00).
	if got := m.wsLastActivity("a2"); got != formatUpdated("2026-12-23T14:00:00Z") {
		t.Errorf("wsLastActivity(a2) = %q, want %q", got, formatUpdated("2026-12-23T14:00:00Z"))
	}
}

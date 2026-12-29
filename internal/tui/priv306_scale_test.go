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
	m.wsAgents, m.wsRuns = agents, runs
	m.currentScreen, m.view, m.wsMode = ScreenAgents, viewList, wsList
	m.wsFetched = true
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = m2.(Model)
	_ = m.View() // warm aggregates
	start := time.Now()
	for i := 0; i < 3; i++ {
		_ = m.View()
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("Agents View too slow: %v for 3 renders (200 agents x 100000 runs); per-row O(len(runs)) scans regressed", d)
	}
}

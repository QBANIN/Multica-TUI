package tui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestPriv306AgentsViewScale(t *testing.T) {
	agents := make([]api.Agent, 200)
	for i := range agents {
		agents[i] = api.Agent{ID: "a" + fmt.Sprint(i), Name: "Agent", Status: "idle", RuntimeAvailability: "online"}
	}
	runs := make([]api.Run, 20000)
	for i := range runs {
		runs[i] = api.Run{ID: "r" + fmt.Sprint(i), AgentID: "a" + fmt.Sprint(i%200), Status: "running", StartedAt: strp("2026-12-23T10:00:00Z")}
	}
	m := wsModel(t, 120)
	m.wsAgents, m.wsRuns = agents, runs
	m.currentScreen, m.view, m.wsMode = ScreenAgents, viewList, wsList
	m.wsFetched = true
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_ = m2.(Model)
	_ = m.View()
}

package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Stub for PRIV-216 (squads screen): the baseline Model/Update
// reference these messages; the full screen lands with PRIV-216.
type sqActionMsg struct {
	err error
}

type sqPickMsg struct {
	assignees []api.Assignee
	err       error
}

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.sqFormErr = msg.err
	}
	return m, nil
}

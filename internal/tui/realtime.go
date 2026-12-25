package tui

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"github.com/QBANIN/multicatui/internal/api"
)

type rtEventMsg struct {
	ev  api.Event
	err error
}

// rtEventCmd blocks on the next WS event (or dial error) and re-arms
// itself from Update. No-op without a realtime client.
func (m Model) rtEventCmd() tea.Cmd {
	if m.rtClient == nil {
		return nil
	}
	return func() tea.Msg {
		if err := m.rtClient.Connect(context.Background()); err != nil {
			return rtEventMsg{err: err}
		}
		ev, err := m.rtClient.Events()
		return rtEventMsg{ev: ev, err: err}
	}
}

func (m Model) applyRTEvent(msg rtEventMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		// Reconnect after a short backoff via a delayed re-arm.
		return m, m.rtEventCmd()
	}
	if isWorkspaceScreen(m.currentScreen) {
		return m.wsRefresh()
	}
	return m, m.fetchCmd()
}

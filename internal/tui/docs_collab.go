package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Doc collab presence (PRIV-289): upstream live editing is a Yjs
// WebSocket session (use-doc-collab.ts); a terminal cannot join it.
// Presence is approximated by polling POST /api/docs/{id}/collab-ticket
// every 15s and reporting enabled + the doc revision. `p` on doc detail
// toggles polling; Esc/leaving the detail stops it.

type DocCollabFunc func(ctx context.Context, id string) (api.DocCollabTicket, error)

func (m Model) WithDocCollab(fn DocCollabFunc) Model { m.docCollabFn = fn; return m }

type docPresenceMsg struct {
	id       string
	ticket   api.DocCollabTicket
	revision int
	err      error
	at       time.Time
}

type docPresenceTickMsg struct{ id string }

const docPresenceInterval = 15 * time.Second

func (m Model) docPresencePoll(id string) tea.Cmd {
	fn, get := m.docCollabFn, m.docGetFn
	return func() tea.Msg {
		msg := docPresenceMsg{id: id, at: time.Now()}
		if fn != nil {
			msg.ticket, msg.err = fn(context.Background(), id)
		} else {
			msg.err = fmt.Errorf("no doc collab function")
		}
		if msg.err == nil && get != nil {
			if d, err := get(context.Background(), id); err == nil {
				msg.revision = d.Revision
			}
		}
		return msg
	}
}

func (m Model) docPresenceTick(id string) tea.Cmd {
	return tea.Tick(docPresenceInterval, func(t time.Time) tea.Msg { return docPresenceTickMsg{id: id} })
}

func (m Model) docTogglePresence() (Model, tea.Cmd) {
	if m.docPresence {
		m.docPresence = false
		return m, nil
	}
	m.docPresence = true
	return m, tea.Batch(m.docPresencePoll(m.wsDetailID), m.docPresenceTick(m.wsDetailID))
}

func (m Model) applyDocPresence(msg docPresenceMsg) (Model, tea.Cmd) {
	if !m.docPresence || m.wsMode != wsDocDetail || msg.id != m.wsDetailID {
		return m, nil
	}
	m.docPresenceEnabled, m.docPresenceRev, m.docPresenceAt, m.docPresenceErr = msg.ticket.Enabled, msg.revision, msg.at, msg.err
	if msg.err == nil && msg.revision > 0 && msg.revision != m.wsDoc.Revision {
		m.wsDoc.Revision = msg.revision // presence hint only; content refreshes via e/r
	}
	return m, m.docPresenceTick(msg.id)
}

func (m Model) docPresenceLine() string {
	if !m.docPresence {
		return ""
	}
	if m.docPresenceErr != nil {
		return fmt.Sprintf("Collab presence (polling): error: %s · p stop", m.docPresenceErr)
	}
	state := "live editing off (solo)"
	if m.docPresenceEnabled {
		state = "live editing enabled (WebUI/Yjs; TUI polls presence only)"
	}
	return fmt.Sprintf("Collab presence (polling): %s · rev %d · polled %s · p stop", state, m.docPresenceRev, m.docPresenceAt.Format("15:04:05"))
}

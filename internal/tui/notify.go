package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/notify"
)

func isTerminalRunStatus(s string) bool {
	return s == "completed" || s == "failed" || s == "cancelled"
}

func (m *Model) notifyBackend() notify.Backend { // pointer receiver: assignment persists
	if m.notifBackend == nil {
		m.notifBackend = notify.NewDBusBackend()
	}
	return m.notifBackend
}

// notifyCmd returns a Cmd sending one notification, or nil when disabled
// or the trigger is off (zero D-Bus calls).
func (m Model) notifyCmd(summary, body string, urgency byte, enabled, trigger bool) tea.Cmd {
	if !enabled || !trigger {
		return nil
	}
	be := m.notifyBackend()
	return func() tea.Msg { return notifyDoneMsg{err: be.Notify(summary, body, urgency)} }
}

func (m Model) notifUrgency() byte { return notify.UrgencyByte(m.notifCfg.Urgency) }

// runFinishedCmd fires when a run transitions to a terminal status.
func (m Model) runFinishedCmd(old, next []api.Run) tea.Cmd {
	if !m.notifCfg.Enabled || !m.notifCfg.RunFinished {
		return nil
	}
	prev := map[string]string{}
	for _, r := range old {
		prev[r.ID] = r.Status
	}
	var cmds []tea.Cmd
	for _, r := range next {
		if !isTerminalRunStatus(r.Status) || prev[r.ID] == r.Status || prev[r.ID] == "" {
			continue
		}
		// Name lookup only when wsAgents is loaded (Agents screen);
		// elsewhere fall back to the agent ID.
		agent := r.AgentID
		for _, a := range m.wsAgents {
			if a.ID == r.AgentID {
				agent = a.Name
			}
		}
		cmds = append(cmds, m.notifyCmd("Run finished: "+agent,
			notify.FirstLine(r.IssueIdentifier+" — "+r.IssueTitle+" · "+r.Status), m.notifUrgency(), true, true))
	}
	return tea.Batch(cmds...)
}

// chatCmd fires for new messages when the chat screen is not current.
func (m Model) chatCmd(prev, next []api.ChatMessage) tea.Cmd {
	if !m.notifCfg.Enabled || !m.notifCfg.ChatMessage || m.currentScreen == ScreenChat || len(prev) == 0 {
		return nil // first load: existing messages are not "new"
	}
	seen := map[string]bool{}
	for _, msg := range prev {
		seen[msg.ID] = true
	}
	for i := len(next) - 1; i >= 0; i-- {
		if !seen[next[i].ID] {
			return m.notifyCmd("New message",
				notify.FirstLine(next[i].Role+": "+next[i].Content),
				notify.CapUrgency(m.notifUrgency(), 1), true, true)
		}
	}
	return nil
}

// apiErrorCmd fires throttled: same error text within 10s sends once.
func (m *Model) apiErrorCmd(endpoint string, err error) tea.Cmd {
	if !m.notifCfg.Enabled || !m.notifCfg.APIError || err == nil {
		return nil
	}
	key := endpoint + ": " + err.Error()
	now := m.now()
	if key == m.lastAPIKey && now.Sub(m.lastAPITime) < 10*time.Second {
		return nil
	}
	m.lastAPIKey, m.lastAPITime = key, now
	return m.notifyCmd("API error", notify.FirstLine(key),
		notify.CapUrgency(m.notifUrgency(), 1), true, true)
}

var _ = config.DefaultNotifications

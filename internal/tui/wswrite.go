package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/QBANIN/multicatui/internal/api"
)

type wsWriteMsg struct{ err error }

func wsWritable(id ScreenID) bool {
	switch id {
	case ScreenAgents, ScreenSquads, ScreenAutopilots, ScreenProjects, ScreenRuntimes:
		return true
	}
	return false
}

func (m Model) wsStartCreate() (Model, tea.Cmd) {
	m.wsComposer.SetValue("")
	m.wsComposer.Focus()
	m.wsWriteErr = nil
	m.wsMode = wsCreate
	return m, nil
}

func (m Model) wsStartEdit() (Model, tea.Cmd) {
	name, id, ok := m.wsCursorName()
	if !ok {
		return m, nil
	}
	m.wsWriteID = id
	m.wsComposer.SetValue(name)
	m.wsComposer.Focus()
	m.wsWriteErr = nil
	m.wsMode = wsEdit
	return m, nil
}

// wsCursorName returns the cursor row's display name and ID. It cannot
// set m.wsWriteID itself: value receiver.
func (m Model) wsCursorName() (string, string, bool) {
	switch m.currentScreen {
	case ScreenAgents:
		if f := m.wsFilteredAgents(); m.wsCursor < len(f) {
			return f[m.wsCursor].Name, f[m.wsCursor].ID, true
		}
	case ScreenSquads:
		if f := m.wsFilteredSquads(); m.wsCursor < len(f) {
			return f[m.wsCursor].Name, f[m.wsCursor].ID, true
		}
	case ScreenAutopilots:
		if f := m.wsFilteredAutopilots(); m.wsCursor < len(f) {
			return f[m.wsCursor].Title, f[m.wsCursor].ID, true
		}
	case ScreenProjects:
		if f := m.wsFilteredProjects(); m.wsCursor < len(f) {
			return f[m.wsCursor].Title, f[m.wsCursor].ID, true
		}
	case ScreenRuntimes:
		if f := m.wsFilteredRuntimes(); m.wsCursor < len(f) {
			return f[m.wsCursor].DisplayName(), f[m.wsCursor].ID, true
		}
	}
	return "", "", false
}

func (m Model) wsStartDelete() (Model, tea.Cmd) {
	_, id, ok := m.wsCursorName()
	if !ok {
		return m, nil
	}
	m.wsWriteID = id
	m.wsWriteErr = nil
	m.wsMode = wsDeleteConfirm
	return m, nil
}

func (m Model) wsSubmitWrite() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.wsComposer.Value())
	if name == "" {
		m.wsWriteErr = fmt.Errorf("name is empty")
		return m, nil
	}
	edit := m.wsMode == wsEdit
	id := m.wsWriteID
	var cmd tea.Cmd
	switch m.currentScreen {
	case ScreenAgents:
		if edit {
			cmd = func() tea.Msg {
				_, err := m.wsUpdateAgentFn(context.Background(), id, name)
				return wsWriteMsg{err: err}
			}
		} else {
			// First runtime as default binding.
			rt := ""
			if len(m.wsRuntimes) > 0 {
				rt = m.wsRuntimes[0].ID
			}
			cmd = func() tea.Msg {
				_, err := m.wsCreateAgentFn(context.Background(), name, rt)
				return wsWriteMsg{err: err}
			}
		}
	case ScreenSquads:
		if edit {
			cmd = func() tea.Msg {
				_, err := m.wsUpdateSquadFn(context.Background(), id, name)
				return wsWriteMsg{err: err}
			}
		} else {
			lead := ""
			if len(m.wsAgents) > 0 {
				lead = m.wsAgents[0].ID
			}
			cmd = func() tea.Msg {
				_, err := m.wsCreateSquadFn(context.Background(), name, lead)
				return wsWriteMsg{err: err}
			}
		}
	case ScreenAutopilots:
		if edit {
			cmd = func() tea.Msg {
				_, err := m.wsUpdateAutoFn(context.Background(), id, name)
				return wsWriteMsg{err: err}
			}
		} else {
			assignee := ""
			if len(m.wsAgents) > 0 {
				assignee = m.wsAgents[0].ID
			}
			cmd = func() tea.Msg {
				_, err := m.wsCreateAutoFn(context.Background(), name, assignee)
				return wsWriteMsg{err: err}
			}
		}
	case ScreenProjects:
		if edit {
			cmd = func() tea.Msg {
				_, err := m.wsUpdateProjectFn(context.Background(), id, name)
				return wsWriteMsg{err: err}
			}
		} else {
			cmd = func() tea.Msg {
				_, err := m.wsCreateProjectFn(context.Background(), name)
				return wsWriteMsg{err: err}
			}
		}
	case ScreenRuntimes:
		if edit {
			cmd = func() tea.Msg {
				_, err := m.wsUpdateRuntimeFn(context.Background(), id, name)
				return wsWriteMsg{err: err}
			}
		} else {
			cmd = nil
		}
	}
	m.wsMode = wsList
	m.wsComposer.Blur()
	return m, cmd
}

func (m Model) wsSubmitDelete() (Model, tea.Cmd) {
	id := m.wsWriteID
	var cmd tea.Cmd
	switch m.currentScreen {
	case ScreenAgents:
		cmd = func() tea.Msg { return wsWriteMsg{err: m.wsDeleteAgentFn(context.Background(), id)} }
	case ScreenSquads:
		cmd = func() tea.Msg { return wsWriteMsg{err: m.wsDeleteSquadFn(context.Background(), id)} }
	case ScreenAutopilots:
		cmd = func() tea.Msg { return wsWriteMsg{err: m.wsDeleteAutoFn(context.Background(), id)} }
	case ScreenProjects:
		cmd = func() tea.Msg { return wsWriteMsg{err: m.wsDeleteProjectFn(context.Background(), id)} }
	case ScreenRuntimes:
		cmd = func() tea.Msg { return wsWriteMsg{err: m.wsDeleteRuntimeFn(context.Background(), id)} }
	}
	m.wsMode = wsList
	return m, cmd
}

func (m Model) handleWSWriteKey(msg keyMsg) (Model, tea.Cmd, bool) {
	if m.wsMode == wsCreate || m.wsMode == wsEdit {
		switch msg.String() {
		case "enter", "ctrl+enter":
			m2, cmd := m.wsSubmitWrite()
			return m2, cmd, true
		case "esc", "ctrl+c":
			m.wsMode, m.wsWriteErr = wsList, nil
			m.wsComposer.Blur()
			return m, nil, true
		}
		var cmd tea.Cmd
		u, cmd := m.wsComposer.Update(toTeaKey(msg))
		m.wsComposer = &u
		return m, cmd, true
	}
	if m.wsMode == wsDeleteConfirm {
		switch msg.String() {
		case "y":
			m2, cmd := m.wsSubmitDelete()
			return m2, cmd, true
		case "n", "esc":
			m.wsMode = wsList
			return m, nil, true
		}
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) applyWSWrite(msg wsWriteMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.wsWriteErr = msg.err
		return m, nil
	}
	m.wsWriteErr = nil
	m.wsFetched = false
	return m, m.wsListCmd(m.currentScreen)
}

var _ = api.Agent{}

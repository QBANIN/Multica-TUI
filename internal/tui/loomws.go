package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"

	"github.com/QBANIN/multicatui/internal/api"
)

// loomWSBody renders workspace list screens (Agents/Squads/Runs/Chat
// sessions) through loom/tml, same breakpoint drop rules as Issues
// (spec §2.1). Detail/chat modes keep their plain rendering. Falls back
// to workspaceBodyLines on loading/error/empty or any loom error.
func (m Model) loomWSBody(width, height int) string {
	if m.wsMode != wsList || m.wsLoading && !m.wsFetched || m.wsErr != nil && !m.wsFetched || m.wsListCount() == 0 {
		return joinLines(m.workspaceBodyLines(width, height))
	}
	var rows []loomRow
	switch m.currentScreen {
	case ScreenAgents:
		for _, a := range m.wsFilteredAgents() {
			rows = append(rows, agentLoomRow(m, a, width))
		}
	case ScreenSquads:
		for _, s := range m.wsFilteredSquads() {
			rows = append(rows, squadLoomRow(s, width))
		}
	case ScreenRuns:
		for _, r := range m.wsFilteredRuns() {
			rows = append(rows, runLoomRow(r, width))
		}
	case ScreenChat:
		for _, s := range m.wsFilteredSessions() {
			rows = append(rows, sessionLoomRow(s, width))
		}
	default:
		return joinLines(m.workspaceBodyLines(width, height))
	}
	if len(rows) == 0 {
		return joinLines(m.workspaceBodyLines(width, height))
	}
	return loomRowsBody(rows, m.wsCursor, m.wsOffset, width, height,
		func() string { return joinLines(m.workspaceBodyLines(width, height)) })
}

func agentLoomRow(m Model, a api.Agent, width int) loomRow {
	name := a.Name
	if name == "" {
		name = a.ID
	}
	cells := []loomCell{{text: name, fill: true}}
	if width < 40 {
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(a.StatusText()), role: "info"})}
	}
	if a.Description != "" {
		cells = append(cells, loomCell{text: a.Description})
	}
	if width < 80 {
		return loomRow{cells: cells}
	}
	cells = append(cells, loomCell{text: "[" + a.StatusText() + "]", role: "info"})
	if width >= 120 {
		if act := m.wsLastActivity(a.ID); act != "" {
			cells = append(cells, loomCell{text: act, role: "dim"})
		}
		if a.Model != "" {
			cells = append(cells, loomCell{text: a.Model, role: "dim"})
		}
	}
	return loomRow{cells: cells}
}

func squadLoomRow(s api.Squad, width int) loomRow {
	name := s.Name
	if name == "" {
		name = s.ID
	}
	cells := []loomCell{{text: name, fill: true}}
	if width < 40 {
		return loomRow{cells: append(cells, loomCell{text: fmt.Sprintf("%d members", s.MemberCount), role: "info"})}
	}
	if s.Description != "" {
		cells = append(cells, loomCell{text: s.Description})
	}
	if width < 80 {
		return loomRow{cells: cells}
	}
	cells = append(cells, loomCell{text: fmt.Sprintf("%d members", s.MemberCount), role: "info"})
	if width >= 120 && s.UpdatedAt != "" {
		cells = append(cells, loomCell{text: formatUpdated(s.UpdatedAt), role: "dim"})
	}
	return loomRow{cells: cells}
}

func runLoomRow(r api.Run, width int) loomRow {
	cells := []loomCell{{text: r.ID, role: "accent"}}
	if width < 40 {
		return loomRow{cells: append(cells,
			loomCell{text: "[" + r.Status + "]", role: "info"},
			loomCell{text: runDuration(r)})}
	}
	if r.AgentID != "" {
		cells = append(cells, loomCell{text: r.AgentID, fill: true})
	} else {
		cells = append(cells, loomCell{fill: true})
	}
	cells = append(cells, loomCell{text: "[" + r.Status + "]", role: "info"})
	if d := runDuration(r); d != "" {
		cells = append(cells, loomCell{text: d, role: "dim"})
	}
	if width < 120 {
		return loomRow{cells: cells}
	}
	issue := r.IssueIdentifier
	if issue == "" {
		issue = r.IssueID
	}
	if issue != "" {
		cells = append(cells, loomCell{text: issue, role: "dim"})
	}
	if s := runStart(r); s != "" {
		cells = append(cells, loomCell{text: formatUpdated(s), role: "dim"})
	}
	return loomRow{cells: cells}
}

func sessionLoomRow(s api.ChatSession, width int) loomRow {
	title := s.Title
	if title == "" {
		title = s.ID
	}
	cells := []loomCell{{text: title, fill: true}}
	if width < 40 {
		return loomRow{cells: cells}
	}
	if s.Status != "" {
		cells = append(cells, loomCell{text: s.Status, role: "info"})
	}
	if width >= 80 {
		if s.HasUnread {
			cells = append(cells, loomCell{text: fmt.Sprintf("%d unread", s.UnreadCount), role: "warning"})
		}
		if s.UpdatedAt != "" {
			cells = append(cells, loomCell{text: formatUpdated(s.UpdatedAt), role: "dim"})
		}
	}
	return loomRow{cells: cells}
}

// loomWSHandleMouse: left press selects a workspace list row; double
// click (<=500ms) opens it via wsEnter (spec §4 parity with Enter).
func (m Model) loomWSHandleMouse(msg tea.MouseMsg) (Model, tea.Cmd, bool) {
	lm := convertMouse(msg)
	if lm.Button != loom.MouseLeft || lm.Action != loom.Press {
		return m, nil, false
	}
	idx, ok := loomRowAt(m.wsOffset, msg.Y-m.bodyTop(), m.wsListCount())
	if !ok {
		return m, nil, false
	}
	double := m.lastClick.screen == m.currentScreen && m.lastClick.row == idx &&
		m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
	m.lastClick = clickMark{screen: m.currentScreen, row: idx, at: m.now()}
	if m.wsCursor != idx {
		m.wsCursor = idx
		m.wsEnsureVisible()
	}
	if double {
		m2, cmd := m.wsEnter()
		return m2, cmd, true
	}
	return m, nil, true
}

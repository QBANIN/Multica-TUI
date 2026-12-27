package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"

	"github.com/QBANIN/multicatui/internal/api"
)

// loomListBody renders the Issues list through loom/tml (spec §2.1):
// micro/narrow: ID + title + status glyph only; >=80: +status, priority;
// >=120: +assignee, updated. Project has no API field, so >=200 matches
// >=120. Host (Model) still owns cursor, filters, keys and mouse actions.
func (m Model) loomListBody(width, height int) string {
	if m.loading && !m.fetched || m.err != nil && len(m.issues) == 0 || len(m.issues) == 0 {
		return joinLines(m.listBodyLines(width, height))
	}
	filtered := m.filtered()
	if len(filtered) == 0 {
		return joinLines(m.listBodyLines(width, height))
	}
	rows := make([]loomRow, len(filtered))
	for i, iss := range filtered {
		rows[i] = issueLoomRow(iss, width)
	}
	fallback := func() string { return joinLines(m.listBodyLines(width, height)) }
	ls := m.loomSurf
	if ls == nil { // Model literal (tests) bypassing newModelWithWrite: ephemeral, still correct.
		ls = newLoomIssuesSurface()
		if ls == nil {
			return fallback()
		}
	}
	header := "ISSUES · " + fmt.Sprint(len(filtered))
	if m.currentScreen == ScreenMyIssues {
		header = "MY ISSUES (" + m.myScope + ") · " + fmt.Sprint(len(filtered))
	}
	if m.winFocus == WinBody {
		header = cursorIcon() + " " + header
	}
	if m.search != "" || !m.filters.empty() {
		header += " · filtered"
	}
	if v, ok := ls.sync(rows, m.cursor, m.offset, width, height, header); ok {
		return v
	}
	return fallback()
}

func statusRole(status string) string {
	switch status {
	case "done":
		return "success"
	case "blocked":
		return "error"
	case "cancelled":
		return "mute" // slate grey (spec §2), strikethrough in statusLabel
	case "in_progress":
		return "busy"
	case "in_review":
		return "attention"
	case "todo":
		return "info"
	case "backlog":
		return "series6" // slate (spec §2)
	default:
		return "dim"
	}
}

func priorityRole(priority string) string {
	switch priority {
	case "urgent":
		return "error"
	case "high":
		return "warning"
	case "medium":
		return "info"
	case "low":
		return "mute"
	default:
		return "edge"
	}
}

// wsStatusRole colours workspace statuses (runs/agents/sessions) by
// meaning, falling back to the issue statusRole for shared names.
func wsStatusRole(status string) string {
	switch strings.ToLower(status) {
	case "running", "active":
		return "busy"
	case "failed", "error":
		return "error"
	case "completed", "online":
		return "success"
	case "queued", "paused":
		return "warning"
	case "offline", "idle":
		return "mute"
	}
	return statusRole(status)
}

// typeRole maps a kind to its distinct hue (spec §2).
func typeRole(kind string) string {
	switch kind {
	case "agent":
		return "series1"
	case "squad":
		return "series2"
	case "run":
		return "warning"
	case "project":
		return "series3"
	case "skill":
		return "series4"
	case "runtime":
		return "series5"
	case "autopilot":
		return "series4"
	case "workspace":
		return "series6"
	}
	return "dim"
}

func issueLoomRow(iss api.Issue, width int) loomRow {
	cells := []loomCell{
		{text: iss.Identifier, role: "accent-bright"},
		{text: iss.Title, role: "fg", fill: true},
	}
	if width < 44 { // frame inner width is Dx-4; a status badge would wrap rows
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(iss.Status), role: statusRole(iss.Status), badge: true})}
	}
	if iss.Status != "" {
		cells = append(cells, loomCell{text: statusLabel(iss.Status, width), role: statusRole(iss.Status), badge: true})
	}
	if width < 76 {
		return loomRow{cells: cells}
	}
	if iss.Priority != "" {
		cells = append(cells, loomCell{text: priorityLabel(iss.Priority, width), role: priorityRole(iss.Priority)})
	}
	if width < 116 {
		return loomRow{cells: cells}
	}
	assignee := iss.AssigneeID != nil && *iss.AssigneeID != ""
	if assignee {
		cells = append(cells, loomCell{text: *iss.AssigneeID, role: "dim"})
	} else if iss.AssigneeType != "" {
		cells = append(cells, loomCell{text: iss.AssigneeType, role: "dim"})
	}
	if iss.UpdatedAt != "" {
		cells = append(cells, loomCell{text: formatUpdated(iss.UpdatedAt), role: "mute"})
	}
	return loomRow{cells: cells}
}

// loomHandleMouse routes a left press on the loom Issues list to a row:
// single click selects, double click (<=500ms) opens the detail (spec §4).
func (m Model) loomHandleMouse(msg tea.MouseMsg) (Model, tea.Cmd, bool) {
	lm := convertMouse(msg)
	if lm.Button != loom.MouseLeft || lm.Action != loom.Press {
		return m, nil, false
	}
	// Row hit-test via the window registry (Rect(id) equivalent):
	// RowRect(idx) for every filtered row; loomRowAt stays the
	// fallback when View has not laid out yet.
	idx, ok := 0, false
	if m.windows != nil {
		filtered := m.filtered()
		for i := range filtered {
			if rect, hit := m.windows.RowRect(m.offset, i); hit && inRect(rect, msg.X, msg.Y) {
				idx, ok = i, true
				break
			}
		}
	}
	if !ok {
		idx, ok = loomRowAt(m.offset, msg.Y-m.bodyTop()-1, len(m.filtered()))
	}
	if m.loomSurf != nil && m.loomSurf.surf != nil {
		_, _ = m.loomSurf.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - m.bodyTop() - 1, Button: lm.Button, Action: lm.Action})
	}
	if !ok {
		return m, nil, false
	}
	double := m.lastClick.screen == m.currentScreen && m.lastClick.row == idx &&
		m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
	m.lastClick = clickMark{screen: m.currentScreen, row: idx, at: m.now()}
	if m.cursor != idx {
		m.cursor, m.notice = idx, ""
		m.ensureVisible()
	}
	if double && len(m.filtered()) > 0 {
		m2, cmd := m.openDetail(m.filtered()[idx])
		m2.backStack = append(m2.backStack, ScreenIssues)
		return m2, cmd, true
	}
	return m, nil, true
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

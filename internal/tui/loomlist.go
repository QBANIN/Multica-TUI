package tui

import (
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
		ls = newLoomSurface()
		if ls == nil {
			return fallback()
		}
	}
	if v, ok := ls.sync(rows, m.cursor, m.offset, width, height); ok {
		return v
	}
	return fallback()
}

func issueLoomRow(iss api.Issue, width int) loomRow {
	cells := []loomCell{
		{text: iss.Identifier, role: "accent"},
		{text: iss.Title, fill: true},
	}
	if width < 40 {
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(iss.Status), role: "info"})}
	}
	if width < 80 {
		return loomRow{cells: cells}
	}
	cells = append(cells,
		loomCell{text: iss.Status, role: "info"},
		loomCell{text: iss.Priority, role: "warning"},
	)
	if width < 120 {
		return loomRow{cells: cells}
	}
	assignee := iss.AssigneeID != nil && *iss.AssigneeID != ""
	if assignee {
		cells = append(cells, loomCell{text: *iss.AssigneeID, role: "dim"})
	} else if iss.AssigneeType != "" {
		cells = append(cells, loomCell{text: iss.AssigneeType, role: "dim"})
	}
	if iss.UpdatedAt != "" {
		cells = append(cells, loomCell{text: formatUpdated(iss.UpdatedAt), role: "dim"})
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
	if m.loomSurf != nil && m.loomSurf.surf != nil {
		// Surface-local coords (body top = 0); rows have no actions,
		// so this only flushes pending state. Index stays loomRowAt:
		// loom v0.2.2 exposes no Surface.Rect(id).
		_, _ = m.loomSurf.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - m.bodyTop(), Button: lm.Button, Action: lm.Action})
	}
	idx, ok := loomRowAt(m.offset, msg.Y-m.bodyTop(), len(m.filtered()))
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

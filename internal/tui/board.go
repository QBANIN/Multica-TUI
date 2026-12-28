package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Board view (PRIV-280): a mode on ScreenIssues, not a new screen.
// `v` toggles list <-> board; the list stays the default. Columns are
// the statuses present in the fetched page (canonical order, unknown
// statuses sorted last); cards come from filtered() so search/filters
// Moves persist through the existing UpdateIssue func,
// preserving priority and assignee. `>` / `<` move to the adjacent
// *present* column (not the next canonical status), so an empty
// in_progress does not become a target.

type boardColumn struct {
	status string
	cards  []api.Issue
}

type boardMovedMsg struct {
	issue  api.Issue
	id     string // issue id before the move (returned issue may be bare)
	status string // target status, fallback when the returned issue is bare
	err    error
}

func (m Model) boardColumns() []boardColumn {
	present := map[string]bool{}
	for _, iss := range m.issues {
		if iss.Status != "" {
			present[iss.Status] = true
		}
	}
	var statuses []string
	for _, s := range Statuses {
		if present[s] {
			statuses = append(statuses, s)
		}
	}
	var unknown []string
	for s := range present {
		if !contains(Statuses, s) {
			unknown = append(unknown, s)
		}
	}
	sort.Strings(unknown)
	statuses = append(statuses, unknown...)
	cols := make([]boardColumn, len(statuses))
	for i, s := range statuses {
		cols[i].status = s
	}
	index := make(map[string]int, len(cols))
	for i, c := range cols {
		index[c.status] = i
	}
	for _, iss := range m.filtered() {
		if i, ok := index[iss.Status]; ok {
			cols[i].cards = append(cols[i].cards, iss)
		}
	}
	return cols
}

func (m Model) boardSelected() (api.Issue, bool) {
	cols := m.boardColumns()
	if m.boardCol < 0 || m.boardCol >= len(cols) {
		return api.Issue{}, false
	}
	if m.boardRow < 0 || m.boardRow >= len(cols[m.boardCol].cards) {
		return api.Issue{}, false
	}
	return cols[m.boardCol].cards[m.boardRow], true
}

// boardGeom returns the column width and how many columns fit in a body
// of the given width. Narrow bodies show one column at a time (the
// board scrolls horizontally to the focused column).
func boardGeom(width, nCols int) (colW, visible int) {
	if width <= 0 {
		width = 80
	}
	if nCols <= 0 {
		return 20, 0
	}
	if width < 56 {
		return width, 1
	}
	visible = min(nCols, max(1, (width-1)/22))
	colW = (width - (visible - 1)) / visible
	if colW < 12 {
		return width, 1
	}
	return colW, visible
}

func (m *Model) clampBoard() {
	cols := m.boardColumns()
	if len(cols) == 0 {
		m.boardCol, m.boardRow, m.boardOffset = 0, 0, 0
		return
	}
	if m.boardCol < 0 {
		m.boardCol = 0
	}
	if m.boardCol >= len(cols) {
		m.boardCol = len(cols) - 1
	}
	if m.boardRow < 0 {
		m.boardRow = 0
	}
	if max := len(cols[m.boardCol].cards) - 1; m.boardRow > max {
		m.boardRow = max
	}
	if m.boardRow < 0 {
		m.boardRow = 0
	}
	// Match boardBodyLines: visible columns are computed on the body
	// width (after the rail), not the full terminal width.
	w := m.width
	if m.view == viewList && m.currentScreen != ScreenIssueDetail && m.overlay != overlayHelp {
		w = rootBodyWidth(m.width, railWidth(m.width))
	}
	_, visible := boardGeom(w, len(cols))
	if visible > 0 {
		if m.boardCol < m.boardOffset {
			m.boardOffset = m.boardCol
		}
		if m.boardCol >= m.boardOffset+visible {
			m.boardOffset = m.boardCol - visible + 1
		}
		if m.boardOffset < 0 {
			m.boardOffset = 0
		}
		if maxOff := len(cols) - visible; m.boardOffset > maxOff && maxOff >= 0 {
			m.boardOffset = maxOff
		}
	}
}

func (m Model) enterBoard() (Model, tea.Cmd) {
	filtered := m.filtered()
	if len(filtered) == 0 {
		m.board = true
		m.boardCol, m.boardRow, m.boardOffset = 0, 0, 0
		return m, nil
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(filtered) {
		m.cursor = len(filtered) - 1
	}
	iss := filtered[m.cursor]
	m.board = true
	m.boardMoving = false
	for i, c := range m.boardColumns() {
		for j, card := range c.cards {
			if card.ID == iss.ID {
				m.boardCol, m.boardRow = i, j
				m.clampBoard()
				return m, nil
			}
		}
	}
	m.boardCol, m.boardRow = 0, 0
	m.clampBoard()
	return m, nil
}

func (m Model) exitBoard() (Model, tea.Cmd) {
	if iss, ok := m.boardSelected(); ok {
		for i, f := range m.filtered() {
			if f.ID == iss.ID {
				m.cursor = i
				break
			}
		}
	}
	m.board = false
	return m, nil
}

func (m Model) boardMove(delta int) (Model, tea.Cmd) {
	cols := m.boardColumns()
	target := m.boardCol + delta
	if target < 0 || target >= len(cols) {
		if len(cols) > 0 {
			if delta < 0 {
				m.notice = "Already at first column: " + cols[0].status
			} else {
				m.notice = "Already at last column: " + cols[len(cols)-1].status
			}
		}
		return m, nil
	}
	iss, ok := m.boardSelected()
	if !ok || m.boardMoving {
		return m, nil
	}
	if m.updateIssue == nil {
		m.notice = "No update function"
		return m, nil
	}
	fn := m.updateIssue
	id, status, priority := iss.ID, cols[target].status, iss.Priority
	var aid *string
	if iss.AssigneeID != nil {
		v := *iss.AssigneeID
		aid = &v
	}
	typ := iss.AssigneeType
	m.boardMoving = true
	m.notice = ""
	return m, func() tea.Msg {
		updated, err := fn(context.Background(), id, status, priority, aid, typ, iss.StartDate, iss.DueDate, iss.Stage)
		return boardMovedMsg{issue: updated, id: id, status: status, err: err}
	}
}

func (m Model) applyBoardMoved(msg boardMovedMsg) (Model, tea.Cmd) {
	m.boardMoving = false
	if msg.err != nil {
		m.notice = "Move failed: " + msg.err.Error()
		return m, nil
	}
	id := msg.id
	if msg.issue.ID != "" {
		id = msg.issue.ID
	}
	// Merge only Status into the local entry: a bare server response
	// (no Title/Identifier) must not wipe the card.
	status := msg.issue.Status
	if status == "" {
		status = msg.status
	}
	found := false
	for i := range m.issues {
		if m.issues[i].ID == id {
			m.issues[i].Status = status
			found = true
			break
		}
	}
	if !found {
		iss := msg.issue
		iss.ID, iss.Status = id, status
		m.issues = append(m.issues, iss)
	}
	for i, c := range m.boardColumns() {
		for j, card := range c.cards {
			if card.ID == id {
				m.boardCol, m.boardRow = i, j
				break
			}
		}
	}
	m.clampBoard()
	m.notice = fmt.Sprintf("Moved %s to %s", displayIdent(msg.issue), status)
	for _, iss := range m.issues {
		if iss.ID == id {
			m.notice = fmt.Sprintf("Moved %s to %s", displayIdent(iss), status)
			break
		}
	}
	return m, nil
}

func (m Model) handleBoardKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "v" {
		return m.exitBoard()
	}
	cols := m.boardColumns()
	if len(cols) == 0 {
		return m, nil
	}
	switch {
	case matches(Keys.Up, key):
		if m.boardRow > 0 {
			m.boardRow--
		}
		return m, nil
	case matches(Keys.Down, key):
		if m.boardRow < len(cols[m.boardCol].cards)-1 {
			m.boardRow++
		}
		return m, nil
	case matches(Keys.Left, key):
		if m.boardCol > 0 {
			m.boardCol--
			m.clampBoard()
		}
		return m, nil
	case matches(Keys.Right, key):
		if m.boardCol < len(cols)-1 {
			m.boardCol++
			m.clampBoard()
		}
		return m, nil
	case matches(Keys.Top, key):
		m.boardRow = 0
		return m, nil
	case matches(Keys.Bottom, key):
		if len(cols) > 0 && len(cols[m.boardCol].cards) > 0 {
			m.boardRow = len(cols[m.boardCol].cards) - 1
		} else {
			m.boardRow = 0
		}
		return m, nil
	case matches(Keys.PageUp, key):
		m.boardRow = max(0, m.boardRow-m.pageSize())
		return m, nil
	case matches(Keys.PageDown, key):
		m.boardRow += m.pageSize()
		m.clampBoard()
		return m, nil
	case key == ">":
		return m.boardMove(1)
	case key == "<":
		return m.boardMove(-1)
	case matches(Keys.Enter, key):
		if iss, ok := m.boardSelected(); ok {
			for i, f := range m.filtered() {
				if f.ID == iss.ID {
					m.cursor = i
					break
				}
			}
			if m.width >= 40 && m.height >= 8 {
				return m.addWin(winDetail)
			}
			m2, cmd := m.openDetail(iss)
			m2.backStack = append(m2.backStack, ScreenIssues)
			return m2, cmd
		}
		return m, nil
	case key == "d":
		if iss, ok := m.boardSelected(); ok {
			for i, f := range m.filtered() {
				if f.ID == iss.ID {
					m.cursor = i
					break
				}
			}
		}
		return m.handleKey(msg)
	default:
		m2, cmd := m.handleKey(msg)
		m2.clampBoard()
		return m2, cmd
	}
}

func (m Model) boardBodyLines(width, height int) []string {
	if m.loading && !m.fetched || m.err != nil && len(m.issues) == 0 || len(m.issues) == 0 || len(m.filtered()) == 0 {
		return m.listBodyLines(width, height)
	}
	cols := m.boardColumns()
	if len(cols) == 0 {
		return m.listBodyLines(width, height)
	}
	colW, visible := boardGeom(width, len(cols))
	if visible <= 0 {
		return m.listBodyLines(width, height)
	}
	mm := m
	mm.clampBoard()
	offset := mm.boardOffset
	lines := []string{truncateRunes(fmt.Sprintf("BOARD · %d issues · v list · ←/→ column · >/< move", len(m.filtered())), width)}
	header := make([]string, 0, visible)
	for i := offset; i < min(offset+visible, len(cols)); i++ {
		marker := "  "
		if i == mm.boardCol {
			marker = "▸ "
		}
		header = append(header, truncateRunes(marker+fmt.Sprintf("%s (%d)", cols[i].status, len(cols[i].cards)), colW))
	}
	lines = append(lines, joinBoardSegments(header, colW, width))
	maxCards := 0
	for i := offset; i < min(offset+visible, len(cols)); i++ {
		maxCards = max(maxCards, len(cols[i].cards))
	}
	maxCards = min(maxCards, max(0, height-2))
	for r := 0; r < maxCards; r++ {
		segs := make([]string, 0, visible)
		for i := offset; i < min(offset+visible, len(cols)); i++ {
			switch {
			case r < len(cols[i].cards):
				iss := cols[i].cards[r]
				marker := "  "
				if i == mm.boardCol && r == mm.boardRow {
					marker = "> "
				}
				text := displayIdent(iss)
				if iss.Title != "" {
					text += " " + iss.Title
				}
				segs = append(segs, truncateRunes(marker+text, colW))
			case r == 0 && len(cols[i].cards) == 0:
				segs = append(segs, truncateRunes("  (empty)", colW))
			default:
				segs = append(segs, "")
			}
		}
		lines = append(lines, joinBoardSegments(segs, colW, width))
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func joinBoardSegments(segs []string, colW, width int) string {
	out := ""
	for i, s := range segs {
		if i > 0 {
			out += " "
		}
		if i < len(segs)-1 {
			out += s + repeatSpaces(colW-cellWidth(s))
		} else {
			out += s
		}
	}
	return truncateRunes(out, width)
}

func repeatSpaces(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

// boardHandleMouse selects a column/card by click; double click opens
// the detail. X is absolute; bodyX0 is rail + modal border.
func (m Model) boardHandleMouse(msg tea.MouseMsg) (Model, tea.Cmd, bool) {
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
		return m, nil, false
	}
	cols := m.boardColumns()
	if len(cols) == 0 {
		return m, nil, false
	}
	rw := 0
	if m.view == viewList && m.currentScreen != ScreenIssueDetail && m.overlay != overlayHelp {
		rw = railWidth(m.width)
	}
	bodyW := rootBodyWidth(m.width, rw)
	colW, visible := boardGeom(bodyW, len(cols))
	if visible <= 0 {
		return m, nil, false
	}
	x0 := rw + 2
	if msg.X < x0 {
		return m, nil, false
	}
	relX := msg.X - x0
	col := m.boardOffset + relX/(colW+1)
	if col < 0 || col >= len(cols) || col >= m.boardOffset+visible {
		return m, nil, false
	}
	relY := msg.Y - m.bodyTop() - 2
	if relY < 0 {
		// Column header (or board title): focus the column.
		if msg.Y-m.bodyTop() == 1 {
			m.boardCol, m.boardRow = col, 0
			m.clampBoard()
		}
		return m, nil, true
	}
	if relY >= len(cols[col].cards) {
		m.boardCol, m.boardRow = col, 0
		m.clampBoard()
		return m, nil, true
	}
	key := col*10000 + relY
	double := m.lastClick.screen == ScreenIssues && m.lastClick.row == key &&
		m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
	m.lastClick = clickMark{screen: ScreenIssues, row: key, at: m.now()}
	m.boardCol, m.boardRow = col, relY
	m.clampBoard()
	if double {
		iss := cols[col].cards[relY]
		for i, f := range m.filtered() {
			if f.ID == iss.ID {
				m.cursor = i
				break
			}
		}
		m2, cmd := m.addWin(winDetail)
		return m2, cmd, true
	}
	return m, nil, true
}

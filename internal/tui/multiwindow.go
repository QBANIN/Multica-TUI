package tui

import (
	"image"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Multi-window manager (PRIV-172, proposal PRIV-171): floating windows
// and a 2-pane horizontal split over the persistent root loom Surface.
// State is per window (cursor/offset), never reset by focus changes;
// geometry is recomputed from terminal size on each View, so resize
// preserves data, cursors and split ratio.

type winKind string

const (
	winList   winKind = "list"
	winDetail winKind = "detail"
	winChat   winKind = "chat"
	winRunlog winKind = "runlog"
	winHelp   winKind = "help"
)

func (k winKind) minWidth() int {
	switch k {
	case winList:
		return 24
	case winDetail:
		return 32
	case winRunlog:
		return 20
	default:
		return 24
	}
}

func (k winKind) title(m Model) string {
	switch k {
	case winList:
		return "Issues"
	case winDetail:
		id := m.detailIssue.Identifier
		if id == "" {
			id = m.detailIssue.ID
		}
		if id == "" {
			id = "detail"
		}
		return id + " Detal"
	case winChat:
		return "Czat"
	case winRunlog:
		return "Log runu"
	default:
		return "Pomoc"
	}
}

// winState is one window: content kind plus its own scroll/cursor and
// floating geometry (dx/dy/fw/fh relative to the body interior).
type winState struct {
	id        string
	kind      winKind
	cursor    int
	offset    int
	minimized bool
	maximized bool
	dx, dy    int
	fw, fh    int
	cascade   int
}

type multiWin struct {
	wins          []winState // wins[0] is the primary window
	focus         int        // index into wins
	split         bool
	splitV        bool    // vertical split (detail primary) vs horizontal
	splitDegraded bool    // split degraded by narrow resize; restore at >=80
	ratio         float64 // left/top-pane share of body in split mode
	minStack      []string
	drag          string // "", "title:<id>", "divider"
	dragX         int
	dragY         int
	dragOrigX     int
	dragOrigY     int
	clickID       string
	clickAt       time.Time
	hoverWin      int    // -1 none
	hoverBtn      string // "", "min", "max", "restore", "close"
	hoverY        int
	resizeFw      int
	resizeFh      int
	resizeHandle  string // "TL","TR","BL","BR","left","right","top","bottom"
	resizeOrigDx  int
	resizeOrigDy  int
	hoverHandle   string
	hoverX        int // absolute X of last hover motion
}

func (m Model) primaryKind() winKind {
	if m.view == viewDetail {
		return winDetail
	}
	if isWorkspaceScreen(m.currentScreen) && m.wsMode == wsChatHistory {
		return winChat
	}
	return winList
}

func (m *Model) ensureMulti() {
	if m.multi != nil && len(m.multi.wins) > 0 && m.multi.wins[0].kind == m.primaryKind() {
		return
	}
	m.multi = &multiWin{ratio: 0.5, hoverWin: -1}
	w := winState{id: string(m.primaryKind()), kind: m.primaryKind()}
	m.multi.wins = []winState{w}
	m.syncWinFromUnderlying(&m.multi.wins[0])
}

func (m Model) multiActive() bool {
	return m.multi != nil && len(m.multi.wins) > 1
}

func (m *Model) syncWinFromUnderlying(w *winState) {
	switch w.kind {
	case winList:
		w.cursor, w.offset = m.cursor, m.offset
	case winDetail:
		w.cursor, w.offset = m.detailCursor, m.detailOffset
	}
}

func (m *Model) syncUnderlyingFromWin(w *winState) {
	switch w.kind {
	case winList:
		m.cursor, m.offset = w.cursor, w.offset
	case winDetail:
		m.detailCursor, m.detailOffset = w.cursor, w.offset
	case winChat:
		m.wsScroll = w.offset
	}
}

func (m *multiWin) visible() []int {
	var out []int
	for i := range m.wins {
		if !m.wins[i].minimized {
			out = append(out, i)
		}
	}
	return out
}

func (m *multiWin) focused() *winState {
	if m == nil || m.focus < 0 || m.focus >= len(m.wins) {
		return nil
	}
	return &m.wins[m.focus]
}

func (m *multiWin) focusIndex(i int) {
	if i >= 0 && i < len(m.wins) {
		m.focus = i
	}
}

func (m Model) multiBodySize() (int, int) {
	// Inner size inside the root modal frame, mirroring rootView.
	w := m.width - 4
	h := m.height
	chrome := 2
	if m.showTabBar() {
		chrome++
	}
	if m.bannerLine(m.width) != "" {
		chrome++
	}
	h -= chrome + 2
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func (m Model) multiChromeRows() int {
	chrome := 2
	if m.showTabBar() {
		chrome++
	}
	if m.bannerLine(m.width) != "" {
		chrome++
	}
	return chrome
}

type paneRect struct {
	winIdx int
	x, y   int // relative to body interior
	w, h   int
	title  bool // hit-test title row (first row of pane)
}

func (m Model) multiLayout() (panes []paneRect, dividerX, dividerY int) {
	if m.multi == nil {
		return nil, -1, -1
	}
	w, h := m.multiBodySize()
	vis := m.multi.visible()
	if len(vis) == 0 {
		return nil, -1, -1
	}
	// Narrow fallback: one window only (state of others preserved).
	if m.width < 40 || m.height < 8 || len(vis) < 2 {
		i := vis[0]
		return []paneRect{{winIdx: i, x: 0, y: 0, w: w, h: h}}, -1, -1
	}
	if m.multi.split && m.multi.splitV && m.width >= 80 && m.height >= 8 && len(vis) >= 2 {
		a, b := vis[0], vis[1]
		th := int(m.multi.ratio * float64(h-1))
		if th < 6 {
			th = 6
		}
		if th > h-1-6 {
			th = h - 1 - 6
		}
		panes = append(panes, paneRect{winIdx: a, x: 0, y: 0, w: w, h: th})
		dividerY = th
		panes = append(panes, paneRect{winIdx: b, x: 0, y: th + 1, w: w, h: h - th - 1})
		for _, idx := range vis[2:] {
			panes = append(panes, m.floatPane(idx, w, h))
		}
		return panes, -1, dividerY
	}
	if m.multi.split && m.width >= 80 && len(vis) >= 2 {
		a, b := vis[0], vis[1]
		// Clamp ratio so both panes keep their minimum width + divider.
		minA, minB := m.multi.wins[a].kind.minWidth(), m.multi.wins[b].kind.minWidth()
		if w-1 < minA+minB {
			// Too narrow for a split: fall through to floating.
		} else {
			lo := float64(minA+1) / float64(w)
			hi := float64(w-minB-1) / float64(w)
			r := min(max(m.multi.ratio, lo), hi)
			lw := int(r * float64(w-1))
			if lw < minA {
				lw = minA
			}
			if lw > w-1-minB {
				lw = w - 1 - minB
			}
			panes = append(panes, paneRect{winIdx: a, x: 0, y: 0, w: lw, h: h})
			dividerX = lw
			panes = append(panes, paneRect{winIdx: b, x: lw + 1, y: 0, w: w - lw - 1, h: h})
			for _, idx := range vis[2:] {
				panes = append(panes, m.floatPane(idx, w, h))
			}
			return panes, dividerX, -1
		}
	}
	// Floating: primary full body, extras cascaded over it.
	panes = append(panes, paneRect{winIdx: vis[0], x: 0, y: 0, w: w, h: h})
	for _, idx := range vis[1:] {
		panes = append(panes, m.floatPane(idx, w, h))
	}
	return panes, -1, -1
}

func (m Model) floatPane(idx, bodyW, bodyH int) paneRect {
	win := &m.multi.wins[idx]
	if win.maximized {
		return paneRect{winIdx: idx, x: 0, y: 0, w: bodyW, h: bodyH}
	}
	fw := win.fw
	if fw <= 0 {
		fw = min(bodyW*3/4, bodyW-4)
		if fw < win.kind.minWidth() {
			fw = min(bodyW, win.kind.minWidth())
		}
	}
	fh := win.fh
	if fh <= 0 {
		fh = min(bodyH-2, bodyH)
		if fh < 6 {
			fh = min(bodyH, 6)
		}
	}
	// Max 90% of body.
	if fw > bodyW*9/10 {
		fw = bodyW * 9 / 10
	}
	if fh > bodyH*9/10 {
		fh = bodyH * 9 / 10
	}
	dx := win.dx
	dy := win.dy
	if win.dx == 0 && win.dy == 0 && win.cascade > 0 {
		dx, dy = 2*win.cascade, win.cascade
	}
	if dx < 0 {
		dx = 0
	}
	if dy < 0 {
		dy = 0
	}
	if dx+fw > bodyW {
		dx = max(0, bodyW-fw)
	}
	if dy+fh > bodyH {
		dy = max(0, bodyH-fh)
	}
	if fw > bodyW {
		fw = bodyW
		dx = 0
	}
	if fh > bodyH {
		fh = bodyH
		dy = 0
	}
	return paneRect{winIdx: idx, x: dx, y: dy, w: fw, h: fh}
}

// relayout after resize: preserve cursors/offsets/ratio, degrade
// split to floating below 80 columns, hide extras below 40.
func (m *Model) multiRelayout() {
	if m.multi == nil {
		return
	}
	if m.width < 80 {
		if m.multi.split {
			m.multi.splitDegraded = true
		}
		m.multi.split, m.multi.splitV = false, false
	} else if m.multi.splitDegraded && len(m.multi.wins) >= 2 {
		m.multi.split, m.multi.splitDegraded = true, false
	} else if m.multi.splitDegraded {
		m.multi.splitDegraded = false
	}
	if m.width < 40 {
		// Single-window fallback: state kept, only primary renders.
		return
	}
	w, h := m.multiBodySize()
	for i := range m.multi.wins {
		win := &m.multi.wins[i]
		if win.maximized {
			continue
		}
		if win.fw > w {
			win.fw = w
		}
		if win.fh > h {
			win.fh = h
		}
		if win.dx+win.fw > w {
			win.dx = max(0, w-win.fw)
		}
		if win.dy+win.fh > h {
			win.dy = max(0, h-win.fh)
		}
		switch win.kind {
		case winList:
			if n := len(m.filtered()); n > 0 {
				if win.cursor >= n {
					win.cursor = n - 1
				}
				if win.cursor < win.offset {
					win.offset = win.cursor
				}
				if win.offset > n-1 {
					win.offset = n - 1
				}
			} else {
				win.cursor, win.offset = 0, 0
			}
		case winDetail:
			if n := m.feedCount(); n > 0 {
				if win.cursor >= n {
					win.cursor = n - 1
				}
				if win.cursor < 0 {
					win.cursor = 0
				}
			} else {
				win.cursor, win.offset = 0, 0
			}
			if win.offset < 0 {
				win.offset = 0
			}
		}
	}
}

// ---- content -------------------------------------------------------

func (m Model) winLines(w *winState, width, height int) []string {
	if height <= 0 || width <= 0 {
		return nil
	}
	switch w.kind {
	case winList:
		m2 := m
		m2.cursor, m2.offset = w.cursor, w.offset
		return m2.listBodyLinesAt(width, height, w.offset, w.cursor)
	case winDetail:
		m2 := m
		m2.detailCursor, m2.detailOffset = w.cursor, w.offset
		return m2.detailBodyLines(width, height)
	case winChat:
		return sliceLines(m.chatAllLines(width), w.offset, height)
	case winRunlog:
		return sliceLines(m.runlogAllLines(width), w.offset, height)
	case winHelp:
		return sliceLines(m.helpLines(), w.offset, height)
	}
	return nil
}

func sliceLines(all []string, offset, height int) []string {
	if offset < 0 {
		offset = 0
	}
	if offset > len(all) {
		offset = len(all)
	}
	end := min(len(all), offset+height)
	if offset >= end {
		return nil
	}
	return all[offset:end]
}

func (m Model) chatAllLines(width int) []string {
	if len(m.wsMessages) == 0 {
		return []string{"No messages yet. Press c to write the first one."}
	}
	var out []string
	for _, msg := range m.wsMessages {
		if msg.Role != "" {
			out = append(out, truncateRunes(msg.Role, width))
		}
		out = append(out, wrapText(msg.Content, width)...)
	}
	return out
}

func (m Model) runlogAllLines(width int) []string {
	if len(m.wsRunMsgs) == 0 {
		return []string{"No run log yet."}
	}
	var out []string
	for _, msg := range m.wsRunMsgs {
		parts := []string{}
		if msg.Type != "" {
			parts = append(parts, msg.Type)
		}
		if msg.Content != "" {
			parts = append(parts, msg.Content)
		}
		if msg.Output != "" {
			parts = append(parts, msg.Output)
		}
		out = append(out, wrapText(strings.Join(parts, " "), width)...)
	}
	return out
}

func (m Model) winCount(w *winState) int {
	switch w.kind {
	case winList:
		return len(m.filtered())
	case winDetail:
		return m.feedCount()
	case winChat:
		return len(m.chatAllLines(m.width))
	case winRunlog:
		return len(m.runlogAllLines(m.width))
	case winHelp:
		return len(m.helpLines())
	}
	return 0
}

// moveWin moves only the focused window's cursor/offset.
func (m *Model) moveWin(delta int) {
	if m.multi == nil || m.multi.focus < 0 || m.multi.focus >= len(m.multi.wins) {
		return
	}
	w := &m.multi.wins[m.multi.focus]
	switch w.kind {
	case winList:
		m.cursor, m.offset = w.cursor, w.offset
		m.move(delta)
		w.cursor, w.offset = m.cursor, m.offset
	case winDetail:
		m.detailCursor, m.detailOffset = w.cursor, w.offset
		m.moveDetail(delta)
		w.cursor, w.offset = m.detailCursor, m.detailOffset
	default:
		w.offset += delta
		maxOff := max(0, m.winCount(w)-4)
		w.offset = min(max(w.offset, 0), maxOff)
		w.cursor = w.offset
	}
	m.notice = ""
}

func (m *Model) focusWin(idx int) {
	if m.multi == nil || idx < 0 || idx >= len(m.multi.wins) {
		return
	}
	m.multi.focus = idx
	m.syncUnderlyingFromWin(&m.multi.wins[idx])
}

func (m *Model) cycleWin(dir int) {
	if m.multi == nil {
		return
	}
	vis := m.multi.visible()
	if len(vis) == 0 {
		return
	}
	pos := 0
	for i, idx := range vis {
		if idx == m.multi.focus {
			pos = i
		}
	}
	m.focusWin(vis[(pos+dir+len(vis))%len(vis)])
}

// ---- rendering -----------------------------------------------------

// winBtnX returns absolute-in-pane button xs for min/max/close, or
// -1 when the pane shows no buttons (primary, split, <40 wide).
func winBtnXs(p paneRect, m Model) [3]int {
	if m.multi == nil || m.width < 40 || p.w < 12 {
		return [3]int{-1, -1, -1}
	}
	// Primary shows no buttons (spec §4); every other pane does.
	if m.multi.wins[p.winIdx].kind == m.primaryKind() && !m.multi.wins[p.winIdx].maximized {
		return [3]int{-1, -1, -1}
	}
	return [3]int{p.x + p.w - 7, p.x + p.w - 5, p.x + p.w - 3}
}

func (m Model) multiComposite() []rootLine {
	w, h := m.multiBodySize()
	panes, dividerX, dividerY := m.multiLayout()
	if len(panes) == 0 {
		return nil
	}
	type cell struct {
		ch   rune
		role string
	}
	grid := make([][]cell, h)
	for i := range grid {
		grid[i] = make([]cell, w)
		for j := range grid[i] {
			grid[i][j] = cell{' ', "fg"}
		}
	}
	draw := func(x, y int, r rune, role string) {
		if x >= 0 && x < w && y >= 0 && y < h {
			grid[y][x] = cell{r, role}
		}
	}
	drawStr := func(x, y int, str, role string) {
		for i, r := range []rune(str) {
			draw(x+i, y, r, role)
		}
	}
	floating := func(p paneRect) bool {
		return !m.multi.split && p.winIdx != 0 && !m.multi.wins[p.winIdx].maximized && p.w < w
	}
	drawPane := func(p paneRect) {
		win := &m.multi.wins[p.winIdx]
		focused := m.multi.focus == p.winIdx
		titleRole, edgeRole, bodyRole := "dim", "edge", "mute"
		topRole := edgeRole // focused: thick top edge in edge grey, not purple
		// (spec §1 <3% non-bg purple; hue lives in the title + cursor only)
		if focused {
			titleRole, bodyRole = "fg", "fg" // §1 <3% purple: title weight via ▸ marker, not hue
		}
		resizable := m.resizablePane(p)
		cornerRole := edgeRole
		if resizable {
			cornerRole = "accent" // corners are resize affordances (PRIV-201)
		}
		title := win.kind.title(m)
		if focused {
			title = cursorIcon() + " " + title
		}
		// Title bar: ╭─ <title> ─… <buttons> ╮ ; buttons are the
		// last 3 cells, separated by a space.
		if focused {
			draw(p.x, p.y, '╦', cornerRole)
			draw(p.x+1, p.y, '═', topRole)
		} else {
			draw(p.x, p.y, '╭', cornerRole)
			draw(p.x+1, p.y, '─', edgeRole)
		}
		draw(p.x+2, p.y, ' ', edgeRole)
		btns := winBtnXs(p, m)
		limit := p.x + p.w - 1
		if btns[0] >= 0 {
			limit = btns[0] - 1 // space before first button
		}
		tx := p.x + 3
		for _, r := range []rune(title) {
			if tx < limit {
				draw(tx, p.y, r, titleRole)
				tx++
			}
		}
		for ; tx < limit; tx++ {
			if focused {
				draw(tx, p.y, '═', topRole)
			} else {
				draw(tx, p.y, '─', edgeRole)
			}
		}
		if btns[0] >= 0 && p.w >= 10 {
			acts := []string{"min", "max", "close"}
			if win.maximized {
				acts[1] = "restore"
			}
			for i, bx := range btns {
				role := titleRole
				if m.multi.hoverWin == p.winIdx && m.multi.hoverBtn == acts[i] {
					role = "warning"
					if acts[i] == "close" {
						role = "error"
					}
				}
				draw(bx, p.y, []rune(winButtonIcon(acts[i]))[0], role)
			}
		}
		if focused {
			draw(p.x+p.w-1, p.y, '╦', cornerRole)
		} else {
			draw(p.x+p.w-1, p.y, '╮', cornerRole)
		}
		// Body.
		innerW := p.w - 4
		innerH := p.h - 2
		if innerW > 0 && innerH > 0 {
			lines := m.winLines(win, innerW, innerH)
			for i := 0; i < innerH; i++ {
				y := p.y + 1 + i
				draw(p.x, y, '│', edgeRole)
				draw(p.x+p.w-1, y, '│', edgeRole)
				rowRole := bodyRole
				if m.multi.hoverWin == p.winIdx && m.multi.hoverY == y {
					rowRole = "accent-bright"
				}
				if i < len(lines) {
					if win.kind == winList {
						rowRole = lineRole(lines[i]) // status hue per row (spec §2)
					}
					drawStr(p.x+1, y, " "+padRight(truncateCells(stripANSI(lines[i]), innerW), innerW)+" ", rowRole)
				} else {
					draw(p.x+1, y, ' ', rowRole)
				}
			}
			// Scrollbar ≥80 when total > innerH (spec §8).
			if m.width >= 80 {
				if total := m.winCount(win); total > innerH {
					sx := p.x + p.w - 2
					thumb := max(1, innerH*innerH/total)
					top := 0
					if total-innerH > 0 {
						top = win.offset * (innerH - thumb) / (total - innerH)
					}
					for i := 0; i < innerH; i++ {
						y := p.y + 1 + i
						if i >= top && i < top+thumb {
							draw(sx, y, '┃', "dim") // scroll-thumb (spec §3: grey, not purple)
						} else {
							draw(sx, y, '│', "track") // scroll-track
						}
					}
				}
			}
		} else {
			for i := 1; i < p.h-1; i++ {
				draw(p.x, p.y+i, '│', edgeRole)
				draw(p.x+p.w-1, p.y+i, '│', edgeRole)
			}
		}
		// Bottom border.
		draw(p.x, p.y+p.h-1, '╰', cornerRole)
		for x := p.x + 1; x < p.x+p.w-1; x++ {
			draw(x, p.y+p.h-1, '─', edgeRole)
		}
		draw(p.x+p.w-1, p.y+p.h-1, '╯', cornerRole)
		// Hover affordance: corner ✚, edge cells in accent (no reverse
		// channel in the grid; accent + ✚ is the visible signal).
		if resizable && m.multi.hoverWin == p.winIdx && m.multi.hoverHandle != "" {
			hx, hy := m.multi.hoverX-2-p.x, m.multi.hoverY-p.y
			switch m.multi.hoverHandle {
			case "TL", "TR", "BL", "BR":
				cx, cy := p.x, p.y
				if m.multi.hoverHandle == "TR" || m.multi.hoverHandle == "BR" {
					cx = p.x + p.w - 1
				}
				if m.multi.hoverHandle == "BL" || m.multi.hoverHandle == "BR" {
					cy = p.y + p.h - 1
				}
				draw(cx, cy, '✚', "accent")
			case "left", "right":
				x := p.x
				if m.multi.hoverHandle == "right" {
					x = p.x + p.w - 1
				}
				for d := -1; d <= 1; d++ {
					if y := hy + d; y >= 1 && y <= p.h-2 {
						draw(x, p.y+y, '│', "accent")
					}
				}
			case "top", "bottom":
				y := p.y
				if m.multi.hoverHandle == "bottom" {
					y = p.y + p.h - 1
				}
				for d := -1; d <= 1; d++ {
					if x := hx + d; x >= 1 && x <= p.w-2 {
						g := '─'
						if y == p.y && focused {
							g = '═'
						}
						draw(p.x+x, y, g, "accent")
					}
				}
			}
		}
	}
	if dividerY >= 0 && len(panes) >= 2 && m.multi.split {
		drawPane(panes[0])
		for x := 0; x < w; x++ {
			draw(x, dividerY, '─', "edge")
		}
		drawPane(panes[1])
		for _, p := range panes[2:] {
			drawPane(p)
		}
	} else if dividerX >= 0 && len(panes) >= 2 && m.multi.split {
		drawPane(panes[0])
		for y := 0; y < h; y++ {
			draw(dividerX, y, '│', "edge")
		}
		drawPane(panes[1])
		for _, p := range panes[2:] {
			drawPane(p)
		}
	} else {
		for _, p := range panes {
			drawPane(p)
		}
	}
	// Drop shadow: 1 col right + 1 row below floating panes only,
	// TrueColor/256 and ≥80, never in a split.
	if shadowAllowed(m.width) && !m.multi.split {
		for _, p := range panes {
			if !floating(p) {
				continue
			}
			for y := p.y; y < p.y+p.h && y < h; y++ {
				if x := p.x + p.w; x < w && grid[y][x].ch == ' ' {
					draw(x, y, '░', "heat1")
				}
			}
			for x := p.x; x < p.x+p.w && x < w; x++ {
				if y := p.y + p.h; y < h && grid[y][x].ch == ' ' {
					draw(x, y, '░', "heat1")
				}
			}
		}
	}
	var out []rootLine
	for _, row := range grid {
		var segs []rootSeg
		var sb strings.Builder
		curRole := ""
		flush := func() {
			if sb.Len() > 0 {
				segs = append(segs, rootSeg{Text: sanitizeLine(sb.String()), Role: curRole})
				sb.Reset()
			}
		}
		for _, c := range row {
			if c.role != curRole {
				flush()
				curRole = c.role
			}
			sb.WriteRune(c.ch)
		}
		flush()
		if len(segs) == 0 {
			segs = []rootSeg{{Text: "", Role: "fg"}}
		}
		out = append(out, rootLine{Segs: segs})
	}
	return out
}

func (m Model) multiFooter() string {
	if !m.multiActive() {
		return ""
	}
	vis := m.multi.visible()
	_ = vis
	title := ""
	if w := m.multi.focused(); w != nil {
		title = " · " + w.kind.title(m)
	}
	mins := ""
	for _, id := range m.multi.minStack {
		mins += " [min] " + id
	}
	return title + mins + " · w next · \\ split · x close · z max · m min · Ctrl+←/→ resize · " + winButtonIcon("min") + " " + winButtonIcon("max") + " " + winButtonIcon("close") + " title bar"
}

// ---- actions -------------------------------------------------------

func (m Model) addWin(kind winKind) (Model, tea.Cmd) {
	m.ensureMulti()
	for i := range m.multi.wins {
		if m.multi.wins[i].kind == kind {
			m.multi.focus = i
			return m, nil
		}
	}
	var cmd tea.Cmd
	switch kind {
	case winDetail:
		if filtered := m.filtered(); len(filtered) > 0 {
			m.syncWinFromUnderlying(&m.multi.wins[0])
			iss := filtered[m.cursor]
			m2, c := m.openDetail(iss)
			// Stay on the list; detail is a window, not a switch.
			m = m2
			m.view, m.currentScreen = viewList, ScreenIssues
			cmd = c
		}
	case winList:
		// List is already primary in most cases; keep underlying state.
	}
	win := winState{id: string(kind), kind: kind, cascade: len(m.multi.wins)}
	switch kind {
	case winDetail:
		win.cursor, win.offset = m.detailCursor, m.detailOffset
	case winList:
		win.cursor, win.offset = m.cursor, m.offset
	}
	m.multi.wins = append(m.multi.wins, win)
	m.multi.focus = len(m.multi.wins) - 1
	return m, cmd
}

func (m Model) toggleSplit() (Model, tea.Cmd) {
	m.ensureMulti()
	if m.width < 40 || m.height < 8 {
		m.notice = "windows need ≥40×8"
		return m, nil
	}
	if m.multi.split {
		m.multi.split = false
		return m, nil
	}
	if m.width < 80 {
		m.notice = "split needs ≥80 columns (floating window instead)"
		// Open the counterpart as a floating window.
		return m.openCounterpart()
	}
	if len(m.multi.wins) < 2 {
		m, cmd := m.openCounterpart()
		if len(m.multi.wins) < 2 {
			return m, cmd
		}
	}
	m.multi.split, m.multi.splitV, m.multi.splitDegraded = true, m.primaryKind() == winDetail, false
	return m, nil
}

func (m Model) openCounterpart() (Model, tea.Cmd) {
	switch m.primaryKind() {
	case winDetail:
		m.ensureMulti()
		win := winState{id: "list", kind: winList, cursor: m.cursor, offset: m.offset, cascade: len(m.multi.wins)}
		m.multi.wins = append(m.multi.wins, win)
		m.multi.focus = len(m.multi.wins) - 1
		return m, nil
	case winChat:
		return m.addWin(winRunlog)
	default:
		return m.addWin(winDetail)
	}
}

func (m Model) closeWin(idx int) Model {
	if m.multi == nil || idx < 0 || idx >= len(m.multi.wins) || len(m.multi.wins) <= 1 {
		return m
	}
	m.multi.wins = append(m.multi.wins[:idx], m.multi.wins[idx+1:]...)
	if m.multi.split && len(m.multi.wins) < 2 {
		m.multi.split = false
	}
	if m.multi.focus >= len(m.multi.wins) {
		m.multi.focus = len(m.multi.wins) - 1
	}
	if m.multi.focus > idx {
		m.multi.focus--
	}
	return m
}

func (m Model) closeFocused() Model {
	if m.multi == nil {
		return m
	}
	// Focused primary in a split closes the other pane.
	if m.multi.split && len(m.multi.wins) >= 2 && m.multi.focus == 0 {
		return m.closeWin(1)
	}
	if m.multi.focus == 0 && len(m.multi.wins) > 1 {
		return m.closeWin(len(m.multi.wins) - 1)
	}
	return m.closeWin(m.multi.focus)
}

func (m Model) handleMultiKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.overlay != overlayNone || m.preview.open {
		return m, nil, false
	}
	if m.detailMode != detailBrowse {
		return m, nil, false
	}
	if isWorkspaceScreen(m.currentScreen) && m.wsMode != wsChatHistory {
		return m, nil, false
	}
	if m.multi != nil && len(m.multi.wins) > 0 && m.multi.wins[0].kind != m.primaryKind() {
		m.multi = nil
		return m, nil, false
	}
	if key == "\\" {
		m.ensureMulti()
		m2, cmd := m.toggleSplit()
		return m2, cmd, true
	}
	if key == "tab" || key == "shift+tab" {
		m.multi = nil // screen focus cycling discards window state
		return m, nil, false
	}
	if key == "?" && m.multiActive() {
		for i := range m.multi.wins {
			if m.multi.wins[i].kind == winHelp {
				m.multi.wins[i].minimized = false
				m.focusWin(i)
				return m, nil, true
			}
		}
		m2, _ := m.addWin(winHelp)
		return m2, nil, true
	}
	if !m.multiActive() {
		return m, nil, false
	}
	switch {
	case key == "w" || key == "ctrl+w" || key == "ctrl+tab":
		m.cycleWin(1)
		return m, nil, true
	case key == "shift+w" || key == "W":
		m.cycleWin(-1)
		return m, nil, true
	case len(key) == 5 && strings.HasPrefix(key, "alt+") && key[4] >= '1' && key[4] <= '9':
		vis := m.multi.visible()
		if n := int(key[4] - '0'); n >= 1 && n <= len(vis) {
			m.focusWin(vis[n-1])
		}
		return m, nil, true
	case key == "x" || key == "alt+x":
		return m.closeFocused(), nil, true
	case key == "z" || key == "alt+enter":
		w := m.multi.focused()
		if w == nil {
			return m, nil, true
		}
		if m.multi.split {
			// Collapse: keep focused pane only.
			other := 1 - m.multi.focus
			if other >= 0 && other < len(m.multi.wins) {
				m = m.closeWin(other)
				m.multi.split = false
			}
		} else if w.kind != m.primaryKind() {
			w.maximized = !w.maximized
		}
		return m, nil, true
	case key == "m" || key == "alt+m":
		if m.multi.split {
			return m, nil, true // m is a no-op in a split (spec)
		}
		if w := m.multi.focused(); w != nil && w.kind != m.primaryKind() {
			w.minimized = true
			m.multi.minStack = append(m.multi.minStack, w.id)
			m.cycleWin(1)
		}
		return m, nil, true
	case key == "shift+m" || key == "M":
		if len(m.multi.minStack) > 0 {
			id := m.multi.minStack[len(m.multi.minStack)-1]
			m.multi.minStack = m.multi.minStack[:len(m.multi.minStack)-1]
			for i := range m.multi.wins {
				if m.multi.wins[i].id == id {
					m.multi.wins[i].minimized = false
					m.focusWin(i)
				}
			}
		}
		return m, nil, true
	case key == "ctrl+up" || key == "ctrl+down":
		if m.multi.split && m.multi.splitV {
			d := 2.0 / float64(max(m.height-4, 1))
			if key == "ctrl+up" {
				m.multi.ratio -= d
			} else {
				m.multi.ratio += d
			}
			m.multi.ratio = min(max(m.multi.ratio, 0.1), 0.9)
		}
		return m, nil, true
	case key == "ctrl+shift+left" || key == "ctrl+shift+right":
		if !m.multi.split {
			if w := m.multi.focused(); w != nil && w.kind != m.primaryKind() && !w.maximized {
				d := 2
				if key == "ctrl+shift+left" {
					d = -2
				}
				bodyW, _ := m.multiBodySize()
				w.fw = min(max(w.kind.minWidth(), w.fw+d), bodyW)
			}
		}
		return m, nil, true
	case key == "ctrl+left" || key == "ctrl+right":
		if m.multi.split && !m.multi.splitV {
			innerW, _ := m.multiBodySize()
			d := 2.0 / float64(max(innerW-1, 1))
			if key == "ctrl+left" {
				m.multi.ratio -= d
			} else {
				m.multi.ratio += d
			}
			m.multi.ratio = min(max(m.multi.ratio, 0.1), 0.9)
		}
		return m, nil, true
	case strings.HasPrefix(key, "alt+"):
		// Detail history (Alt+←/→) keeps priority in the detail view.
		if m.view == viewDetail && (key == "alt+left" || key == "alt+right") {
			return m, nil, false
		}
		if w := m.multi.focused(); w != nil && w.kind != m.primaryKind() && !w.maximized {
			switch key {
			case "alt+left":
				w.dx -= 2
			case "alt+right":
				w.dx += 2
			case "alt+up":
				w.dy -= 2
			case "alt+down":
				w.dy += 2
			}
		}
		return m, nil, true
	case matches(Keys.Up, key):
		m.moveWin(-1)
		return m, nil, true
	case matches(Keys.Down, key):
		m.moveWin(1)
		return m, nil, true
	case matches(Keys.Top, key):
		if w := m.multi.focused(); w != nil {
			w.cursor, w.offset = 0, 0
			m.syncUnderlyingFromWin(w)
		}
		return m, nil, true
	case matches(Keys.Bottom, key):
		if w := m.multi.focused(); w != nil {
			m.moveWin(1 << 30)
		}
		return m, nil, true
	case matches(Keys.PageUp, key):
		m.moveWin(-m.pageSize())
		return m, nil, true
	case matches(Keys.PageDown, key):
		m.moveWin(m.pageSize())
		return m, nil, true
	case matches(Keys.Enter, key):
		// Enter on a focused detail window promotes it to the primary view.
		if w := m.multi.focused(); w != nil && w.kind == winDetail && m.view != viewDetail {
			m.detailCursor, m.detailOffset = w.cursor, w.offset
			m.view, m.currentScreen, m.multi = viewDetail, ScreenIssueDetail, nil
			return m, nil, true
		}
		vis := m.multi.visible()
		if len(vis) >= 2 {
			for _, idx := range vis {
				if idx != m.multi.focus {
					m.focusWin(idx)
					break
				}
			}
		}
		return m, nil, true
	case key == "q":
		// q first closes the topmost extra window.
		for i := len(m.multi.wins) - 1; i >= 1; i-- {
			if !m.multi.wins[i].minimized {
				m = m.closeWin(i)
				return m, nil, true
			}
		}
		return m, nil, false
	}
	return m, nil, false
}

// resizeHandleAt returns the resize handle under absolute (x,y) for a
// floating pane, or "". Corners use a 3x3 zone, edges ±1 from the border;
// corners take precedence over edges. Presses 2+ cells from a border are
// not handles (body/title instead).
func resizeHandleAt(p paneRect, x, y, chrome int) string {
	rx, ry := x-2-p.x, y-chrome-p.y
	near := func(v, c int) bool { return v >= c-1 && v <= c+1 }
	switch {
	case near(rx, 0) && near(ry, 0):
		return "TL"
	case near(rx, p.w-1) && near(ry, 0):
		return "TR"
	case near(rx, 0) && near(ry, p.h-1):
		return "BL"
	case near(rx, p.w-1) && near(ry, p.h-1):
		return "BR"
	case rx >= -1 && rx <= 1 && ry >= 2 && ry <= p.h-3:
		return "left"
	case rx >= p.w-2 && rx <= p.w && ry >= 2 && ry <= p.h-3:
		return "right"
	case ry >= -1 && ry <= 1 && rx >= 2 && rx <= p.w-3:
		return "top"
	case ry >= p.h-2 && ry <= p.h && rx >= 2 && rx <= p.w-3:
		return "bottom"
	}
	return ""
}
func (m Model) resizablePane(p paneRect) bool {
	return !m.multi.split && p.winIdx >= 0 && p.winIdx < len(m.multi.wins) &&
		m.multi.wins[p.winIdx].kind != m.primaryKind() && !m.multi.wins[p.winIdx].maximized
}

// applyResizeMotion recomputes fw/fh/dx/dy absolutely from the press
// point (no drift), keeping the opposite edge/corner fixed for
// left/top handles. Clamps per axis: fw>=kind.minWidth(), fh>=6,
// fw<=90% bodyW, fh<=90% bodyH; past a minimum the window never inverts.
func (m *Model) applyResizeMotion(x, y int) {
	id := strings.TrimPrefix(m.multi.drag, "resize:")
	bodyW, bodyH := m.multiBodySize()
	dx, dy := m.multi.dragX, m.multi.dragY
	for i := range m.multi.wins {
		if m.multi.wins[i].id != id {
			continue
		}
		w := &m.multi.wins[i]
		h := m.multi.resizeHandle
		fw, fh := m.multi.resizeFw, m.multi.resizeFh
		ndx, ndy := m.multi.resizeOrigDx, m.multi.resizeOrigDy
		if h == "left" || h == "TL" || h == "BL" {
			fw = m.multi.resizeFw - (x - dx)
		} else if h == "right" || h == "TR" || h == "BR" {
			fw = m.multi.resizeFw + (x - dx)
		}
		if h == "top" || h == "TL" || h == "TR" {
			fh = m.multi.resizeFh - (y - dy)
		} else if h == "bottom" || h == "BL" || h == "BR" {
			fh = m.multi.resizeFh + (y - dy)
		}
		minFw := min(w.kind.minWidth(), bodyW)
		maxFw := max(minFw, bodyW*9/10)
		minFh := min(6, bodyH)
		maxFh := max(minFh, bodyH*9/10)
		fw = min(max(fw, minFw), maxFw)
		fh = min(max(fh, minFh), maxFh)
		if h == "left" || h == "TL" || h == "BL" {
			ndx = m.multi.resizeOrigDx + m.multi.resizeFw - fw
			if ndx < 0 { // keep right edge anchored, grow only to body edge
				ndx, fw = 0, min(max(m.multi.resizeOrigDx+m.multi.resizeFw, minFw), bodyW)
			}
		}
		if h == "top" || h == "TL" || h == "TR" {
			ndy = m.multi.resizeOrigDy + m.multi.resizeFh - fh
			if ndy < 0 {
				ndy, fh = 0, min(max(m.multi.resizeOrigDy+m.multi.resizeFh, minFh), bodyH)
			}
		}
		if h == "right" || h == "TR" || h == "BR" {
			fw = min(fw, max(minFw, bodyW-ndx)) // stay inside body
		}
		if h == "bottom" || h == "BL" || h == "BR" {
			fh = min(fh, max(minFh, bodyH-ndy))
		}
		w.fw, w.fh, w.dx, w.dy = fw, fh, ndx, ndy
	}
}

func (m Model) handleMultiMouse(msg tea.MouseMsg) (Model, tea.Cmd, bool) {
	if !m.multiActive() || m.width < 40 || m.height < 8 {
		return m, nil, false
	}
	panes, dividerX, dividerY := m.multiLayout()
	_, h := m.multiBodySize()
	chrome := m.multiChromeRows()
	abs := func(p paneRect) image.Rectangle {
		return image.Rect(2+p.x, chrome+p.y, 2+p.x+p.w, chrome+p.y+p.h)
	}
	hitPane := func() (paneRect, bool, bool) {
		for i := len(panes) - 1; i >= 0; i-- {
			p := panes[i]
			if r := abs(p); inRect(r, msg.X, msg.Y) {
				return p, msg.Y == r.Min.Y, true
			}
		}
		return paneRect{}, false, false
	}
	// Title-bar buttons: returns action for a press/motion on a button.
	btnAt := func(p paneRect) string {
		btns := winBtnXs(p, m)
		if btns[0] < 0 || msg.Y != chrome+p.y {
			return ""
		}
		acts := []string{"min", "max", "close"}
		if m.multi.wins[p.winIdx].maximized {
			acts[1] = "restore"
		}
		for i, bx := range btns {
			if msg.X-2 == bx {
				return acts[i]
			}
		}
		return ""
	}
	if msg.Action == tea.MouseActionMotion {
		if m.multi.drag == "divider" {
			innerW, _ := m.multiBodySize()
			if innerW > 2 {
				m.multi.ratio = float64(msg.X-2) / float64(innerW-1)
				m.multi.ratio = min(max(m.multi.ratio, 0.1), 0.9)
			}
			return m, nil, true
		}
		if strings.HasPrefix(m.multi.drag, "resize:") {
			id := strings.TrimPrefix(m.multi.drag, "resize:")
			for i := range m.multi.wins {
				if m.multi.wins[i].id == id {
					m.applyResizeMotion(msg.X, msg.Y)
					m.multi.hoverWin, m.multi.hoverHandle = i, m.multi.resizeHandle
					m.multi.hoverX, m.multi.hoverY = msg.X, msg.Y-chrome
				}
			}
			return m, nil, true
		}
		if strings.HasPrefix(m.multi.drag, "title:") {
			if (msg.X-m.multi.dragX < 2 && msg.X-m.multi.dragX > -2) && (msg.Y-m.multi.dragY < 2 && msg.Y-m.multi.dragY > -2) {
				return m, nil, true
			}
			id := strings.TrimPrefix(m.multi.drag, "title:")
			for i := range m.multi.wins {
				if m.multi.wins[i].id == id {
					m.multi.wins[i].dx = m.multi.dragOrigX + (msg.X - m.multi.dragX)
					m.multi.wins[i].dy = m.multi.dragOrigY + (msg.Y - m.multi.dragY)
				}
			}
			return m, nil, true
		}
		// Hover state (host-owned; WithMouseAllMotion already on).
		// Resize-handle hover (topmost resizable pane, incl. ±1 outside).
		for i := len(panes) - 1; i >= 0; i-- {
			if !m.resizablePane(panes[i]) {
				continue
			}
			if h := resizeHandleAt(panes[i], msg.X, msg.Y, chrome); h != "" && btnAt(panes[i]) == "" {
				m.multi.hoverWin, m.multi.hoverY, m.multi.hoverX = panes[i].winIdx, msg.Y-chrome, msg.X
				m.multi.hoverBtn, m.multi.hoverHandle = "", h
				return m, nil, true
			}
		}
		if p, onTitle, ok := hitPane(); ok {
			m.multi.hoverWin, m.multi.hoverY = p.winIdx, msg.Y-chrome
			m.multi.hoverBtn, m.multi.hoverHandle = "", ""
			if onTitle {
				m.multi.hoverBtn = btnAt(p)
			}
			return m, nil, true
		}
		m.multi.hoverWin, m.multi.hoverBtn, m.multi.hoverHandle = -1, "", ""
		return m, nil, false
	}
	if msg.Action == tea.MouseActionRelease {
		if m.multi.drag != "" {
			m.multi.drag = ""
			m.multi.hoverHandle = ""
			return m, nil, true
		}
		m.multi.hoverWin, m.multi.hoverBtn, m.multi.hoverHandle = -1, "", ""
		return m, nil, false
	}
	if msg.Action != tea.MouseActionPress {
		return m, nil, false
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		if p, _, ok := hitPane(); ok {
			m.focusWin(p.winIdx)
			m.multi.focus = p.winIdx
			d := -3
			if msg.Button == tea.MouseButtonWheelDown {
				d = 3
			}
			saved := m.multi.focus
			m.multi.focus = p.winIdx
			m.moveWin(d)
			m.multi.focus = saved
			return m, nil, true
		}
		return m, nil, false
	}
	if dividerX >= 0 && msg.X == 2+dividerX && msg.Y >= chrome && msg.Y < chrome+h {
		m.multi.drag = "divider"
		return m, nil, true
	}
	if dividerY >= 0 && msg.Y == chrome+dividerY && msg.X >= 2 && msg.X < 2+h {
		m.multi.drag = "divider"
		return m, nil, true
	}
	// Resize handles (topmost resizable pane first, incl. ±1 outside the
	// border); title-bar buttons beat corners, corners beat title move.
	if msg.Button == tea.MouseButtonLeft {
		for i := len(panes) - 1; i >= 0; i-- {
			if !m.resizablePane(panes[i]) {
				continue
			}
			if h := resizeHandleAt(panes[i], msg.X, msg.Y, chrome); h != "" && btnAt(panes[i]) == "" {
				p := panes[i]
				m.multi.drag = "resize:" + m.multi.wins[p.winIdx].id
				m.multi.resizeHandle = h
				m.multi.dragX, m.multi.dragY = msg.X, msg.Y
				m.multi.resizeFw, m.multi.resizeFh = p.w, p.h
				m.multi.resizeOrigDx, m.multi.resizeOrigDy = p.x, p.y
				m.focusWin(p.winIdx)
				return m, nil, true
			}
		}
	}
	p, onTitle, ok := hitPane()
	if !ok {
		return m, nil, false
	}
	win := &m.multi.wins[p.winIdx]
	if msg.Button == tea.MouseButtonRight && onTitle {
		if win.kind != m.primaryKind() {
			m = m.closeWin(p.winIdx)
		}
		return m, nil, true
	}
	if msg.Button != tea.MouseButtonLeft {
		return m, nil, false
	}
	// Title-bar buttons first.
	if onTitle {
		if act := btnAt(p); act != "" {
			m.focusWin(p.winIdx)
			switch act {
			case "min":
				if win.kind != m.primaryKind() {
					win.minimized = true
					m.multi.minStack = append(m.multi.minStack, win.id)
					m.multi.split = false
					m.cycleWin(1)
				}
			case "max", "restore":
				if win.kind != m.primaryKind() {
					m.multi.split = false
					win.maximized = !win.maximized
				}
			case "close":
				if win.kind != m.primaryKind() {
					m = m.closeWin(p.winIdx)
				}
			}
			return m, nil, true
		}
	}
	double := m.multi.clickID == win.id && m.now().Sub(m.multi.clickAt) <= 500*time.Millisecond
	m.multi.clickID, m.multi.clickAt = win.id, m.now()
	m.focusWin(p.winIdx)
	if !onTitle && win.kind == winList && m.view == viewList && m.currentScreen == ScreenIssues {
		r := abs(p)
		row := msg.Y - r.Min.Y - 1 // skip frame title row
		if row >= 0 {
			if filtered := m.filtered(); row < len(filtered) {
				m.multi.wins[p.winIdx].cursor = m.multi.wins[p.winIdx].offset + row
				m.syncUnderlyingFromWin(&m.multi.wins[p.winIdx])
				if double {
					m2, cmd := m.addWin(winDetail)
					return m2, cmd, true
				}
			}
		}
		return m, nil, true
	}
	if onTitle {
		if double && win.kind != m.primaryKind() && !m.multi.split {
			win.maximized = !win.maximized
		} else if !m.multi.split && win.kind != m.primaryKind() && !win.maximized {
			m.multi.drag = "title:" + win.id
			m.multi.dragX, m.multi.dragY = msg.X, msg.Y
			m.multi.dragOrigX, m.multi.dragOrigY = win.dx, win.dy
		}
	}
	return m, nil, true
}

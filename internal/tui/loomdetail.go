package tui

import "github.com/charmbracelet/bubbletea"

// loomDetailBody renders the issue detail (header, feed, rail >=120)
// through one persistent *loom.Surface (PRIV-143). Host still owns
// detailCursor/detailOffset, tabs, composer (Bubbles) and keys.
// Falls back to detailBodyLines on loading/error/edit or any loom error.
func (m Model) loomDetailBody(width, height int) string {
	fallback := func() string { return joinLines(m.detailBodyLines(width, height)) }
	if m.detailLoading && !m.detailFetched || m.detailErr != nil || height <= 0 ||
		m.detailMode == detailEdit || !m.detailFetched {
		return fallback()
	}
	railW := 0
	if width >= 120 {
		railW = min(36, width/4)
	}
	effW := width - railW
	if railW > 0 {
		effW-- // separator column
	}
	header := m.detailHeaderLines(effW)
	if len(header) >= height {
		return fallback()
	}
	feedHeight := height - len(header)
	var lines []loomBlockLine
	add := func(s string, sel bool) { lines = append(lines, loomBlockLine{Text: s, Sel: sel}) }
	for _, h := range header {
		add(h, false)
	}
	if m.detailTab == 1 && m.activityErr {
		add("Activity unavailable.", false)
	} else {
		blocks := m.feedBlocks(effW, true)
		if len(blocks) == 0 {
			if m.detailTab == 1 {
				add("No activity yet.", false)
			} else {
				add("No comments yet. Press c to write the first one.", false)
			}
		} else {
			var flat []loomBlockLine
			for bi, b := range blocks {
				for _, l := range b.lines {
					flat = append(flat, loomBlockLine{Text: l, Sel: bi == m.detailCursor})
				}
			}
			off := m.detailOffset
			if off < 0 || off > len(flat) {
				off = max(0, min(off, len(flat)))
			}
			end := min(len(flat), off+feedHeight)
			lines = append(lines, flat[off:end]...)
		}
	}
	if railW == 0 {
		return m.loomDetailSync(lines, width, height, fallback)
	}
	rail := m.detailRailLines(railW)
	if len(lines) > height {
		lines = lines[:height]
	}
	if len(rail) > height {
		rail = rail[:height]
	}
	out := make([]loomBlockLine, 0, max(len(lines), len(rail)))
	for i := 0; i < len(lines) || i < len(rail); i++ {
		l, r := "", ""
		sel := false
		if i < len(lines) {
			l, sel = lines[i].Text, lines[i].Sel
		}
		if i < len(rail) {
			r = rail[i]
		}
		out = append(out, loomBlockLine{Text: truncateRunes(padRight(l, effW)+" "+r, width), Sel: sel})
	}
	return m.loomDetailSync(out, width, height, fallback)
}

func (m Model) loomDetailSync(lines []loomBlockLine, width, height int, fallback func() string) string {
	ls := m.loomDetail
	if ls == nil {
		ls = newLoomBlockSurface()
		if ls == nil {
			return fallback()
		}
	}
	if v, ok := ls.sync(lines, width, height); ok {
		return v
	}
	return fallback()
}

// loomChatBody renders chat history through one persistent
// *loom.Surface (PRIV-143). Composer stays Bubbles (viewBody handles
// wsChatComposer separately); host owns wsScroll and keys.
func (m Model) loomChatBody(width, height int) string {
	fallback := func() string { return joinLines(m.wsChatLinesView(width, height)) }
	if m.wsDetailLoading || m.wsDetailErr != nil || height <= 0 {
		return fallback()
	}
	lines := m.wsChatLinesView(width, height)
	if len(lines) == 0 {
		return fallback()
	}
	bl := make([]loomBlockLine, len(lines))
	for i, l := range lines {
		bl[i] = loomBlockLine{Text: l}
	}
	ls := m.loomChat
	if ls == nil {
		ls = newLoomBlockSurface()
		if ls == nil {
			return fallback()
		}
	}
	if v, ok := ls.sync(bl, width, height); ok {
		return v
	}
	return fallback()
}

// loomWSDetailBody renders agent/squad/run details through one
// persistent *loom.Surface per screen (PRIV-143), same pattern as
// loomWSBody. Falls back to workspaceBodyLines on loading/error.
func (m Model) loomWSDetailBody(width, height int) string {
	fallback := func() string { return joinLines(m.workspaceBodyLines(width, height)) }
	if m.wsDetailLoading || m.wsDetailErr != nil || height <= 0 {
		return fallback()
	}
	var lines []string
	switch m.wsMode {
	case wsAgentDetail:
		lines = m.wsAgentDetailLines(width, height)
	case wsSquadDetail:
		lines = m.wsSquadDetailLines(width, height)
	case wsRunDetail:
		lines = m.wsRunDetailLines(width, height)
	default:
		return fallback()
	}
	if len(lines) == 0 {
		return fallback()
	}
	bl := make([]loomBlockLine, len(lines))
	for i, l := range lines {
		bl[i] = loomBlockLine{Text: l}
	}
	ls := m.wsDetailLoomSurface()
	if ls == nil {
		return fallback()
	}
	if v, ok := ls.sync(bl, width, height); ok {
		return v
	}
	return fallback()
}

// wsDetailLoomSurface returns the persistent surface for the current
// workspace detail screen, creating it on first use.
func (m Model) wsDetailLoomSurface() *loomBlockSurface {
	if m.loomWSDetail == nil {
		return newLoomBlockSurface()
	}
	if ls := m.loomWSDetail[m.currentScreen]; ls != nil {
		return ls
	}
	ls := newLoomBlockSurface()
	if ls != nil {
		m.loomWSDetail[m.currentScreen] = ls
	}
	return ls
}

// flushDetailLoomMouse forwards a detail feed click to the loom surface.
func (m Model) flushDetailLoomMouse(msg tea.MouseMsg) {
	m.loomDetail.flushMouse(msg, m.bodyTop())
}

package tui

import (
	"image"

	"tuios.dev/loom"
)

// Window IDs for the Issues screen. loom v0.2.2 has no public
// Surface.Rect(id) (only unexported box rects), so windowRegistry is
// the equivalent Rect(id) registry: layout() recomputes every window
// rect from w/h + band on each View, and mouse/focus use it instead
// of ad-hoc bodyTop() arithmetic.
type WindowID string

const (
	WinHeader  WindowID = "header"
	WinTabbar  WindowID = "tabbar"
	WinBody    WindowID = "body"
	WinFooter  WindowID = "footer"
	WinHelp    WindowID = "help"
	WinFilter  WindowID = "filter"
	WinSearch  WindowID = "search"
	WinOverlay WindowID = "overlay"
	WinFeed    WindowID = "feed"
	WinRail    WindowID = "rail"
	WinForm    WindowID = "form"
)

func overlayWindowID(k overlayKind) WindowID {
	switch k {
	case overlayHelp:
		return WinHelp
	case overlayFilter:
		return WinFilter
	case overlaySearch:
		return WinSearch
	default:
		return WinBody
	}
}

type windowRegistry struct {
	rects       map[WindowID]loom.Rect
	band        string
	width       int
	height      int
	lastOverlay overlayKind
	formStarts  []int // first inner-line index of each form field
	formEnds    []int // exclusive end inner-line index of each form field
	// tabs are the tabbar segments computed by layout, so mouse
	// hit-testing uses the registry, not a second tabRects pass.
	tabs       []tabRect
	tabsScreen ScreenID // screen the cached tabs were computed for
}

func newWindowRegistry() *windowRegistry {
	return &windowRegistry{rects: map[WindowID]loom.Rect{}}
}

// computeTabRects is the one tabbar geometry: segments exactly as
// rendered (Short below 120, "│" separators, padding at >=120), so
// the registry's tabs and the loom tabbar row always agree.
func computeTabRects(m Model) []tabRect {
	if m.width < 40 { // tabbar geometry exists from 40 even for config (hidden)
		return nil
	}
	var rects []tabRect
	x := 0
	for i, s := range m.visibleTabs() {
		seg := m.tabLabelAt(s, m.width)
		if m.width >= 120 {
			seg = " " + seg + " "
		}
		if i > 0 {
			seg = "│" + seg
		}
		rects = append(rects, tabRect{id: s.ID, x0: x, x1: x + len([]rune(seg))})
		x += len([]rune(seg))
	}
	return rects
}

// TabRects returns the tabbar segments from the last layout.
func (r *windowRegistry) TabRects() []tabRect {
	if r == nil {
		return nil
	}
	return append([]tabRect(nil), r.tabs...)
}

func windowBand(width int) string {
	switch {
	case width < 72:
		return "narrow"
	case width < 120:
		return "medium"
	default:
		return "wide"
	}
}

// layout recomputes all window rects for the Issues screen. Chrome
// rules stay host-owned (tabbar >40, banner row when present); the
// body rect is the loom surface rect, so row rects derive from it.
func (r *windowRegistry) layout(m Model, width, height int) {
	r.rects = map[WindowID]loom.Rect{}
	r.tabs = computeTabRects(m)
	r.tabsScreen = m.currentScreen
	r.formStarts, r.formEnds = nil, nil
	r.band, r.width, r.height = windowBand(width), width, height
	if width <= 0 || height <= 0 {
		return
	}
	r.rects[WinHeader] = image.Rect(0, 0, width, 1)
	y := 1
	if m.showTabBar() {
		r.rects[WinTabbar] = image.Rect(0, y, width, y+1)
		y++
	}
	if m.bannerLine(width) != "" {
		y++
	}
	bodyH := height - y - 1 // footer
	if bodyH < 0 {
		bodyH = 0
	}
	r.rects[WinBody] = image.Rect(0, y, width, y+bodyH)
	r.lastOverlay = m.overlay
	if m.overlay != overlayNone {
		// Overlays cover the body; the body state underneath is kept.
		r.rects[overlayWindowID(m.overlay)] = r.rects[WinBody]
	}
	r.rects[WinFooter] = image.Rect(0, height-1, width, height)
}

// layoutDetail recomputes windows for detail and chat-history
// screens: header, feed (and rail >=120), footer. Body = feed+rail
// area below header/tabbar/banner; rail is read-only.
func (r *windowRegistry) layoutDetail(m Model, width, height int) {
	r.rects = map[WindowID]loom.Rect{}
	r.tabs = computeTabRects(m)
	r.tabsScreen = m.currentScreen
	r.formStarts, r.formEnds = nil, nil
	r.band, r.width, r.height = windowBand(width), width, height
	if width <= 0 || height <= 0 {
		return
	}
	r.rects[WinHeader] = image.Rect(0, 0, width, 1)
	y := 1
	if m.showTabBar() {
		r.rects[WinTabbar] = image.Rect(0, y, width, y+1)
		y++
	}
	if m.bannerLine(width) != "" {
		y++
	}
	y++                     // root <modal> top border: body surface starts below it
	bodyH := height - y - 1 // footer
	if bodyH < 0 {
		bodyH = 0
	}
	r.rects[WinBody] = image.Rect(0, y, width, y+bodyH)
	r.rects[WinFeed] = r.rects[WinBody]
	if m.view == viewDetail && m.detailFetched && width >= 120 {
		railW := min(36, width/4)
		r.rects[WinRail] = image.Rect(width-railW, y, width, y+bodyH)
		r.rects[WinFeed] = image.Rect(0, y, width-railW, y+bodyH) // separator col included
	}
	r.lastOverlay = m.overlay
	if m.overlay != overlayNone {
		r.rects[overlayWindowID(m.overlay)] = r.rects[WinBody]
	}
	r.rects[WinFooter] = image.Rect(0, height-1, width, height)
}

// layoutForm recomputes windows for config/plan forms: header,
// tabbar (plan only), the modal form window and footer. starts/ends
// are inner-line indices (first line sits one row below the modal
// top border, inset 2 columns); FieldRect derives from them.
func (r *windowRegistry) layoutForm(m Model, width, height int, starts, ends []int) {
	r.rects = map[WindowID]loom.Rect{}
	r.tabs = computeTabRects(m)
	r.tabsScreen = m.currentScreen
	r.band, r.width, r.height = windowBand(width), width, height
	r.formStarts, r.formEnds = append([]int(nil), starts...), append([]int(nil), ends...)
	if width <= 0 || height <= 0 {
		return
	}
	r.rects[WinHeader] = image.Rect(0, 0, width, 1)
	y := 1
	if m.showTabBar() {
		r.rects[WinTabbar] = image.Rect(0, y, width, y+1)
		y++
	}
	if m.bannerLine(width) != "" {
		y++
	}
	y++                     // root <modal> top border: body surface starts below it
	bodyH := height - y - 1 // footer
	if bodyH < 0 {
		bodyH = 0
	}
	r.rects[WinForm] = image.Rect(0, y, width, y+bodyH)
	r.rects[WinBody] = r.rects[WinForm]
	r.lastOverlay = m.overlay
	if m.overlay != overlayNone {
		r.rects[overlayWindowID(m.overlay)] = r.rects[WinBody]
	}
	r.rects[WinFooter] = image.Rect(0, height-1, width, height)
}

// FieldRect returns the rect of form field f inside the modal
// window (border row + 2-column inset), from layoutForm.
func (r *windowRegistry) FieldRect(field int) (loom.Rect, bool) {
	form, ok := r.Rect(WinForm)
	if !ok || field < 0 || field >= len(r.formStarts) || field >= len(r.formEnds) {
		return loom.Rect{}, false
	}
	y := form.Min.Y + r.formStarts[field] // first inner line is at form top (root modal owns the frame)
	if y >= form.Max.Y {
		return loom.Rect{}, false
	}
	h := r.formEnds[field] - r.formStarts[field]
	if h < 1 {
		h = 1
	}
	if y+h > form.Max.Y {
		h = form.Max.Y - y
	}
	return image.Rect(form.Min.X+2, y, form.Max.X-2, y+h), true
}

func inRect(r loom.Rect, x, y int) bool {
	return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}

// Rect is the Surface.Rect(id) equivalent.
func (r *windowRegistry) Rect(id WindowID) (loom.Rect, bool) {
	if r == nil {
		return loom.Rect{}, false
	}
	rect, ok := r.rects[id]
	return rect, ok
}

// RowRect returns the rect of filtered row idx inside the body
// window (header line is 1 row below the body top).
func (r *windowRegistry) RowRect(offset, idx int) (loom.Rect, bool) {
	body, ok := r.Rect(WinBody)
	if !ok || idx < offset {
		return loom.Rect{}, false
	}
	y := body.Min.Y + 2 + (idx - offset) // root modal border + header line
	if y >= body.Max.Y {
		return loom.Rect{}, false
	}
	return image.Rect(body.Min.X, y, body.Max.X, y+1), true
}

// RowRectAt returns the rect of feed line idx (offset into the flat
// feed) headerLen rows below the feed window top. RowRect is the
// list case (frame + header = 2 rows).
func (r *windowRegistry) RowRectAt(offset, idx, headerLen int) (loom.Rect, bool) {
	feed, ok := r.Rect(WinFeed)
	if !ok {
		feed, ok = r.Rect(WinBody) // workspace lists lay out WinBody only
	}
	if !ok || idx < offset {
		return loom.Rect{}, false
	}
	y := feed.Min.Y + headerLen + (idx - offset)
	if y >= feed.Max.Y {
		return loom.Rect{}, false
	}
	return image.Rect(feed.Min.X, y, feed.Max.X, y+1), true
}

// Hit returns the topmost window at (x, y): overlay first, then
// body, tabbar, header, footer.
func (r *windowRegistry) Hit(x, y int) WindowID {
	if r == nil {
		return WinBody
	}
	if r.lastOverlay != overlayNone {
		if rect, ok := r.Rect(overlayWindowID(r.lastOverlay)); ok && inRect(rect, x, y) {
			return overlayWindowID(r.lastOverlay)
		}
	}
	for _, id := range []WindowID{WinForm, WinBody, WinTabbar, WinHeader, WinFooter} {
		if rect, ok := r.Rect(id); ok && inRect(rect, x, y) {
			return id
		}
	}
	return WinBody
}

func (r *windowRegistry) overlayKind() overlayKind { return r.lastOverlay }

// focusable lists windows taking Tab focus for the current state:
// the top overlay replaces body focus, otherwise chrome + body.
func (m Model) focusableWindows() []WindowID {
	if m.view == viewConfig || m.view == viewPlan {
		// Tab moves fields on forms (not windows); this list is only
		// for Hit/focus reporting.
		ids := []WindowID{WinForm, WinHeader}
		if m.showTabBar() {
			ids = append(ids, WinTabbar)
		}
		return append(ids, WinFooter)
	}
	if m.view == viewDetail {
		ids := []WindowID{WinFeed, WinHeader}
		if m.showTabBar() {
			ids = append(ids, WinTabbar)
		}
		return append(ids, WinFooter)
	}
	if isWorkspaceScreen(m.currentScreen) && m.wsMode == wsChatHistory {
		ids := []WindowID{WinBody, WinHeader}
		if m.showTabBar() {
			ids = append(ids, WinTabbar)
		}
		return append(ids, WinFooter)
	}
	if m.overlay != overlayNone {
		return []WindowID{WinBody, overlayWindowID(m.overlay)}
	}
	ids := []WindowID{WinBody, WinHeader}
	if m.showTabBar() {
		ids = append(ids, WinTabbar)
	}
	return append(ids, WinFooter)
}

// isWindowedList reports whether the current screen is a loom list
// (Issues or a workspace list) owned by the window registry.
func (m Model) isWindowedList() bool {
	if m.view != viewList {
		return false
	}
	return m.currentScreen == ScreenIssues ||
		(isWorkspaceScreen(m.currentScreen) && m.wsMode == wsList)
}

func (m Model) cycleFocus(dir int) Model {
	ids := m.focusableWindows()
	if len(ids) == 0 {
		return m
	}
	idx := -1
	for i, id := range ids {
		if id == m.winFocus {
			idx = i
			break
		}
	}
	if idx < 0 { // focus was on a window this screen does not have
		if dir < 0 {
			m.winFocus = ids[len(ids)-1]
		} else {
			m.winFocus = ids[0]
		}
		return m
	}
	m.winFocus = ids[(idx+dir+len(ids))%len(ids)]
	return m
}

// clampOffset clamps the Issues viewport after a resize: offset never
// exceeds len-page, cursor stays visible, offset never negative.
func (m *Model) clampOffset() {
	n := len(m.filtered())
	page := m.pageSize()
	if page <= 0 {
		return
	}
	if max := n - page; m.offset > max {
		m.offset = max
	}
	if m.offset < 0 {
		m.offset = 0
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

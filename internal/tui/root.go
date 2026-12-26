package tui

import (
	"encoding/json"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
	"tuios.dev/tml"
)

// rootDoc is the one document for the whole screen (PRIV-168): header,
// tabbar, banner, one loom <modal> window for the body and footer.
// Per-screen loom surfaces only produce body lines; this persistent
// *loom.Surface is the only thing View() renders. No string View
// joining, no lipgloss, no loom.ASCII anywhere in the path.
const rootDoc = `<tml version="1"><state>{"header": "", "tabs": [], "showTabs": false, "banner": "", "showBanner": false, "bannerRole": "warning", "lines": [], "footer": ""}</state><col gap="0"><text role="fg" w="fill">{state.header}</text><row if="state.showTabs" gap="0"><text each="state.tabs" as="t" role="{t.role}">{t.text}</text></row><text if="state.showBanner" role="{state.bannerRole}" w="fill">{state.banner}</text><modal open="true"><col gap="0"><row each="state.lines" as="l" gap="0"><text each="l.segs" as="s" role="{s.role}">{s.text}</text></row></col></modal><text role="dim" w="fill">{state.footer}</text></col></tml>`

type rootSeg struct {
	Text string `json:"text"`
	Role string `json:"role"`
}

type rootLine struct {
	Segs []rootSeg `json:"segs"`
}

func singleLine(text, role string) rootLine {
	return rootLine{Segs: []rootSeg{{Text: text, Role: role}}}
}

type rootState struct {
	Header     string          `json:"header"`
	Tabs       []loomChromeTab `json:"tabs"`
	ShowTabs   bool            `json:"showTabs"`
	Banner     string          `json:"banner"`
	ShowBanner bool            `json:"showBanner"`
	BannerRole string          `json:"bannerRole"`
	Lines      []rootLine      `json:"lines"`
	Footer     string          `json:"footer"`
}

type rootSurface struct {
	surf  *loom.Surface
	key   string
	depth loom.Depth
	mono  bool
	gen   int64
}

func newRootSurface() *rootSurface {
	doc, problems, err := tml.Check([]byte(rootDoc), nil)
	if err != nil || len(problems) > 0 {
		return nil
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return nil
	}
	return &rootSurface{surf: s, depth: depthFor(os.LookupEnv), mono: monoFor(os.LookupEnv)}
}

type rootHolder struct{ ls *rootSurface }

func (h *rootHolder) get() *rootSurface {
	if h == nil {
		return newRootSurface()
	}
	if h.ls == nil {
		h.ls = newRootSurface()
	}
	return h.ls
}

func (h *rootHolder) flushMouse(msg tea.MouseMsg) {
	if h == nil {
		return
	}
	if ls := h.get(); ls != nil && ls.surf != nil {
		lm := convertMouse(msg)
		_, _ = ls.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y, Button: lm.Button, Action: lm.Action})
	}
}

func (ls *rootSurface) sync(st rootState, width, height int) (string, bool) {
	if ls == nil || ls.surf == nil || width <= 0 || height <= 0 {
		return "", false
	}
	raw, _ := json.Marshal(st)
	if string(raw) != ls.key {
		if err := ls.surf.Patch([]tml.Op{
			{Op: "replace", Path: "/header", Value: json.RawMessage(mustJSON(st.Header))},
			{Op: "replace", Path: "/tabs", Value: json.RawMessage(mustJSON(st.Tabs))},
			{Op: "replace", Path: "/showTabs", Value: json.RawMessage(mustJSON(st.ShowTabs))},
			{Op: "replace", Path: "/banner", Value: json.RawMessage(mustJSON(st.Banner))},
			{Op: "replace", Path: "/showBanner", Value: json.RawMessage(mustJSON(st.ShowBanner))},
			{Op: "replace", Path: "/bannerRole", Value: json.RawMessage(mustJSON(st.BannerRole))},
			{Op: "replace", Path: "/lines", Value: json.RawMessage(mustJSON(st.Lines))},
			{Op: "replace", Path: "/footer", Value: json.RawMessage(mustJSON(st.Footer))},
		}); err != nil {
			return "", false
		}
		ls.key = string(raw)
	}
	if depth, mono := depthFor(os.LookupEnv), monoFor(os.LookupEnv); depth != ls.depth || mono != ls.mono || currentLoomThemeGen() != ls.gen {
		ls.surf.SetPalette(loomPaletteFor(depth, mono))
		ls.depth, ls.mono, ls.gen = depth, mono, currentLoomThemeGen()
	}
	buf := ls.surf.Render(width, height)
	if buf == nil {
		return "", false
	}
	return buf.Render(), true
}

// lineRole gives every body line its own palette role: selection,
// status, priority and errors are never plain fg.
func lineRole(line string) string {
	switch {
	case strings.HasPrefix(line, "> "):
		// Selected row: status hue + ▌ bar (spec §2–§3), not purple.
		if i := strings.Index(line, "["); i >= 0 {
			if j := strings.Index(line[i:], "]"); j > 0 {
				if r := statusRole(line[i+1 : i+j]); r != "dim" {
					return r
				}
			}
		}
		return "accent"
	case strings.HasPrefix(line, "▸ "):
		return "accent"
	case strings.Contains(line, "✓"), strings.Contains(line, "[done]"), strings.Contains(line, "[completed]"):
		return "success"
	case strings.Contains(line, "◐"), strings.Contains(line, "[ip]"), strings.Contains(line, "[running]"):
		return "busy"
	case strings.Contains(line, "◑"), strings.Contains(line, "[rev]"):
		return "attention"
	case strings.Contains(line, "○"), strings.Contains(line, "[todo]"), strings.Contains(line, "[queued]"):
		return "info"
	case strings.Contains(line, "✕"), strings.Contains(line, "[blck]"):
		return "error"
	case strings.Contains(line, "⊘"), strings.Contains(line, "[x]"):
		return "mute"
	case strings.Contains(line, "◌"), strings.Contains(line, "[bl]"):
		return "series6" // backlog slate (spec §2)
	case strings.Contains(line, "[backlog]"), strings.Contains(line, "[todo]"), strings.Contains(line, "[in_progress]"), strings.Contains(line, "[in_review]"), strings.Contains(line, "[done]"), strings.Contains(line, "[blocked]"), strings.Contains(line, "[cancelled]"):
		// Multi-window plain rows: [status] bracket, not glyph.
		if i := strings.Index(line, "["); i >= 0 {
			if j := strings.Index(line[i:], "]"); j > 0 {
				if r := statusRole(line[i+1 : i+j]); r != "dim" {
					return r
				}
			}
		}
	case strings.Contains(line, "▲▲"), strings.Contains(line, "▲ urgent"), strings.Contains(line, "▲ high"), strings.Contains(line, "! "):
		return "warning"
	case strings.Contains(line, "▲ "), strings.Contains(line, "^ "):
		return "info"
	case strings.HasPrefix(line, "▲"):
		return "warning"
	}
	return "fg"
}

func bannerRole(banner string) string {
	if banner == "" {
		return "warning"
	}
	if strings.Contains(banner, "offline") || strings.Contains(banner, "failed") || strings.Contains(banner, "error") || strings.Contains(banner, "błąd") {
		return "error"
	}
	return "warning"
}

// rootView renders the whole screen through the one persistent root
// Surface. Composer/preview paths keep viewBody (textarea is host UI,
// not a loom window).
func rootBodyWidth(width, rw int) int {
	if rw > 0 {
		return width - 4 - rw - 1
	}
	return width - 4
}

func (m Model) rootView() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	if m.windows == nil {
		m.windows = newWindowRegistry()
	}
	switch {
	case m.isWindowedList():
		m.windows.layout(m, width, height)
	case m.view == viewDetail || (isWorkspaceScreen(m.currentScreen) && (m.wsMode == wsChatHistory || m.wsMode == wsChatConfirm || m.wsMode == wsChatDiscard)):
		m.windows.layoutDetail(m, width, height)
	default:
		m.windows.layout(m, width, height)
	}
	if m.preview.open && !m.preview.transient || m.wsMode == wsChatComposer && isWorkspaceScreen(m.currentScreen) && height > 5 ||
		m.view == viewDetail && (m.detailMode == detailComposer || m.detailMode == detailDiscard) && height > 5 {
		return m.viewBody()
	}
	// PRIV-200: left rail replaces the tab bar at >=80 cols.
	rw := 0
	if m.view == viewList && m.currentScreen != ScreenIssueDetail && m.overlay != overlayHelp {
		rw = railWidth(width)
	}
	header := stripANSI(m.renderHeader(width))
	footer := stripANSI(m.renderFooter(width))
	show := m.showTabBar() && rw == 0 && m.overlay != overlayHelp
	tabs := []loomChromeTab{}
	if show {
		for i, s := range m.visibleTabs() {
			seg := m.tabLabelAt(s, width)
			if width >= 120 {
				seg = " " + seg + " "
			}
			if i > 0 {
				seg = "│" + seg
			}
			role := "dim"
			if s.ID == m.currentScreen {
				role = "mute" // active tab distinct from header/footer, no purple (§1 <3%)
			}
			tabs = append(tabs, loomChromeTab{Text: seg, Role: role})
		}
	}
	switch m.winFocus {
	case WinHeader:
		header = cursorIcon() + " " + header
	case WinTabbar:
		if show {
			tabs[0].Text = cursorIcon() + " " + tabs[0].Text
		}
	case WinFooter:
		footer = cursorIcon() + " " + footer
	}
	banner := m.bannerLine(width)
	chrome := 2 // header + footer
	if show {
		chrome++
	}
	if banner != "" {
		chrome++
	}
	innerH := height - chrome - 2 // modal border rows
	if innerH < 1 {
		innerH = 1
	}
	bodyH := innerH // help body is unframed too: root modal is the only frame
	lines := []rootLine{}
	if m.overlay == overlayTheme {
		lines = m.themePickerLines()
	} else if m.multiActive() && m.overlay == overlayNone && !m.preview.open &&
		(m.view == viewList || m.view == viewDetail) {
		lines = m.multiComposite()
	} else if body := m.renderBody(max(1, rootBodyWidth(width, rw)), bodyH); body != "" {
		bodyLines := strings.Split(body, "\n")
		var rail []string
		if rw > 0 {
			rail = railLines(m, width, bodyH)
			// Pad short bodies so the grouped rail is fully visible
			// (PRIV-249 spec) instead of being clipped to body length.
			for len(bodyLines) < len(rail) {
				bodyLines = append(bodyLines, "")
			}
		}
		for ri, l := range bodyLines {
			l = truncateCells(stripANSI(l), max(1, rootBodyWidth(width, rw)))
			if rw > 0 {
				r := strings.Repeat(" ", rw-1) + "│"
				if ri < len(rail) {
					r = rail[ri]
				}
				l = r + " " + l
			}
			if l == "" {
				// Keep empty separator lines: dropping them shifts
				// later rows up while RowRectAt counts original offsets.
				lines = append(lines, singleLine("", "fg"))
				continue
			}
			lines = append(lines, singleLine(sanitizeLine(l), lineRole(l)))
		}
	}
	// PRIV-200 §4: do not pad content with trailing empty rows.
	for len(lines) > 0 && len(lines[len(lines)-1].Segs) == 1 && lines[len(lines)-1].Segs[0].Text == "" {
		lines = lines[:len(lines)-1]
	}
	// Narrow terminals: fill the modal to innerH so the frame reaches
	// the footer instead of ending mid-screen (PRIV-261).
	if width < 80 {
		for len(lines) < innerH {
			lines = append(lines, singleLine("", "fg"))
		}
	}
	if extra := m.multiFooter(); extra != "" {
		footer += extra
	}
	st := rootState{
		Header: header, Tabs: tabs, ShowTabs: show,
		Banner: banner, ShowBanner: banner != "", BannerRole: bannerRole(banner),
		Lines: lines, Footer: footer,
	}
	if v, ok := m.root.get().sync(st, width, height); ok {
		return v
	}
	return m.viewBody()
}

package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
)

func rgbOf(p *loom.Palette, role string) [3]uint32 {
	c := polishColor(p, role)
	if c == nil {
		return [3]uint32{}
	}
	r, g, b, _ := c.RGBA()
	return [3]uint32{r >> 8, g >> 8, b >> 8}
}

func TestPolishPaletteDistinct(t *testing.T) {
	for _, d := range []loom.Depth{loom.TrueColor, loom.Color256, loom.Color16} {
		p := loomPaletteFor(d, false)
		pairs := [][2]string{
			{"busy", "info"}, {"attention", "warning"}, {"win-edge-active", "win-edge-inactive"},
			{"scroll-thumb", "scroll-track"}, {"win-title-active", "win-title-inactive"},
			{"success", "error"}, {"series1", "series2"}, {"series3", "series4"},
		}
		for _, pr := range pairs {
			if rgbOf(p, pr[0]) == rgbOf(p, pr[1]) || rgbOf(p, pr[0]) == ([3]uint32{}) {
				t.Errorf("depth %v: %s %v == %s %v", d, pr[0], rgbOf(p, pr[0]), pr[1], rgbOf(p, pr[1]))
			}
		}
		// TrueColor spec hexes.
		if d == loom.TrueColor {
			if got := rgbOf(p, "busy"); got != [3]uint32{0, 200, 200} {
				t.Errorf("busy = %v, want #00C8C8", got)
			}
			if got := rgbOf(p, "attention"); got != [3]uint32{0xFF, 0xC4, 0x00} {
				t.Errorf("attention = %v, want #FFC400", got)
			}
			if rgbOf(p, "shadow") == ([3]uint32{}) {
				t.Error("shadow missing at TrueColor")
			}
		}
		if d == loom.Color16 && rgbOf(p, "shadow") == [3]uint32{0, 0, 0} {
			t.Error("shadow ground should fall back at Color16, not own black")
		}
	}
	mono := loomPaletteFor(loom.TrueColor, true)
	if rgbOf(mono, "fg") != ([3]uint32{}) {
		t.Error("mono palette should have nil fg")
	}
}

func TestIconsModes(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	if statusIcon("in_progress") != "◐" || statusIcon("done") != "✓" || statusIcon("blocked") != "✕" {
		t.Errorf("unicode status icons: %q %q %q", statusIcon("in_progress"), statusIcon("done"), statusIcon("blocked"))
	}
	if priorityIcon("urgent") != "▲▲" || priorityIcon("medium") != "▽" {
		t.Errorf("unicode priority icons: %q %q", priorityIcon("urgent"), priorityIcon("medium"))
	}
	if typeIcon("agent") != "◆" || typeIcon("squad") != "◇" || typeIcon("project") != "■" || typeIcon("runtime") != "◎" || typeIcon("autopilot") != "↻" {
		t.Errorf("type icons: %q %q", typeIcon("agent"), typeIcon("autopilot"))
	}
	if winButtonIcon("close") != "✕" || winButtonIcon("max") != "□" || winButtonIcon("restore") != "◻" {
		t.Errorf("window buttons: %q %q", winButtonIcon("close"), winButtonIcon("max"))
	}
	t.Setenv("MULTICATUI_ICONS", "text")
	if statusIcon("in_progress") != "[ip]" || statusLabel("in_progress", 43) != "[ip]" {
		t.Errorf("text mode: %q %q", statusIcon("in_progress"), statusLabel("in_progress", 43))
	}
	if statusLabel("in_progress", 44) != "[ip] in_progress" {
		t.Errorf("text label ≥44: %q", statusLabel("in_progress", 44))
	}
	t.Setenv("MULTICATUI_ICONS", "ascii")
	if priorityIcon("high") != "^" || winButtonIcon("min") != "-" {
		t.Errorf("ascii mode: %q %q", priorityIcon("high"), winButtonIcon("min"))
	}
	t.Setenv("MULTICATUI_ICONS", "")
	t.Setenv("NO_COLOR", "1")
	if iconMode() != "ascii" {
		t.Errorf("NO_COLOR should force ascii, got %q", iconMode())
	}
}

// TestNoRareGlyphs: unicode-mode icons must be glyphs present in
// DejaVu Sans Mono and Liberation Mono (no emoji, chess, gear,
// dingbat or private-use tofu), each exactly one cell wide.
func TestNoRareGlyphs(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	icons := []string{
		statusIcon("done"), statusIcon("in_progress"), statusIcon("in_review"),
		statusIcon("todo"), statusIcon("backlog"), statusIcon("blocked"), statusIcon("cancelled"),
		priorityIcon("urgent"), priorityIcon("high"), priorityIcon("medium"), priorityIcon("low"),
		typeIcon("agent"), typeIcon("squad"), typeIcon("run"), typeIcon("project"),
		typeIcon("runtime"), typeIcon("autopilot"),
		winButtonIcon("min"), winButtonIcon("max"), winButtonIcon("restore"), winButtonIcon("close"),
		headingIcon(), cursorIcon(), fieldIcon(), errIcon(), attachIcon(),
		dotIcon(true), dotIcon(false),
	}
	rare := map[rune]bool{'♞': true, '⚙': true, '⛶': true, '◫': true, '◈': true, '▣': true, '✦': true, '📎': true}
	for _, ic := range icons {
		for _, r := range ic {
			if rare[r] || r >= 0xE000 || r >= 0x1F000 {
				t.Errorf("rare/tofu glyph %U in icon %q", r, ic)
			}
			if w := cellWidth(string(r)); w != 1 {
				t.Errorf("icon %q glyph %U width %d, want 1", ic, r, w)
			}
		}
	}
	if cellWidth(attachIcon()) != 1 {
		t.Errorf("attachIcon width %d, want 1 (emoji 📎 was 2)", cellWidth(attachIcon()))
	}
}

func TestIconHelpersASCII(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "ascii")
	for _, want := range []struct {
		got, want string
	}{
		{headingIcon(), "*"}, {cursorIcon(), ">"}, {fieldIcon(), ">"},
		{errIcon(), "x"}, {attachIcon(), ">"}, {dotIcon(true), "*"}, {dotIcon(false), "o"},
	} {
		if want.got != want.want {
			t.Errorf("ascii icon = %q, want %q", want.got, want.want)
		}
	}
}

func TestFloatingButtonsAndMouse(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("MULTICATUI_ICONS", "unicode")
	m := multiModel(t, 80, 24)
	m, _ = mwSendKey(t, m, "enter")
	v := m.View()
	for _, b := range []string{"▁", "□", "✕"} {
		if !strings.Contains(v, b) {
			t.Errorf("floating title missing button %q\n%s", b, v)
		}
	}
	panes, _, _ := m.multiLayout()
	p := panes[1]
	chrome := m.multiChromeRows()
	btns := winBtnXs(p, m)
	if btns[0] < 0 {
		t.Fatalf("no buttons for floating pane %+v", p)
	}
	click := func(x, y int) Model {
		mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y})
		m = mm.(Model)
		return m
	}
	// close via ✕
	click(2+btns[2], chrome+p.y)
	if len(m.multi.wins) != 1 {
		t.Fatalf("✕ should close: %+v", m.multi.wins)
	}
	// reopen, min via ▁
	m, _ = mwSendKey(t, m, "enter")
	panes, _, _ = m.multiLayout()
	p = panes[1]
	btns = winBtnXs(p, m)
	click(2+btns[0], chrome+p.y)
	if !m.multi.wins[1].minimized {
		t.Fatal("▁ should minimize")
	}
	m, _ = mwSendKey(t, m, "M")
	// max via □
	panes, _, _ = m.multiLayout()
	p = panes[1]
	btns = winBtnXs(p, m)
	click(2+btns[1], chrome+p.y)
	if !m.multi.wins[1].maximized {
		t.Fatal("□ should maximize")
	}
	// double-click title toggles restore
	m.multi.clickID = ""
	panes, _, _ = m.multiLayout()
	p = panes[1]
	click(2+p.x+4, chrome+p.y)
	click(2+p.x+4, chrome+p.y)
	if m.multi.wins[1].maximized {
		t.Fatalf("double-click title should restore: wins=%+v drag=%q clickID=%q", m.multi.wins, m.multi.drag, m.multi.clickID)
	}
}

func TestResizeDragAndHover(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	m := multiModel(t, 80, 24)
	m, _ = mwSendKey(t, m, "enter")
	panes, _, _ := m.multiLayout()
	p := panes[1]
	chrome := m.multiChromeRows()
	// press right edge
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 2 + p.x + p.w - 1, Y: chrome + p.y + 2})
	m = mm.(Model)
	if !strings.HasPrefix(m.multi.drag, "resize:") {
		t.Fatalf("right edge press should start resize, drag=%q", m.multi.drag)
	}
	before := m.multi.wins[1].fw
	mm, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: 2 + p.x + p.w - 1 + 4, Y: chrome + p.y + 2})
	m = mm.(Model)
	if m.multi.wins[1].fw <= before {
		t.Fatalf("resize drag should grow fw: %d -> %d", before, m.multi.wins[1].fw)
	}
	mm, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	m = mm.(Model)
	// hover title button
	panes, _, _ = m.multiLayout()
	btns := winBtnXs(panes[1], m)
	mm, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: 2 + btns[2], Y: chrome + panes[1].y})
	m = mm.(Model)
	if m.multi.hoverBtn != "close" {
		t.Fatalf("hover over ✕: hoverBtn=%q hoverWin=%d panes=%+v btns=%v X=%d Y=%d chrome=%d", m.multi.hoverBtn, m.multi.hoverWin, panes, btns, 2+btns[2], chrome+panes[1].y, chrome)
	}
	mm, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	m = mm.(Model)
	if m.multi.hoverBtn != "" {
		t.Fatal("hover should clear on release")
	}
}

func TestWindowKeyAliases(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	m, _ = mwSendKey(t, m, "alt+m")
	if !m.multi.wins[1].minimized {
		t.Fatal("alt+m should minimize")
	}
	m, _ = mwSendKey(t, m, "M")
	m, _ = mwSendKey(t, m, "ctrl+tab")
	if m.multi.focus != 0 {
		t.Fatalf("ctrl+tab should cycle, focus=%d", m.multi.focus)
	}
	m, _ = mwSendKey(t, m, "alt+2")
	m, _ = mwSendKey(t, m, "alt+enter")
	if !m.multi.wins[1].maximized {
		t.Fatal("alt+enter should maximize")
	}
	m, _ = mwSendKey(t, m, "alt+x")
	if len(m.multi.wins) != 1 {
		t.Fatalf("alt+x should close: %+v", m.multi.wins)
	}
}

func TestPolishBreakpointsAndNoColor(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	for _, sz := range []struct{ w, h int }{{39, 18}, {40, 20}, {200, 50}} {
		m := multiModel(t, sz.w, sz.h)
		m, _ = mwSendKey(t, m, "enter")
		v := m.View()
		if strings.Contains(v, "\x1b[2J\x1b[H") {
			v = strings.TrimPrefix(v, "\x1b[2J\x1b[H")
		}
		if sz.w < 40 && strings.Contains(v, "▁") {
			t.Errorf("%dx%d: buttons below 40\n%s", sz.w, sz.h, v)
		}
		if sz.w == 200 && !strings.Contains(v, "▁") {
			t.Errorf("200: floating buttons missing\n%s", v)
		}
	}
	t.Setenv("MULTICATUI_ICONS", "")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "dumb")
	m := multiModel(t, 80, 24)
	m, _ = mwSendKey(t, m, "enter")
	v := strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H")
	if strings.Contains(v, "\x1b[") {
		t.Errorf("NO_COLOR/dumb leaks SGR: %q", v)
	}
	if !strings.Contains(v, "[done]") && !strings.Contains(v, "▁") && !strings.Contains(v, "x") {
		t.Errorf("dumb view should use text icons: %q", v)
	}
}

func TestReviewFixes(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("MULTICATUI_ICONS", "unicode")
	// hover row: body-relative hoverY highlights a body row
	m := multiModel(t, 80, 24)
	m, _ = mwSendKey(t, m, "enter")
	chrome := m.multiChromeRows()
	panes, _, _ := m.multiLayout()
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: 10, Y: chrome + panes[1].y + 2})
	m = mm.(Model)
	if m.multi.hoverY != panes[1].y+2 {
		t.Fatalf("hoverY=%d want %d", m.multi.hoverY, panes[1].y+2)
	}
	// buttons separated by spaces, shadow not over border
	v := m.View()
	if strings.Contains(v, "▁─") || strings.Contains(v, "□─") {
		t.Errorf("buttons glued to fill:\n%s", v)
	}
	if strings.Contains(v, "─░░░░") || strings.Contains(v, "╰─░░") {
		t.Errorf("shadow overwrites border:\n%s", v)
	}
	// buttons at 40 and in split
	m40 := multiModel(t, 40, 20)
	m40, _ = mwSendKey(t, m40, "enter")
	if !strings.Contains(m40.View(), "▁") {
		t.Errorf("40-col floating pane should show buttons\n%s", m40.View())
	}
	ms := multiModel(t, 120, 35)
	ms, _ = mwSendKey(t, ms, "\\")
	if !strings.Contains(ms.View(), "▁") {
		t.Errorf("split panes should show buttons\n%s", ms.View())
	}
	// shadow distinct from canvas
	p := loomPaletteFor(loom.TrueColor, false)
	if rgbOf(p, "shadow") == rgbOf(p, "canvas") {
		t.Error("shadow should differ from canvas")
	}
}

func TestSplitButtonsMinMax(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("MULTICATUI_ICONS", "unicode")
	clickBtn := func(m Model, idx int, btn int) Model {
		panes, _, _ := m.multiLayout()
		p := panes[idx]
		btns := winBtnXs(p, m)
		if btns[btn] < 0 {
			t.Fatalf("pane %d has no buttons", idx)
		}
		mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 2 + btns[btn], Y: m.multiChromeRows() + p.y})
		return mm.(Model)
	}
	m := multiModel(t, 120, 35)
	m, _ = mwSendKey(t, m, "\\")
	if !m.multi.split {
		t.Fatal("want split")
	}
	// primary (pane 0) has no buttons in split
	if btns := winBtnXs(multiLayout0(m), m); btns[0] >= 0 {
		t.Fatal("primary in split should show no buttons")
	}
	m = clickBtn(m, 1, 0) // min
	if !m.multi.wins[1].minimized || m.multi.split {
		t.Fatalf("split min: minimized=%v split=%v", m.multi.wins[1].minimized, m.multi.split)
	}
	m, _ = mwSendKey(t, m, "M") // restore
	m = clickBtn(m, 1, 1)       // max
	if !m.multi.wins[1].maximized || m.multi.split {
		t.Fatalf("split max: maximized=%v split=%v", m.multi.wins[1].maximized, m.multi.split)
	}
}

func multiLayout0(m Model) paneRect {
	panes, _, _ := m.multiLayout()
	return panes[0]
}

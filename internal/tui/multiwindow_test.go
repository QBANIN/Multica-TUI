package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"tuios.dev/shot"
)

func multiModel(t *testing.T, width, height int) Model {
	t.Helper()
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil),
		func(context.Context, string) (Detail, error) { return sampleDetail(), nil }, nil, "", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "2")
	return m
}

func mwSendKey(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()
	return send(t, m, key)
}

func TestEnterOpensFloatingDetailAndKeepsList(t *testing.T) {
	m := multiModel(t, 120, 24)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	m, _ = mwSendKey(t, m, "j")
	m, _ = mwSendKey(t, m, "enter")
	if !m.multiActive() || m.view != viewList || m.detailID != "2" {
		t.Fatalf("want floating detail, view=%v multi=%v id=%q", m.view, m.multiActive(), m.detailID)
	}
	if m.multi.wins[0].cursor != 1 {
		t.Fatalf("list cursor lost: %+v", m.multi.wins[0])
	}
	v := ansiRe.ReplaceAllString(m.View(), "")
	if !strings.Contains(v, "╭─ Issues") || !strings.Contains(v, "PRIV-2 Detal") {
		t.Fatalf("floating view missing frames:\n%s", v)
	}
}

func TestSplitToggleAndCtrlResize(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "\\")
	if !m.multi.split || len(m.multi.wins) != 2 {
		t.Fatalf("want split with 2 wins: %+v", m.multi)
	}
	before := m.multi.ratio
	m, _ = mwSendKey(t, m, "ctrl+right")
	if m.multi.ratio <= before {
		t.Fatalf("ctrl+right should grow ratio: %v -> %v", before, m.multi.ratio)
	}
	m, _ = mwSendKey(t, m, "\\")
	if m.multi.split {
		t.Fatal("\\ should toggle split off")
	}
}

func TestFocusAndScrollIndependence(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter") // detail focused
	m, _ = mwSendKey(t, m, "j")
	m, _ = mwSendKey(t, m, "j")
	detailCursor := m.multi.wins[1].cursor
	m, _ = mwSendKey(t, m, "w") // cycle to list (wrap)
	if m.multi.focus != 0 {
		t.Fatalf("w should focus list, focus=%d", m.multi.focus)
	}
	m, _ = mwSendKey(t, m, "j")
	if m.multi.wins[1].cursor != detailCursor {
		t.Fatalf("detail cursor changed: %d -> %d", detailCursor, m.multi.wins[1].cursor)
	}
	if m.multi.wins[0].cursor != 1 {
		t.Fatalf("list cursor = %d, want 1", m.multi.wins[0].cursor)
	}
	m, _ = mwSendKey(t, m, "alt+2")
	if m.multi.focus != 1 {
		t.Fatalf("alt+2 should focus detail, focus=%d", m.multi.focus)
	}
}

func TestCloseMinimizeMaximizeAndQ(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	m, _ = mwSendKey(t, m, "m") // minimize detail
	if len(m.multi.wins) != 2 || !m.multi.wins[1].minimized {
		t.Fatalf("m should minimize, not close: %+v", m.multi)
	}
	m, _ = mwSendKey(t, m, "M")
	if m.multi.wins[1].minimized || m.multi.focus != 1 {
		t.Fatalf("shift+m should restore+focus: %+v", m.multi)
	}
	m, _ = mwSendKey(t, m, "z")
	if !m.multi.wins[1].maximized {
		t.Fatal("z should maximize floating window")
	}
	m, _ = mwSendKey(t, m, "z")
	if m.multi.wins[1].maximized {
		t.Fatal("z should restore floating window")
	}
	m, _ = mwSendKey(t, m, "q") // closes window, not app
	if len(m.multi.wins) != 1 {
		t.Fatalf("q should close topmost window: %+v", m.multi)
	}
}

func TestCloseInSplitFocusesNeighbour(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "\\") // split, focus detail (second pane)
	m, _ = mwSendKey(t, m, "x")
	if m.multi.split || len(m.multi.wins) != 1 || m.multi.focus != 0 {
		t.Fatalf("x in split should close pane and focus neighbour: %+v", m.multi)
	}
}

func TestResizeDegradesSplitToFloatingAndPreservesCursor(t *testing.T) {
	m := multiModel(t, 120, 24)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	m, _ = mwSendKey(t, m, "j")
	m, _ = mwSendKey(t, m, "\\")
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24})
	if m.multi.split {
		t.Fatal("79 columns should degrade split to floating")
	}
	if m.multi.wins[0].cursor != 1 {
		t.Fatalf("resize lost cursor: %+v", m.multi.wins[0])
	}
	m = apply(m, tea.WindowSizeMsg{Width: 39, Height: 24})
	if len(m.multi.wins) != 2 {
		t.Fatal("39 columns should keep window state, hide extras")
	}
	panes, _, _ := m.multiLayout()
	if len(panes) != 1 {
		t.Fatalf("39 columns should render one window, got %d panes", len(panes))
	}
}

func TestMouseWheelScrollsWindowUnderCursor(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter") // detail focused, floating over list
	// Wheel over the primary list area (top-left corner, outside float).
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 3, Y: 3})
	m = mm.(Model)
	if m.multi.wins[0].cursor != 2 {
		t.Fatalf("wheel over list should scroll list only: %+v", m.multi.wins[0])
	}
	if m.multi.wins[1].cursor != 0 {
		t.Fatalf("detail cursor should stay 0: %+v", m.multi.wins[1])
	}
}

func TestMouseTitleClickFocuses(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	// Move the float away so (3, chrome) is primary-only: ±1 from a
	// border is a resize handle (PRIV-201), so the old point hit it.
	m.multi.wins[1].dx, m.multi.wins[1].dy = 40, 1
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 3, Y: m.multiChromeRows()})
	m = mm.(Model)
	if m.multi.focus != 0 {
		t.Fatalf("clicking list title should focus list, focus=%d", m.multi.focus)
	}
}

func TestNarrowEnterKeepsOldSwitch(t *testing.T) {
	m := multiModel(t, 39, 24)
	m, _ = mwSendKey(t, m, "enter")
	if m.view != viewDetail || m.multiActive() {
		t.Fatalf("39 columns: enter should switch view, view=%v multi=%v", m.view, m.multiActive())
	}
}

func TestChatRunlogSplit(t *testing.T) {
	m := multiModel(t, 120, 24)
	m.currentScreen, m.view, m.wsMode = ScreenChat, viewList, wsChatHistory
	m.wsMessages = []api.ChatMessage{{Role: "agent", Content: "hello"}}
	m.wsRunMsgs = []api.RunMessage{{Type: "build", Content: "ok"}}
	m, _ = mwSendKey(t, m, "\\")
	if !m.multi.split || len(m.multi.wins) != 2 || m.multi.wins[1].kind != winRunlog {
		t.Fatalf("chat \\ should split with runlog: %+v", m.multi)
	}
	if v := ansiRe.ReplaceAllString(m.View(), ""); !strings.Contains(v, "Czat") || !strings.Contains(v, "Log runu") {
		t.Fatalf("chat split view missing panes:\n%s", v)
	}
}

// dePurpleIssues covers every status hue (spec PRIV-179 §2) so the
// split PNG measures >=5 hue families.
func dePurpleIssues() []api.Issue {
	return []api.Issue{
		{ID: "1", Identifier: "PRIV-1", Title: "Backlog item", Status: "backlog", Priority: "low"},
		{ID: "2", Identifier: "PRIV-2", Title: "Todo item", Status: "todo", Priority: "high"},
		{ID: "3", Identifier: "PRIV-3", Title: "In progress item", Status: "in_progress", Priority: "urgent"},
		{ID: "4", Identifier: "PRIV-4", Title: "In review item", Status: "in_review", Priority: "medium"},
		{ID: "5", Identifier: "PRIV-5", Title: "Done item", Status: "done"},
		{ID: "6", Identifier: "PRIV-6", Title: "Blocked item", Status: "blocked"},
		{ID: "7", Identifier: "PRIV-7", Title: "Cancelled item", Status: "cancelled"},
	}
}

func TestMultiWindowPNGs(t *testing.T) {
	dir := os.Getenv("MULTICATUI_PNG_DIR")
	if dir == "" {
		t.Skip("set MULTICATUI_PNG_DIR to render PNGs")
	}
	// Screenshot protocol (PRIV-179 §6): truecolor, no NO_COLOR.
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	render := func(name string, m Model) {
		t.Helper()
		_ = m.View()
		buf := m.root.ls.surf.Render(m.width, m.height)
		// Paint grounds (Major 2): loom Buffer leaves Bg nil on empty
		// cells, so fill them with the palette canvas — never black.
		canvas := shot.RGB(0x17, 0x15, 0x12)
		if c := loomPalette().Color("canvas"); c != nil {
			r, gg, b, _ := c.RGBA()
			canvas = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
		}
		g := shot.NewGrid(m.width, m.height, shot.RGB(0xe5, 0xe5, 0xe5), shot.RGB(0, 0, 0))
		for y := 0; y < m.height; y++ {
			for x := 0; x < m.width; x++ {
				c := buf.Cell(x, y)
				cell := &g.Cells[y][x]
				if c.Content == "" {
					cell.Cluster = " "
					cell.BG = canvas
					cell.BGDefault = false // else bgRuns skips the cell
					continue
				}
				cell.Cluster = c.Content
				if c.Fg != nil {
					r, gg, b, _ := c.Fg.RGBA()
					cell.FG = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
				}
				if c.Bg != nil {
					r, gg, b, _ := c.Bg.RGBA()
					cell.BG = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
				} else {
					cell.BG = canvas // text cells sit on the ground, not black
				}
				cell.BGDefault = false
				cell.Bold = c.Bold
			}
		}
		png, err := shot.Render(shot.FormatPNG, g, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), png, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := multiModel(t, 120, 40)
	m.issues = dePurpleIssues()
	m, _ = mwSendKey(t, m, "\\")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	render("split.png", m)
	m2 := multiModel(t, 80, 24)
	m2.issues = dePurpleIssues()
	m2, _ = mwSendKey(t, m2, "enter")
	m2 = apply(m2, detailLoadedMsg{detail: sampleDetail()})
	render("floating.png", m2)
	m3 := multiModel(t, 40, 18)
	m3.issues = dePurpleIssues()
	m3, _ = mwSendKey(t, m3, "enter")
	m3 = apply(m3, detailLoadedMsg{detail: sampleDetail()})
	render("narrow40.png", m3)
}

func TestShiftWAndMRealKeys(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	m, _ = mwSendKey(t, m, "m")
	if !m.multi.wins[1].minimized {
		t.Fatal("m should minimize")
	}
	// Restore via Shift+M with focus on the minimized window.
	m.multi.focus = 1
	m, _ = mwSendKey(t, m, "M")
	if m.multi.wins[1].minimized {
		t.Fatal("M (Shift+M) should restore last minimized")
	}
	m, _ = mwSendKey(t, m, "W") // Shift+W: previous window
	if m.multi.focus != 0 {
		t.Fatalf("W should focus previous window, focus=%d", m.multi.focus)
	}
}

func TestWheelOverFloatingScrollsFloating(t *testing.T) {
	m := multiModel(t, 80, 24)
	m, _ = mwSendKey(t, m, "enter")
	// Floating pane covers most of the body; wheel inside it scrolls detail.
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 10, Y: 10})
	m = mm.(Model)
	if m.multi.wins[1].cursor == 0 && m.multi.wins[0].cursor != 0 {
		t.Fatalf("wheel over floating should scroll detail, not list: %+v", m.multi.wins)
	}
}

func TestTabClearsMulti(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	m, _ = mwSendKey(t, m, "tab")
	if m.multi != nil {
		t.Fatalf("Tab should clear multi, got %+v", m.multi)
	}
}

func TestBodyClickSelectsRow(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	// Click second list row (abs y = chrome+1+1, x outside float? float starts x=2 rel)
	// Use narrow float: set detail pane small via resize? Instead click row at x=3,y=4 (inside float by layout).
	// Force float to cascade offset by setting dx/dy.
	m.multi.wins[1].dx, m.multi.wins[1].dy = 40, 1
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 3, Y: 5})
	m = mm.(Model)
	if m.multi.wins[0].cursor != 1 {
		t.Fatalf("body click should select row 1, got %+v", m.multi.wins[0])
	}
}

func TestMinimizeNoOpInSplit(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "\\")
	m, _ = mwSendKey(t, m, "m")
	if m.multi.wins[1].minimized || !m.multi.split {
		t.Fatalf("m in split should be no-op: %+v", m.multi)
	}
}

func TestHelpWindowWhenMulti(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "enter")
	m, _ = mwSendKey(t, m, "?")
	if len(m.multi.wins) != 3 || m.multi.wins[2].kind != winHelp {
		t.Fatalf("? in multi should open help window: %+v", m.multi)
	}
}

func TestMultiWindowGoldens(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		key           string
		nocolor       bool
		dumb          bool
	}{
		{"multi-120x35-split", 120, 35, "\\", false, false},
		{"multi-80x24-floating", 80, 24, "enter", false, false},
		{"multi-120x35-nocolor", 120, 35, "\\", true, false},
		{"multi-80x24-dumb", 80, 24, "enter", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TERM", "xterm-256color")
			t.Setenv("NO_COLOR", "")
			if tc.nocolor {
				t.Setenv("NO_COLOR", "1")
			}
			if tc.dumb {
				t.Setenv("TERM", "dumb")
			}
			m := multiModel(t, tc.width, tc.height)
			m, _ = mwSendKey(t, m, tc.key)
			m = apply(m, detailLoadedMsg{detail: sampleDetail()})
			got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
			path := filepath.Join("testdata", "golden", tc.name+".txt")
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", tc.name, got, want)
			}
		})
	}
}

// --- PRIV-201: corner/edge resize for floating windows ---

func resizeFixture(t *testing.T) Model {
	t.Helper()
	m := multiModel(t, 120, 35)
	m, _ = mwSendKey(t, m, "enter")
	if !m.multiActive() || len(m.multi.wins) < 2 {
		t.Fatalf("want floating detail: %+v", m.multi)
	}
	w := &m.multi.wins[1]
	w.dx, w.dy, w.fw, w.fh = 10, 3, 50, 14
	w.maximized, w.minimized = false, false
	return m
}

func mouseAt(m Model, action tea.MouseAction, btn tea.MouseButton, x, y int) Model {
	mm, _ := m.Update(tea.MouseMsg{Action: action, Button: btn, X: x, Y: y})
	return mm.(Model)
}

// abs converts pane-relative (rx, ry) to absolute mouse coords.
func (m Model) abs(rx, ry int) (int, int) {
	w := m.multi.wins[1]
	return 2 + w.dx + rx, m.multiChromeRows() + w.dy + ry
}

func resizePress(m Model, rx, ry int) Model {
	x, y := m.abs(rx, ry)
	return mouseAt(m, tea.MouseActionPress, tea.MouseButtonLeft, x, y)
}

func resizeMotion(m Model, rx, ry int) Model {
	x, y := m.abs(rx, ry)
	return mouseAt(m, tea.MouseActionMotion, tea.MouseButtonLeft, x, y)
}

func resizeDrag(t *testing.T, m Model, pressX, pressY, dx, dy int) Model {
	t.Helper()
	m = resizePress(m, pressX, pressY)
	if m.multi.drag != "resize:detail" {
		t.Fatalf("press (%d,%d): drag=%q, want resize:detail", pressX, pressY, m.multi.drag)
	}
	if w := m.multi.wins[1]; w.dx != 10 || w.dy != 3 || w.fw != 50 || w.fh != 14 {
		t.Fatalf("press must not jump geometry: %+v", w)
	}
	return resizeMotion(m, pressX+dx, pressY+dy)
}

func wantGeom(t *testing.T, m Model, dx, dy, fw, fh int) {
	t.Helper()
	if w := m.multi.wins[1]; w.dx != dx || w.dy != dy || w.fw != fw || w.fh != fh {
		t.Fatalf("geom dx=%d dy=%d fw=%d fh=%d, want %d/%d/%d/%d", w.dx, w.dy, w.fw, w.fh, dx, dy, fw, fh)
	}
}

func TestResizeHandlesShrinkAndGrow(t *testing.T) {
	for _, tc := range []struct {
		name           string
		pressX, pressY int
		dx, dy         int
		wantDX, wantDY int
		wantFw, wantFh int
	}{
		{"BR inward", 49, 13, -5, -4, 10, 3, 45, 10},
		{"BR outward", 49, 13, 5, 4, 10, 3, 55, 18},
		{"TL inward", 0, 0, 5, 4, 15, 7, 45, 10},
		{"TL outward", 0, 0, -3, -2, 7, 1, 53, 16},
		{"TR inward", 49, 0, -5, 4, 10, 7, 45, 10},
		{"TR outward", 49, 0, 5, -2, 10, 1, 55, 16},
		{"BL inward", 0, 13, 5, -4, 15, 3, 45, 10},
		{"BL outward", 0, 13, -3, 4, 7, 3, 53, 18},
		{"left inward", 0, 7, 5, 0, 15, 3, 45, 14},
		{"left outward", 0, 7, -5, 0, 5, 3, 55, 14},
		{"right inward", 49, 7, -5, 0, 10, 3, 45, 14},
		{"right outward", 49, 7, 5, 0, 10, 3, 55, 14},
		{"top inward", 25, 0, 0, 4, 10, 7, 50, 10},
		{"top outward", 25, 0, 0, -2, 10, 1, 50, 16},
		{"bottom inward", 25, 13, 0, -4, 10, 3, 50, 10},
		{"bottom outward", 25, 13, 0, 4, 10, 3, 50, 18},
		{"BR x only", 49, 13, 5, 0, 10, 3, 55, 14},
		{"TL y only", 0, 0, 0, 4, 10, 7, 50, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := resizeDrag(t, resizeFixture(t), tc.pressX, tc.pressY, tc.dx, tc.dy)
			wantGeom(t, m, tc.wantDX, tc.wantDY, tc.wantFw, tc.wantFh)
		})
	}
}

func TestResizeMinClamp(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pressX int
		pressY int
		dx, dy int
		wantDX int
		wantDY int
		wantFw int
		wantFh int
	}{
		{"BR past min", 49, 13, -100, -100, 10, 3, 32, 6}, // detail minWidth
		{"left past min", 0, 7, 100, 0, 28, 3, 32, 14},    // right edge 60 fixed
		{"top past min", 25, 0, 0, 100, 10, 11, 50, 6},    // bottom edge 17 fixed
		{"TL past min", 0, 0, 100, 100, 28, 11, 32, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := resizeDrag(t, resizeFixture(t), tc.pressX, tc.pressY, tc.dx, tc.dy)
			wantGeom(t, m, tc.wantDX, tc.wantDY, tc.wantFw, tc.wantFh)
		})
	}
}

func TestResizeMaxClamp(t *testing.T) {
	m := resizeFixture(t)
	bodyW, bodyH := m.multiBodySize()
	m = resizeDrag(t, m, 49, 13, 100, 100)
	wantGeom(t, m, 10, 3, min(bodyW*9/10, bodyW-10), min(bodyH*9/10, bodyH-3))
}

func TestResizeTolerance(t *testing.T) {
	for _, tc := range []struct {
		name string
		rx   int
		ry   int
	}{
		{"corner 1 outside", -1, -1},
		{"left 1 inside", 1, 7},
		{"right 1 outside", 50, 7},
		{"top 1 outside", 25, -1},
		{"bottom 1 outside", 25, 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := resizePress(resizeFixture(t), tc.rx, tc.ry)
			if m.multi.drag != "resize:detail" {
				t.Fatalf("press (%d,%d): drag=%q, want resize:detail", tc.rx, tc.ry, m.multi.drag)
			}
		})
	}
	// 2 cells from a border is body, not a handle.
	m := resizePress(resizeFixture(t), 2, 7)
	if m.multi.drag == "resize:detail" {
		t.Fatal("press 2 cells from border should not start resize")
	}
}

func TestResizePrecedence(t *testing.T) {
	// Title-bar corner resizes instead of moving.
	m := resizePress(resizeFixture(t), 0, 0)
	if m.multi.drag != "resize:detail" || m.multi.resizeHandle != "TL" {
		t.Fatalf("TL press: drag=%q handle=%q", m.multi.drag, m.multi.resizeHandle)
	}
	// Title-bar interior is the top edge, not a move.
	m = resizePress(resizeFixture(t), 25, 0)
	if m.multi.drag != "resize:detail" || m.multi.resizeHandle != "top" {
		t.Fatalf("top press: drag=%q handle=%q", m.multi.drag, m.multi.resizeHandle)
	}
	// Title-bar button beats the corner zone.
	m = resizePress(resizeFixture(t), 43, 0) // min button (p.w-7)
	if m.multi.drag != "" || !m.multi.wins[1].minimized {
		t.Fatalf("min button: drag=%q minimized=%v", m.multi.drag, m.multi.wins[1].minimized)
	}
}

func TestResizeReleaseEndsDrag(t *testing.T) {
	m := resizeDrag(t, resizeFixture(t), 49, 13, 5, 4)
	wantGeom(t, m, 10, 3, 55, 18)
	x, y := m.abs(54, 17)
	m = mouseAt(m, tea.MouseActionRelease, tea.MouseButtonLeft, x, y)
	if m.multi.drag != "" {
		t.Fatalf("release should end drag, got %q", m.multi.drag)
	}
	m = resizeMotion(m, 60, 20)
	wantGeom(t, m, 10, 3, 55, 18) // motion after release is hover only
}

func TestResizeHover(t *testing.T) {
	m := resizeMotion(resizeFixture(t), 49, 13)
	if m.multi.hoverWin != 1 || m.multi.hoverHandle != "BR" {
		t.Fatalf("hover BR: win=%d handle=%q", m.multi.hoverWin, m.multi.hoverHandle)
	}
	wantGeom(t, m, 10, 3, 50, 14)
	if v := ansiRe.ReplaceAllString(m.View(), ""); !strings.Contains(v, "✚") {
		t.Fatalf("hover corner should render ✚:\n%s", v)
	}
	m = resizeMotion(resizeFixture(t), 0, 7)
	if m.multi.hoverHandle != "left" {
		t.Fatalf("hover left edge: handle=%q", m.multi.hoverHandle)
	}
	m = resizeMotion(resizeFixture(t), 25, 7)
	if m.multi.hoverHandle != "" {
		t.Fatalf("hover body: handle=%q, want empty", m.multi.hoverHandle)
	}
}

func TestResizeIgnoresPrimaryMaximizedSplit(t *testing.T) {
	// Primary corner.
	m := resizeFixture(t)
	x, y := 2, m.multiChromeRows()
	m = mouseAt(m, tea.MouseActionPress, tea.MouseButtonLeft, x, y)
	if m.multi.drag == "resize:detail" {
		t.Fatal("primary corner should not resize")
	}
	// Maximized float.
	m = resizeFixture(t)
	m.multi.wins[1].maximized = true
	m = resizePress(m, 49, 13)
	if m.multi.drag == "resize:detail" {
		t.Fatal("maximized window should not resize")
	}
	// Split: second pane's corner is not a handle.
	m = resizeFixture(t)
	m, _ = mwSendKey(t, m, "\\")
	if !m.multi.split {
		t.Fatalf("want split: %+v", m.multi)
	}
	panes, _, _ := m.multiLayout()
	p := panes[1]
	m = mouseAt(m, tea.MouseActionPress, tea.MouseButtonLeft, 2+p.x, m.multiChromeRows()+p.y)
	if m.multi.drag == "resize:detail" {
		t.Fatal("split pane corner should not resize")
	}
}

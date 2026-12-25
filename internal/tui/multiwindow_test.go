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
	return m
}

func mwSendKey(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()
	return send(t, m, key)
}

func TestEnterOpensFloatingDetailAndKeepsList(t *testing.T) {
	m := multiModel(t, 120, 24)
	m, _ = mwSendKey(t, m, "j")
	m, _ = mwSendKey(t, m, "enter")
	if !m.multiActive() || m.view != viewList || m.detailID != "2" {
		t.Fatalf("want floating detail, view=%v multi=%v id=%q", m.view, m.multiActive(), m.detailID)
	}
	if m.multi.wins[0].cursor != 1 {
		t.Fatalf("list cursor lost: %+v", m.multi.wins[0])
	}
	v := m.View()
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
	m, _ = mwSendKey(t, m, "shift+m")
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
	panes, _ := m.multiLayout()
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
	// Click the list title row (first body row, absolute chrome+0).
	mm, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 3, Y: 3})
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
	if v := m.View(); !strings.Contains(v, "Czat") || !strings.Contains(v, "Log runu") {
		t.Fatalf("chat split view missing panes:\n%s", v)
	}
}

func TestMultiWindowPNGs(t *testing.T) {
	dir := os.Getenv("MULTICATUI_PNG_DIR")
	if dir == "" {
		t.Skip("set MULTICATUI_PNG_DIR to render PNGs")
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	render := func(name string, m Model) {
		t.Helper()
		_ = m.View()
		buf := m.root.ls.surf.Render(m.width, m.height)
		g := shot.NewGrid(m.width, m.height, shot.RGB(0xe5, 0xe5, 0xe5), shot.RGB(0, 0, 0))
		for y := 0; y < m.height; y++ {
			for x := 0; x < m.width; x++ {
				c := buf.Cell(x, y)
				if c.Content == "" {
					continue
				}
				cell := &g.Cells[y][x]
				cell.Cluster = c.Content
				if c.Fg != nil {
					r, gg, b, _ := c.Fg.RGBA()
					cell.FG = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
				}
				if c.Bg != nil {
					r, gg, b, _ := c.Bg.RGBA()
					cell.BG = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
				}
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
	m := multiModel(t, 120, 35)
	m, _ = mwSendKey(t, m, "\\")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	render("split.png", m)
	m2 := multiModel(t, 80, 24)
	m2, _ = mwSendKey(t, m2, "enter")
	m2 = apply(m2, detailLoadedMsg{detail: sampleDetail()})
	render("floating.png", m2)
}

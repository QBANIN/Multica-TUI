package tui

import (
	"fmt"
	"strings"

	"github.com/QBANIN/multicatui/internal/api"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func manyIssues(t *testing.T, n int) []api.Issue {
	t.Helper()
	out := make([]api.Issue, n)
	for i := range out {
		out[i] = api.Issue{ID: fmt.Sprint(i + 1), Identifier: fmt.Sprintf("PRIV-%d", i+1), Title: fmt.Sprintf("Issue %d", i+1), Status: "todo"}
	}
	return out
}

func windowedModel(t *testing.T, width, height int) Model {
	t.Helper()
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	_ = m.View() // layout() populates the window registry
	return m
}

func TestWindowRectHitTest(t *testing.T) {
	for _, tc := range []struct {
		width, height int
	}{
		{80, 24}, {40, 20}, {120, 35},
	} {
		m := windowedModel(t, tc.width, tc.height)
		if m.windows == nil {
			t.Fatal("no window registry")
		}
		if m.windows.band != windowBand(tc.width) {
			t.Errorf("%d: band %q, want %q", tc.width, m.windows.band, windowBand(tc.width))
		}
		if rect, ok := m.windows.Rect(WinBody); !ok || rect.Min.Y != m.bodyTop()-1 || rect.Max.X != tc.width {
			t.Errorf("%dx%d: body rect %+v ok=%v, want y=%d width=%d", tc.width, tc.height, rect, ok, m.bodyTop(), tc.width)
		}
		if tc.width < 80 {
			if _, ok := m.windows.Rect(WinTabbar); ok {
				t.Errorf("%d: tabbar rect should be absent", tc.width)
			}
			if got := m.windows.Hit(1, 1); got != WinBody {
				t.Errorf("%d: hit(1,1)=%q, want body (no tabbar)", tc.width, got)
			}
		} else if got := m.windows.Hit(1, 1); got != WinTabbar {
			t.Errorf("%d: hit(1,1)=%q, want tabbar", tc.width, got)
		}
		// Row 0 is 1 line below the body top (header line).
		if rect, ok := m.windows.RowRect(m.offset, 0); !ok || rect.Min.Y != m.bodyTop()+1 {
			t.Fatalf("%dx%d: row 0 rect %+v ok=%v, want y=%d", tc.width, tc.height, rect, ok, m.bodyTop()+1)
		}
		if got := m.windows.Hit(1, m.bodyTop()+1); got != WinBody {
			t.Errorf("%dx%d: hit row 0 = %q, want body", tc.width, tc.height, got)
		}
		if got := m.windows.Hit(1, tc.height-1); got != WinFooter {
			t.Errorf("%dx%d: hit footer = %q, want footer", tc.width, tc.height, got)
		}
	}
}

func TestWindowFocusCycle(t *testing.T) {
	m := windowedModel(t, 80, 24)
	if m.winFocus != WinBody {
		t.Fatalf("default focus %q, want body", m.winFocus)
	}
	for _, want := range []WindowID{WinHeader, WinTabbar} {
		m = apply(m, tea.KeyMsg{Type: tea.KeyTab})
		if m.winFocus != want {
			t.Fatalf("Tab focus %q, want %q", m.winFocus, want)
		}
	}
	// Tab on the tabbar switches screens and refocuses the body.
	m = apply(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.currentScreen != ScreenIssueDetail || m.winFocus != WinBody {
		t.Fatalf("tabbar Tab: screen=%q focus=%q, want issue-detail/body", m.currentScreen, m.winFocus)
	}
	// Back on Issues via number key, Shift+Tab from body -> footer.
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = apply(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.winFocus != WinFooter {
		t.Fatalf("Shift+Tab focus %q, want footer", m.winFocus)
	}
	// Clicking a window focuses it.
	m2 := apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 0})
	if m2.winFocus != WinHeader {
		t.Fatalf("click header focus %q, want header", m2.winFocus)
	}
	// Body actions are gated by focus: j does nothing on header focus.
	m3 := apply(m2, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if m3.cursor != m2.cursor {
		t.Errorf("j on header focus moved cursor %d -> %d", m2.cursor, m3.cursor)
	}
}

func TestWindowOverlayPreservesBodyState(t *testing.T) {
	m := windowedModel(t, 80, 24)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if m.cursor != 2 {
		t.Fatalf("cursor %d, want 2", m.cursor)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	if m.overlay != overlayFilter || len(m.winStack) != 1 {
		t.Fatalf("filter overlay=%v stack=%v", m.overlay, m.winStack)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone || m.cursor != 2 || len(m.winStack) != 0 {
		t.Fatalf("Esc: overlay=%v cursor=%d stack=%v, want none/2/empty", m.overlay, m.cursor, m.winStack)
	}
	// Help overlay covers the body rect but keeps cursor/offset.
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	_ = m.View()
	if rect, ok := m.windows.Rect(WinHelp); !ok {
		t.Fatal("help rect missing after View")
	} else if body, _ := m.windows.Rect(WinBody); rect != body {
		t.Errorf("help rect %+v != body rect %+v", rect, body)
	}
	if m.cursor != 2 {
		t.Errorf("help open moved cursor to %d", m.cursor)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone || m.cursor != 2 {
		t.Errorf("help Esc: overlay=%v cursor=%d, want none/2", m.overlay, m.cursor)
	}
}

func TestWindowResizeClampsOffset(t *testing.T) {
	m := loadedModel(t, manyIssues(t, 20), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	// Force a deep offset, then shrink the viewport: offset must clamp
	// to len-page and the cursor stay visible.
	m.offset, m.cursor = 18, 19
	m = apply(m, tea.WindowSizeMsg{Width: 40, Height: 10})
	if m.offset < 0 || m.offset > len(m.filtered())-m.pageSize() {
		t.Errorf("offset %d out of clamp (n=%d page=%d)", m.offset, len(m.filtered()), m.pageSize())
	}
	if m.cursor < m.offset || m.cursor >= m.offset+m.pageSize() {
		t.Errorf("cursor %d not visible at offset %d page %d", m.cursor, m.offset, m.pageSize())
	}
	if v := m.View(); len(v) == 0 {
		t.Error("empty view after resize")
	}
}

func TestViewHeightEqualsTerminalHeight(t *testing.T) {
	for _, tc := range []struct{ w, h int }{{80, 24}, {40, 20}, {120, 35}} {
		m := windowedModel(t, tc.w, tc.h)
		got := strings.Count(strings.TrimRight(m.View(), "\n"), "\n") + 1
		if got != tc.h {
			t.Errorf("%dx%d: View() has %d lines, want %d", tc.w, tc.h, got, tc.h)
		}
	}
}

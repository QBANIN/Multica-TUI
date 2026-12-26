package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// PRIV-260: every registered screen must be reachable by keyboard
// without Tab-focus cycling: Ctrl+Right/Left cycles all 14, m/u/p
// jump to the non-rail screens, n opens Plan from any list.

func TestCtrlArrowsCycleAllScreens(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	seen := map[ScreenID]bool{m.currentScreen: true}
	for i := 0; i < len(registry); i++ {
		m, _ = send(t, m, "ctrl+right")
		seen[m.currentScreen] = true
	}
	if len(seen) != len(registry) {
		t.Fatalf("Ctrl+Right visited %d/%d screens: %v", len(seen), len(registry), seen)
	}
	if m.currentScreen != ScreenIssues {
		t.Fatalf("full cycle should return to Issues, got %q", m.currentScreen)
	}
	m, _ = send(t, m, "ctrl+left")
	if m.currentScreen != ScreenHome {
		t.Fatalf("Ctrl+Left from Issues = %q, want home", m.currentScreen)
	}
}

func TestLetterJumpsToNonRailScreens(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "m")
	if m.currentScreen != ScreenMyIssues {
		t.Fatalf("m = %q", m.currentScreen)
	}
	m, _ = send(t, m, "u")
	if m.currentScreen != ScreenRuntimes {
		t.Fatalf("u = %q", m.currentScreen)
	}
	m, _ = send(t, m, "p")
	if m.currentScreen != ScreenAutopilots {
		t.Fatalf("p = %q", m.currentScreen)
	}
	// Digits still hit the rail.
	m, _ = send(t, m, "1")
	if m.currentScreen != ScreenHome {
		t.Fatalf("1 = %q", m.currentScreen)
	}
}

func TestPlanCtrlArrowsAndReturn(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "n")
	if m.view != viewPlan {
		t.Fatalf("n: view=%v", m.view)
	}
	for range 10 { // Tab moves fields only; it never leaves Plan.
		m, _ = send(t, m, "tab")
	}
	if m.view != viewPlan {
		t.Fatalf("Tab left Plan: view=%v", m.view)
	}
	m, _ = send(t, m, "ctrl+right") // Plan -> Config
	if m.view != viewConfig {
		t.Fatalf("Ctrl+Right from Plan: view=%v screen=%q", m.view, m.currentScreen)
	}
	m, _ = send(t, m, "ctrl+left") // Config -> Plan
	if m.view != viewPlan {
		t.Fatalf("Ctrl+Left from Config: view=%v", m.view)
	}
	m, _ = send(t, m, "esc") // clean plan returns to its origin (Issues)
	if m.view != viewList || m.currentScreen != ScreenIssues {
		t.Fatalf("Esc from Plan: view=%v screen=%q", m.view, m.currentScreen)
	}
}

func TestHelpCtrlArrowsSwitchScreen(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "?")
	if m.overlay != overlayHelp {
		t.Fatalf("? overlay=%v", m.overlay)
	}
	if strings.Contains(m.View(), "│Home│") || strings.Contains(m.View(), " Home ") {
		// tabbar row must be gone behind the help modal
		t.Errorf("help still shows tabbar:\n%s", m.View())
	}
	m, _ = send(t, m, "ctrl+right")
	if m.overlay != overlayNone || m.currentScreen != ScreenIssueDetail {
		t.Fatalf("Ctrl+Right in help: overlay=%v screen=%q", m.overlay, m.currentScreen)
	}
}

func TestFrameInvariantNarrowAndWide(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	for _, tc := range []struct{ w, h int }{{40, 20}, {39, 18}, {80, 24}, {120, 35}} {
		m := loadedModel(t, sampleIssues(), nil)
		m = apply(m, tea.WindowSizeMsg{Width: tc.w, Height: tc.h})
		_ = m.View()
		lines := strings.Split(strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H"), "\n")
		if len(lines) != tc.h {
			t.Errorf("%dx%d: %d lines, want %d", tc.w, tc.h, len(lines), tc.h)
		}
		for i, l := range lines {
			if cellWidth(l) > tc.w {
				t.Errorf("%dx%d line %d wider than width: %q", tc.w, tc.h, i, l)
			}
		}
		top, bottom := false, false
		for _, l := range lines {
			if strings.Contains(l, "╭") {
				top = true
			}
			if strings.Contains(l, "╰") {
				bottom = true
			}
		}
		if !top || !bottom {
			t.Errorf("%dx%d: modal borders top=%v bottom=%v:\n%s", tc.w, tc.h, top, bottom, m.View())
		}
		if lines[tc.h-1] == "" {
			t.Errorf("%dx%d: footer missing", tc.w, tc.h)
		}
	}
}

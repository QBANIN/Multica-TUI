package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestRailUpDownCyclesRailScreensWithWrap(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil) // Issues, 120 cols
	for _, tc := range []struct {
		key  string
		want ScreenID
	}{
		{"down", ScreenInbox}, {"j", ScreenChat}, {"up", ScreenInbox}, {"k", ScreenIssues},
		{"up", ScreenHome}, {"up", ScreenConfig}, // wrap to last rail entry
	} {
		m, _ = send(t, m, tc.key)
		if m.currentScreen != tc.want {
			t.Fatalf("after %s: screen = %q, want %q", tc.key, m.currentScreen, tc.want)
		}
	}
	// Config opens viewConfig, so Down-wrap from the last rail entry is
	// exercised via switchRail directly.
	m2, _ := m.switchRail(1)
	if m2.currentScreen != ScreenHome {
		t.Fatalf("switchRail(1) from last rail entry = %q, want Home", m2.currentScreen)
	}
}

func TestRailLeftRightAreNoOpsAt80(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	for _, key := range []string{"left", "right", "h", "l"} {
		m, _ = send(t, m, key)
		if m.currentScreen != ScreenIssues {
			t.Fatalf("after %s at 120: screen = %q, want Issues", key, m.currentScreen)
		}
	}
}

func TestLeftRightSwitchBelow80(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24})
	m, _ = send(t, m, "left")
	if m.currentScreen != ScreenHome {
		t.Fatalf("left at 79: screen = %q, want Home", m.currentScreen)
	}
	m, _ = send(t, m, "right")
	if m.currentScreen != ScreenIssues {
		t.Fatalf("right at 79: screen = %q, want Issues", m.currentScreen)
	}
	m, _ = send(t, m, "l")
	if m.currentScreen != ScreenIssueDetail {
		t.Fatalf("l at 79: screen = %q, want IssueDetail", m.currentScreen)
	}
}

func TestUpDownMoveCursorBelow80(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24})
	m, _ = send(t, m, "j")
	if m.cursor != 1 || m.currentScreen != ScreenIssues {
		t.Fatalf("j at 79: cursor=%d screen=%q, want cursor 1 on Issues", m.cursor, m.currentScreen)
	}
	m, _ = send(t, m, "up")
	if m.cursor != 0 {
		t.Fatalf("up at 79: cursor = %d, want 0", m.cursor)
	}
}

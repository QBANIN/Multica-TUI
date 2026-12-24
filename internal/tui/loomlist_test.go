package tui

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
	"tuios.dev/swatch"
)

var errTestBanner = errors.New("offline")

var ansiRe = regexp.MustCompile(`\x1b\[2J\x1b\[H|\x1b\[[0-9;]*m`)

func loomView(t *testing.T, width, height int) (string, Model) {
	t.Helper()
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	return m.View(), m
}

func TestLoomListWidthsDropColumns(t *testing.T) {
	for _, tc := range []struct {
		width, height int
		want          []string
		notWant       []string
	}{
		{39, 18, []string{"PRIV-1", "First issue"}, []string{"todo", "high", "user-1"}},
		{40, 20, []string{"PRIV-1", "First issue"}, []string{"todo", "high", "user-1"}},
		{80, 24, []string{"PRIV-1", "todo", "high"}, []string{"user-1"}},
		{120, 35, []string{"PRIV-1", "todo", "high", "user-1", "2026-12-23"}, nil},
		{200, 50, []string{"PRIV-1", "todo", "high", "user-1", "2026-12-23"}, nil},
	} {
		t.Run(strconv.Itoa(tc.width)+"x"+strconv.Itoa(tc.height), func(t *testing.T) {
			v, _ := loomView(t, tc.width, tc.height)
			plain := ansiRe.ReplaceAllString(v, "")
			for _, w := range tc.want {
				if !strings.Contains(plain, w) {
					t.Errorf("%d: missing %q\n%s", tc.width, w, plain)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(plain, w) {
					t.Errorf("%d: should drop %q\n%s", tc.width, w, plain)
				}
			}
			for _, line := range strings.Split(plain, "\n") {
				if lipgloss.Width(line) > tc.width {
					t.Errorf("%dx%d: line display width %d > width: %q", tc.width, tc.height, lipgloss.Width(line), line)
				}
			}
		})
	}
}

func TestLoomListDepthMapping(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want loom.Depth
	}{
		{map[string]string{"NO_COLOR": "1"}, loom.ASCII},
		{map[string]string{"TERM": "dumb"}, loom.ASCII},
		{map[string]string{"COLORTERM": "truecolor"}, loom.TrueColor},
		{map[string]string{"COLORTERM": "24bit"}, loom.TrueColor},
		{map[string]string{"TERM": "xterm-256color"}, loom.Color256},
		{map[string]string{"TERM": "xterm"}, loom.Color16},
	}
	for _, c := range cases {
		if got := loomDepth(func(k string) (string, bool) { v, ok := c.env[k]; return v, ok }); got != c.want {
			t.Errorf("env %v: depth %v, want %v", c.env, got, c.want)
		}
	}
}

func TestLoomMouseIntegration(t *testing.T) {
	_, m := loomView(t, 80, 24) // View() must populate hit-testing state
	click := func(m Model, y int) Model {
		m2, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: y})
		return m2.(Model)
	}
	if m2 := click(m, m.bodyTop()+1); m2.cursor != 1 {
		t.Fatalf("click on row 1: cursor=%d, want 1", m2.cursor)
	}
	// Second click on the same row within 500ms opens the detail view.
	m2 := click(click(m, m.bodyTop()+1), m.bodyTop()+1)
	if m2.view != viewDetail {
		t.Fatalf("double click: view=%v, want viewDetail", m2.view)
	}
	if _, ok := loomRowAt(0, 99, 3); ok {
		t.Error("loomRowAt past last row should miss")
	}
}

func TestLoomListPaletteTheme(t *testing.T) {
	path := t.TempDir() + "/theme.conf"
	if err := os.WriteFile(path, []byte("foreground #ebdbb2\nbackground #282828\ncolor1 #cc241d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTICATUI_THEME", path)
	t.Setenv("TERM", "xterm")
	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "")
	loomThemeCache = map[string]swatch.Palette{}
	if got := loomPalette(); got.Depth != loom.Color16 {
		t.Errorf("palette depth = %v, want Color16", got.Depth)
	}
}

func TestLoomMouseWithBanner(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, issuesLoadedMsg{issues: sampleIssues(), err: errTestBanner})
	if m.bannerLine(m.width) == "" {
		t.Fatal("probe: banner should be visible")
	}
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View() // populate hit-testing state
	click := func(m Model, y int) Model {
		m2, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: y})
		return m2.(Model)
	}
	// First visible row is at bodyTop() (header + tab bar + banner).
	if m2 := click(m, m.bodyTop()); m2.cursor != 0 {
		t.Fatalf("click on first row with banner: cursor=%d, want 0", m2.cursor)
	}
	m2 := click(click(m, m.bodyTop()), m.bodyTop())
	if m2.view != viewDetail || m2.detailID != "1" {
		t.Fatalf("double click with banner: view=%v detailID=%q, want viewDetail/1", m2.view, m2.detailID)
	}
}

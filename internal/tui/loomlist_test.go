package tui

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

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
	t.Setenv("MULTICATUI_ICONS", "unicode")
	for _, tc := range []struct {
		width, height int
		want          []string
		notWant       []string
	}{
		{39, 18, []string{"PRIV-1", "First issue"}, []string{"todo", "high", "user-1"}},
		{40, 20, []string{"PRIV-1", "First issue"}, []string{"todo", "high", "user-1"}},
		{80, 24, []string{"PRIV-1", "todo"}, []string{"high", "user-1"}},                // rail takes 4 cols
		{120, 35, []string{"PRIV-1", "todo", "high"}, []string{"user-1", "2026-12-23"}}, // rail takes 15 cols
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
				if cellWidth(line) > tc.width {
					t.Errorf("%dx%d: line display width %d > width: %q", tc.width, tc.height, cellWidth(line), line)
				}
			}
		})
	}
}

func TestDepthForAndMono(t *testing.T) {
	lookup := func(env map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	}
	// depthFor never returns ASCII: NO_COLOR/TERM=dumb only set mono.
	for _, c := range []struct {
		env  map[string]string
		want loom.Depth
	}{
		{map[string]string{"NO_COLOR": "1"}, loom.Color16},
		{map[string]string{"NO_COLOR": ""}, loom.Color16},
		{map[string]string{"TERM": "dumb"}, loom.Color16},
		{map[string]string{"COLORTERM": "truecolor"}, loom.TrueColor},
		{map[string]string{"COLORTERM": "24bit"}, loom.TrueColor},
		{map[string]string{"TERM": "xterm-256color"}, loom.Color256},
		{map[string]string{"TERM": "xterm"}, loom.Color16},
	} {
		if got := depthFor(lookup(c.env)); got != c.want {
			t.Errorf("env %v: depth %v, want %v", c.env, got, c.want)
		}
	}
	for _, c := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{"NO_COLOR": "1"}, true},
		{map[string]string{"NO_COLOR": ""}, false},
		{map[string]string{"TERM": "dumb"}, true},
		{map[string]string{"TERM": "xterm-256color"}, false},
		{map[string]string{}, false},
	} {
		if got := monoFor(lookup(c.env)); got != c.want {
			t.Errorf("env %v: mono %v, want %v", c.env, got, c.want)
		}
	}
}

func TestMonoPaletteUnicodeNoANSI(t *testing.T) {
	// NO_COLOR must keep the Unicode frame (root modal) and drop only colour.
	t.Setenv("NO_COLOR", "1")
	v, _ := loomView(t, 40, 6)
	if rest := strings.TrimPrefix(v, "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") || !strings.Contains(rest, "╭─") || strings.Contains(rest, "+-") {
		t.Errorf("mono palette should be Unicode without ANSI:\n%q", rest)
	}
}

func TestLoomMouseIntegration(t *testing.T) {
	_, m := loomView(t, 80, 24) // View() must populate hit-testing state
	click := func(m Model, y int) Model {
		m2, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: y})
		return m2.(Model)
	}
	if m2 := click(m, m.bodyTop()+2); m2.cursor != 1 {
		t.Fatalf("click on row 1: cursor=%d, want 1", m2.cursor)
	}
	// Second click on the same row within 500ms opens the detail view.
	m2 := click(click(m, m.bodyTop()+2), m.bodyTop()+2)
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
	// First visible row is 1 below bodyTop() (header line).
	if m2 := click(m, m.bodyTop()+1); m2.cursor != 0 {
		t.Fatalf("click on first row with banner: cursor=%d, want 0", m2.cursor)
	}
	m2 := click(click(m, m.bodyTop()+1), m.bodyTop()+1)
	if m2.view != viewDetail || m2.detailID != "1" {
		t.Fatalf("double click with banner: view=%v detailID=%q, want viewDetail/1", m2.view, m2.detailID)
	}
}

// PRIV-141: one persistent surface; a View with no state change issues no
// Patch (loom Render repaints nothing), a cursor move patches once.
func TestLoomListPersistentSurface(t *testing.T) {
	v, m := loomView(t, 80, 24)
	if m.loomSurf == nil || m.loomSurf.surf == nil {
		t.Fatal("loomSurf not initialized")
	}
	_ = v
	ver := m.loomSurf.surf.Version()
	if got := m.View(); got != v {
		t.Error("second View with no change differs")
	}
	if m.loomSurf.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, m.loomSurf.surf.Version())
	}
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: Down moves cursor, not rail
	m2 := apply(m, tea.KeyMsg{Type: tea.KeyDown})
	_ = m2.View()
	if m.loomSurf.surf.Version() != ver+1 {
		t.Errorf("cursor move: version %d -> %d, want +1 Patch", ver, m.loomSurf.surf.Version())
	}
}

func TestLoomListNoColorView(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	_, m := loomView(t, 80, 24)
	v := m.View() // second View: no resize clear, palette already ASCII
	if rest := strings.TrimPrefix(v, "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR Issues view leaks ESC beyond resize clear: %q", rest)
	}
}

func TestLoomListGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1") // Unicode frame, no colour; colour frame is TestLoomListFramedAndColored
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"40x20", 40, 20}, {"120x35", 120, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, _ := loomView(t, tc.width, tc.height)
			got := strings.TrimPrefix(stripANSIForTest(v), "\x1b[2J\x1b[H")
			path := "testdata/golden/issues-list-" + tc.name + ".txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}

func BenchmarkLoomListBodyNoChange(b *testing.B) {
	m := newModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	_ = m.View() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_ = m.loomListBody(80, 21)
	}
}

// Redesign: framed body, colour in colour mode, Unicode frame under NO_COLOR.
func TestLoomListFramedAndColored(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM", "xterm-256color")
	v, _ := loomView(t, 80, 24)
	if !strings.Contains(v, "╭") || !strings.Contains(v, "ISSUES · 3") {
		t.Errorf("framed list missing frame/header:\n%s", ansiRe.ReplaceAllString(v, ""))
	}
	if !strings.Contains(v, "38;2;") {
		t.Errorf("colour-mode list should carry truecolor codes:\n%q", v)
	}
	t.Setenv("NO_COLOR", "1")
	_, m := loomView(t, 80, 24)
	if rest := strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") || !strings.Contains(rest, "╭─") || strings.Contains(rest, "+-") {
		t.Errorf("NO_COLOR framed list should be Unicode without ANSI:\n%q", rest)
	}
}

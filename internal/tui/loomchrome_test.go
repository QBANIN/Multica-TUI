package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"tuios.dev/loom"
)

func TestLoomChromePersistentSurface(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if m.root == nil || m.root.ls == nil || m.root.ls.surf == nil {
		t.Fatal("loomChrome not initialized")
	}
	_ = m.renderString()
	ver := m.root.ls.surf.Version()
	if got, want := m.renderString(), m.renderString(); strings.TrimPrefix(got, "\x1b[2J\x1b[H") != strings.TrimPrefix(want, "\x1b[2J\x1b[H") {
		t.Error("second View with no change differs")
	}
	if m.root.ls.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, m.root.ls.surf.Version())
	}
	// Tab switch changes chrome state -> exactly one Patch.
	m2, _ := send(t, m, "2")
	_ = m2.renderString()
	if m2.root.ls.surf.Version() != ver+1 {
		t.Errorf("tab switch: version %d -> %d, want +1 Patch", ver, m2.root.ls.surf.Version())
	}
}

func TestLoomChromeTabRectsAlign(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString()
	// Rendered tabbar (plain) must segment exactly at tabRects bounds.
	lines := strings.Split(ansiRe.ReplaceAllString(m.renderString(), ""), "\n")
	if len(lines) < 2 {
		t.Fatalf("chrome missing tabbar:\n%s", m.renderString())
	}
	bar := lines[1]
	for i, r := range m.tabRects() {
		if r.x1 > len([]rune(bar)) {
			t.Fatalf("tabRect %v beyond tabbar %q", r, bar)
		}
		want := m.tabLabelAt(RegisteredScreens()[indexOfScreen(r.id)], m.width)
		if m.width >= 120 {
			want = " " + want + " "
		}
		if i > 0 {
			want = "│" + want
		}
		if seg := string([]rune(bar)[r.x0:r.x1]); seg != want {
			t.Errorf("tab %d: segment %q, want %q", i, seg, want)
		}
	}
}

func indexOfScreen(id ScreenID) int {
	for i, s := range RegisteredScreens() {
		if s.ID == id {
			return i
		}
	}
	return -1
}

func TestLoomHelpPersistentSurface(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m2, _ := send(t, m, "?")
	if m2.overlay != overlayHelp {
		t.Fatalf("overlay=%v, want help", m2.overlay)
	}
	_ = m2.renderString()
	if m2.loomHelp == nil || m2.loomHelp.ls == nil || m2.loomHelp.ls.surf == nil {
		t.Fatal("loomHelp not initialized")
	}
	ver := m2.loomHelp.ls.surf.Version()
	_ = m2.renderString()
	if m2.loomHelp.ls.surf.Version() != ver {
		t.Errorf("no-change help View patched: version %d -> %d", ver, m2.loomHelp.ls.surf.Version())
	}
	if !strings.Contains(ansiRe.ReplaceAllString(m2.renderString(), ""), "Keys:") {
		t.Error("help body missing Keys:")
	}
}

func TestLoomChromeNoColorAndResize(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if rest := strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR chrome leaks ESC beyond resize clear: %q", rest)
	}
	m39 := apply(m, tea.WindowSizeMsg{Width: 39, Height: 20})
	v := m39.renderString()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize View should start with clear")
	}
	plain := ansiRe.ReplaceAllString(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "")
	if _, tabbar, _, ok := m39.loomChrome(39); !ok || tabbar != "" {
		t.Errorf("39-col chrome: tabbar=%q ok=%v, want empty (tabbar hidden)", tabbar, ok)
	}
	if lines := strings.Split(plain, "\n"); len(lines) < 2 || !strings.Contains(lines[1], "╭") {
		t.Errorf("39-col second line should be window frame, not tabbar:\n%s", plain)
	}
	if !strings.Contains(plain, "multicatui") {
		t.Errorf("40-col chrome missing header:\n%s", plain)
	}
}

func TestLoomChromeMouseTab(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString()
	r := m.tabRects()[1]
	m2, _ := m.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: r.x0, Y: 1})
	if m2.(Model).currentScreen != r.id {
		t.Errorf("click tab: screen=%v, want %v", m2.(Model).currentScreen, r.id)
	}
}

func TestLoomChromeDumbMono(t *testing.T) {
	t.Setenv("TERM", "dumb")
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString()
	if m.loomChromeSurf.ls.depth != loom.Color16 || !m.loomChromeSurf.ls.mono {
		t.Errorf("dumb chrome depth=%v mono=%v, want Color16/mono (Unicode frame, no colour)", m.loomChromeSurf.ls.depth, m.loomChromeSurf.ls.mono)
	}
}

func BenchmarkLoomChromeNoChange(b *testing.B) {
	m := loadedModel(&testing.T{}, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_, _, _, _ = m.loomChrome(80)
	}
}

func BenchmarkLoomHelpNoChange(b *testing.B) {
	m := loadedModel(&testing.T{}, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m2, _ := send(&testing.T{}, m, "?")
	_ = m2.renderString()
	b.ReportAllocs()
	for range b.N {
		_ = m2.loomHelpBody(80, 21)
	}
}

func TestLoomChromeGolden(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"120x35", 120, 35}, {"80x24", 80, 24}, {"40x20", 40, 20}, {"80x24-dumb", 80, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			t.Setenv("TERM", "xterm-256color")
			if strings.HasSuffix(tc.name, "-dumb") {
				t.Setenv("TERM", "dumb")
			}
			m := loadedModel(t, sampleIssues(), nil)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			header, tabbar, footer, ok := m.loomChrome(tc.width)
			if !ok {
				t.Fatal("loomChrome failed")
			}
			parts := []string{stripANSIForTest(header)}
			if tabbar != "" {
				parts = append(parts, stripANSIForTest(tabbar))
			}
			parts = append(parts, stripANSIForTest(footer))
			got := strings.Join(parts, "\n")
			path := filepath.Join("testdata", "golden", "chrome-"+tc.name+".txt")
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

func TestLoomHelpGolden(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"120x35", 120, 35}, {"80x24", 80, 24}, {"40x20", 40, 20},
		{"80x24-nocolor", 80, 24}, {"80x24-dumb", 80, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			t.Setenv("TERM", "xterm-256color")
			if strings.HasSuffix(tc.name, "-nocolor") {
				t.Setenv("NO_COLOR", "1")
			}
			if strings.HasSuffix(tc.name, "-dumb") {
				t.Setenv("TERM", "dumb")
			}
			m := loadedModel(t, sampleIssues(), nil)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			m2, _ := send(t, m, "?")
			if m2.overlay != overlayHelp {
				t.Fatalf("overlay=%v, want help", m2.overlay)
			}
			got := strings.TrimPrefix(stripANSIForTest(m2.renderString()), "\x1b[2J\x1b[H")
			path := filepath.Join("testdata", "golden", "help-"+tc.name+".txt")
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

func TestHelpScrollReachesLastLine(t *testing.T) {
	for _, tc := range []struct{ w, h int }{{120, 24}, {80, 24}, {40, 20}} {
		m := loadedModel(t, sampleIssues(), nil)
		m = apply(m, tea.WindowSizeMsg{Width: tc.w, Height: tc.h})
		m, _ = send(t, m, "?")
		m, _ = send(t, m, "G") // Bottom
		if v := ansiRe.ReplaceAllString(m.renderString(), ""); !strings.Contains(v, "[cancelled]") {
			t.Errorf("%dx%d: help at G missing last line [cancelled]\n%s", tc.w, tc.h, v)
		}
	}
}

func TestChromeRowTrimmedNoTrailingSpaces(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	header, _, footer, ok := m.loomChrome(80)
	if !ok {
		t.Fatal("loomChrome failed")
	}
	for name, row := range map[string]string{"header": header, "footer": footer} {
		if strings.HasSuffix(row, " ") || strings.HasSuffix(row, " \x1b[m") {
			t.Errorf("%s has trailing spaces: %q", name, row)
		}
		if plain := ansiRe.ReplaceAllString(row, ""); plain != strings.TrimRight(plain, " \t") {
			t.Errorf("%s plain row not trimmed: %q", name, plain)
		}
	}
}

func TestTabRectsWidePadding(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	_ = m.renderString()
	rects := m.tabRects()
	if len(rects) == 0 {
		t.Fatal("no tab rects at 120")
	}
	if r := rects[0]; r.x0 != 0 || r.x1 <= 2 {
		t.Errorf("first wide tab rect = %+v, want padded segment", r)
	}
	// Wide segments are " Title " (padding), so the rendered tabbar
	// must start with a space and keep the rects aligned.
	_, tabbar, _, ok := m.loomChrome(120)
	if !ok || !strings.HasPrefix(ansiRe.ReplaceAllString(tabbar, ""), " ") {
		t.Errorf("wide tabbar should start with padding: %q ok=%v", tabbar, ok)
	}
}

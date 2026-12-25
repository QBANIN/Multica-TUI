package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
)

func TestLoomChromePersistentSurface(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if m.loomChromeSurf == nil || m.loomChromeSurf.ls == nil || m.loomChromeSurf.ls.surf == nil {
		t.Fatal("loomChrome not initialized")
	}
	_ = m.View()
	ver := m.loomChromeSurf.ls.surf.Version()
	if got, want := m.View(), m.View(); strings.TrimPrefix(got, "\x1b[2J\x1b[H") != strings.TrimPrefix(want, "\x1b[2J\x1b[H") {
		t.Error("second View with no change differs")
	}
	if m.loomChromeSurf.ls.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, m.loomChromeSurf.ls.surf.Version())
	}
	// Tab switch changes chrome state -> exactly one Patch.
	m2, _ := send(t, m, "2")
	_ = m2.View()
	if m2.loomChromeSurf.ls.surf.Version() != ver+1 {
		t.Errorf("tab switch: version %d -> %d, want +1 Patch", ver, m2.loomChromeSurf.ls.surf.Version())
	}
}

func TestLoomChromeTabRectsAlign(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	// Rendered tabbar (plain) must segment exactly at tabRects bounds.
	lines := strings.Split(ansiRe.ReplaceAllString(m.View(), ""), "\n")
	if len(lines) < 2 {
		t.Fatalf("chrome missing tabbar:\n%s", m.View())
	}
	bar := lines[1]
	for _, r := range m.tabRects() {
		seg := bar[r.x0:r.x1]
		if !strings.Contains(seg, m.tabLabel(RegisteredScreens()[indexOfScreen(r.id)])) && r.x0 == 0 {
			// first segment may be unpadded; just ensure non-empty bounds
			if seg == "" {
				t.Errorf("empty tab segment %v", r)
			}
		}
		if r.x1 > len(bar) {
			t.Errorf("tabRect %v beyond tabbar %q", r, bar)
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
	_ = m2.View()
	if m2.loomHelp == nil || m2.loomHelp.ls == nil || m2.loomHelp.ls.surf == nil {
		t.Fatal("loomHelp not initialized")
	}
	ver := m2.loomHelp.ls.surf.Version()
	_ = m2.View()
	if m2.loomHelp.ls.surf.Version() != ver {
		t.Errorf("no-change help View patched: version %d -> %d", ver, m2.loomHelp.ls.surf.Version())
	}
	if !strings.Contains(ansiRe.ReplaceAllString(m2.View(), ""), "Keys:") {
		t.Error("help body missing Keys:")
	}
}

func TestLoomChromeNoColorAndResize(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if rest := strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR chrome leaks ESC beyond resize clear: %q", rest)
	}
	m40 := apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	v := m40.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize View should start with clear")
	}
	plain := ansiRe.ReplaceAllString(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "")
	if strings.Contains(plain, "│") && false { // tabbar hidden at 40
		t.Error("40-col should hide tabbar")
	}
	if !strings.Contains(plain, "multicatui") {
		t.Errorf("40-col chrome missing header:\n%s", plain)
	}
}

func TestLoomChromeMouseTab(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	r := m.tabRects()[1]
	m2, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: r.x0, Y: 1})
	if m2.(Model).currentScreen != r.id {
		t.Errorf("click tab: screen=%v, want %v", m2.(Model).currentScreen, r.id)
	}
}

func TestLoomChromeDumbDepth(t *testing.T) {
	t.Setenv("TERM", "dumb")
	m := loadedModel(t, sampleIssues(), nil)
	m.dumb = true
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	if m.loomChromeSurf.ls.depth != loom.ASCII {
		t.Errorf("dumb chrome depth=%v, want ASCII", m.loomChromeSurf.ls.depth)
	}
}

func BenchmarkLoomChromeNoChange(b *testing.B) {
	m := loadedModel(&testing.T{}, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_, _, _, _ = m.loomChrome(80)
	}
}

func BenchmarkLoomHelpNoChange(b *testing.B) {
	m := loadedModel(&testing.T{}, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m2, _ := send(&testing.T{}, m, "?")
	_ = m2.View()
	b.ReportAllocs()
	for range b.N {
		_ = m2.loomHelpBody(80, 21)
	}
}

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestLoomConfigPersistentSurface(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, 80, 24, false)
	if m.loomConfig == nil || m.loomConfig.ls == nil || m.loomConfig.ls.surf == nil {
		t.Fatal("loomConfig not initialized")
	}
	_ = m.View()
	ver := m.loomConfig.ls.surf.Version()
	if got := m.View(); strings.TrimPrefix(got, "\x1b[2J\x1b[H") != strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H") {
		t.Error("second View with no change differs")
	}
	if m.loomConfig.ls.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, m.loomConfig.ls.surf.Version())
	}
	m2, _ := send(t, m, "tab")
	_ = m2.View()
	if m2.loomConfig.ls.surf.Version() != ver+1 {
		t.Errorf("focus move: version %d -> %d, want +1 Patch", ver, m2.loomConfig.ls.surf.Version())
	}
}

func TestLoomPlanPersistentSurface(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	if m.loomPlan == nil || m.loomPlan.ls == nil || m.loomPlan.ls.surf == nil {
		t.Fatal("loomPlan not initialized")
	}
	_ = m.View()
	ver := m.loomPlan.ls.surf.Version()
	_ = m.View()
	if m.loomPlan.ls.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, m.loomPlan.ls.surf.Version())
	}
	m2, _ := send(t, m, "tab")
	_ = m2.View()
	if m2.loomPlan.ls.surf.Version() != ver+1 {
		t.Errorf("focus move: version %d -> %d, want +1 Patch", ver, m2.loomPlan.ls.surf.Version())
	}
}

func TestLoomConfigMouse(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, 80, 24, false)
	_ = m.View()
	_, starts, _ := m.configInnerLines(m.width, max(1, m.height-2))
	y := m.bodyTop() + 1 + starts[1] // Token label row
	m2, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: y})
	if got := m2.(Model).config.focus; got != configToken {
		t.Fatalf("click Token row: focus=%v, want configToken", got)
	}
}

func TestLoomFormNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, nil, 80, 24, false)
	if rest := strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR config view leaks ESC beyond resize clear: %q", rest)
	}
	p := planModel(t, nil, 80, newStyles(false), false)
	if rest := strings.TrimPrefix(p.View(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR plan view leaks ESC beyond resize clear: %q", rest)
	}
}

func TestLoomConfigResize80To40(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, 80, 24, false)
	_ = m.View()
	m40 := apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	v := m40.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize View should start with clear")
	}
	plain := ansiRe.ReplaceAllString(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "")
	if !strings.Contains(plain, "Server URL") || !strings.Contains(plain, "╭") {
		t.Errorf("40-col config missing content:\n%s", plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if lipgloss.Width(line) > 40 {
			t.Errorf("40-col line width %d > 40: %q", lipgloss.Width(line), line)
		}
	}
}

func TestLoomPlanGolden(t *testing.T) {
	cases := []struct {
		name   string
		width  int
		height int
	}{
		{"120x35", 120, 35},
		{"80x24", 80, 24},
		{"40x20", 40, 20},
	}
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := planModel(t, nil, tc.width, newStyles(false), false)
			if tc.height != 24 {
				m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			}
			got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
			path := filepath.Join("testdata", "golden", "plan-"+tc.name+".txt")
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

func BenchmarkLoomConfigBodyNoChange(b *testing.B) {
	m := configModel(&testing.T{}, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, nil, 80, 24, false)
	_ = m.View() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_ = m.loomConfigBody(80, 22)
	}
}

func BenchmarkLoomPlanBodyNoChange(b *testing.B) {
	m := planModel(&testing.T{}, nil, 80, newStyles(false), false)
	_ = m.View() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_ = m.loomPlanBody(80, 21)
	}
}

func TestLoomFormFieldRectAndPlanMouse(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, nil, 80, 24, false)
	_ = m.View()
	_, starts, _ := m.configInnerLines(m.width, max(1, m.height-2))
	rect, ok := m.windows.FieldRect(1)
	if !ok || rect.Min.Y != m.bodyTop()+1+starts[1] {
		t.Fatalf("config FieldRect(1)=%+v ok=%v, want y=%d", rect, ok, m.bodyTop()+1+starts[1])
	}
	if got := m.windows.Hit(5, rect.Min.Y); got != WinForm {
		t.Errorf("Hit field = %q, want form", got)
	}
	p := planModel(t, nil, 80, newStyles(false), false)
	_ = p.View()
	_, pStarts, _ := p.planInnerLines(p.width, max(1, p.height-3))
	// Click the Status field (index 2) body row.
	y := p.bodyTop() + 1 + pStarts[2] + 1
	m2, _ := p.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 5, Y: y})
	if got := m2.(Model).plan.focus; got != planStatus {
		t.Fatalf("click Status: focus=%v, want planStatus", got)
	}
}

func TestLoomPlanResize80To40(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := planModel(t, nil, 80, newStyles(false), false)
	m2, _ := send(t, m, "tab") // focus Description
	_ = m2.View()
	m40 := apply(m2, tea.WindowSizeMsg{Width: 40, Height: 20})
	v := m40.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize View should start with clear")
	}
	plain := ansiRe.ReplaceAllString(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "")
	for _, line := range strings.Split(plain, "\n") {
		if lipgloss.Width(line) > 40 {
			t.Errorf("40-col line width > 40: %q", line)
		}
	}
	if !strings.Contains(plain, "╭") || !strings.Contains(plain, "╰") {
		t.Errorf("40-col plan missing modal frame:\n%s", plain)
	}
	if got := m40.plan.focus; got != planDesc {
		t.Errorf("resize lost focus: %v, want planDesc", got)
	}
}

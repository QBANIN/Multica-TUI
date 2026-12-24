package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"

	"github.com/QBANIN/multicatui/internal/config"
)

func frameLines(t *testing.T, v string) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(stripANSIForTest(v), "\n") {
		if strings.Contains(l, "┌") || strings.Contains(l, "└") || strings.Contains(l, "│") ||
			strings.HasPrefix(strings.TrimLeft(l, " "), "+") {
			out = append(out, l)
		}
	}
	if len(out) < 3 {
		t.Fatalf("no frame found in:\n%s", v)
	}
	return out
}

func TestConfigFrameTrueCornersUniformWidth(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL, Token: "tok"}, nil, 80, 24, false)
	v := m.View()
	for _, want := range []string{"┌", "┐", "└", "┘"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing corner %q\n%s", want, v)
		}
	}
	lines := frameLines(t, v)
	w := len([]rune(lines[0]))
	for _, l := range lines {
		if len([]rune(l)) != w {
			t.Errorf("frame row width %d != %d: %q", len([]rune(l)), w, l)
		}
	}
	if strings.Contains(v, "v+") || strings.Contains(v, "│─") && strings.Contains(lines[0], "v") {
		t.Errorf("old v+ corner leaked:\n%s", v)
	}
}

func TestConfigLongWarningNoANSILeak(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL}, nil, 80, 24, false)
	m.config.warning = "parse config /home/qba/.multica/config.json: unexpected end of JSON input: " + strings.Repeat("x", 200)
	v := m.View()
	if rest := stripANSIForTest(v); strings.Contains(rest, "38;5;") || strings.Contains(rest, "ESC") {
		t.Errorf("raw ANSI leaked after stripping:\n%s", rest)
	}
	found := false
	for _, l := range strings.Split(stripANSIForTest(v), "\n") {
		if strings.Contains(l, "parse config") {
			found = true
			if !strings.Contains(l, "…") || !strings.HasSuffix(strings.TrimRight(l, " "), "│") {
				t.Errorf("warning should end with ellipsis at frame edge: %q", l)
			}
		}
	}
	if !found {
		t.Errorf("warning missing:\n%s", v)
	}
}

func TestConfigLoginCentredLikeEditing(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 120, 35, false)
	lead := func(v string) int {
		for _, l := range strings.Split(stripANSIForTest(v), "\n") {
			if strings.Contains(l, "┌") {
				return len(l) - len(strings.TrimLeft(l, " "))
			}
		}
		t.Fatalf("no top border:\n%s", v)
		return 0
	}
	editLead := lead(m.View())
	for i := 0; i < 3; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter")
	if m.config.loginPhase == loginIdle {
		t.Fatalf("login not opened")
	}
	if got := lead(m.View()); got != editLead {
		t.Errorf("login pad %d != editing pad %d", got, editLead)
	}
	if editLead != 22 { // (120-76)/2
		t.Errorf("frame not max 76 centred: pad=%d", editLead)
	}
}

func TestConfigResizeFullRepaintBottomWins(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL, Token: "tok"}, nil, 120, 35, false)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	v := m.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Errorf("resize View should clear first:\n%q", v[:min(20, len(v))])
	}
	for _, l := range strings.Split(stripANSIForTest(v), "\n") {
		if len([]rune(l)) > 80 {
			t.Errorf("line wider than 80 after resize: %q", l)
		}
	}
	if !strings.Contains(v, "└") || !strings.Contains(v, "┘") {
		t.Errorf("bottom border lost after resize:\n%s", v)
	}
	m, _ = send(t, m, "tab") // next Update clears the repaint flag
	if strings.Contains(m.View(), "\x1b[2J") {
		t.Errorf("clear should be emitted once")
	}
}

func TestConfigDumbFrameAndMask(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok-1"}, nil, 80, 24, true)
	m, _ = send(t, m, "tab"); m, _ = send(t, m, "tab") // unfocus token
	v := m.View()
	if strings.Contains(v, "\x1b") {
		t.Errorf("dumb view must have no ANSI:\n%s", v)
	}
	if !strings.Contains(v, "+---") || !strings.Contains(v, "********") {
		t.Errorf("dumb frame/mask:\n%s", v)
	}
}

func TestConfigNarrowSingleLineFields(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 39, 18, false)
	v := m.View()
	if !strings.Contains(v, "Server URL: ") {
		t.Errorf("narrow should be single-line fields:\n%s", v)
	}
	if strings.Contains(v, " Configuration") {
		t.Errorf("narrow frame should have no header:\n%s", v)
	}
	if !strings.Contains(v, "Tab next") {
		t.Errorf("narrow footer should be short:\n%s", v)
	}
}

func TestPlanFrameTrueCorners(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	v := m.View()
	for _, want := range []string{"┌", "┐", "└", "┘"} {
		if !strings.Contains(v, want) {
			t.Errorf("plan missing corner %q\n%s", want, v)
		}
	}
}

func TestCellBufDiffAndSimulationScreen(t *testing.T) {
	a := newCellBuf(10, 4)
	a.drawBox(0, 0, 10, 4, false)
	b := newCellBuf(10, 4)
	b.drawBox(0, 0, 10, 4, false)
	if d := Diff(a, b); len(d) != 0 {
		t.Fatalf("identical buffers diff=%v", d)
	}
	b.write(2, 1, "X", kindAccent)
	if d := Diff(a, b); len(d) != 1 || d[0].x != 2 || d[0].y != 1 {
		t.Fatalf("diff=%v", d)
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(10, 4)
	PutOnScreen(screen, b)
	screen.Show()
	mainc, _, _, _ := screen.GetContent(0, 0)
	if mainc != '┌' {
		t.Errorf("screen corner=%q want ┌", mainc)
	}
	mainc, _, _, _ = screen.GetContent(2, 1)
	if mainc != 'X' {
		t.Errorf("screen cell=%q want X", mainc)
	}
}

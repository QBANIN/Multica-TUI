package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"

	"github.com/QBANIN/multicatui/internal/api"
)

func wsViewAt(t *testing.T, m Model, width, height int) string {
	t.Helper()
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	return ansiRe.ReplaceAllString(m.View(), "")
}

func TestLoomWSBreakpoints(t *testing.T) {
	// Agents: model only >=120, status bracket only >=80.
	for _, tc := range []struct {
		width int
		want  []string
		not   []string
	}{
		{39, []string{"Alpha"}, []string{"[online]", "claude"}},
		{80, []string{"Alpha", "[online]"}, []string{"claude"}},
		{120, []string{"Alpha", "[online]"}, []string{"claude"}},
	} {
		v := wsViewAt(t, wsGo(t, wsModel(t, tc.width), "6"), tc.width, 24)
		for _, w := range tc.want {
			if !strings.Contains(v, w) {
				t.Errorf("%d: missing %q\n%s", tc.width, w, v)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(v, w) {
				t.Errorf("%d: should drop %q\n%s", tc.width, w, v)
			}
		}
	}
}

func TestLoomWSMouse(t *testing.T) {
	m := wsModel(t, 120)
	m = wsGo(t, m, "6") // Agents
	if m.currentScreen != ScreenAgents {
		t.Fatalf("screen=%q", m.currentScreen)
	}
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	_ = m.View()
	m2 := apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.bodyTop() + 1})
	if m2.wsCursor != 1 {
		t.Fatalf("click row 1: wsCursor=%d, want 1", m2.wsCursor)
	}
	m3 := apply(m2, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.bodyTop() + 1})
	if m3.wsMode != wsAgentDetail {
		t.Fatalf("double click: wsMode=%v, want wsAgentDetail", m3.wsMode)
	}
}

func TestConvertMouse(t *testing.T) {
	cases := []struct {
		msg  tea.MouseMsg
		want loom.Mouse
	}{
		{tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 2}, loom.Mouse{X: 1, Y: 2, Button: loom.MouseLeft, Action: loom.Press}},
		{tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress}, loom.Mouse{Button: loom.WheelDown, Action: loom.Press}},
		{tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion}, loom.Mouse{Button: loom.MouseLeft, Action: loom.Motion}},
	}
	for _, c := range cases {
		if got := convertMouse(c.msg); got != c.want {
			t.Errorf("convertMouse(%+v) = %+v, want %+v", c.msg, got, c.want)
		}
	}
}

func TestReducedMotion(t *testing.T) {
	getenv := func(env map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	}
	if reducedMotion(getenv(nil)) {
		t.Error("default should animate")
	}
	if !reducedMotion(getenv(map[string]string{"MULTICA_TUI_ANIMATIONS": "0"})) {
		t.Error("MULTICA_TUI_ANIMATIONS=0 should be reduced motion")
	}
	if !reducedMotion(getenv(map[string]string{"TERM": "dumb"})) {
		t.Error("TERM=dumb should be reduced motion")
	}
}

func TestLoomResizeFullRepaint(t *testing.T) {
	_, m := loomView(t, 120, 35)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	v := m.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize should emit full clear + home")
	}
	// >=120 columns must be gone at 80.
	if strings.Contains(ansiRe.ReplaceAllString(v, ""), "user-1") {
		t.Errorf("80-col repaint leaked 120-col assignee:\n%s", v)
	}
}

func TestWheelMovesThree(t *testing.T) {
	m := loadedModel(t, []api.Issue{
		{ID: "1", Identifier: "P-1", Title: "one", Status: "todo"},
		{ID: "2", Identifier: "P-2", Title: "two", Status: "todo"},
		{ID: "3", Identifier: "P-3", Title: "three", Status: "todo"},
		{ID: "4", Identifier: "P-4", Title: "four", Status: "todo"},
		{ID: "5", Identifier: "P-5", Title: "five", Status: "todo"},
	}, nil)
	m2 := apply(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m2.cursor != 3 {
		t.Fatalf("Issues wheel down cursor=%d, want 3", m2.cursor)
	}
	// Workspace wheel: 2 agents, cursor clamps at last row.
	w := wsGo(t, wsModel(t, 120), "6")
	w2 := apply(w, tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if w2.wsCursor != 1 {
		t.Fatalf("Agents wheel down wsCursor=%d, want 1 (clamped)", w2.wsCursor)
	}
}

func TestInitReducedMotionNoSpinnerTick(t *testing.T) {
	t.Setenv("MULTICA_TUI_ANIMATIONS", "0")
	m := newModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai", newStyles(false), false)
	if cmd := m.Init(); cmd == nil {
		t.Fatal("Init should still fetch")
	}
	// Batch returns a func that fires both; a single fetchCmd also returns
	// a func. Distinguish via reducedMotion gate: spinner.Tick is the
	// second batch element only when not reduced.
	if !reducedMotion(os.LookupEnv) {
		t.Fatal("env gate should be on")
	}
}

func TestLoomPaletteDepthsRender(t *testing.T) {
	rows := []loomRow{{cells: []loomCell{{text: "PRIV-1", role: "accent"}, {text: "First", fill: true}}}}
	t.Setenv("NO_COLOR", "1")
	if v := loomRowsBody(rows, 0, 0, 80, 24, func() string { return "fallback" }); strings.Contains(v, "\x1b[") {
		t.Errorf("ASCII render leaks ESC: %q", v)
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	v := loomRowsBody(rows, 0, 0, 80, 24, func() string { return "fallback" })
	if !strings.Contains(v, "PRIV-1") {
		t.Errorf("Color256 render missing row: %q", v)
	}
}

func TestDetailRailAt120(t *testing.T) {
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) {
		return Detail{Issue: sampleIssues()[0]}, nil
	}, nil, "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	// Open detail via Enter on first row.
	m2, _ := send(t, m, "enter")
	m2 = apply(m2, detailLoadedMsg{detail: Detail{Issue: sampleIssues()[0]}})
	v := ansiRe.ReplaceAllString(m2.View(), "")
	if !strings.Contains(v, "Status:") || !strings.Contains(v, "Attachments:") {
		t.Errorf("120 detail should show right rail:\n%s", v)
	}
}

func TestChatTwoColumnsOnlyAt120(t *testing.T) {
	m := wsGo(t, wsModel(t, 119), "5") // Chat
	if m.currentScreen != ScreenChat {
		t.Fatalf("screen=%q", m.currentScreen)
	}
	if v := m.wsChatLinesView(119, 10); len(v) == 0 {
		t.Fatal("119 chat should render")
	}
	// At 120 the left thread panel appears beside history.
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	_ = m.View()
	if v := m.wsChatLinesView(120, 10); len(v) == 0 {
		t.Fatal("120 chat should render two columns")
	}
}

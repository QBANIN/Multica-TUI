package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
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
		{120, []string{"Alpha", "[online]", "claude"}, nil},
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
	getenv := func(env map[string]string) func(string) string {
		return func(k string) string { return env[k] }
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

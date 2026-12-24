package tui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
)

var ansiRe = regexp.MustCompile(`\x1b\[2J\x1b\[H|\x1b\[[0-9;]*m`)

func loomView(t *testing.T, width, height int) (string, Model) {
	t.Helper()
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	return m.View(), m
}

func TestLoomListWidthsDropColumns(t *testing.T) {
	for _, tc := range []struct {
		width   int
		want    []string
		notWant []string
	}{
		{39, []string{"PRIV-1", "First issue"}, []string{"todo", "high", "user-1"}},
		{40, []string{"PRIV-1", "First issue"}, []string{"todo", "high", "user-1"}},
		{80, []string{"PRIV-1", "todo"}, []string{"high", "user-1"}},
		{120, []string{"PRIV-1", "todo", "high", "user-1"}, nil},
		{200, []string{"PRIV-1", "todo", "high", "user-1"}, nil},
	} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			v, _ := loomView(t, tc.width, 24)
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
				if len([]rune(line)) > tc.width {
					t.Errorf("%d: line %d runes > width: %q", tc.width, len([]rune(line)), line)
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
		if got := loomListDepth(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("env %v: depth %v, want %v", c.env, got, c.want)
		}
	}
}

func TestLoomMouseRowAt(t *testing.T) {
	_, m := loomView(t, 80, 24)
	m.loomFirst, m.loomCount = 2, 3
	if idx, ok := m.loomRowAt(0, 1); !ok || idx != 3 {
		t.Errorf("loomRowAt(0,1) = %d,%v, want 3,true", idx, ok)
	}
	if _, ok := m.loomRowAt(0, 3); ok {
		t.Error("loomRowAt past last row should miss")
	}
}

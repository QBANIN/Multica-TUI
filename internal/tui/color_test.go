package tui

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tuios.dev/loom"
	"tuios.dev/tml"
)

// setColorOverrideForTest installs the override and restores auto on cleanup.
func setColorOverrideForTest(t *testing.T, force bool) {
	t.Helper()
	setColorOverride(force)
	t.Cleanup(func() { colorOverride = nil })
}

func renderIssuesPalette(t *testing.T) string {
	t.Helper()
	doc, _, err := tml.Check([]byte(loomIssuesDoc), nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := json.Marshal([]loomStateRow{{Idx: 0, Cells: []loomStateCell{{Text: "PRIV-1", Role: "fg"}}}})
	_ = s.Patch([]tml.Op{
		{Op: "replace", Path: "/rows", Value: rows},
		{Op: "replace", Path: "/header", Value: json.RawMessage(`"ISSUES · 1"`)},
		{Op: "replace", Path: "/cursor", Value: json.RawMessage("-1")},
	})
	return s.Render(80, 6).Render()
}

func TestColorOverrideForcesColourUnderNO_COLORAndDumb(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "dumb")
	t.Setenv("COLORTERM", "truecolor")
	setColorOverrideForTest(t, true)

	if !colorEnabled(os.Getenv) || monoFor(os.LookupEnv) {
		t.Error("--color should enable colour and clear mono despite NO_COLOR/TERM=dumb")
	}
	if got := depthFor(os.LookupEnv); got != loom.TrueColor {
		t.Errorf("depth = %v, want TrueColor", got)
	}
	if v := renderIssuesPalette(t); !strings.Contains(v, "38;2;") {
		t.Errorf("--color palette should emit truecolor SGR with Unicode frame:\n%q", v)
	}
}

func TestNoColorOverrideForcesMonoUnderTruecolor(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM", "xterm-256color")
	setColorOverrideForTest(t, false)

	if colorEnabled(os.Getenv) || !monoFor(os.LookupEnv) {
		t.Error("--no-color should disable colour and set mono despite COLORTERM/TERM")
	}
	if v := renderIssuesPalette(t); strings.Contains(v, "\x1b[") {
		t.Errorf("--no-color palette should be Unicode without SGR:\n%q", v)
	}
}

func TestColorOverrideInView(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("COLORTERM", "truecolor")
	setColorOverrideForTest(t, true)
	if v, _ := loomView(t, 80, 24); !strings.Contains(v, "38;2;") {
		t.Errorf("--color view should carry truecolor codes:\n%q", v)
	}

	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM", "xterm-256color")
	setColorOverrideForTest(t, false)
	if v, _ := loomView(t, 80, 24); strings.Contains(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "\x1b[") {
		t.Errorf("--no-color view should carry no SGR:\n%q", v)
	}
}

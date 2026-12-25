package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"tuios.dev/loom"
	"tuios.dev/tml"
)

// TestBadgePaintsDistinctTints asserts the forked loom paints each
// status/type chip on its own tint background (PRIV-180 Major 3),
// not just that specPalette holds the values.
func TestBadgePaintsDistinctTints(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	doc, _, err := tml.Check([]byte(loomIssuesDoc), nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := json.Marshal([]loomStateRow{{
		Idx: 0, Bar: "info",
		Cells: []loomStateCell{
			{Text: "PRIV-1", Role: "fg"},
			{Text: "todo", Role: "info", Badge: true},
			{Text: "in_progress", Role: "busy", Badge: true},
			{Text: "in_review", Role: "attention", Badge: true},
			{Text: "done", Role: "success", Badge: true},
			{Text: "blocked", Role: "error", Badge: true},
			{Text: "backlog", Role: "series6", Badge: true},
			{Text: "cancelled", Role: "mute", Badge: true},
		},
	}})
	if err := s.Patch([]tml.Op{
		{Op: "replace", Path: "/rows", Value: rows},
		{Op: "replace", Path: "/header", Value: json.RawMessage(`"ISSUES · 1"`)},
		{Op: "replace", Path: "/cursor", Value: json.RawMessage("0")},
	}); err != nil {
		t.Fatal(err)
	}
	v := s.Render(120, 4).Render()
	// TrueColor bg SGR: 48;2;R;G;B from each tint hex.
	for _, want := range []string{
		"48;2;16;41;61", // info-tint #10293D
		"48;2;14;46;48", // busy-tint #0E2E30
		"48;2;51;42;11", // attention-tint #332A0B
		"48;2;14;51;32", // success-tint #0E3320
		"48;2;58;20;20", // error-tint #3A1414
		"48;2;31;39;48", // series6-tint #1F2730
		"48;2;35;35;35", // mute-tint #232323
	} {
		if !strings.Contains(v, want) {
			t.Errorf("render missing tint bg %s:\n%s", want, v)
		}
	}
}

package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestCellsWideAndPolish(t *testing.T) {
	if got := cellWidth("中文"); got != 4 {
		t.Errorf("CJK width %d want 4", got)
	}
	if got := cellWidth("😀"); got != 2 {
		t.Errorf("emoji width %d want 2", got)
	}
	if got := truncateCells("😀😀😀", 3); cellWidth(got) > 3 {
		t.Errorf("truncate emoji %q width %d", got, cellWidth(got))
	}
	for _, l := range wrapCells("中文", 1) {
		if cellWidth(l) > 1 {
			t.Errorf("wrap width 1 over: %q %d", l, cellWidth(l))
		}
	}
	if got := sanitizeLine("\x7f\x01"); got != "^?^A" {
		t.Errorf("sanitize DEL/control %q want ^?^A", got)
	}
	if got := cellWidth("zażółć"); got != 6 {
		t.Errorf("Polish width %d want 6", got)
	}
	if got := truncateCells("中文中文中文", 5); cellWidth(got) > 5 || !strings.HasSuffix(got, "…") {
		t.Errorf("truncate CJK %q width %d", got, cellWidth(got))
	}
	if got := truncateCells("zażółć gęślą", 4); cellWidth(got) > 4 {
		t.Errorf("truncate Polish %q width %d", got, cellWidth(got))
	}
	if got := wrapCells("a\tb\x01c d中文 e", 4); len(got) < 2 || strings.Contains(strings.Join(got, ""), "\t") || strings.Contains(strings.Join(got, ""), "\x01") {
		t.Errorf("wrap sanitize: %q", got)
	}
	for _, l := range wrapCells("中文中文中文中文", 4) {
		if cellWidth(l) > 4 {
			t.Errorf("wrapped line over width: %q %d", l, cellWidth(l))
		}
	}
}

func TestPlanCompactNoANSILeak(t *testing.T) {
	// Real ANSI256 styles: newStyles(false) emits no codes, so the test
	// passed on buggy main too (Reviewer major 2).
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	for _, h := range []int{19, 24} { // compact + full form
		m := planModel(t, nil, 80, newStyles(true), false)
		m = apply(m, tea.WindowSizeMsg{Width: 80, Height: h})
		if rest := stripANSIForTest(m.View()); strings.Contains(rest, "38;5") || strings.Contains(rest, "0m") {
			t.Errorf("height %d ANSI leak:\n%s", h, rest)
		}
		if !strings.Contains(strings.Join(m.planFieldLines(planTitle, 76), "\n"), "38;5;") {
			t.Errorf("height %d: no real ANSI256 in field lines (test vacuous)", h)
		}
	}
	m := planModel(t, nil, 80, newStyles(true), false)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 19})
	m2, _ := send(t, m, "ctrl+enter") // empty title blocks, like Ctrl+S
	if m2.plan.mode != planEditing || m2.plan.focus != planTitle {
		t.Errorf("Ctrl+Enter empty: mode=%v focus=%v", m2.plan.mode, m2.plan.focus)
	}
	called := false
	m = planModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		called = true
		return api.Issue{}, nil
	}, 80, newStyles(false), false)
	m, _ = send(t, m, "a")         // title rune
	m, cmd := send(t, m, "ctrl+j") // real terminal sends LF for Ctrl+Enter
	if cmd == nil || m.plan.mode != planSubmitting {
		t.Fatalf("Ctrl+Enter submit: cmd=%v mode=%v", cmd, m.plan.mode)
	}
	cmd()
	if !called {
		t.Error("Ctrl+Enter did not call create")
	}
	if !slices.Contains(Keys.Send, "ctrl+j") || !slices.Contains(Keys.PlanSubmit, "ctrl+j") || !slices.Contains(Keys.Send, "ctrl+enter") {
		t.Errorf("Keys.Send/PlanSubmit missing ctrl+enter: %v %v", Keys.Send, Keys.PlanSubmit)
	}
}

func TestPlanPickerEnterAndPgKeys(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	m, _ = send(t, m, "tab") // desc
	m, _ = send(t, m, "tab") // status picker
	m, _ = send(t, m, "enter")
	if m.plan.focus != planPriority {
		t.Errorf("Enter in picker focus=%v want Priority", m.plan.focus)
	}
	m, _ = send(t, m, "pgdn") // picker ignores page keys (no crash, stays)
	if m.plan.focus != planPriority {
		t.Errorf("pgdn changed focus: %v", m.plan.focus)
	}
}

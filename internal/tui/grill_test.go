package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestCellsWideAndPolish(t *testing.T) {
	if got := cellWidth("中文"); got != 4 {
		t.Errorf("CJK width %d want 4", got)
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
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	m := planModel(t, nil, 80, newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 19}) // compact path
	// Leak = literal 38;5 / 0m surviving after stripping real sequences.
	if rest := stripANSIForTest(m.View()); strings.Contains(rest, "38;5") || strings.Contains(rest, "0m") {
		t.Errorf("ANSI leak in compact plan:\n%s", rest)
	}
	m2, _ := send(t, m, "ctrl+enter") // empty title blocks, like Ctrl+S
	if m2.plan.mode != planEditing || m2.plan.focus != planTitle {
		t.Errorf("Ctrl+Enter empty: mode=%v focus=%v", m2.plan.mode, m2.plan.focus)
	}
	called := false
	m = planModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		called = true
		return api.Issue{}, nil
	}, 80, newStyles(false), false)
	m, _ = send(t, m, "a") // title rune
	m, cmd := send(t, m, "ctrl+enter")
	if cmd == nil || m.plan.mode != planSubmitting {
		t.Fatalf("Ctrl+Enter submit: cmd=%v mode=%v", cmd, m.plan.mode)
	}
	cmd()
	if !called {
		t.Error("Ctrl+Enter did not call create")
	}
	if !slices.Contains(Keys.Send, "ctrl+enter") || !slices.Contains(Keys.PlanSubmit, "ctrl+enter") {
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

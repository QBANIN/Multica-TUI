package tui

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func planModel(t *testing.T, create CreateIssueFunc, width int, st styles, dumb bool) Model {
	t.Helper()
	m := newModelWithPlan(fakeFetch(sampleIssues(), nil), nil, nil, create, "", st, dumb)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "2")
	m, _ = send(t, m, "n")
	if m.view != viewPlan {
		t.Fatalf("n did not open plan: view=%v screen=%q", m.view, m.currentScreen)
	}
	return m
}

func stripANSIForTest(s string) string {
	s = regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(s, "")
	// Trailing padding depends on ANSI presence (loom pads with a ground
	// colour in colour mode only); goldens must be env-independent.
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Join(lines, "\n")
}

func TestPlanOpensAndEscEmptyReturns(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	v := m.View()
	for _, want := range []string{"New plan", "Title", "Description", "Status", "Priority", "Assignee", "Unassigned", "e.g. Fix login timeout", "Ctrl+S/Ctrl+Enter/Ctrl+J create"} {
		if !strings.Contains(v, want) {
			t.Errorf("plan view missing %q\n%s", want, v)
		}
	}
	m, _ = send(t, m, "esc")
	if m.view != viewList || m.currentScreen != ScreenIssues {
		t.Errorf("Esc empty: view=%v screen=%q", m.view, m.currentScreen)
	}
}

func TestPlanTabOrderAndPicker(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	// Assignee is disabled: not a Tab stop (spec §3 v1).
	for i, want := range []planField{planDesc, planStatus, planPriority} {
		m, _ = send(t, m, "tab")
		if m.plan.focus != want {
			t.Fatalf("Tab %d focus=%v want %v", i, m.plan.focus, want)
		}
	}
	m, _ = send(t, m, "tab") // 4th Tab leaves the form
	if m.currentScreen != ScreenConfig {
		t.Fatalf("Tab from last field screen=%q", m.currentScreen)
	}
	m, _ = send(t, m, "ctrl+p") // back to Plan
	if m.currentScreen != ScreenPlan {
		t.Fatalf("ctrl+p screen=%q", m.currentScreen)
	}
	for m.plan.focus != planPriority && m.currentScreen == ScreenPlan {
		m, _ = send(t, m, "tab") // back to Priority
	}
	if m.plan.focus != planPriority {
		t.Fatalf("Tab to Priority focus=%v", m.plan.focus)
	}
	m, _ = send(t, m, "k") // none -> low (up: idx 4 -> 3)
	if m.plan.prioIdx != 3 || planPriorities[m.plan.prioIdx] != "low" {
		t.Fatalf("k priority=%q", planPriorities[m.plan.prioIdx])
	}
	m, _ = send(t, m, "shift+tab") // Status
	m, _ = send(t, m, "down")
	if Statuses[m.plan.statusIdx] != "in_progress" {
		t.Fatalf("down status=%q", Statuses[m.plan.statusIdx])
	}
}

func TestPlanSubmitEmptyTitleBlocks(t *testing.T) {
	called := false
	m := planModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		called = true
		return api.Issue{}, nil
	}, 80, newStyles(false), false)
	m, cmd := send(t, m, "ctrl+s")
	if cmd != nil || called || m.plan.mode != planEditing || m.plan.focus != planTitle {
		t.Fatalf("empty submit: cmd=%v called=%v mode=%v focus=%v", cmd, called, m.plan.mode, m.plan.focus)
	}
	if !strings.Contains(m.View(), "Title is required.") {
		t.Errorf("view missing validation:\n%s", m.View())
	}
}

func TestPlanSubmitSuccessAndEnterOpensDetail(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	var got api.CreateIssueRequest
	m := planModel(t, func(_ context.Context, req api.CreateIssueRequest) (api.Issue, error) {
		got = req
		return api.Issue{ID: "9", Identifier: "PRIV-9", Title: req.Title, Status: req.Status, Priority: req.Priority}, nil
	}, 80, newStyles(false), false)
	m, _ = send(t, m, "H")
	m, _ = send(t, m, "i")
	cmd := func() tea.Cmd { return nil }
	_ = cmd
	m, c := send(t, m, "ctrl+s")
	if c == nil || m.plan.mode != planSubmitting {
		t.Fatalf("submit: cmd=%v mode=%v", c, m.plan.mode)
	}
	m = apply(m, c())
	if got.Title != "Hi" || got.Status != "todo" || got.Priority != "none" {
		t.Errorf("request = %+v", got)
	}
	if !strings.Contains(m.View(), "Created PRIV-9") || !strings.Contains(m.View(), "✓") {
		t.Errorf("success view:\n%s", m.View())
	}
	m, _ = send(t, m, "enter")
	if m.view != viewDetail {
		t.Errorf("Enter on success view=%v", m.view)
	}
}

func TestPlanAPIErrorKeepsDataAnd401Text(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	m := planModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		return api.Issue{}, &api.APIError{StatusCode: 401, Message: "unauthorized"}
	}, 80, newStyles(false), false)
	m, _ = send(t, m, "X")
	m, c := send(t, m, "ctrl+s")
	m = apply(m, c())
	if m.plan.mode != planEditing || m.plan.title != "X" {
		t.Errorf("error state mode=%v title=%q", m.plan.mode, m.plan.title)
	}
	if !strings.Contains(m.View(), "Cannot reach server (401)") || !strings.Contains(m.View(), "✗") {
		t.Errorf("error view:\n%s", m.View())
	}
}

func TestPlanDiscardPrompt(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	m, _ = send(t, m, "X")
	m, _ = send(t, m, "esc")
	if m.plan.mode != planDiscard {
		t.Fatalf("dirty Esc mode=%v", m.plan.mode)
	}
	m, _ = send(t, m, "n")
	if m.plan.mode != planEditing || m.view != viewPlan {
		t.Fatalf("n should stay: mode=%v view=%v", m.plan.mode, m.view)
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "y")
	if m.view != viewList {
		t.Errorf("y should discard to list, view=%v", m.view)
	}
}

func TestPlanTitleTooLong(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	m.plan.title = strings.Repeat("x", 121)
	m, _ = send(t, m, "ctrl+s")
	if !strings.Contains(m.View(), "Title is too long (max 120).") {
		t.Errorf("too-long view:\n%s", m.View())
	}
}

func TestPlanNoColorAndDumb(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := planModel(t, nil, 80, newStyles(false), false)
	v := m.View()
	if strings.Contains(v, "38;5;") || strings.Contains(v, "48;5;") {
		t.Errorf("NO_COLOR view has color codes:\n%q", v)
	}
	if !strings.Contains(v, "┃") || !strings.Contains(v, ">") {
		t.Errorf("NO_COLOR must keep markers:\n%s", v)
	}
	// NO_COLOR forces ascii icons (iconMode), even on a dumb host:
	// headings/fields use * and >, frames stay Unicode (loom).
	d := planModel(t, nil, 80, newStyles(false), true)
	dv := d.View()
	for _, want := range []string{"* New plan", "> todo", "┃ Title"} {
		if !strings.Contains(dv, want) {
			t.Errorf("dumb view missing %q:\n%s", want, dv)
		}
	}
	d.plan.mode = planSubmitting
	if got := planFooterText(80, d); got != "Creating…" {
		t.Errorf("dumb submitting footer = %q", got)
	}
}

func TestPlanColorPalette(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(true), false)
	raw := m.planFieldLines(planTitle, 76)
	if !strings.Contains(strings.Join(raw, "\n"), "Title") {
		t.Errorf("field lines missing label:\n%q", raw)
	}
	if rest := stripANSIForTest(m.View()); strings.Contains(rest, "38;5") || strings.Contains(rest, "0m") {
		t.Errorf("colored View leaks ANSI:\n%s", rest)
	}
}

func TestPlanNarrowWidthsNoOverflow(t *testing.T) {
	for _, w := range []int{30, 50, 80} {
		m := planModel(t, nil, w, newStyles(false), false)
		for _, line := range strings.Split(m.View(), "\n") {
			if n := len([]rune(stripANSIForTest(line))); n > w {
				t.Errorf("width %d: line %d runes > %d: %q", w, n, w, line)
			}
		}
		if !strings.Contains(m.View(), "Title") || !strings.Contains(m.View(), "Assignee") {
			t.Errorf("width %d clipped fields:\n%s", w, m.View())
		}
	}
	if w := planModel(t, nil, 30, newStyles(false), false).View(); !strings.Contains(w, "Ctrl+S/Ctrl+Enter create") {
		t.Errorf("narrow footer:\n%s", w)
	}
}

func TestPlanHelpSection(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 40}) // help grew with Config
	m, _ = send(t, m, "?")
	if !strings.Contains(m.View(), "Tab on a form's last field") || !strings.Contains(m.View(), "p Plan") {
		t.Errorf("help missing plan section:\n%s", m.View())
	}
}

var _ = errors.New // keep errors import for future cases

func TestPlanHeights15_18_20KeepAllFields(t *testing.T) {
	for _, h := range []int{15, 18, 20, 24} {
		m := newModelWithPlan(fakeFetch(sampleIssues(), nil), nil, nil, nil, "", newStyles(false), false)
		m = apply(m, tea.WindowSizeMsg{Width: 80, Height: h})
		m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
		m, _ = send(t, m, "2")
		m, _ = send(t, m, "n")
		v := m.View()
		for _, want := range []string{"Title", "Description", "Status", "Priority", "Assignee"} {
			if !strings.Contains(v, want) {
				t.Errorf("height %d missing %q:\n%s", h, want, v)
			}
		}
		for _, line := range strings.Split(v, "\n") {
			if n := len([]rune(stripANSIForTest(line))); n > 80 {
				t.Errorf("height %d line %d runes: %q", h, n, line)
			}
		}
	}
}

func TestPlanTitleBatchedRunes(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Hello world")})
	if m.plan.title != "Hello world" {
		t.Fatalf("batched title = %q", m.plan.title)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("!")})
	if m.plan.title != "Hello world!" {
		t.Fatalf("second batch title = %q", m.plan.title)
	}
}

func TestPlanTitleKeySpaceBetweenBatches(t *testing.T) {
	m := planModel(t, nil, 80, newStyles(false), false)
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Fix")})
	m = apply(m, tea.KeyMsg{Type: tea.KeySpace})
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("login")})
	if m.plan.title != "Fix login" {
		t.Fatalf("title = %q", m.plan.title)
	}
}

package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/QBANIN/multicatui/internal/api"
)

func planModel(t *testing.T, create CreateIssueFunc, color bool, dumb bool) Model {
	t.Helper()
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) {
		return Detail{Issue: api.Issue{ID: "99", Identifier: "PRIV-99", Title: "Created plan"}}, nil
	}, nil, "https://api.multica.ai", newStyles(color), dumb, create)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	return m
}

func openPlanModel(t *testing.T, create CreateIssueFunc) Model {
	t.Helper()
	m := planModel(t, create, false, false)
	m, _ = send(t, m, "n")
	if m.view != viewPlan {
		t.Fatalf("n: view = %v, want viewPlan", m.view)
	}
	return m
}

func TestPlanOpensWithDefaults(t *testing.T) {
	m := openPlanModel(t, nil)
	if m.plan.focus != planFieldTitle || m.plan.statusIdx != indexOf(Statuses, "todo") || m.plan.priorityIx != indexOf(planPriorities, "none") {
		t.Fatalf("defaults: focus=%v status=%q priority=%q", m.plan.focus, Statuses[m.plan.statusIdx], planPriorities[m.plan.priorityIx])
	}
	v := m.View()
	for _, want := range []string{"New plan", "Title", "Description", "Status", "[todo]", "Priority", "[none]", "Assignee", "Unassigned", "Tab next field · Ctrl+S create · Esc cancel · ? help"} {
		if !strings.Contains(v, want) {
			t.Errorf("plan view missing %q\n%s", want, v)
		}
	}
}

func TestPlanEscEmptyReturns(t *testing.T) {
	m := openPlanModel(t, nil)
	m, _ = send(t, m, "esc")
	if m.view != viewList || m.currentScreen != ScreenIssues {
		t.Fatalf("Esc: view=%v screen=%q", m.view, m.currentScreen)
	}
}

func TestPlanDirtyEscAsksDiscard(t *testing.T) {
	m := openPlanModel(t, nil)
	m, _ = send(t, m, "x")
	m, _ = send(t, m, "esc")
	if m.plan.mode != planDiscard || m.view != viewPlan {
		t.Fatalf("dirty Esc: mode=%v view=%v", m.plan.mode, m.view)
	}
	m, _ = send(t, m, "n")
	if m.plan.mode != planEditing {
		t.Fatalf("n in discard: mode=%v", m.plan.mode)
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "y")
	if m.view != viewList {
		t.Fatalf("y in discard: view=%v", m.view)
	}
}

func TestPlanTabOrderAndChoiceKeys(t *testing.T) {
	m := openPlanModel(t, nil)
	for want := planField(1); ; want++ {
		m, _ = send(t, m, "tab")
		if m.plan.focus != want {
			t.Fatalf("Tab: focus=%v want %v", m.plan.focus, want)
		}
		if want == planFieldAssignee {
			break
		}
	}
	m, _ = send(t, m, "tab") // wrap
	if m.plan.focus != planFieldTitle {
		t.Fatalf("Tab wrap: focus=%v", m.plan.focus)
	}
	// Status: j moves, k moves back, Enter confirms and advances.
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "j")
	if Statuses[m.plan.statusIdx] != "in_progress" {
		t.Fatalf("j status=%q", Statuses[m.plan.statusIdx])
	}
	m, _ = send(t, m, "k")
	if Statuses[m.plan.statusIdx] != "todo" {
		t.Fatalf("k status=%q", Statuses[m.plan.statusIdx])
	}
	m, _ = send(t, m, "enter")
	if m.plan.focus != planFieldPriority {
		t.Fatalf("Enter on choice: focus=%v", m.plan.focus)
	}
}

func TestPlanCtrlSEmptyTitleBlocks(t *testing.T) {
	var calls int
	m := openPlanModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		calls++
		return api.Issue{}, nil
	})
	m, cmd := send(t, m, "ctrl+s")
	if calls != 0 || cmd != nil || m.plan.titleErr != "Title is required." || m.plan.focus != planFieldTitle {
		t.Fatalf("empty Ctrl+S: calls=%d cmd=%v err=%q focus=%v", calls, cmd, m.plan.titleErr, m.plan.focus)
	}
	if v := m.View(); !strings.Contains(v, "Title is required.") {
		t.Errorf("view missing title error:\n%s", v)
	}
}

func TestPlanCreateSuccessAndEnterOpensDetail(t *testing.T) {
	var got api.CreateIssueRequest
	m := openPlanModel(t, func(_ context.Context, req api.CreateIssueRequest) (api.Issue, error) {
		got = req
		return api.Issue{ID: "99", Identifier: "PRIV-99", Title: req.Title, Status: req.Status, Priority: req.Priority}, nil
	})
	m, _ = send(t, m, "My plan")
	m, cmd := send(t, m, "ctrl+s")
	if !m.plan.submitting || cmd == nil {
		t.Fatalf("submitting=%v cmd=%v", m.plan.submitting, cmd)
	}
	m = apply(m, cmd())
	if m.plan.mode != planSuccess || got.Title != "My plan" || got.Status != "todo" || got.Priority != "none" {
		t.Fatalf("success: mode=%v req=%+v", m.plan.mode, got)
	}
	if v := m.View(); !strings.Contains(v, "Created PRIV-99 — My plan") || !strings.Contains(v, "[todo]") {
		t.Errorf("success view:\n%s", v)
	}
	m, _ = send(t, m, "enter")
	if m.view != viewDetail || m.detailID != "99" {
		t.Fatalf("Enter success: view=%v detail=%q", m.view, m.detailID)
	}
}

func TestPlanCreateAPIErrorFocusesField(t *testing.T) {
	m := openPlanModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		return api.Issue{}, &api.APIError{StatusCode: 400, Message: "invalid status"}
	})
	m, _ = send(t, m, "T")
	m, cmd := send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.plan.mode != planEditing || m.plan.focus != planFieldStatus || !strings.Contains(m.plan.apiErr, "invalid status") {
		t.Fatalf("api error: mode=%v focus=%v err=%q", m.plan.mode, m.plan.focus, m.plan.apiErr)
	}
	if m.plan.title.Value() != "T" {
		t.Errorf("data lost: title=%q", m.plan.title.Value())
	}
}

func TestPlanColorAndDumbDegradation(t *testing.T) {
	// Lipgloss defaults to Ascii on a non-TTY; force 256 for this test.
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	m := planModel(t, nil, true, false)
	m, _ = send(t, m, "n")
	if v := m.View(); !strings.Contains(v, "\x1b[") {
		t.Errorf("color view has no ANSI:\n%q", v)
	}
	lipgloss.SetColorProfile(termenv.Ascii)
	d := planModel(t, nil, false, true)
	d, _ = send(t, d, "n")
	if v := d.View(); strings.Contains(v, "\x1b[") || !strings.Contains(v, "* New plan") {
		t.Errorf("dumb view = %q", v)
	}
}

func TestPlanNarrowWidthsNoOverflow(t *testing.T) {
	for _, width := range []int{30, 50, 80} {
		m := planModel(t, nil, false, false)
		m = apply(m, tea.WindowSizeMsg{Width: width, Height: 24})
		m, _ = send(t, m, "n")
		for _, line := range strings.Split(m.View(), "\n") {
			if len([]rune(stripANSI(line))) > width {
				t.Errorf("width %d: line %d runes > width: %q", width, len([]rune(stripANSI(line))), line)
			}
		}
		if width < 40 && !strings.Contains(m.View(), "Ctrl+S create · Esc cancel") {
			t.Errorf("width %d: narrow footer missing:\n%s", width, m.View())
		}
	}
}

func TestPlanHelpSection(t *testing.T) {
	m := openPlanModel(t, nil)
	m, _ = send(t, m, "?")
	if !strings.Contains(m.View(), "New plan:") {
		t.Errorf("help missing New plan section:\n%s", m.View())
	}
}

func TestPlanSubmittingIgnoresCtrlS(t *testing.T) {
	m := openPlanModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		return api.Issue{}, nil
	})
	m, _ = send(t, m, "T")
	m, _ = send(t, m, "ctrl+s")
	if !m.plan.submitting {
		t.Fatal("not submitting")
	}
	m2, cmd := send(t, m, "ctrl+s")
	if m2.plan.submitting != true || cmd != nil {
		t.Fatalf("Ctrl+S while submitting: submitting=%v cmd=%v", m2.plan.submitting, cmd)
	}
}

func stripANSI(s string) string {
	out := ""
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		out += string(r)
	}
	return out
}

var _ = errors.New

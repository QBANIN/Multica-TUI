package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func extrasModel(t *testing.T) Model {
	t.Helper()
	m := detailModel(t, sampleDetail(), nil)
	m = m.WithExtras(
		func(context.Context, string) error { return nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string) error { return nil },
		func(_ context.Context, id, emoji string) (api.IssueReaction, error) {
			return api.IssueReaction{Reaction: api.Reaction{Emoji: emoji}, IssueID: id}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(_ context.Context, id, emoji string) (api.Reaction, error) {
			return api.Reaction{Emoji: emoji}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context, string) ([]api.IssueView, error) {
			return []api.IssueView{{ID: "v1", Name: "Mine", ScopeType: "all", Visibility: "private", Query: map[string]any{"status": "todo"}}}, nil
		},
		func(_ context.Context, req api.CreateIssueViewRequest) (api.IssueView, error) {
			return api.IssueView{ID: "v2", Name: req.Name}, nil
		},
		func(context.Context, string, map[string]any) (api.IssueView, error) { return api.IssueView{}, nil },
		func(context.Context, string) error { return nil },
		func(context.Context) ([]api.IssueWorkflow, error) {
			return []api.IssueWorkflow{{ID: "w1", Name: "Default", IsDefault: true, Steps: []api.WorkflowStep{{StatusKey: "todo", Handler: api.WorkflowHandler{Type: "none"}}}}}, nil
		},
		func(_ context.Context, name, desc string, steps []api.WorkflowStep) (api.IssueWorkflow, error) {
			return api.IssueWorkflow{ID: "w2", Name: name, Steps: steps}, nil
		},
		func(context.Context, string) error { return nil },
		func(_ context.Context, _, _ string, h api.WorkflowHandler, _ string) (api.IssueWorkflow, error) {
			return api.IssueWorkflow{ID: "w1", Name: "Default", Steps: []api.WorkflowStep{{StatusKey: "todo", Handler: h}}}, nil
		},
		func(context.Context, string, string) (map[string]any, error) {
			return map[string]any{"from_status": "todo", "to_status": "in_progress", "handler_type": "agent"}, nil
		},
		func(context.Context, string) ([]api.Subscriber, error) {
			return []api.Subscriber{{UserType: "member", UserID: "u1", Reason: "manual"}}, nil
		},
		func(context.Context, string) ([]api.Reaction, error) {
			return []api.Reaction{{Emoji: "👍", ActorType: "member", ActorID: "u1"}}, nil
		},
		func(context.Context, string) error { return nil },
	)
	return m
}

func TestExtrasDetailReadSubscribeReaction(t *testing.T) {
	m := extrasModel(t)
	m, cmd := send(t, m, "m")
	if cmd != nil {
		m = apply(m, cmd())
	}
	m, cmd = send(t, m, "s")
	if cmd != nil {
		m = apply(m, cmd())
	}
	m, cmd = send(t, m, "y") // first feed item is a comment
	if cmd != nil {
		m = apply(m, cmd())
	}
	if m.exNotice == "" {
		t.Fatalf("notice empty after reaction: %+v", m)
	}
}

func TestExtrasViewsAndWorkflows(t *testing.T) {
	m := extrasModel(t)
	m2, cmd := m.openExtras(exViews)
	m2 = apply(m2, cmd())
	if m2.view != viewExtras || len(m2.exViews) != 1 {
		t.Fatalf("views: view=%v n=%d err=%v", m2.view, len(m2.exViews), m2.exErr)
	}
	if !strings.Contains(m2.View(), "Mine") {
		t.Fatalf("views body:\n%s", m2.View())
	}
	m3, cmd := m.openExtras(exWorkflows)
	m3 = apply(m3, cmd())
	m3, _ = send(t, m3, "enter")
	if m3.exKind != exWorkflowDetail || len(m3.exWorkflow.Steps) != 1 {
		t.Fatalf("workflow detail: kind=%d steps=%d", m3.exKind, len(m3.exWorkflow.Steps))
	}
	m3, cmd = send(t, m3, "h")
	if cmd != nil {
		m3 = apply(m3, cmd())
	}
	if m3.exWorkflows[0].Steps[0].Handler.Type != "agent" {
		t.Fatalf("handoff handler=%+v", m3.exWorkflows[0].Steps[0].Handler)
	}
}

func TestExtrasDeliverablesAndExport(t *testing.T) {
	m := extrasModel(t)
	m.comments[0].Attachments = []api.Attachment{{ID: "a1", Filename: "report.pdf", ContentType: "application/pdf", CreatedAt: "2026-12-24T00:00:00Z"}}
	m2, _ := m.openExtras(exDeliverables)
	if ds := m2.deliverables(); len(ds) != 1 || ds[0].Name != "report.pdf" {
		t.Fatalf("deliverables=%+v", ds)
	}
	dir := t.TempDir()
	old, _ := os.Getwd()
	_ = os.Chdir(dir)
	defer func() { _ = os.Chdir(old) }()
	m3, _ := m2.exportIssuesCSV()
	if _, err := os.Stat("issues.csv"); err != nil {
		t.Fatalf("export: %v notice=%q", err, m3.notice)
	}
	_ = tea.KeyMsg{}
}

func TestExtrasEscReturnsToDetail(t *testing.T) {
	m := extrasModel(t)
	m2, cmd := m.openExtras(exViews)
	m2 = apply(m2, cmd())
	if !m2.exReturnDetail {
		t.Fatal("exReturnDetail not set from detail")
	}
	m2, cmd = send(t, m2, "esc")
	if m2.view != viewDetail || m2.currentScreen != ScreenIssueDetail {
		t.Fatalf("esc: view=%v screen=%v", m2.view, m2.currentScreen)
	}
	if cmd == nil {
		t.Fatal("esc should refetch detail")
	}
	// From list: Esc returns to list, not detail.
	m3 := extrasModel(t)
	m3.view, m3.currentScreen = viewList, ScreenIssues
	m4, _ := m3.openExtras(exViews)
	m4, _ = send(t, m4, "esc")
	if m4.view != viewList {
		t.Fatalf("esc from list: view=%v", m4.view)
	}
}

func TestExtrasHUpdatesWorkflowInPlace(t *testing.T) {
	m := extrasModel(t)
	m2, cmd := m.openExtras(exWorkflows)
	m2 = apply(m2, cmd())
	m2, _ = send(t, m2, "enter")
	m2, cmd = send(t, m2, "h")
	m2 = apply(m2, cmd())
	if len(m2.exWorkflows) != 1 || m2.exWorkflow.Steps[0].Handler.Type != "agent" {
		t.Fatalf("h: workflows=%d step=%+v", len(m2.exWorkflows), m2.exWorkflow.Steps)
	}
}

func TestExtrasViewApplyClearsAndParsesListQuery(t *testing.T) {
	m := extrasModel(t)
	m.filters.Status = map[string]bool{"done": true}
	m2, cmd := m.openExtras(exViews)
	m2 = apply(m2, cmd())
	// Fake view has status=todo (string); apply clears done, sets todo.
	m2, _ = send(t, m2, "enter")
	if m2.filters.Status["done"] || !m2.filters.Status["todo"] {
		t.Fatalf("apply filters=%v", m2.filters.Status)
	}
	if vals := queryVals([]string{"todo", "done"}); len(vals) != 2 {
		t.Fatalf("queryVals []string=%v", vals)
	}
	if vals := queryVals([]any{"todo"}); len(vals) != 1 {
		t.Fatalf("queryVals []any=%v", vals)
	}
}

func TestExtrasBodyTruncatesAtNarrowWidth(t *testing.T) {
	m := extrasModel(t)
	m2, cmd := m.openExtras(exViews)
	m2 = apply(m2, cmd())
	for _, line := range strings.Split(m2.extrasBody(40, 10), "\n") {
		if len([]rune(line)) > 40 {
			t.Fatalf("line over 40: %q", line)
		}
	}
}

func TestExtrasExportConfirmWhenExists(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	_ = os.WriteFile("issues.csv", []byte("old"), 0o644)
	m := extrasModel(t)
	m.view, m.currentScreen = viewList, ScreenIssues
	m2, _ := send(t, m, "x")
	if !m2.exExportConfirm {
		t.Fatal("expected export confirm")
	}
	m3, _ := send(t, m2, "y")
	if m3.exExportConfirm {
		t.Fatal("confirm should clear")
	}
	b, _ := os.ReadFile("issues.csv")
	if strings.Contains(string(b), "old") {
		t.Fatalf("not overwritten: %s", b)
	}
}

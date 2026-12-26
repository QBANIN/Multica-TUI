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

func exModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	var pinned []string
	m = m.WithSquadExtras(
		func(context.Context, string) (string, []byte, error) { return "team.squad", []byte("BLOB"), nil },
		func(_ context.Context, req api.ImportSquadRequest) (api.Issue, error) {
			return api.Issue{ID: "imp-1", Title: "Import squad: " + req.SquadName}, nil
		},
		func(context.Context, string) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Available: true, Name: "Q", Enabled: true, MaxConcurrency: 3, RunTimeoutMinutes: 60}, nil
		},
		func(_ context.Context, _ string, in api.QoderInput) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Name: in.Name, Enabled: true}, nil
		},
		func(_ context.Context, _ string, in api.QoderInput) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Name: in.Name, Enabled: true}, nil
		},
		func(context.Context, string, api.QoderInput) error { return nil },
		func(context.Context, string) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Enabled: false}, nil
		},
		func(context.Context, string, []string) (api.QoderConnection, error) {
			return api.QoderConnection{}, nil
		},
		func(context.Context, string, string, string) ([]map[string]any, error) {
			return []map[string]any{{"id": "e1"}}, nil
		},
		func(context.Context, string) ([]api.RuntimeLocalSkillSummary, error) {
			return []api.RuntimeLocalSkillSummary{{Key: "k1", Name: "Go", Provider: "claude", SourcePath: "/s"}}, nil
		},
		func(context.Context, string, string) (string, error) { return "completed", nil },
		func(context.Context, string) ([]api.ChatWakeup, error) { return nil, nil },
		func(context.Context) ([]api.ChatWakeup, error) {
			return []api.ChatWakeup{{ID: "w1", ChatSessionID: "c1", Title: "Wake", Kind: "check", Status: "active", NextEvalAt: "2026-12-26T10:00:00Z"}}, nil
		},
		func(_ context.Context, _, _, action string) error {
			pinned = append(pinned, action)
			return nil
		},
		func(context.Context) ([]api.ChatPinnedAgent, error) {
			return []api.ChatPinnedAgent{{AgentID: "a1", Position: 0}}, nil
		},
		func(_ context.Context, id string) error { pinned = append(pinned, "pin:"+id); return nil },
		func(_ context.Context, id string) error { pinned = append(pinned, "unpin:"+id); return nil },
		func(context.Context) ([]api.PendingChatTaskItem, error) {
			return []api.PendingChatTaskItem{{TaskID: "t1", Status: "queued", ChatSessionID: "c1"}}, nil
		},
		func(context.Context, string) error { pinned = append(pinned, "clear"); return nil },
		"ws-1",
	)
	m.wsAgents = []api.Agent{{ID: "a1", Name: "Alpha", RuntimeID: "rt-1"}, {ID: "a2", Name: "Beta", RuntimeID: "rt-2"}}
	return m
}

func exKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	m2, cmd := send(t, m, key)
	return drain(t, m2, cmd)
}

func TestExtrasQoder(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenRuntimes
	m = exKey(t, m, "q")
	if m.exView != "qoder" || !m.exQoder.Configured {
		t.Fatalf("qoder open: view=%q %+v", m.exView, m.exQoder)
	}
	if v := m.View(); !strings.Contains(v, "QODER") {
		t.Fatalf("qoder view:\n%s", v)
	}
	m = exKey(t, m, "s") // edit mode: typing, no save
	if m.exQForm[0].Value() != "Qs" {
		t.Fatalf("typing hijacked: %q", m.exQForm[0].Value())
	}
	m = exKey(t, m, "enter") // action mode
	m = exKey(t, m, "s")     // save
	if m.exQoder.Name != "Qs" || !m.exQoder.Enabled {
		t.Fatalf("qoder save: %+v", m.exQoder)
	}
}

func TestExtrasChatWakeupsPinnedPending(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenChat
	m = exKey(t, m, "w")
	if len(m.exWakeups) != 1 || len(m.exPinned) != 1 || len(m.exPending) != 1 {
		t.Fatalf("chat load: %+v %+v %+v", m.exWakeups, m.exPinned, m.exPending)
	}
	m = exKey(t, m, "c") // cancel wakeup
	if m.exNotice == "" || !strings.Contains(m.exNotice, "cancel wakeup w1") {
		t.Fatalf("cancel notice: %q", m.exNotice)
	}
	m = exKey(t, m, "a") // pinned tab
	m = exKey(t, m, "p") // unpin a1
	if !strings.Contains(m.exNotice, "unpinned") {
		t.Fatalf("unpin: %q", m.exNotice)
	}
	m = exKey(t, m, "a") // pending tab
	m = exKey(t, m, "x") // clear queue
	if !strings.Contains(m.exNotice, "cleared queue") {
		t.Fatalf("clear: %q", m.exNotice)
	}
}

func TestExtrasSkills(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenRuntimes
	m = exKey(t, m, "s")
	if len(m.exSkills) != 1 || m.exRuntimeID != "rt-1" {
		t.Fatalf("skills: %+v rt=%q", m.exSkills, m.exRuntimeID)
	}
	m = exKey(t, m, "enter")
	if !strings.Contains(m.exNotice, "Imported skill k1: completed") {
		t.Fatalf("import skill: %q", m.exNotice)
	}
}

func TestExtrasImportForm(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenSquads
	m2, cmd := m.wsOpenSquad("s1")
	m = drain(t, m2, cmd)
	m = exKey(t, m, "i")
	if m.exView != "import" {
		t.Fatalf("import view: %q", m.exView)
	}
	m = exKey(t, m, "enter")
	if !strings.Contains(m.exNotice, "imp-1") {
		t.Fatalf("import submit: %q err=%v", m.exNotice, m.exErr)
	}
}

func TestExtrasSquadExport(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenSquads
	m2, cmd := m.wsOpenSquad("s1")
	m = drain(t, m2, cmd)
	m = exKey(t, m, "E")
	if !strings.Contains(m.exNotice, "Exported to") {
		t.Fatalf("export: %q err=%v", m.exNotice, m.exErr)
	}
	_ = tea.KeyMsg{}
}

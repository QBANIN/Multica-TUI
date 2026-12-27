package tui

import (
	"context"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestIssueCoreSortPageSelectBatchMove(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m.width, m.height = 79, 24 // <80: down moves cursor, not rail
	var lastQ api.ListQuery
	m.fetchQuery = func(_ context.Context, q api.ListQuery) ([]api.Issue, error) { lastQ = q; return sampleIssues(), nil }
	m.batchDelete = func(_ context.Context, ids []string) (int, error) { return len(ids), nil }
	m.moveIssue = func(_ context.Context, id string, before, after *string) (api.Issue, error) {
		return api.Issue{ID: id, Identifier: "PRIV-1"}, nil
	}
	// s cycles sort, ] pages, Space selects, D confirms batch.
	m, cmd := send(t, m, "s")
	_ = cmd()
	if m.listSort != "updated_at" || lastQ.Sort != "updated_at" || cmd == nil {
		t.Fatalf("sort=%q q=%+v", m.listSort, lastQ)
	}
	m, cmd = send(t, m, "]")
	_ = cmd()
	if m.listOffset != 100 || lastQ.Offset != 100 {
		t.Fatalf("offset=%d q=%+v", m.listOffset, lastQ)
	}
	m, _ = send(t, m, " ")
	if !m.selected["1"] {
		t.Fatalf("selected=%v", m.selected)
	}
	m, _ = send(t, m, "D")
	if m.overlay != overlayConfirm || !m.batchPending {
		t.Fatalf("overlay=%v batch=%v", m.overlay, m.batchPending)
	}
	m, cmd = send(t, m, "y")
	if msg, ok := cmd().(batchDeletedMsg); !ok || len(msg.ids) != 1 {
		t.Fatalf("batch msg=%+v", msg)
	}
	m, _ = send(t, m, "down")
	m, _ = send(t, m, " ")   // move only on selected row
	m, cmd = send(t, m, ".") // move down: after neighbour
	if _, ok := cmd().(movedMsg); !ok {
		t.Fatalf("move msg=%T", cmd())
	}
}

func TestIssueCoreMyIssuesScopeAndCommentEdit(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m.width, m.height = 80, 24
	var lastQ api.ListQuery
	m.fetchQuery = func(_ context.Context, q api.ListQuery) ([]api.Issue, error) { lastQ = q; return sampleIssues(), nil }
	m.meID = "me-1"
	m.meFn = func(context.Context) (api.User, error) { return api.User{ID: "me-1"}, nil }
	m2, cmd := m.gotoScreen(ScreenMyIssues)
	if m2.currentScreen != ScreenMyIssues || cmd == nil {
		t.Fatalf("my-issues goto %q cmd=%v", m2.currentScreen, cmd)
	}
	m2, cmd = send(t, m2, "3")
	_ = cmd() // agents -> involves_user_id
	if m2.myScope != "agents" || lastQ.InvolvesUser != "me-1" {
		t.Fatalf("scope=%q q=%+v", m2.myScope, lastQ)
	}
	// Comment edit: detail with one comment, u loads composer, Send updates.
	m.comments = []api.Comment{{ID: "c1", Body: "old"}}
	m.detailMode, m.view, m.currentScreen = detailBrowse, viewDetail, ScreenIssueDetail
	m.updateCommentFn = func(_ context.Context, id, body string) (api.Comment, error) {
		return api.Comment{ID: id, Body: body}, nil
	}
	m, _ = send(t, m, "u")
	if m.editingComment != "c1" || m.composer.Value() != "old" {
		t.Fatalf("edit mode=%v body=%q", m.editingComment, m.composer.Value())
	}
	m.composer.SetValue("new")
	m, cmd = send(t, m, "ctrl+s")
	if msg, ok := cmd().(commentEditedMsg); !ok || msg.comment.Body != "new" {
		t.Fatalf("edited msg=%+v", msg)
	}
}

func TestIssueCoreReviewMajors(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m.width, m.height = 120, 24
	// 1: "," without selection opens config, not move.
	m.moveIssue = func(_ context.Context, id string, before, after *string) (api.Issue, error) { return api.Issue{}, nil }
	m, _ = send(t, m, ",")
	if m.view != viewConfig {
		t.Fatalf("comma without selection: view=%v", m.view)
	}
	m.view, m.currentScreen = viewList, ScreenIssues
	// 2: D -> n clears batchPending; later d -> y deletes only current.
	m.batchDelete = func(_ context.Context, ids []string) (int, error) { return len(ids), nil }
	m.selected = map[string]bool{"1": true}
	m, _ = send(t, m, "D")
	m, _ = send(t, m, "n")
	if m.batchPending {
		t.Fatal("batchPending not cleared on n")
	}
	m, _ = send(t, m, "d")
	m, _ = send(t, m, "y")
	// 3: edit error keeps composer text and mode.
	m.detailMode, m.view, m.currentScreen = detailBrowse, viewDetail, ScreenIssueDetail
	m.comments = []api.Comment{{ID: "c1", Body: "old"}}
	m.updateCommentFn = func(_ context.Context, id, body string) (api.Comment, error) {
		return api.Comment{}, context.Canceled
	}
	m, _ = send(t, m, "u")
	m.composer.SetValue("new")
	m, cmd := send(t, m, "ctrl+s")
	m2, _ := m.Update(cmd())
	m2m := m2.(Model)
	if m2m.detailMode != detailComposer || m2m.composer.Value() != "new" {
		t.Fatalf("edit error: mode=%v body=%q", m2m.detailMode, m2m.composer.Value())
	}
}

func TestPlanWithAssigneesAndSortDirDefault(t *testing.T) {
	p := newPlanState()
	p.assigneeIdx = 1
	req := p.withAssignees([]api.Assignee{{ID: "a1", Type: "agent", Label: "Bot"}})
	if req.AssigneeID == nil || *req.AssigneeID != "a1" || req.AssigneeType == nil || *req.AssigneeType != "agent" {
		t.Fatalf("assignee not sent: %+v", req)
	}
	m := loadedModel(t, sampleIssues(), nil)
	m.listSort = "updated_at"
	m, cmd := send(t, m, "S")
	_ = cmd()
	if m.listDir != "asc" {
		t.Fatalf("first S dir=%q want asc", m.listDir)
	}
}

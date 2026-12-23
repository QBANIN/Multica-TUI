package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func writeModel(t *testing.T, create CreateIssueFunc, update UpdateIssueFunc) Model {
	t.Helper()
	m := newModelWithWrite(fakeFetch(sampleIssues(), nil),
		func(context.Context, string) (Detail, error) { return sampleDetail(), nil },
		nil, create, update,
		func(context.Context) ([]api.Assignee, error) {
			return []api.Assignee{{ID: "u-1", Type: "member", Label: "Ann"}, {ID: "a-1", Type: "agent", Label: "Bot"}}, nil
		},
		"https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	return m
}

func TestCreateEmptyTitleBlocksSubmit(t *testing.T) {
	called := false
	m := writeModel(t, func(context.Context, api.CreateIssueRequest) (api.Issue, error) {
		called = true
		return api.Issue{}, nil
	}, nil)
	m, cmd := send(t, m, "n")
	if m.view != viewCreate || cmd == nil {
		t.Fatalf("n should open create form, view=%v cmd=%v", m.view, cmd)
	}
	if msg := cmd(); msg != nil {
		m = apply(m, msg)
	}
	m, cmd = send(t, m, "ctrl+s")
	if called || cmd != nil || !strings.Contains(m.View(), "Title is required.") || m.formFocus != 0 {
		t.Errorf("empty title: called=%v cmd=%v focus=%d view:\n%s", called, cmd, m.formFocus, m.View())
	}
}

func TestCreateRoundTrip(t *testing.T) {
	var got api.CreateIssueRequest
	m := writeModel(t, func(_ context.Context, req api.CreateIssueRequest) (api.Issue, error) {
		got = req
		return api.Issue{ID: "9", Identifier: "PRIV-9", Title: req.Title}, nil
	}, nil)
	m, cmd := send(t, m, "n")
	m = apply(m, cmd())
	for _, r := range "New issue" {
		m, _ = send(t, m, string(r))
	}
	m, cmd = send(t, m, "tab") // description
	m, _ = send(t, m, "tab")   // status
	m, _ = send(t, m, "down")  // in_progress
	m, cmd = send(t, m, "ctrl+s")
	if cmd == nil {
		t.Fatal("ctrl+s should create")
	}
	m = apply(m, cmd())
	if got.Title != "New issue" || got.Status != "in_progress" || got.Priority != "none" {
		t.Errorf("request = %+v", got)
	}
	if m.view != viewList || !strings.Contains(m.View(), "Created PRIV-9") {
		t.Errorf("after create view=%v:\n%s", m.view, m.View())
	}
}

func TestCreateEscDirtyDiscards(t *testing.T) {
	m := writeModel(t, nil, nil)
	m, cmd := send(t, m, "n")
	m = apply(m, cmd())
	m, _ = send(t, m, "x")
	m, _ = send(t, m, "esc")
	if m.view != viewCreate || !strings.Contains(m.View(), "Discard draft? y/n") {
		t.Fatalf("dirty Esc should ask, view=%v:\n%s", m.view, m.View())
	}
	m, _ = send(t, m, "y")
	if m.view != viewList {
		t.Errorf("y should discard to list, view=%v", m.view)
	}
}

func TestEditSavesWithOneUpdate(t *testing.T) {
	var gotID, gotStatus, gotPriority string
	var gotAssignee *string
	m := writeModel(t, nil, func(_ context.Context, id, status, priority string, aid *string, typ string) (api.Issue, error) {
		gotID, gotStatus, gotPriority, gotAssignee = id, status, priority, aid
		return api.Issue{ID: id, Identifier: "PRIV-1", Title: "First issue", Status: status, Priority: priority, AssigneeID: aid}, nil
	})
	m, _ = send(t, m, "enter")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	m, cmd := send(t, m, "e")
	m = apply(m, cmd()) // assignees
	if m.detailMode != detailEdit || !strings.Contains(m.View(), "Edit issue") {
		t.Fatalf("e should open edit, mode=%v:\n%s", m.detailMode, m.View())
	}
	m, _ = send(t, m, "down") // status -> in_review
	m, _ = send(t, m, "esc")  // cancel: no update
	if gotID != "" || m.detailMode != detailBrowse {
		t.Fatalf("Esc should cancel without update, got=%s mode=%v", gotID, m.detailMode)
	}
	m, _ = send(t, m, "e")
	m = apply(m, m.assigneesCmd()())
	m, _ = send(t, m, "down")
	m, cmd = send(t, m, "enter")
	if cmd == nil {
		t.Fatal("Enter should save")
	}
	m = apply(m, cmd())
	if gotID != "1" || gotStatus != "in_review" || gotPriority != "high" || gotAssignee == nil || *gotAssignee != "user-1" {
		t.Errorf("update = %s %s %s %v, want 1 in_review high user-1", gotID, gotStatus, gotPriority, gotAssignee)
	}
	if m.detailMode != detailBrowse || !strings.Contains(m.View(), "Saved: status in_review") {
		t.Errorf("after save mode=%v:\n%s", m.detailMode, m.View())
	}
}

func TestBannerStaleData(t *testing.T) {
	m := writeModel(t, nil, nil)
	m = apply(m, issuesLoadedMsg{err: errors.New("dial tcp: connection refused")})
	v := m.View()
	if !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "Offline — showing last-known data (updated 2026-12-23)") || !strings.Contains(v, "status: offline") {
		t.Errorf("stale banner wrong:\n%s", v)
	}
}

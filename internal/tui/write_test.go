package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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

func TestEditSavesWithOneUpdate(t *testing.T) {
	var gotID, gotStatus, gotPriority string
	var gotAssignee *string
	m := writeModel(t, nil, func(_ context.Context, id, status, priority string, aid *string, typ string) (api.Issue, error) {
		gotID, gotStatus, gotPriority, gotAssignee = id, status, priority, aid
		return api.Issue{ID: id, Identifier: "PRIV-1", Title: "First issue", Status: status, Priority: priority, AssigneeID: aid}, nil
	})
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter") // promote floating detail
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	m, cmd := send(t, m, "e")
	m = apply(m, cmd()) // assignees
	if m.detailMode != detailEdit || !strings.Contains(m.renderString(), "Edit issue") {
		t.Fatalf("e should open edit, mode=%v:\n%s", m.detailMode, m.renderString())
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
	if m.detailMode != detailBrowse || !strings.Contains(m.renderString(), "Saved: status in_review") {
		t.Errorf("after save mode=%v:\n%s", m.detailMode, m.renderString())
	}
}

func TestBannerStaleData(t *testing.T) {
	m := writeModel(t, nil, nil)
	m = apply(m, issuesLoadedMsg{err: errors.New("dial tcp: connection refused")})
	v := m.renderString()
	if !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "Offline — showing last-known data (updated 2026-12-23)") || !strings.Contains(v, "status: offline") {
		t.Errorf("stale banner wrong:\n%s", v)
	}
}

func TestBannerText(t *testing.T) {
	cases := []struct {
		err     error
		want    string
		hasData bool
		updated string
	}{
		{&api.APIError{StatusCode: 401}, "Session expired", false, ""},
		{&api.APIError{StatusCode: 401, IsTaskToken: true}, "Task token expired (mat_…", false, ""},
		{&api.APIError{StatusCode: 404}, "! Not found (404).", false, ""},
		{&api.APIError{StatusCode: 500, Message: "boom"}, "! boom (500)", false, ""},
		{errors.New("dial"), "Offline — showing last-known data (updated 2026-12-23)", true, "2026-12-23"},
		{errors.New("dial"), "Offline — no data yet", false, ""},
	}
	for _, tc := range cases {
		if got := bannerText(tc.err, tc.hasData, tc.updated); !strings.Contains(got, tc.want) {
			t.Errorf("bannerText(%v, %v) = %q, want %q", tc.err, tc.hasData, got, tc.want)
		}
	}
}

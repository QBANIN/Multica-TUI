package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestMyIssuesAndInboxLists(t *testing.T) {
	issueID := "i1"
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "https://api.multica.ai")
	m.fetchQuery = func(ctx context.Context, q api.ListQuery) ([]api.Issue, error) {
		return []api.Issue{{ID: "i1", Identifier: "PRIV-1", Title: "Mine", Status: "todo", AssigneeID: strptr("u1")}}, nil
	}
	m.meFn = func(ctx context.Context) (api.User, error) { return api.User{ID: "u1"}, nil }
	m = m.WithInbox(func(ctx context.Context) ([]api.InboxItem, error) {
		return []api.InboxItem{{ID: "n1", Type: "new_comment", IssueID: &issueID, Title: "Comment on Mine", Read: false}}, nil
	}, nil, nil, nil, nil, nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})

	m, cmd := m.gotoScreen(ScreenMyIssues)
	m = drain(t, m, cmd)
	if m.currentScreen != ScreenMyIssues {
		t.Fatalf("my issues: screen=%q", m.currentScreen)
	}
	if v := m.renderString(); !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "Mine") {
		t.Fatalf("my issues render:\n%s", v)
	}
	m = wsGo(t, m, "enter")
	if m.view != viewDetail || m.detailID != "i1" {
		t.Fatalf("enter my issue: view=%v detailID=%q", m.view, m.detailID)
	}

	m, cmd = m.gotoScreen(ScreenInbox)
	m = drain(t, m, cmd)
	if m.currentScreen != ScreenInbox || len(m.inboxItems) != 1 {
		t.Fatalf("inbox: screen=%q n=%d err=%v", m.currentScreen, len(m.inboxItems), m.inboxErr)
	}
	if v := m.renderString(); !strings.Contains(v, "Comment on Mine") {
		t.Fatalf("inbox render:\n%s", v)
	}
}

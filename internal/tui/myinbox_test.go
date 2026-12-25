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
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		func(context.Context) ([]api.Issue, error) {
			return []api.Issue{{ID: "i1", Identifier: "PRIV-1", Title: "Mine", Status: "todo", AssigneeID: strptr("u1")}}, nil
		},
		func(context.Context) ([]api.InboxItem, error) {
			return []api.InboxItem{{ID: "n1", Type: "new_comment", IssueID: &issueID, Title: "Comment on Mine", Read: false}}, nil
		},
		"https://api.multica.ai")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})

	m = wsGo(t, m, "3") // My issues
	if m.currentScreen != ScreenMyIssues || len(m.wsMyIssues) != 1 {
		t.Fatalf("my issues: screen=%q n=%d err=%v", m.currentScreen, len(m.wsMyIssues), m.wsErr)
	}
	if v := m.renderString(); !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "Mine") {
		t.Fatalf("my issues render:\n%s", v)
	}
	m = wsGo(t, m, "enter")
	if m.view != viewDetail || m.detailID != "i1" {
		t.Fatalf("enter my issue: view=%v detailID=%q", m.view, m.detailID)
	}

	m = wsGo(t, m, "4") // Inbox (detail -> back via number switch)
	if m.currentScreen != ScreenInbox || len(m.wsInbox) != 1 {
		t.Fatalf("inbox: screen=%q n=%d err=%v", m.currentScreen, len(m.wsInbox), m.wsErr)
	}
	if v := m.renderString(); !strings.Contains(v, "Comment on Mine") {
		t.Fatalf("inbox render:\n%s", v)
	}
	m = wsGo(t, m, "enter")
	if m.view != viewDetail || m.detailID != "i1" {
		t.Fatalf("enter inbox item: view=%v detailID=%q", m.view, m.detailID)
	}
}

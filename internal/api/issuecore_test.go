package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestListIssuesQueryParams(t *testing.T) {
	var got string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		w.Write([]byte(`{"issues":[]}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	if _, err := c.ListIssuesQuery(context.Background(), ListQuery{Limit: 10, Offset: 20, Sort: "updated_at", Direction: "asc", AssigneeID: "u1"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"limit=10", "offset=20", "sort=updated_at", "direction=asc", "assignee_id=u1"} {
		if !strings.Contains(got, want) {
			t.Errorf("query %q missing %q", got, want)
		}
	}
}

func TestMoveBatchQuickCommentMe(t *testing.T) {
	type req struct {
		Method, Path string
		Body         map[string]any
	}
	var got []req
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		got = append(got, req{r.Method, r.URL.Path, b})
		switch r.URL.Path {
		case "/api/me":
			w.Write([]byte(`{"id":"u1","name":"Q"}`))
		case "/api/issues/i1/move":
			w.Write([]byte(`{"id":"i1","identifier":"PRIV-1"}`))
		case "/api/issues/batch-delete":
			w.Write([]byte(`{"deleted":2}`))
		case "/api/issues/quick-create":
			w.Write([]byte(`{"task_id":"t9"}`))
		case "/api/comments/c1":
			w.Write([]byte(`{"id":"c1","body":"hi"}`))
		}
	}, config.Config{Token: "tok"})
	ctx := context.Background()
	before, after := "a", "b"
	if _, err := c.MoveIssue(ctx, "i1", &before, &after); err != nil {
		t.Fatal(err)
	}
	if n, err := c.BatchDeleteIssues(ctx, []string{"i1", "i2"}); err != nil || n != 2 {
		t.Fatalf("batch %d %v", n, err)
	}
	if id, err := c.QuickCreateIssue(ctx, QuickCreateRequest{Prompt: "fix it"}); err != nil || id != "t9" {
		t.Fatalf("quick %q %v", id, err)
	}
	if _, err := c.UpdateComment(ctx, "c1", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteComment(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	if u, err := c.GetMe(ctx); err != nil || u.ID != "u1" {
		t.Fatalf("me %+v %v", u, err)
	}
	if got[0].Body["before_id"] != "a" || got[1].Body["issue_ids"].([]any)[0] != "i1" || got[2].Body["prompt"] != "fix it" || got[3].Body["content"] != "hi" {
		t.Fatalf("bodies: %+v", got)
	}
	if got[4].Method != "DELETE" {
		t.Fatalf("delete method %s", got[4].Method)
	}
}

func TestListIssuesQueryNoWorkspace(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
	}, config.Config{Token: "tok"})
	got, err := c.ListIssuesQuery(context.Background(), ListQuery{Limit: 10, Status: "todo"})
	if err != nil || len(got) != 0 || calls != 0 {
		t.Fatalf("ListIssuesQuery() = %v, %v, calls=%d; want empty, nil, 0", got, err, calls)
	}
	// ListIssues delegates to ListIssuesQuery, so it is guarded too.
	if got, err := c.ListIssues(context.Background(), 10); err != nil || len(got) != 0 || calls != 0 {
		t.Fatalf("ListIssues() = %v, %v, calls=%d; want empty, nil, 0", got, err, calls)
	}
}

func TestListIssueViewsNoWorkspace(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
	}, config.Config{Token: "tok"})
	got, err := c.ListIssueViews(context.Background(), "my")
	if err != nil || len(got) != 0 || calls != 0 {
		t.Fatalf("ListIssueViews() = %v, %v, calls=%d; want empty, nil, 0", got, err, calls)
	}
}

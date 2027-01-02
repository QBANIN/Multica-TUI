package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestListIssuesEnvelope(t *testing.T) {
	var gotPath, gotQuery string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issues":[{"id":"1","identifier":"PRIV-1","title":"First","status":"in_progress","priority":"high","assignee_id":"u-1","updated_at":"2026-12-23T10:00:00Z"}],"total":1}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})

	issues, err := c.ListIssues(context.Background(), 0)
	if err != nil {
		t.Fatalf("ListIssues() error: %v", err)
	}
	if len(issues) != 1 || issues[0].Identifier != "PRIV-1" || issues[0].Status != "in_progress" {
		t.Errorf("issues = %+v", issues)
	}
	if issues[0].AssigneeID == nil || *issues[0].AssigneeID != "u-1" {
		t.Errorf("AssigneeID = %v, want u-1", issues[0].AssigneeID)
	}
	if gotPath != "/api/issues" || !strings.Contains(gotQuery, "limit=100") || !strings.Contains(gotQuery, "workspace_id=ws-9") {
		t.Errorf("request = %s?%s", gotPath, gotQuery)
	}
}

func TestListIssuesBareArrayAndExplicitLimit(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`[{"id":"2","identifier":"PRIV-2","title":"Bare","status":"todo"}]`))
	}))
	t.Cleanup(srv.Close)
	c, err := New(config.Config{ServerURL: srv.URL, Token: "tok", WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatal(err)
	}
	issues, err := c.ListIssues(context.Background(), 5)
	if err != nil {
		t.Fatalf("ListIssues() error: %v", err)
	}
	if len(issues) != 1 || issues[0].Title != "Bare" {
		t.Errorf("issues = %+v", issues)
	}
	if !strings.Contains(gotQuery, "limit=5") || !strings.Contains(gotQuery, "workspace_id=ws-1") {
		t.Errorf("query = %s, want limit=5 and workspace_id=ws-1", gotQuery)
	}
}

func TestListIssuesEmptyEnvelope(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"issues":null,"total":0}`))
	}, config.Config{Token: "tok"})
	issues, err := c.ListIssues(context.Background(), 100)
	if err != nil {
		t.Fatalf("ListIssues() error: %v", err)
	}
	if issues == nil || len(issues) != 0 {
		t.Errorf("issues = %#v, want empty non-nil slice", issues)
	}
}

func TestListIssuesError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	if _, err := c.ListIssues(context.Background(), 100); !IsUnauthorized(err) {
		t.Errorf("err = %v, want 401", err)
	}
}

func TestGetIssueBareAndEnvelope(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/issues/9" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"issue":{"id":"9","identifier":"PRIV-9","title":"Nine","status":"todo","description":"desc"}}`))
	}, config.Config{Token: "tok"})
	iss, err := c.GetIssue(context.Background(), "9")
	if err != nil || iss.Identifier != "PRIV-9" || iss.Description != "desc" {
		t.Errorf("GetIssue() = %+v, err %v", iss, err)
	}
	c2 := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"10","identifier":"PRIV-10","title":"Bare"}`))
	}, config.Config{Token: "tok"})
	iss, err = c2.GetIssue(context.Background(), "10")
	if err != nil || iss.Identifier != "PRIV-10" {
		t.Errorf("bare GetIssue() = %+v, err %v", iss, err)
	}
}

func TestListCommentsAndPost(t *testing.T) {
	var gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path != "/api/issues/1/comments" || !strings.Contains(r.URL.RawQuery, "limit=100") {
				t.Errorf("GET %s?%s", r.URL.Path, r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"comments":[{"id":"c1","author_id":"u-1","body":"hi","updated_at":"2026-12-23T10:00:00Z"}]}`))
		case http.MethodPost:
			b, _ := readBody(r)
			gotBody = string(b)
			_, _ = w.Write([]byte(`{"comment":{"id":"c2","author":"u-2","body":"hello"}}`))
		}
	}, config.Config{Token: "tok"})
	comments, err := c.ListComments(context.Background(), "1", 0)
	if err != nil || len(comments) != 1 || comments[0].AuthorDisplay() != "u-1" {
		t.Errorf("ListComments() = %+v, err %v", comments, err)
	}
	cm, err := c.PostComment(context.Background(), "1", "hello")
	if err != nil || cm.ID != "c2" || cm.AuthorDisplay() != "u-2" || gotBody != `{"body":"hello"}` {
		t.Errorf("PostComment() = %+v body=%s err %v", cm, gotBody, err)
	}
}

func TestCommentResolvePinRestore(t *testing.T) {
	var calls []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			_, _ = w.Write([]byte(`{"id":"c1","content":"hi","resolved_at":null,"pinned_at":null}`))
			return
		}
		switch r.URL.Path {
		case "/api/comments/c1/resolve":
			_, _ = w.Write([]byte(`{"id":"c1","content":"hi","resolved_at":"2026-12-23T10:00:00Z"}`))
		case "/api/comments/c1/pin":
			_, _ = w.Write([]byte(`{"id":"c1","content":"hi","pinned_at":"2026-12-23T10:00:00Z"}`))
		default:
			_, _ = w.Write([]byte(`{"id":"c1","content":"hi","resolved_at":null,"pinned_at":null}`))
		}
	}, config.Config{Token: "tok"})
	ctx := context.Background()
	if cm, err := c.SetCommentResolved(ctx, "c1", true); err != nil || !cm.Resolved() || cm.Body != "hi" {
		t.Fatalf("resolve = %+v %v", cm, err)
	}
	if cm, err := c.SetCommentPinned(ctx, "c1", true); err != nil || !cm.Pinned() {
		t.Fatalf("pin = %+v %v", cm, err)
	}
	if _, err := c.SetCommentResolved(ctx, "c1", false); err != nil {
		t.Fatalf("unresolve: %v", err)
	}
	if _, err := c.SetCommentPinned(ctx, "c1", false); err != nil {
		t.Fatalf("unpin: %v", err)
	}
	if cm, err := c.RestoreComment(ctx, "c1"); err != nil || cm.Resolved() || cm.Pinned() {
		t.Fatalf("restore = %+v %v", cm, err)
	}
	want := []string{
		"POST /api/comments/c1/resolve", "POST /api/comments/c1/pin",
		"DELETE /api/comments/c1/resolve", "DELETE /api/comments/c1/pin",
		"DELETE /api/comments/c1/resolve", "DELETE /api/comments/c1/pin",
	}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestListActivity(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"a1","type":"status_change","actor_id":"u-1","text":"todo -> done"}]`))
	}, config.Config{Token: "tok"})
	entries, err := c.ListActivity(context.Background(), "1", 5)
	if err != nil || len(entries) != 1 || entries[0].Text() != "todo -> done" {
		t.Errorf("ListActivity() = %+v, err %v", entries, err)
	}
}

func TestCreateAndUpdateIssue(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := readBody(r)
		gotBody = string(b)
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"issue":{"id":"9","identifier":"PRIV-9","title":"New","status":"todo","priority":"none"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"9","identifier":"PRIV-9","title":"New","status":"done","priority":"urgent"}`))
	}, config.Config{Token: "tok"})
	uid, ut := "u-1", "member"
	iss, err := c.CreateIssue(context.Background(), CreateIssueRequest{Title: "New", Status: "todo", Priority: "none", AssigneeID: &uid, AssigneeType: &ut})
	if err != nil || iss.Identifier != "PRIV-9" {
		t.Fatalf("CreateIssue() = %+v, err %v", iss, err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/issues" || !strings.Contains(gotBody, `"assignee_type":"member"`) {
		t.Errorf("create request = %s %s %s", gotMethod, gotPath, gotBody)
	}
	iss, err = c.UpdateIssue(context.Background(), "9", "done", "urgent", nil, "", nil, nil, nil)
	if err != nil || iss.Status != "done" {
		t.Fatalf("UpdateIssue() = %+v, err %v", iss, err)
	}
	if gotMethod != http.MethodPut || gotPath != "/api/issues/9" || !strings.Contains(gotBody, `"assignee_id":null`) || !strings.Contains(gotBody, `"assignee_type":null`) {
		t.Errorf("update request = %s %s %s, want PUT with null assignee", gotMethod, gotPath, gotBody)
	}
}

func TestListAssignees(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/workspaces/ws-1/members":
			_, _ = w.Write([]byte(`[{"user_id":"u-1","name":"Ann"}]`))
		case "/api/agents":
			if !strings.Contains(r.URL.RawQuery, "workspace_id=ws-1") {
				t.Errorf("agents query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"id":"a-1","name":"Bot"}]`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	got, err := c.ListAssignees(context.Background())
	if err != nil || len(got) != 2 || got[0] != (Assignee{ID: "u-1", Type: "member", Label: "Ann"}) || got[1] != (Assignee{ID: "a-1", Type: "agent", Label: "Bot"}) {
		t.Errorf("ListAssignees() = %+v, err %v", got, err)
	}
}

func TestListAssigneesPartialFailure(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/agents" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`[{"user_id":"u-1","name":"Ann"}]`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	got, err := c.ListAssignees(context.Background())
	if err == nil || len(got) != 1 || got[0].ID != "u-1" {
		t.Errorf("ListAssignees() = %+v, err %v, want partial + error", got, err)
	}
}

func TestDeleteIssue(t *testing.T) {
	var gotMethod, gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.EscapedPath()
		w.WriteHeader(http.StatusNoContent)
	}, config.Config{Token: "tok"})
	if err := c.DeleteIssue(context.Background(), "i 1"); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/api/issues/i%201" {
		t.Errorf("delete = %s %s", gotMethod, gotPath)
	}
}

func TestListAssigneesNoWorkspace(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
	}, config.Config{Token: "tok"})
	got, err := c.ListAssignees(context.Background())
	if err != nil || len(got) != 0 || calls != 0 {
		t.Fatalf("ListAssignees() = %v, %v, calls=%d; want empty, nil, 0", got, err, calls)
	}
}

func TestListIssuesNoWorkspace(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
	}, config.Config{Token: "tok"})
	got, err := c.ListIssues(context.Background(), 10)
	if err != nil || len(got) != 0 || calls != 0 {
		t.Fatalf("ListIssues() = %v, %v, calls=%d; want empty, nil, 0", got, err, calls)
	}
}

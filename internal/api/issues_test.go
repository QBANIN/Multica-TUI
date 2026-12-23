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
	c, err := New(config.Config{ServerURL: srv.URL, Token: "tok"})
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
	if !strings.Contains(gotQuery, "limit=5") || strings.Contains(gotQuery, "workspace_id") {
		t.Errorf("query = %s, want limit=5 and no workspace_id", gotQuery)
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
	}, config.Config{Token: "tok"})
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

func TestListActivity(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"a1","type":"status_change","actor_id":"u-1","text":"todo -> done"}]`))
	}, config.Config{Token: "tok"})
	entries, err := c.ListActivity(context.Background(), "1", 5)
	if err != nil || len(entries) != 1 || entries[0].Text() != "todo -> done" {
		t.Errorf("ListActivity() = %+v, err %v", entries, err)
	}
}

func TestCreateIssueBareAndEnvelope(t *testing.T) {
	var gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		b, _ := readBody(r)
		gotBody = string(b)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"issue":{"id":"9","identifier":"PRIV-9","title":"Plan","status":"todo","priority":"none"}}`))
	}, config.Config{Token: "tok"})
	iss, err := c.CreateIssue(context.Background(), CreateIssueRequest{Title: "Plan", Status: "todo", Priority: "none"})
	if err != nil || iss.Identifier != "PRIV-9" {
		t.Errorf("CreateIssue() = %+v, err %v", iss, err)
	}
	for _, want := range []string{`"title":"Plan"`, `"status":"todo"`, `"priority":"none"`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("body %s missing %s", gotBody, want)
		}
	}
	if strings.Contains(gotBody, "description") || strings.Contains(gotBody, "assignee_id") {
		t.Errorf("empty optionals should be omitted: %s", gotBody)
	}
	c2 := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"10","identifier":"PRIV-10","title":"Bare"}`))
	}, config.Config{Token: "tok"})
	if iss, err := c2.CreateIssue(context.Background(), CreateIssueRequest{Title: "Bare"}); err != nil || iss.Identifier != "PRIV-10" {
		t.Errorf("bare CreateIssue() = %+v, err %v", iss, err)
	}
}

func TestCreateIssueError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}, config.Config{Token: "tok"})
	if _, err := c.CreateIssue(context.Background(), CreateIssueRequest{Title: "X"}); !IsUnauthorized(err) {
		t.Errorf("err = %v, want 401", err)
	}
}

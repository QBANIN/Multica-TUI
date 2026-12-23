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

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func sp(s string) *string { return &s }

func TestProjectRuntimeWritesAndSearch(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects/p1":
			w.Write([]byte(`{"id":"p1","title":"Launch","status":"active","issue_count":3,"done_count":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/projects":
			w.Write([]byte(`{"id":"p2","title":"New","status":"planned"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/projects/p1":
			w.Write([]byte(`{"id":"p1","title":"Renamed","status":"active"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/projects/p1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch && r.URL.Path == "/api/runtimes/r1":
			w.Write([]byte(`{"id":"r1","name":"mac","custom_name":"Mine","status":"online"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/runtimes/r1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/issues/search"):
			if r.URL.Query().Get("q") != "launch" {
				t.Errorf("search q = %q", r.URL.Query().Get("q"))
			}
			w.Write([]byte(`{"issues":[{"id":"i1","identifier":"PRIV-1","title":"Launch"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/agents":
			w.Write([]byte(`{"id":"a1","name":"Bot","description":"d","model":"opus","runtime_id":"r1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := New(config.Config{ServerURL: srv.URL, Token: "tok", WorkspaceID: "ws1"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if p, err := c.GetProject(ctx, "p1"); err != nil || p.IssueCount != 3 || p.DoneCount != 1 {
		t.Fatalf("GetProject: %+v %v", p, err)
	}
	if p, err := c.CreateProject(ctx, CreateProjectRequest{Title: "New"}); err != nil || p.ID != "p2" {
		t.Fatalf("CreateProject: %+v %v", p, err)
	}
	if p, err := c.UpdateProject(ctx, "p1", UpdateProjectRequest{Title: sp("Renamed")}); err != nil || p.Title != "Renamed" {
		t.Fatalf("UpdateProject: %+v %v", p, err)
	}
	if err := c.DeleteProject(ctx, "p1"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if rt, err := c.UpdateRuntime(ctx, "r1", UpdateRuntimeRequest{CustomName: sp("Mine")}); err != nil || rt.DisplayName() != "Mine" {
		t.Fatalf("UpdateRuntime: %+v %v", rt, err)
	}
	if err := c.DeleteRuntime(ctx, "r1"); err != nil {
		t.Fatalf("DeleteRuntime: %v", err)
	}
	if iss, err := c.SearchIssues(ctx, "launch", 20); err != nil || len(iss) != 1 || iss[0].Issue.Identifier != "PRIV-1" {
		t.Fatalf("SearchIssues: %+v %v", iss, err)
	}
	if a, err := c.CreateAgent(ctx, CreateAgentRequest{Name: "Bot", RuntimeID: "r1", Description: "d", Model: "opus"}); err != nil || a.Model != "opus" {
		t.Fatalf("CreateAgentFull: %+v %v", a, err)
	}
	if !strings.Contains(strings.Join(seen, ","), "PATCH /api/runtimes/r1") {
		t.Fatalf("seen = %v", seen)
	}
}

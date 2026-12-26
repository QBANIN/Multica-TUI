package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestWorkspacesEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/workspaces":
			_, _ = w.Write([]byte(`[{"id":"ws-1","name":"Acme","slug":"acme","issue_prefix":"ACME"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/workspaces/ws-1":
			_, _ = w.Write([]byte(`{"id":"ws-1","name":"Acme","slug":"acme","issue_prefix":"ACME"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/workspaces/ws-1":
			_, _ = w.Write([]byte(`{"id":"ws-1","name":"Acme Renamed","slug":"acme","issue_prefix":"ACME"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/workspaces/ws-1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/workspaces/ws-1/leave":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	ws, err := c.ListWorkspaces(ctx)
	if err != nil || len(ws) != 1 || ws[0].Name != "Acme" || ws[0].IssuePrefix != "ACME" {
		t.Fatalf("ListWorkspaces = %+v err=%v", ws, err)
	}
	one, err := c.GetWorkspace(ctx, "ws-1")
	if err != nil || one.Slug != "acme" {
		t.Fatalf("GetWorkspace = %+v err=%v", one, err)
	}
	upd, err := c.UpdateWorkspace(ctx, "ws-1", UpdateWorkspaceRequest{Name: StrPtr("Acme Renamed")})
	if err != nil || upd.Name != "Acme Renamed" {
		t.Fatalf("UpdateWorkspace = %+v err=%v", upd, err)
	}
	if err := c.DeleteWorkspace(ctx, "ws-1"); err != nil {
		t.Fatalf("DeleteWorkspace err=%v", err)
	}
	if err := c.LeaveWorkspace(ctx, "ws-1"); err != nil {
		t.Fatalf("LeaveWorkspace err=%v", err)
	}
	if len(got) != 5 || got[4] != "POST /api/workspaces/ws-1/leave" {
		t.Errorf("calls = %v", got)
	}
}

func TestCreateAndListWorkspaces(t *testing.T) {
	var body []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/workspaces":
			body, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"id":"w1","name":"Acme","slug":"acme","issue_prefix":"ACME","created_at":"2026-12-25T00:00:00Z"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/workspaces":
			_, _ = w.Write([]byte(`{"workspaces":[{"id":"w1","name":"Acme","slug":"acme"}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok"})
	desc := "first"
	ws, err := c.CreateWorkspace(t.Context(), CreateWorkspaceRequest{Name: "Acme", Slug: "acme", Description: &desc})
	if err != nil || ws.ID != "w1" || ws.IssuePrefix != "ACME" {
		t.Fatalf("create: %+v err=%v", ws, err)
	}
	var sent CreateWorkspaceRequest
	if err := json.Unmarshal(body, &sent); err != nil || sent.Name != "Acme" || sent.Slug != "acme" || sent.Description == nil || *sent.Description != "first" {
		t.Fatalf("sent body: %s err=%v", body, err)
	}
	list, err := c.ListWorkspaces(t.Context())
	if err != nil || len(list) != 1 || list[0].Slug != "acme" {
		t.Fatalf("list: %+v err=%v", list, err)
	}
}

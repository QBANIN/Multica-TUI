package api

import (
	"context"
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
		case r.Method == http.MethodPut && r.URL.Path == "/api/workspaces/ws-1":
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

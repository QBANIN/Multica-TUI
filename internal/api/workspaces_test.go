package api

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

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

package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestChatSessionCRUD(t *testing.T) {
	var bodies []string
	var calls []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/chat/sessions":
			_, _ = w.Write([]byte(`{"id":"s1","agent_id":"a1","title":"Hi","status":"active"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/chat/sessions/s1":
			_, _ = w.Write([]byte(`{"id":"s1","agent_id":"a1","title":"Renamed","status":"active"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/chat/sessions/s1/pin":
			_, _ = w.Write([]byte(`{"id":"s1","pinned":true,"status":"active"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/chat/sessions/s1/archive":
			_, _ = w.Write([]byte(`{"id":"s1","status":"archived"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/chat/sessions/s1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	s, err := c.CreateChatSession(ctx, "a1", "Hi")
	if err != nil || s.ID != "s1" {
		t.Fatalf("CreateChatSession = %+v err=%v", s, err)
	}
	s, err = c.UpdateChatSession(ctx, "s1", "Renamed")
	if err != nil || s.Title != "Renamed" {
		t.Fatalf("UpdateChatSession = %+v err=%v", s, err)
	}
	s, err = c.SetChatSessionPinned(ctx, "s1", true)
	if err != nil || !s.Pinned {
		t.Fatalf("SetChatSessionPinned = %+v err=%v", s, err)
	}
	s, err = c.SetChatSessionArchived(ctx, "s1", true)
	if err != nil || s.Status != "archived" {
		t.Fatalf("SetChatSessionArchived = %+v err=%v", s, err)
	}
	if err := c.DeleteChatSession(ctx, "s1"); err != nil {
		t.Fatalf("DeleteChatSession err=%v", err)
	}
	want := []string{"POST /api/chat/sessions", "PATCH /api/chat/sessions/s1", "PATCH /api/chat/sessions/s1/pin", "PATCH /api/chat/sessions/s1/archive", "DELETE /api/chat/sessions/s1"}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v", calls)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("call %d = %s, want %s", i, calls[i], want[i])
		}
	}
	var pinBody map[string]bool
	if err := json.Unmarshal([]byte(bodies[2]), &pinBody); err != nil || !pinBody["pinned"] {
		t.Fatalf("pin body = %s err=%v", bodies[2], err)
	}
}

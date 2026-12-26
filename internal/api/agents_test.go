package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestAgentsEndpoints(t *testing.T) {
	var paths []string
	var bodies []map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			if len(b) > 0 {
				var m map[string]any
				_ = json.Unmarshal(b, &m)
				bodies = append(bodies, m)
			}
		}
		switch r.URL.Path {
		case "/api/runtimes":
			_, _ = w.Write([]byte(`[{"id":"rt-1","name":"Local","provider":"claude","status":"online"}]`))
		case "/api/agents":
			_, _ = w.Write([]byte(`{"id":"a1","name":"Alpha","runtime_id":"rt-1"}`))
		case "/api/agents/a1":
			_, _ = w.Write([]byte(`{"id":"a1","name":"Alpha2"}`))
		case "/api/agents/a1/archive", "/api/agents/a1/restore":
			_, _ = w.Write([]byte(`{"id":"a1"}`))
		case "/api/agents/a1/cancel-tasks":
			_, _ = w.Write([]byte(`{"cancelled":3}`))
		case "/api/agent-builder/sessions":
			_, _ = w.Write([]byte(`{"session_id":"s1","builder_agent_id":"b1","runtime_id":"rt-1"}`))
		default:
			http.NotFound(w, r)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})
	ctx := context.Background()

	rts, err := c.ListRuntimes(ctx)
	if err != nil || len(rts) != 1 || rts[0].Label() != "Local" {
		t.Fatalf("runtimes = %+v err=%v", rts, err)
	}
	a, err := c.CreateAgent(ctx, CreateAgentRequest{Name: "Alpha", RuntimeID: "rt-1", Template: "code-reviewer"})
	if err != nil || a.ID != "a1" {
		t.Fatalf("create = %+v err=%v", a, err)
	}
	if bodies[0]["template"] != "code-reviewer" || bodies[0]["runtime_id"] != "rt-1" {
		t.Fatalf("create body = %v", bodies[0])
	}
	if _, err := c.UpdateAgent(ctx, "a1", UpdateAgentRequest{Name: StrPtr("Alpha2")}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := c.ArchiveAgent(ctx, "a1"); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, err := c.RestoreAgent(ctx, "a1"); err != nil {
		t.Fatalf("restore: %v", err)
	}
	cancelled, err := c.CancelAgentTasks(ctx, "a1")
	if err != nil || cancelled.Cancelled != 3 {
		t.Fatalf("cancel = %+v err=%v", cancelled, err)
	}
	sess, err := c.CreateAgentBuilderSession(ctx, "rt-1", "")
	if err != nil || sess.SessionID != "s1" || sess.BuilderAgentID != "b1" {
		t.Fatalf("builder = %+v err=%v", sess, err)
	}
	joined := strings.Join(paths, "\n")
	for _, want := range []string{"POST /api/agents", "PUT /api/agents/a1", "POST /api/agents/a1/archive", "POST /api/agents/a1/restore", "POST /api/agents/a1/cancel-tasks", "POST /api/agent-builder/sessions", "GET /api/runtimes"} {
		if !strings.Contains(joined, want) {
			t.Errorf("paths missing %q:\n%s", want, joined)
		}
	}
	ag := Agent{ArchivedAt: StrPtr("2026-01-01T00:00:00Z")}
	if !ag.Archived() || (Agent{}).Archived() {
		t.Error("Archived() wrong")
	}
}

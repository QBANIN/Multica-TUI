package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestWorkspaceEndpoints(t *testing.T) {
	var paths []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/agents":
			_, _ = w.Write([]byte(`{"agents":[{"id":"a1","name":"Alpha","status":"idle","runtime_availability":"online","runtime_id":"rt-1","model":"claude","created_at":"2026-12-01T00:00:00Z"}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/agents/") && strings.HasSuffix(r.URL.Path, "/tasks"):
			_, _ = w.Write([]byte(`[{"id":"r1","agent_id":"a1","status":"running","started_at":"2026-12-23T10:00:00Z"}]`))
		case r.URL.Path == "/api/squads":
			_, _ = w.Write([]byte(`{"squads":[{"id":"s1","name":"Squad","leader_id":"a1","member_count":2,"updated_at":"2026-12-22T00:00:00Z"}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/squads/") && strings.HasSuffix(r.URL.Path, "/members"):
			_, _ = w.Write([]byte(`[{"id":"m1","member_type":"agent","member_id":"a1","role":"lead"}]`))
		case r.URL.Path == "/api/agent-task-snapshot":
			_, _ = w.Write([]byte(`{"tasks":[{"id":"r1","agent_id":"a1","issue_id":"i1","issue_identifier":"PRIV-1","status":"failed","failure_reason":"boom"}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/tasks/") && strings.HasSuffix(r.URL.Path, "/messages"):
			_, _ = w.Write([]byte(`[{"seq":1,"type":"log","content":"hi"}]`))
		case r.URL.Path == "/api/chat/sessions":
			_, _ = w.Write([]byte(`{"sessions":[{"id":"c1","title":"Run chat","agent_id":"a1","status":"active","updated_at":"2026-12-23T10:00:00Z"}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/chat/sessions/") && strings.HasSuffix(r.URL.Path, "/messages") && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[{"id":"m1","role":"user","content":"hi","created_at":"2026-12-23T09:00:00Z"}]`))
		case strings.HasPrefix(r.URL.Path, "/api/chat/sessions/") && strings.HasSuffix(r.URL.Path, "/messages"):
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"m2"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})

	ctx := context.Background()
	agents, err := c.ListAgents(ctx)
	if err != nil || len(agents) != 1 || agents[0].RuntimeAvailability != "online" || agents[0].Model != "claude" {
		t.Fatalf("agents = %+v err=%v", agents, err)
	}
	runs, err := c.ListAgentRuns(ctx, "a1", 50)
	if err != nil || len(runs) != 1 || runs[0].Status != "running" {
		t.Fatalf("agent runs = %+v err=%v", runs, err)
	}
	squads, err := c.ListSquads(ctx)
	if err != nil || len(squads) != 1 || squads[0].LeaderID != "a1" {
		t.Fatalf("squads = %+v err=%v", squads, err)
	}
	members, err := c.ListSquadMembers(ctx, "s1")
	if err != nil || len(members) != 1 || members[0].Role != "lead" {
		t.Fatalf("members = %+v err=%v", members, err)
	}
	all, err := c.ListRuns(ctx)
	if err != nil || len(all) != 1 || all[0].FailureReason != "boom" {
		t.Fatalf("runs = %+v err=%v", all, err)
	}
	msgs, err := c.ListRunMessages(ctx, "r1")
	if err != nil || len(msgs) != 1 || msgs[0].Seq != 1 {
		t.Fatalf("run messages = %+v err=%v", msgs, err)
	}
	sessions, err := c.ListChatSessions(ctx)
	if err != nil || len(sessions) != 1 || sessions[0].Status != "active" {
		t.Fatalf("sessions = %+v err=%v", sessions, err)
	}
	cmsgs, err := c.ListChatMessages(ctx, "c1")
	if err != nil || len(cmsgs) != 1 || cmsgs[0].Content != "hi" {
		t.Fatalf("chat messages = %+v err=%v", cmsgs, err)
	}
	if err := c.SendChatMessage(ctx, "c1", "hello"); err != nil {
		t.Fatalf("send: %v", err)
	}
	joined := strings.Join(paths, "\n")
	for _, want := range []string{"/api/agents?include_archived=true&workspace_id=ws-9", "/api/agents/a1/tasks?limit=50", "/api/squads?workspace_id=ws-9", "/api/squads/s1/members", "/api/agent-task-snapshot", "/api/tasks/r1/messages", "/api/chat/sessions?status=all", "/api/chat/sessions/c1/messages"} {
		if !strings.Contains(joined, want) {
			t.Errorf("paths missing %q:\n%s", want, joined)
		}
	}
}

// PRIV-228: regenerate quick actions, create session (restart), decode
// quick_actions on messages.
func TestChatQuickActionsAndCreate(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/chat/sessions/c1/quick-actions/regenerate":
			b, _ := readBody(r)
			bodies = append(bodies, string(b))
			w.WriteHeader(http.StatusAccepted)
		case r.URL.Path == "/api/chat/sessions" && r.Method == http.MethodPost:
			b, _ := readBody(r)
			bodies = append(bodies, string(b))
			_, _ = w.Write([]byte(`{"id":"c2","agent_id":"a1","status":"active"}`))
		case strings.HasSuffix(r.URL.Path, "/messages"):
			_, _ = w.Write([]byte(`[{"id":"m1","role":"assistant","content":"done","quick_actions":[{"label":"Next","prompt":"do next","primary":true}]}]`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})

	ctx := context.Background()
	if err := c.RegenerateChatQuickActions(ctx, "c1", "m1"); err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	s, err := c.CreateChatSession(ctx, "a1", "")
	if err != nil || s.ID != "c2" {
		t.Fatalf("create = %+v err=%v", s, err)
	}
	msgs, err := c.ListChatMessages(ctx, "c1")
	if err != nil || len(msgs) != 1 || len(msgs[0].QuickActions) != 1 || msgs[0].QuickActions[0].Prompt != "do next" {
		t.Fatalf("messages = %+v err=%v", msgs, err)
	}
	for _, want := range []string{`"message_id":"m1"`, `"agent_id":"a1"`} {
		if !strings.Contains(strings.Join(bodies, " "), want) {
			t.Errorf("bodies missing %s: %v", want, bodies)
		}
	}
}

// TestNoWorkspaceSkipsAgentsAndSquads: with no workspace_id the
// upstream /api/agents and /api/squads endpoints 400, so ListAgents
// and ListSquads must issue no request at all (PRIV-350).
func TestNoWorkspaceSkipsAgentsAndSquads(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	}, config.Config{Token: "tok"})
	ctx := context.Background()
	agents, err := c.ListAgents(ctx)
	if err != nil || len(agents) != 0 {
		t.Fatalf("ListAgents() = %v, %v; want empty, nil", agents, err)
	}
	squads, err := c.ListSquads(ctx)
	if err != nil || len(squads) != 0 {
		t.Fatalf("ListSquads() = %v, %v; want empty, nil", squads, err)
	}
	if calls != 0 {
		t.Fatalf("HTTP calls = %d, want 0", calls)
	}
}

func TestNoWorkspaceAssigneesSkipsAgents(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	}, config.Config{Token: "tok"})
	got, err := c.ListAssignees(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("ListAssignees() = %v, %v; want empty, nil", got, err)
	}
	if calls != 0 {
		t.Fatalf("HTTP calls = %d, want 0", calls)
	}
}

// ListRuns/ListChatSessions resolve workspace from the header, so
// with none set they must also issue no request (PRIV-350: the
// snapshot 400 was reported as "agents: 400 …" after ListAgents
// was already guarded).
func TestNoWorkspaceSkipsRunsAndChatSessions(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	}, config.Config{Token: "tok"})
	ctx := context.Background()
	if runs, err := c.ListRuns(ctx); err != nil || len(runs) != 0 {
		t.Fatalf("ListRuns() = %v, %v; want empty, nil", runs, err)
	}
	if sessions, err := c.ListChatSessions(ctx); err != nil || len(sessions) != 0 {
		t.Fatalf("ListChatSessions() = %v, %v; want empty, nil", sessions, err)
	}
	if calls != 0 {
		t.Fatalf("HTTP calls = %d, want 0", calls)
	}
}

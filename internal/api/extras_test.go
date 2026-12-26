package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestExtrasEndpoints(t *testing.T) {
	var got []string
	var lastBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			b, _ := readBody(r)
			lastBody = string(b)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/squads/s1/export-preview":
			_, _ = w.Write([]byte(`{"squad":{"id":"s1","name":"S"},"members":[{"agent_id":"a1","name":"A","role":"leader"}],"skills":[]}`))
		case "/api/squads/s1/export":
			w.Header().Set("Content-Disposition", `attachment; filename="team.squad"`)
			_, _ = w.Write([]byte("BLOB"))
		case "/api/workspaces/ws-1/qoder":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"configured":true,"available":true,"name":"Q","enabled":true,"max_concurrency":3,"run_timeout_minutes":60}`))
			} else if r.Method == http.MethodPut {
				_, _ = w.Write([]byte(`{"configured":true,"available":true,"name":"Q2","enabled":true}`))
			} else {
				_, _ = w.Write([]byte(`{"configured":false}`))
			}
		case "/api/workspaces/ws-1/qoder/resume":
			_, _ = w.Write([]byte(`{"configured":true,"enabled":true}`))
		case "/api/workspaces/ws-1/qoder/check":
		case "/api/workspaces/ws-1/qoder/stop":
			_, _ = w.Write([]byte(`{"configured":true,"enabled":false}`))
		case "/api/workspaces/ws-1/qoder/environments":
			_, _ = w.Write([]byte(`[{"id":"e1"}]`))
		case "/api/workspaces/ws-1/qoder/agents":
			_, _ = w.Write([]byte(`[{"id":"qa1"}]`))
		case "/api/runtimes/rt1/local-skills":
			_, _ = w.Write([]byte(`{"id":"req1","runtime_id":"rt1","status":"pending","supported":true}`))
		case "/api/runtimes/rt1/local-skills/req1":
			_, _ = w.Write([]byte(`{"id":"req1","runtime_id":"rt1","status":"completed","supported":true,"skills":[{"key":"k1","name":"Go","source_path":"/s","provider":"claude","file_count":2}]}`))
		case "/api/runtimes/rt1/local-skills/import":
			_, _ = w.Write([]byte(`{"id":"imp1","runtime_id":"rt1","skill_key":"k1","status":"pending"}`))
		case "/api/runtimes/rt1/local-skills/import/imp1":
			_, _ = w.Write([]byte(`{"id":"imp1","runtime_id":"rt1","skill_key":"k1","status":"completed"}`))
		case "/api/chat/pinned-agents":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`[{"agent_id":"a1","position":0}]`))
			} else {
				_, _ = w.Write([]byte(`{"agent_id":"a2","position":1}`))
			}
		case "/api/chat/pinned-agents/a1":
			w.WriteHeader(http.StatusNoContent)
		case "/api/chat/sessions/cs1/wakeups":
			_, _ = w.Write([]byte(`[{"id":"w1","chat_session_id":"cs1","title":"T","kind":"check","status":"active","next_eval_at":"2026-12-26T10:00:00Z"}]`))
		case "/api/chat/my-wakeups":
			_, _ = w.Write([]byte(`[]`))
		case "/api/chat/pending-tasks":
			_, _ = w.Write([]byte(`{"tasks":[{"task_id":"t1","status":"queued","chat_session_id":"cs1"}]}`))
		case "/api/chat/pending-tasks/has-any":
			_, _ = w.Write([]byte(`{"has_pending":true}`))
		case "/api/chat/sessions/cs1/pending-task":
			_, _ = w.Write([]byte(`{"task_id":"t1","status":"queued"}`))
		case "/api/chat/sessions/cs1/queued-tasks":
			w.WriteHeader(http.StatusNoContent)
		default:
			if r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/wakeups/") {
				return
			}
			if strings.HasSuffix(r.URL.Path, "/cancel") || strings.HasSuffix(r.URL.Path, "/restore") || strings.HasSuffix(r.URL.Path, "/retry") || strings.HasSuffix(r.URL.Path, "/fire") {
				return
			}
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	p, err := c.GetSquadExportPreview(ctx, "s1")
	if err != nil || p.Squad.Name != "S" || len(p.Members) != 1 {
		t.Fatalf("preview: %+v %v", p, err)
	}
	name, blob, err := c.ExportSquad(ctx, "s1", nil)
	if err != nil || name != "team.squad" || string(blob) != "BLOB" {
		t.Fatalf("export: %q %q %v", name, blob, err)
	}
	q, err := c.GetQoderConnection(ctx, "ws-1")
	if err != nil || !q.Configured || !q.Enabled {
		t.Fatalf("qoder get: %+v %v", q, err)
	}
	q, err = c.SaveQoderConnection(ctx, "ws-1", QoderInput{Name: "Q2", BaseURL: "https://api.qoder.com/api/v1/cloud", MaxConcurrency: 3, RunTimeoutMinutes: 60})
	if err != nil || q.Name != "Q2" {
		t.Fatalf("qoder save: %+v %v", q, err)
	}
	if _, err := c.ResumeQoderConnection(ctx, "ws-1", QoderInput{Name: "Q2"}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if err := c.CheckQoderConnection(ctx, "ws-1", QoderInput{Name: "Q2"}); err != nil {
		t.Fatalf("check: %v", err)
	}
	if q, err := c.StopQoderConnection(ctx, "ws-1"); err != nil || q.Enabled {
		t.Fatalf("stop: %+v %v", q, err)
	}
	if _, err := c.DisconnectQoderConnection(ctx, "ws-1", []string{"qa1"}); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if _, err := c.ListQoderEnvironments(ctx, "ws-1", "tok", "https://x"); err != nil {
		t.Fatalf("envs: %v", err)
	}
	if _, err := c.ListQoderAgents(ctx, "ws-1"); err != nil {
		t.Fatalf("qoder agents: %v", err)
	}

	r, err := c.InitiateListLocalSkills(ctx, "rt1")
	if err != nil || r.ID != "req1" {
		t.Fatalf("initiate list: %+v %v", r, err)
	}
	r, err = c.GetListLocalSkillsResult(ctx, "rt1", "req1")
	if err != nil || len(r.Skills) != 1 || r.Skills[0].Key != "k1" {
		t.Fatalf("list result: %+v %v", r, err)
	}
	imp, err := c.InitiateImportLocalSkill(ctx, "rt1", ImportLocalSkillRequest{SkillKey: "k1", Action: "overwrite"})
	if err != nil || imp.ID != "imp1" {
		t.Fatalf("initiate import: %+v %v", imp, err)
	}
	imp, err = c.GetImportLocalSkillResult(ctx, "rt1", "imp1")
	if err != nil || imp.Status != "completed" {
		t.Fatalf("import result: %+v %v", imp, err)
	}

	pins, err := c.ListChatPinnedAgents(ctx)
	if err != nil || len(pins) != 1 || pins[0].AgentID != "a1" {
		t.Fatalf("pinned: %+v %v", pins, err)
	}
	if _, err := c.PinChatAgent(ctx, "a2"); err != nil {
		t.Fatalf("pin: %v", err)
	}
	if err := c.UnpinChatAgent(ctx, "a1"); err != nil {
		t.Fatalf("unpin: %v", err)
	}

	wk, err := c.ListChatSessionWakeups(ctx, "cs1")
	if err != nil || len(wk) != 1 || wk[0].ID != "w1" {
		t.Fatalf("wakeups: %+v %v", wk, err)
	}
	if _, err := c.ListMyChatWakeups(ctx); err != nil {
		t.Fatalf("my wakeups: %v", err)
	}
	iv := 900
	if err := c.RescheduleChatWakeup(ctx, "cs1", "w1", ChatWakeupTiming{IntervalSeconds: &iv}); err != nil {
		t.Fatalf("reschedule: %v", err)
	}
	for _, f := range []func() error{
		func() error { return c.CancelChatWakeup(ctx, "cs1", "w1") },
		func() error { return c.RestoreChatWakeup(ctx, "cs1", "w1") },
		func() error { return c.RetryChatWakeup(ctx, "cs1", "w1") },
		func() error { return c.FireChatWakeup(ctx, "cs1", "w1") },
	} {
		if err := f(); err != nil {
			t.Fatalf("wakeup action: %v", err)
		}
	}
	pt, err := c.ListPendingChatTasks(ctx)
	if err != nil || len(pt.Tasks) != 1 || pt.Tasks[0].TaskID != "t1" {
		t.Fatalf("pending: %+v %v", pt, err)
	}
	has, err := c.HasAnyPendingChatTasks(ctx)
	if err != nil || !has {
		t.Fatalf("has-any: %v %v", has, err)
	}
	if _, err := c.GetPendingChatTask(ctx, "cs1"); err != nil {
		t.Fatalf("pending task: %v", err)
	}
	if err := c.ClearQueuedChatTasks(ctx, "cs1"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	_ = lastBody
	if len(got) < 25 {
		t.Fatalf("too few calls: %v", got)
	}
}

func TestImportSquadGitHub(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/issues" {
			b, _ := readBody(r)
			bodies = append(bodies, string(b))
			_, _ = w.Write([]byte(`{"id":"i1","title":"Import squad: Team"}`))
			return
		}
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	iss, err := c.ImportSquad(context.Background(), ImportSquadRequest{GitHubURL: "https://github.com/x/y", SquadName: "Team", AssigneeID: "a1"})
	if err != nil || iss.ID != "i1" {
		t.Fatalf("import: %+v %v", iss, err)
	}
	if len(bodies) != 1 || !strings.Contains(bodies[0], `"attachment_ids"`) == false && !strings.Contains(bodies[0], "Import squad: Team") {
		t.Fatalf("body: %s", bodies)
	}
	if !strings.Contains(bodies[0], "Import squad: Team") || !strings.Contains(bodies[0], "github.com/x/y") {
		t.Fatalf("body: %s", bodies)
	}
}

func TestImportSquadLocal(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "team.squad")
	if err := os.WriteFile(f, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	var uploads, issues int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/upload-file":
			uploads++
			_, _ = w.Write([]byte(`{"id":"att1","filename":"team.squad"}`))
		case "/api/issues":
			issues++
			b, _ := readBody(r)
			if !strings.Contains(string(b), "att1") {
				t.Errorf("issue missing attachment id: %s", b)
			}
			_, _ = w.Write([]byte(`{"id":"i2"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	if _, err := c.ImportSquad(context.Background(), ImportSquadRequest{FilePath: f, AssigneeID: "a1"}); err != nil {
		t.Fatalf("import local: %v", err)
	}
	if uploads != 1 || issues != 1 {
		t.Fatalf("uploads=%d issues=%d", uploads, issues)
	}
}

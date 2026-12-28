package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestRuntimesEndpoints(t *testing.T) {
	var got []string
	var patchBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/runtimes":
			_, _ = w.Write([]byte(`[{"id":"r1","name":"mac","provider":"claude","status":"online","runtime_mode":"local","visibility":"private"}]`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/runtimes/r1":
			b := make([]byte, 1024)
			n, _ := r.Body.Read(b)
			patchBody = string(b[:n])
			_, _ = w.Write([]byte(`{"id":"r1","name":"mac","custom_name":"My Mac","visibility":"public","max_concurrent_tasks":4}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/runtimes/r1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/unbind-agents-and-delete"):
			_, _ = w.Write([]byte(`{"status":"deleted","agents_unbound":2,"tasks_cancelled":3}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/usage/by-agent"):
			_, _ = w.Write([]byte(`[{"agent_id":"a1","input_tokens":5,"output_tokens":7,"task_count":1}]`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/usage"):
			_, _ = w.Write([]byte(`[{"date":"2026-12-25","provider":"claude","model":"opus","input_tokens":10,"output_tokens":20,"cache_read_tokens":3}]`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/rate-limits"):
			_, _ = w.Write([]byte(`{"rate_limits":{"plan_type":"pro","status":"allowed","observed_at":"2026-12-25T00:00:00Z","windows":[{"kind":"session","used_percent":42,"window_minutes":300,"status":"allowed"}]}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	rs, err := c.ListRuntimes(ctx)
	if err != nil || len(rs) != 1 || rs[0].DisplayName() != "mac" || !rs[0].Online() {
		t.Fatalf("ListRuntimes = %+v err=%v", rs, err)
	}
	if !strings.Contains(got[0], "workspace_id=ws-1") {
		t.Errorf("ListRuntimes query: %v", got)
	}
	r, err := c.GetRuntime(ctx, "r1")
	if err != nil || r.ID != "r1" {
		t.Fatalf("GetRuntime = %+v err=%v", r, err)
	}
	if _, err := c.GetRuntime(ctx, "nope"); err == nil {
		t.Error("GetRuntime missing id should error")
	}
	max4 := 4
	upd, err := c.UpdateRuntime(ctx, "r1", UpdateRuntimeRequest{CustomName: StrPtr("My Mac"), Visibility: StrPtr("public"), MaxConcurrentTask: &max4})
	if err != nil || upd.DisplayName() != "My Mac" {
		t.Fatalf("UpdateRuntime = %+v err=%v", upd, err)
	}
	if !strings.Contains(patchBody, `"custom_name":"My Mac"`) || !strings.Contains(patchBody, `"max_concurrent_tasks":4`) {
		t.Errorf("patch body = %s", patchBody)
	}
	_, err = c.UpdateRuntime(ctx, "r1", UpdateRuntimeRequest{ClearMaxConcurrent: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(patchBody, `"max_concurrent_tasks":null`) {
		t.Errorf("clear patch body = %s", patchBody)
	}
	if err := c.DeleteRuntime(ctx, "r1"); err != nil {
		t.Fatalf("DeleteRuntime err=%v", err)
	}
	res, err := c.UnbindAgentsAndDeleteRuntime(ctx, "r1", []string{"a1", "a2"})
	if err != nil || res.AgentsUnbound != 2 || res.TasksCancelled != 3 {
		t.Fatalf("Unbind = %+v err=%v", res, err)
	}
	u, err := c.GetRuntimeUsage(ctx, "r1", 30)
	if err != nil || len(u) != 1 || u[0].InputTokens != 10 {
		t.Fatalf("Usage = %+v err=%v", u, err)
	}
	byA, err := c.GetRuntimeUsageByAgent(ctx, "r1", 30)
	if err != nil || len(byA) != 1 || byA[0].TaskCount != 1 {
		t.Fatalf("UsageByAgent = %+v err=%v", byA, err)
	}
	rl, err := c.GetRuntimeRateLimits(ctx, "r1")
	if err != nil || rl == nil || rl.PlanType != "pro" || len(rl.Windows) != 1 || rl.Windows[0].UsedPercent == nil || *rl.Windows[0].UsedPercent != 42 {
		t.Fatalf("RateLimits = %+v err=%v", rl, err)
	}
}

func TestActiveAgentsConflict(t *testing.T) {
	err := &APIError{StatusCode: 409, Body: `{"code":"runtime_has_active_agents","active_agents":[{"id":"a1","name":"Alpha"},{"id":"a2","name":"Beta"}]}`}
	code, ids, names, ok := ActiveAgentsConflict(err)
	if !ok || code != "runtime_has_active_agents" || len(ids) != 2 || names[1] != "Beta" {
		t.Fatalf("conflict = %q %v %v %v", code, ids, names, ok)
	}
	if _, _, _, ok := ActiveAgentsConflict(&APIError{StatusCode: 500, Body: `{}`}); ok {
		t.Error("500 should not be conflict")
	}
	if _, _, _, ok := ActiveAgentsConflict(&APIError{StatusCode: 409, Body: `{"code":"other"}`}); ok {
		t.Error("other code should not be conflict")
	}
}

func TestRuntimeProfilesEndpoints(t *testing.T) {
	var postBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/workspaces/ws-1/runtime-profiles":
			_, _ = w.Write([]byte(`{"runtime_profiles":[{"id":"p1","display_name":"Dev","protocol_family":"claude","command_name":"claude","fixed_args":["--fast"],"visibility":"workspace","enabled":true}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/workspaces/ws-1/runtime-profiles":
			b := make([]byte, 1024)
			n, _ := r.Body.Read(b)
			postBody = string(b[:n])
			_, _ = w.Write([]byte(`{"id":"p2","display_name":"New","command_name":"codex","enabled":true}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/workspaces/ws-1/runtime-profiles/p1":
			_, _ = w.Write([]byte(`{"id":"p1","display_name":"Dev2","command_name":"claude","enabled":false}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/workspaces/ws-1/runtime-profiles/p1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	ps, err := c.ListRuntimeProfiles(ctx)
	if err != nil || len(ps) != 1 || ps[0].DisplayName != "Dev" || ps[0].Type() != "claude" || ps[0].CommandLine() != "claude --fast" {
		t.Fatalf("ListRuntimeProfiles = %+v err=%v", ps, err)
	}
	en := true
	created, err := c.CreateRuntimeProfile(ctx, CreateRuntimeProfileRequest{DisplayName: "New", CommandName: "codex", Enabled: &en})
	if err != nil || created.ID != "p2" || !strings.Contains(postBody, `"display_name":"New"`) || !strings.Contains(postBody, `"enabled":true`) {
		t.Fatalf("Create = %+v err=%v body=%s", created, err, postBody)
	}
	name := "Dev2"
	upd, err := c.UpdateRuntimeProfile(ctx, "p1", UpdateRuntimeProfileRequest{DisplayName: &name, Enabled: apiBoolPtr(false)})
	if err != nil || upd.DisplayName != "Dev2" {
		t.Fatalf("Update = %+v err=%v", upd, err)
	}
	if err := c.DeleteRuntimeProfile(ctx, "p1"); err != nil {
		t.Fatalf("Delete err=%v", err)
	}
	ticks := 25_000_000_000
	if (RuntimeUsage{CostUSDTicks: &ticks}).CostUSD() != 2.5 {
		t.Error("CostUSD ticks conversion")
	}
}
func apiBoolPtr(b bool) *bool { return &b }

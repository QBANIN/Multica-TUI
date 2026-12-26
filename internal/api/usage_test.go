package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestUsageEndpoints(t *testing.T) {
	var paths []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/dashboard/usage/daily":
			_, _ = w.Write([]byte(`[{"date":"2026-12-25","provider":"claude","model":"opus","input_tokens":10,"output_tokens":20,"cache_read_tokens":1,"cache_write_tokens":2,"cost_usd_ticks":15000000000,"task_count":3}]`))
		case "/api/dashboard/usage/by-agent":
			_, _ = w.Write([]byte(`[{"agent_id":"a1","provider":"claude","model":"opus","input_tokens":5,"task_count":1}]`))
		case "/api/dashboard/usage/by-squad":
			_, _ = w.Write([]byte(`[{"agent_id":"a1","squad_id":"s1","input_tokens":5,"task_count":1}]`))
		case "/api/workspaces/ws-1/storage-usage":
			_, _ = w.Write([]byte(`{"action":"enforce","used_bytes":2048,"limit_bytes":4096,"reached":false}`))
		case "/api/workspaces/ws-1/app-call-usage":
			_, _ = w.Write([]byte(`{"action":"observe","used":3,"limit":10,"reached":false,"reset_at":"2027-01-01T00:00:00Z","members":[{"user_id":"u1","calls":2}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})

	daily, byAgent, bySquad, storage, appCalls, err := c.UsageAll(context.Background(), 7)
	if err != nil {
		t.Fatalf("UsageAll() error: %v", err)
	}
	if len(daily) != 1 || daily[0].InputTokens != 10 || daily[0].CostUSDTicks == nil || *daily[0].CostUSDTicks != 15000000000 {
		t.Errorf("daily = %+v", daily)
	}
	if len(byAgent) != 1 || byAgent[0].AgentID != "a1" {
		t.Errorf("byAgent = %+v", byAgent)
	}
	if len(bySquad) != 1 || bySquad[0].SquadID != "s1" {
		t.Errorf("bySquad = %+v", bySquad)
	}
	if storage.UsedBytes == nil || *storage.UsedBytes != 2048 || storage.Action != "enforce" {
		t.Errorf("storage = %+v", storage)
	}
	if appCalls.Used == nil || *appCalls.Used != 3 || len(appCalls.Members) != 1 || appCalls.Members[0].Calls != 2 {
		t.Errorf("appCalls = %+v", appCalls)
	}
	want := []string{
		"/api/dashboard/usage/daily?days=7",
		"/api/dashboard/usage/by-agent?days=7",
		"/api/dashboard/usage/by-squad?days=7",
		"/api/workspaces/ws-1/storage-usage?",
		"/api/workspaces/ws-1/app-call-usage?",
	}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("path[%d] = %q, want %q", i, paths[i], want[i])
		}
	}
}

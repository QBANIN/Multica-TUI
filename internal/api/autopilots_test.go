package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestAutopilotEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/autopilots":
			_, _ = w.Write([]byte(`{"autopilots":[{"id":"a1","title":"Nightly","status":"active","assignee_id":"ag1","execution_mode":"create_issue","trigger_kinds":["webhook"]}],"total":1}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/autopilots/a1":
			_, _ = w.Write([]byte(`{"autopilot":{"id":"a1","title":"Nightly","status":"active","assignee_id":"ag1","execution_mode":"create_issue","subscribers":[{"user_type":"member","user_id":"u1","created_at":"2026-12-25T00:00:00Z"}]},"triggers":[{"id":"t1","kind":"webhook","enabled":true,"webhook_url":"https://x/hook"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/autopilots":
			_, _ = w.Write([]byte(`{"id":"a2","title":"New","status":"active"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/autopilots/a1":
			_, _ = w.Write([]byte(`{"id":"a1","title":"Renamed","status":"paused"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/autopilots/a1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/autopilots/a1/triggers":
			_, _ = w.Write([]byte(`{"id":"t2","kind":"webhook","enabled":true}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/autopilots/a1/triggers/t1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/autopilots/a1/runs":
			_, _ = w.Write([]byte(`{"runs":[{"id":"r1","autopilot_id":"a1","source":"webhook","status":"completed","triggered_at":"2026-12-25T00:00:00Z"}],"total":1}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/autopilots/a1/deliveries":
			_, _ = w.Write([]byte(`{"deliveries":[{"id":"d1","autopilot_id":"a1","trigger_id":"t1","provider":"github","event":"push","status":"dispatched","received_at":"2026-12-25T00:00:00Z","last_attempt_at":"2026-12-25T00:00:00Z","created_at":"2026-12-25T00:00:00Z"}],"total":1}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/autopilots/a1/runs/r1":
			_, _ = w.Write([]byte(`{"id":"r1","autopilot_id":"a1","source":"webhook","status":"completed"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/autopilots/a1/trigger":
			_, _ = w.Write([]byte(`{"id":"r2","autopilot_id":"a1","source":"manual","status":"running"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/system-wakeups":
			_, _ = w.Write([]byte(`[{"rule":"child_done","enabled":true,"instruction":"","builtin_instruction":"go","customized":2}]`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	list, err := c.ListAutopilots(ctx, "active")
	if err != nil || len(list) != 1 || list[0].Title != "Nightly" || list[0].TriggerKinds[0] != "webhook" {
		t.Fatalf("ListAutopilots = %+v err=%v", list, err)
	}
	a, trigs, err := c.GetAutopilot(ctx, "a1")
	if err != nil || a.Title != "Nightly" || len(trigs) != 1 || trigs[0].WebhookURL == nil || len(a.Subscribers) != 1 || a.Subscribers[0].UserID != "u1" {
		t.Fatalf("GetAutopilot = %+v %+v err=%v", a, trigs, err)
	}
	if _, err := c.CreateAutopilot(ctx, CreateAutopilotRequest{Title: "New", AssigneeID: "ag1", ExecutionMode: "run_only"}); err != nil {
		t.Fatalf("CreateAutopilot err=%v", err)
	}
	if _, err := c.UpdateAutopilot(ctx, "a1", UpdateAutopilotRequest{Title: StrPtr("Renamed"), Status: StrPtr("paused")}); err != nil {
		t.Fatalf("UpdateAutopilot err=%v", err)
	}
	if err := c.DeleteAutopilot(ctx, "a1"); err != nil {
		t.Fatalf("DeleteAutopilot err=%v", err)
	}
	if _, err := c.CreateAutopilotTrigger(ctx, "a1", CreateAutopilotTriggerRequest{Kind: "webhook", Label: "ci"}); err != nil {
		t.Fatalf("CreateAutopilotTrigger err=%v", err)
	}
	if err := c.DeleteAutopilotTrigger(ctx, "a1", "t1"); err != nil {
		t.Fatalf("DeleteAutopilotTrigger err=%v", err)
	}
	runs, err := c.ListAutopilotRuns(ctx, "a1", 10)
	if err != nil || len(runs) != 1 || runs[0].ID != "r1" {
		t.Fatalf("ListAutopilotRuns = %+v err=%v", runs, err)
	}
	if r, err := c.GetAutopilotRun(ctx, "a1", "r1"); err != nil || r.Status != "completed" {
		t.Fatalf("GetAutopilotRun = %+v err=%v", r, err)
	}
	if r, err := c.TriggerAutopilot(ctx, "a1"); err != nil || r.ID != "r2" {
		t.Fatalf("TriggerAutopilot = %+v err=%v", r, err)
	}
	ws, err := c.ListWorkspaceSystemWakeups(ctx)
	if err != nil || len(ws) != 1 || ws[0].Rule != "child_done" || ws[0].Customized != 2 {
		t.Fatalf("ListWorkspaceSystemWakeups = %+v err=%v", ws, err)
	}
	ds, err := c.ListAutopilotDeliveries(ctx, "a1", 5)
	if err != nil || len(ds) != 1 || ds[0].ID != "d1" || ds[0].Status != "dispatched" || ds[0].Provider != "github" {
		t.Fatalf("ListAutopilotDeliveries = %+v err=%v", ds, err)
	}
	if !strings.Contains(got[len(got)-1], "limit=5") {
		t.Errorf("deliveries query missing limit: %v", got)
	}
	if !strings.Contains(got[0], "status=active") || !strings.Contains(got[7], "limit=10") {
		t.Errorf("queries missing: %v", got)
	}
}

func TestAutopilotTemplatesCatalog(t *testing.T) {
	tpls := AutopilotTemplates()
	if len(tpls) != 6 {
		t.Fatalf("templates = %d, want 6 (upstream catalog)", len(tpls))
	}
	for _, tpl := range tpls {
		if tpl.ID == "" || tpl.Title == "" || tpl.Prompt == "" || tpl.Cron == "" || tpl.Schedule == "" {
			t.Errorf("incomplete template: %+v", tpl)
		}
	}
	if tpls[0].ID != "daily_news" || tpls[0].Cron != "0 9 * * *" {
		t.Errorf("first template = %+v", tpls[0])
	}
}

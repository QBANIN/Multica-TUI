package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func autoModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	autos := []api.Autopilot{{ID: "a1", Title: "Nightly", Status: "active", AssigneeID: "ag1", ExecutionMode: "create_issue", TriggerKinds: []string{"webhook"}}}
	m = m.WithAutopilots(
		func(context.Context, string) ([]api.Autopilot, error) { return autos, nil },
		func(context.Context, string) (api.Autopilot, []api.AutopilotTrigger, error) {
			return autos[0], []api.AutopilotTrigger{{ID: "t1", Kind: "webhook", Enabled: true, WebhookURL: strPtr("https://x/hook")}}, nil
		},
		func(_ context.Context, req api.CreateAutopilotRequest) (api.Autopilot, error) {
			return api.Autopilot{ID: "a2", Title: req.Title, AssigneeID: req.AssigneeID, ExecutionMode: req.ExecutionMode}, nil
		},
		func(context.Context, string, api.UpdateAutopilotRequest) (api.Autopilot, error) { return autos[0], nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string, api.CreateAutopilotTriggerRequest) (api.AutopilotTrigger, error) {
			return api.AutopilotTrigger{ID: "t2", Kind: "webhook", Enabled: true}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context, string, int) ([]api.AutopilotRun, error) {
			return []api.AutopilotRun{{ID: "r1", Source: "webhook", Status: "completed", TriggeredAt: "2026-12-25T00:00:00Z"}}, nil
		},
		func(context.Context, string, string) (api.AutopilotRun, error) {
			return api.AutopilotRun{ID: "r1", Source: "webhook", Status: "completed", TriggeredAt: "2026-12-25T00:00:00Z"}, nil
		},
		func(context.Context, string) (api.AutopilotRun, error) {
			return api.AutopilotRun{ID: "r2", Source: "manual", Status: "running"}, nil
		},
		func(context.Context) ([]api.WorkspaceSystemWakeup, error) {
			return []api.WorkspaceSystemWakeup{{Rule: "child_done", Enabled: true, Customized: 1}}, nil
		},
	)
	m2, cmd := m.gotoScreen(ScreenAutopilots)
	m = drain(t, m2, cmd)
	if m.currentScreen != ScreenAutopilots {
		t.Fatalf("screen = %q mode=%v err=%v", m.currentScreen, m.wsMode, m.wsErr)
	}
	return m
}

func strPtr(s string) *string { return &s }

func TestAutopilotsListDetailRun(t *testing.T) {
	m := autoModel(t)
	if len(m.wsAutopilots) != 1 {
		t.Fatalf("autopilots = %v err=%v", m.wsAutopilots, m.wsErr)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAutoDetail || m.wsAuto.Title != "Nightly" || len(m.wsAutoTriggers) != 1 || len(m.wsAutoRuns) != 1 || len(m.wsWakeups) != 1 {
		t.Fatalf("detail mode=%v auto=%+v trigs=%v runs=%v wakeups=%v", m.wsMode, m.wsAuto, m.wsAutoTriggers, m.wsAutoRuns, m.wsWakeups)
	}
	v := m.View()
	for _, want := range []string{"https://x/hook", "completed", "child_done"} {
		if !strings.Contains(v, want) {
			t.Errorf("detail view missing %q:\n%s", want, v)
		}
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAutoRun || m.wsAutoRun.ID != "r1" {
		t.Fatalf("run mode=%v run=%+v", m.wsMode, m.wsAutoRun)
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsAutoDetail {
		t.Fatalf("back from run mode=%v", m.wsMode)
	}
	// Run now lands on the new run.
	m = wsGo(t, m, "T")
	if m.wsMode != wsAutoRun || m.wsAutoRun.ID != "r2" {
		t.Fatalf("trigger mode=%v run=%+v", m.wsMode, m.wsAutoRun)
	}
}

func TestAutopilotsCreateWebhook(t *testing.T) {
	m := autoModel(t)
	m = wsGo(t, m, "n")
	if m.wsMode != wsAutoForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "Deploy" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "tab")
	m = wsGo(t, m, "tab")
	for _, r := range "ag9" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList {
		t.Fatalf("after create mode=%v err=%v", m.wsMode, m.autoFormErr)
	}
	// Webhook trigger from detail.
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "w")
	if m.wsMode != wsAutoWebhook {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "ci" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAutoDetail {
		t.Fatalf("after webhook mode=%v err=%v", m.wsMode, m.autoFormErr)
	}
}

func TestAutopilotsDeleteAndValidation(t *testing.T) {
	m := autoModel(t)
	m = wsGo(t, m, "n")
	m = wsGo(t, m, "ctrl+s")
	if m.autoFormErr == nil {
		t.Fatal("empty title should error")
	}
	m = wsGo(t, m, "esc")
	m = wsGo(t, m, "d")
	if m.wsMode != wsAutoConfirm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsList {
		t.Fatalf("after delete mode=%v", m.wsMode)
	}
}

func TestAutopilotsTriggerErrorClearsLoading(t *testing.T) {
	m := autoModel(t)
	m.autoTriggerFn = func(context.Context, string) (api.AutopilotRun, error) {
		return api.AutopilotRun{}, errBoom
	}
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "T")
	if m.wsDetailLoading || m.wsDetailErr == nil {
		t.Fatalf("loading=%v detailErr=%v", m.wsDetailLoading, m.wsDetailErr)
	}
}

func TestAutopilotsTriggerCursorIndependent(t *testing.T) {
	m := autoModel(t)
	// Two triggers, one run: j then x must target the second trigger.
	m.autoGetFn = func(context.Context, string) (api.Autopilot, []api.AutopilotTrigger, error) {
		return api.Autopilot{ID: "a1", Title: "Nightly"}, []api.AutopilotTrigger{
			{ID: "t1", Kind: "webhook", Enabled: true}, {ID: "t2", Kind: "webhook", Enabled: true},
		}, nil
	}
	var deleted string
	m.autoDeleteTrigFn = func(_ context.Context, _, trigID string) error { deleted = trigID; return nil }
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "j")
	if m.autoTriggerCursor != 1 {
		t.Fatalf("triggerCursor=%d", m.autoTriggerCursor)
	}
	m = wsGo(t, m, "x")
	m = wsGo(t, m, "y")
	if deleted != "t2" {
		t.Fatalf("deleted=%q", deleted)
	}
}

var errBoom = &boomErr{}

type boomErr struct{}

func (*boomErr) Error() string { return "boom" }

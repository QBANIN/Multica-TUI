package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func rtModel(t *testing.T) Model {
	t.Helper()
	r := api.Runtime{ID: "r1", Name: "mac", Provider: "claude", RuntimeMode: "local", Status: "online", Visibility: "private", DeviceInfo: "MacBook"}
	conflict := &api.APIError{StatusCode: 409, Body: `{"code":"runtime_has_active_agents","active_agents":[{"id":"a1","name":"Alpha"},{"id":"a2","name":"Beta"}]}`}
	m := wsModel(t, 120)
	m = m.WithRuntimes(
		func(context.Context) ([]api.Runtime, error) { return []api.Runtime{r}, nil },
		func(context.Context, string) (api.Runtime, error) { return r, nil },
		func(context.Context, string, api.UpdateRuntimeRequest) (api.Runtime, error) { return r, nil },
		func(context.Context, string) error { return conflict },
		func(context.Context, string, []string) (api.DeleteRuntimeResult, error) {
			return api.DeleteRuntimeResult{AgentsUnbound: 2, TasksCancelled: 3}, nil
		},
		func(context.Context, string, int) ([]api.RuntimeUsage, error) {
			return []api.RuntimeUsage{{Date: "2026-12-25", InputTokens: 10, OutputTokens: 20}}, nil
		},
		func(context.Context, string) (*api.RuntimeRateLimits, error) {
			return &api.RuntimeRateLimits{PlanType: "pro", Windows: []api.RuntimeRateLimitWindow{{Kind: "session", Status: "allowed"}}}, nil
		},
	)
	m2, cmd := m.enterScreen(ScreenRuntimes)
	return drain(t, m2, cmd)
}

func TestRuntimesListDetailDeleteUnbind(t *testing.T) {
	m := rtModel(t)
	if m.currentScreen != ScreenRuntimes || len(m.wsRuntimes) != 1 {
		t.Fatalf("screen=%q runtimes=%v err=%v", m.currentScreen, m.wsRuntimes, m.wsErr)
	}
	if v := m.View(); !strings.Contains(v, "mac") || !strings.Contains(v, "[online]") {
		t.Errorf("list view missing runtime:\n%s", v)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsRuntimeDetail || m.wsRuntime.ID != "r1" || len(m.rtUsage) != 1 || m.rtLimits == nil {
		t.Fatalf("detail mode=%v runtime=%+v usage=%v limits=%v", m.wsMode, m.wsRuntime, m.rtUsage, m.rtLimits)
	}
	if v := m.View(); !strings.Contains(v, "Usage (30 days): 10 input") || !strings.Contains(v, "Rate limits (pro)") {
		t.Errorf("detail view missing usage/limits:\n%s", v)
	}
	// Strict delete 409 -> unbind confirm listing agents.
	m = wsGo(t, m, "d")
	if m.wsMode != wsRuntimeConfirm || m.rtConfirm != "delete" {
		t.Fatalf("confirm mode=%v action=%q", m.wsMode, m.rtConfirm)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsRuntimeConfirm || m.rtConfirm != "unbind" || len(m.rtConflictIDs) != 2 {
		t.Fatalf("after 409 mode=%v action=%q ids=%v", m.wsMode, m.rtConfirm, m.rtConflictIDs)
	}
	if v := m.View(); !strings.Contains(v, "Alpha") || !strings.Contains(v, "unbind") {
		t.Errorf("unbind confirm view:\n%s", v)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsList || m.wsNotice == "" || !strings.Contains(m.wsNotice, "2 agents unbound") {
		t.Fatalf("after unbind mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
}

func TestRuntimesEditForm(t *testing.T) {
	m := rtModel(t)
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "e")
	if m.wsMode != wsRuntimeForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "v")
	if m.rtVisibility != "public" {
		t.Fatalf("visibility = %q", m.rtVisibility)
	}
	m = wsGo(t, m, "tab")
	for _, r := range "4" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsRuntimeDetail {
		t.Fatalf("after save mode=%v err=%v", m.wsMode, m.rtFormErr)
	}
}

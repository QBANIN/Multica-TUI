package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func rtModel(t *testing.T) Model { return rtModelW(t, 120) }

func rtModelW(t *testing.T, width int) Model {
	t.Helper()
	r := api.Runtime{ID: "r1", Name: "mac", Provider: "claude", RuntimeMode: "local", Status: "online", Visibility: "private", DeviceInfo: "MacBook"}
	conflict := &api.APIError{StatusCode: 409, Body: `{"code":"runtime_has_active_agents","active_agents":[{"id":"a1","name":"Alpha"},{"id":"a2","name":"Beta"}]}`}
	m := wsModel(t, width)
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
		func(context.Context, string, int) ([]api.RuntimeUsage, error) {
			return []api.RuntimeUsage{{AgentID: "a1", TaskCount: 1}}, nil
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
	if v := m.renderString(); !strings.Contains(v, "mac") || !strings.Contains(v, "[online]") {
		t.Errorf("list view missing runtime:\n%s", v)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsRuntimeDetail || m.wsRuntime.ID != "r1" || len(m.rtUsage) != 1 || m.rtLimits == nil {
		t.Fatalf("detail mode=%v runtime=%+v usage=%v limits=%v", m.wsMode, m.wsRuntime, m.rtUsage, m.rtLimits)
	}
	if v := m.renderString(); !strings.Contains(v, "Usage (30 days): 10 input") || !strings.Contains(v, "Rate limits (pro)") {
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
	if v := m.renderString(); !strings.Contains(v, "Alpha") || !strings.Contains(v, "unbind") {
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
	for _, r := range "Dev" { // major: lowercase v must type, not cycle visibility
		m = wsGo(t, m, string(r))
	}
	if m.rtName.Value() != "Dev" || m.rtVisibility != "private" {
		t.Fatalf("typing v: name=%q visibility=%q", m.rtName.Value(), m.rtVisibility)
	}
	m = wsGo(t, m, "V")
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

func TestRuntimesListGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"120x35", 120, 35}, {"80x24", 80, 24}, {"40x20", 40, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := rtModelW(t, tc.width)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/runtimes-list-" + tc.name + ".txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s: %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}

func TestRuntimesProfilesPricingGuide(t *testing.T) {
	m := rtModel(t)
	m = m.WithRuntimeProfiles(func(context.Context) ([]api.RuntimeProfile, error) {
		return []api.RuntimeProfile{{ID: "p1", DisplayName: "Dev", ProtocolFamily: "claude", CommandName: "claude", FixedArgs: []string{"--fast"}, Visibility: "workspace", Enabled: true}}, nil
	})
	m = wsGo(t, m, "enter")
	ticks := 25_000_000_000
	m.rtUsage = []api.RuntimeUsage{{Date: "2026-12-25", Provider: "claude", Model: "opus", InputTokens: 10, OutputTokens: 20, TaskCount: 2, CostUSDTicks: &ticks}}
	m = wsGo(t, m, "p")
	if m.wsMode != wsRuntimeProfiles || len(m.rtProfiles) != 1 {
		t.Fatalf("profiles mode=%v profiles=%v err=%v", m.wsMode, m.rtProfiles, m.rtProfilesErr)
	}
	if v := m.renderString(); !strings.Contains(v, "Dev") || !strings.Contains(v, "claude --fast") || !strings.Contains(v, "Built-in targets") {
		t.Errorf("profiles view:\n%s", v)
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsRuntimeDetail {
		t.Fatalf("after esc mode=%v", m.wsMode)
	}
	// esc reloads usage via mock; restore priced usage for pricing view.
	m.rtUsage = []api.RuntimeUsage{{Date: "2026-12-25", Provider: "claude", Model: "opus", InputTokens: 10, OutputTokens: 20, TaskCount: 2, CostUSDTicks: &ticks}}
	m = wsGo(t, m, "P")
	if v := m.renderString(); m.wsMode != wsRuntimePricing || !strings.Contains(v, "claude/opus") || !strings.Contains(v, "$2.5000") {
		t.Fatalf("pricing mode=%v view:\n%s", m.wsMode, v)
	}
	m = wsGo(t, m, "esc")
	m = wsGo(t, m, "g")
	if v := m.renderString(); m.wsMode != wsRuntimeGuide || !strings.Contains(v, "multica daemon restart") || !strings.Contains(v, "profile: default") {
		t.Fatalf("guide mode=%v view:\n%s", m.wsMode, v)
	}
	// Cost chart appears on detail.
	m = wsGo(t, m, "esc")
	m.rtUsage = []api.RuntimeUsage{{Date: "2026-12-25", Provider: "claude", Model: "opus", InputTokens: 10, OutputTokens: 20, TaskCount: 2, CostUSDTicks: &ticks}}
	if v := m.renderString(); !strings.Contains(v, "Daily cost") {
		t.Errorf("detail missing cost chart:\n%s", v)
	}
}

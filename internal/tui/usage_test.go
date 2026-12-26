package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func usageSample() UsageFunc {
	return func(_ context.Context, days int) ([]api.UsageDaily, []api.UsageByAgent, []api.UsageBySquad, api.StorageUsage, api.AppCallUsage, error) {
		cost := 1.5
		used, limit := int64(2048), int64(4096)
		usedCalls, callLimit := int64(3), int64(10)
		return []api.UsageDaily{
				{Date: "2026-12-24", Provider: "claude", Model: "opus", InputTokens: 10, OutputTokens: 20, TaskCount: 3, CostUSDTicks: &cost},
				{Date: "2026-12-25", Provider: "claude", Model: "sonnet", InputTokens: 5, OutputTokens: 7, TaskCount: 1},
			},
			[]api.UsageByAgent{{AgentID: "agent-12345678", Provider: "claude", Model: "opus", InputTokens: 10, OutputTokens: 20, TaskCount: 3}},
			[]api.UsageBySquad{{UsageByAgent: api.UsageByAgent{AgentID: "agent-12345678", Provider: "claude", Model: "opus", InputTokens: 10, TaskCount: 3}, SquadID: "squad-87654321"}},
			api.StorageUsage{Action: "enforce", UsedBytes: &used, LimitBytes: &limit},
			api.AppCallUsage{Action: "observe", Used: &usedCalls, Limit: &callLimit, Members: []api.AppCallMember{{UserID: strPtr("user-11111111"), Calls: 2}}}, nil
	}
}

func strPtr(s string) *string { return &s }

func TestUsageScreen(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
	m, cmd := send(t, m, "tab") // cycle; may land elsewhere, use goto directly
	_ = cmd
	// Navigate via Tab cycling until Usage (registry order) — simpler: gotoScreen.
	m2, cmd := m.gotoScreen(ScreenUsage)
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if m2.currentScreen != ScreenUsage {
		t.Fatalf("screen = %q, want usage", m2.currentScreen)
	}
	v := m2.View()
	for _, want := range []string{"Usage", "last 30 days", "2026-12-25", "Totals: 15 input · 27 output tokens · 4 tasks"} {
		if !strings.Contains(v, want) {
			t.Errorf("daily view missing %q:\n%s", want, v)
		}
	}
	// Tab switching with l/h.
	m2, _ = send(t, m2, "l")
	if m2.usageTab != usageTabAgents || !strings.Contains(m2.View(), "agent-12") {
		t.Fatalf("agents tab=%d view:\n%s", m2.usageTab, m2.View())
	}
	m2, _ = send(t, m2, "l")
	if m2.usageTab != usageTabSquads || !strings.Contains(m2.View(), "squad-87") {
		t.Fatalf("squads tab=%d view:\n%s", m2.usageTab, m2.View())
	}
	m2, _ = send(t, m2, "l")
	v = m2.View()
	for _, want := range []string{"Storage", "2.0 KiB", "App calls", "used: 3 · limit: 10"} {
		if !strings.Contains(v, want) {
			t.Errorf("storage view missing %q:\n%s", want, v)
		}
	}
	m2, _ = send(t, m2, "h")
	if m2.usageTab != usageTabSquads {
		t.Fatalf("h tab=%d, want squads", m2.usageTab)
	}
	// Period cycle.
	m2, _ = send(t, m2, "+")
	if m2.usageDays != 90 {
		t.Fatalf("days = %d, want 90", m2.usageDays)
	}
	m2, _ = send(t, m2, "-")
	if m2.usageDays != 30 {
		t.Fatalf("days = %d, want 30", m2.usageDays)
	}
	// Error state.
	mErr := loadedModel(t, sampleIssues(), nil).WithUsage(func(_ context.Context, _ int) ([]api.UsageDaily, []api.UsageByAgent, []api.UsageBySquad, api.StorageUsage, api.AppCallUsage, error) {
		return nil, nil, nil, api.StorageUsage{}, api.AppCallUsage{}, context.DeadlineExceeded
	})
	mErr, cmd = mErr.gotoScreen(ScreenUsage)
	if cmd != nil {
		mErr = apply(mErr, cmd())
	}
	if !strings.Contains(mErr.View(), "Press r to retry.") {
		t.Errorf("error view:\n%s", mErr.View())
	}
	// No func.
	mNil, cmd := loadedModel(t, sampleIssues(), nil).gotoScreen(ScreenUsage)
	if cmd != nil {
		mNil = apply(mNil, cmd())
	}
	if !strings.Contains(mNil.View(), "no usage function") {
		t.Errorf("nil-func view:\n%s", mNil.View())
	}
}

func TestUsageHelpers(t *testing.T) {
	if got := cycleDays(30, 1); got != 90 {
		t.Errorf("cycleDays(30,+1) = %d", got)
	}
	if got := cycleDays(7, -1); got != 90 {
		t.Errorf("cycleDays(7,-1) = %d", got)
	}
	if got := fmtBytes(nil); got != "—" {
		t.Errorf("fmtBytes(nil) = %q", got)
	}
	if got := fmtBytes(usageIntPtr(512)); got != "512 B" {
		t.Errorf("fmtBytes(512) = %q", got)
	}
	if got := fmtBytes(usageIntPtr(1536)); got != "1.5 KiB" {
		t.Errorf("fmtBytes(1536) = %q", got)
	}
}

func usageIntPtr(v int64) *int64 { return &v }

func TestUsageGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"120x35", 120, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			m2, cmd := m.gotoScreen(ScreenUsage)
			if cmd != nil {
				m2 = apply(m2, cmd())
			}
			got := strings.TrimPrefix(stripANSIForTest(m2.View()), "\x1b[2J\x1b[H")
			path := "testdata/golden/usage-" + tc.name + ".txt"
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

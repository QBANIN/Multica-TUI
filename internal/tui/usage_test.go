package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func usageSample() UsageFunc {
	return func(_ context.Context, days int) ([]api.UsageDaily, []api.UsageByAgent, []api.UsageBySquad, api.StorageUsage, api.AppCallUsage, error) {
		cost := int64(15000000000)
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

func TestUsageScreen(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
	m2, cmd := m.gotoScreen(ScreenUsage)
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if m2.currentScreen != ScreenUsage {
		t.Fatalf("screen = %q, want usage", m2.currentScreen)
	}
	v := m2.renderString()
	for _, want := range []string{"Usage", "last 30 days", "2026-12-25", "Totals: 15 input · 27 output tokens · 4 tasks"} {
		if !strings.Contains(v, want) {
			t.Errorf("daily view missing %q:\n%s", want, v)
		}
	}
	// Tab switching with l/h.
	m2, _ = send(t, m2, "l")
	if m2.usageTab != usageTabAgents || !strings.Contains(m2.renderString(), "agent-12") {
		t.Fatalf("agents tab=%d view:\n%s", m2.usageTab, m2.renderString())
	}
	m2, _ = send(t, m2, "l")
	if m2.usageTab != usageTabSquads || !strings.Contains(m2.renderString(), "squad-87") {
		t.Fatalf("squads tab=%d view:\n%s", m2.usageTab, m2.renderString())
	}
	m2, _ = send(t, m2, "l")
	v = m2.renderString()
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
	if !strings.Contains(mErr.renderString(), "Press r to retry.") {
		t.Errorf("error view:\n%s", mErr.renderString())
	}
	// No func.
	mNil, cmd := loadedModel(t, sampleIssues(), nil).gotoScreen(ScreenUsage)
	if cmd != nil {
		mNil = apply(mNil, cmd())
	}
	if !strings.Contains(mNil.renderString(), "no usage function") {
		t.Errorf("nil-func view:\n%s", mNil.renderString())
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
		{"80x24", 80, 24}, {"120x35", 120, 35}, {"40x20", 40, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			m2, cmd := m.gotoScreen(ScreenUsage)
			if cmd != nil {
				m2 = apply(m2, cmd())
			}
			got := strings.TrimPrefix(stripANSIForTest(m2.renderString()), "\x1b[2J\x1b[H")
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

func TestUsageReloadWrapEmptySortStale(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
	m, cmd := m.gotoScreen(ScreenUsage)
	m = apply(m, cmd())
	// r reloads.
	m2, cmd := send(t, m, "r")
	if cmd == nil || !m2.usageLoading {
		t.Fatalf("r: cmd=%v loading=%v", cmd, m2.usageLoading)
	}
	// h wraps from Daily to Storage tab; l wraps back.
	m3, _ := send(t, m, "h")
	if m3.usageTab != usageTabStorage {
		t.Fatalf("h wrap tab=%d", m3.usageTab)
	}
	m3, _ = send(t, m3, "l")
	if m3.usageTab != usageTabDaily {
		t.Fatalf("l wrap tab=%d", m3.usageTab)
	}
	// Stale seq dropped: apply older msg after newer.
	stale := m3
	stale.usageSeq = 5
	stale = apply(stale, usageLoadedMsg{seq: 4, daily: []api.UsageDaily{{Date: "1999-01-01"}}})
	if len(stale.usageDaily) != 2 {
		t.Fatalf("stale applied: %v", stale.usageDaily)
	}
	// Empty state.
	empty := loadedModel(t, sampleIssues(), nil).WithUsage(func(_ context.Context, _ int) ([]api.UsageDaily, []api.UsageByAgent, []api.UsageBySquad, api.StorageUsage, api.AppCallUsage, error) {
		return nil, nil, nil, api.StorageUsage{}, api.AppCallUsage{}, nil
	})
	empty, cmd = empty.gotoScreen(ScreenUsage)
	empty = apply(empty, cmd())
	if !strings.Contains(empty.renderString(), "No usage in this period.") {
		t.Errorf("empty view:\n%s", empty.renderString())
	}
	// Daily sorted newest first + cost ticks.
	if v := m.renderString(); !strings.Contains(v, "$1.50") || strings.Index(v, "2026-12-25") > strings.Index(v, "2026-12-24") {
		t.Errorf("sort/cost view:\n%s", v)
	}
	if got := cycleDays(0, 1); got != 90 {
		t.Errorf("cycleDays(0,+1) = %d, want 90", got)
	}
	if got := cycleDays(0, -1); got != 7 {
		t.Errorf("cycleDays(0,-1) = %d, want 7", got)
	}
}

func TestUsageGoldenDumb(t *testing.T) {
	t.Setenv("TERM", "dumb")
	m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m2, cmd := m.gotoScreen(ScreenUsage)
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	got := strings.TrimPrefix(stripANSIForTest(m2.renderString()), "\x1b[2J\x1b[H")
	path := "testdata/golden/usage-80x24-dumb.txt"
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
}

func TestUsageSeqGrowsViaKeys(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil).WithUsage(usageSample())
	m, cmd := m.gotoScreen(ScreenUsage)
	m = apply(m, cmd())
	if m.usageSeq != 1 {
		t.Fatalf("enter seq = %d, want 1", m.usageSeq)
	}
	// Two period changes through send() only (no manual usageSeq).
	m, cmd1 := send(t, m, "+")
	if m.usageSeq != 2 {
		t.Fatalf("first + seq = %d, want 2", m.usageSeq)
	}
	m, cmd2 := send(t, m, "-")
	if m.usageSeq != 3 {
		t.Fatalf("second - seq = %d, want 3", m.usageSeq)
	}
	// Newer reply first, then stale one: stale must be dropped.
	m = apply(m, cmd2())
	m = apply(m, cmd1())
	if len(m.usageDaily) != 2 || m.usageLoading {
		t.Fatalf("after stale apply: daily=%d loading=%v", len(m.usageDaily), m.usageLoading)
	}
}

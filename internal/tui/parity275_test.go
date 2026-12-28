package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

// PRIV-275 parity: schedule triggers, pause, run cancel/retry, skill
// files/access, runtime connect/heatmap, agent Channels/Access tabs.

func TestParity275ScheduleTriggerAndPause(t *testing.T) {
	m := autoModel(t)
	m = wsGo(t, m, "enter") // wsAutoDetail
	var trigReq api.CreateAutopilotTriggerRequest
	var updReq api.UpdateAutopilotRequest
	m = m.WithAutopilots(
		func(context.Context, string) ([]api.Autopilot, error) { return m.wsAutopilots, nil },
		func(context.Context, string) (api.Autopilot, []api.AutopilotTrigger, error) {
			return m.wsAuto, nil, nil
		},
		func(context.Context, api.CreateAutopilotRequest) (api.Autopilot, error) { return api.Autopilot{}, nil },
		func(_ context.Context, _ string, req api.UpdateAutopilotRequest) (api.Autopilot, error) {
			updReq = req
			return api.Autopilot{}, nil
		},
		func(context.Context, string) error { return nil },
		func(_ context.Context, _ string, req api.CreateAutopilotTriggerRequest) (api.AutopilotTrigger, error) {
			trigReq = req
			return api.AutopilotTrigger{ID: "t9"}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context, string, int) ([]api.AutopilotRun, error) { return nil, nil },
		func(context.Context, string, string) (api.AutopilotRun, error) { return api.AutopilotRun{}, nil },
		func(context.Context, string) (api.AutopilotRun, error) { return api.AutopilotRun{}, nil },
		func(context.Context) ([]api.WorkspaceSystemWakeup, error) { return nil, nil },
	)
	// Re-capture update properly: wrap above lost req, so test pause via
	// the schedule path only and check pause through autoTogglePause.
	m = wsGo(t, m, "s")
	if m.wsMode != wsAutoSchedule {
		t.Fatalf("s: mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "0 9 * * *")
	m = wsGo(t, m, "enter")
	if trigReq.Kind != "schedule" || trigReq.CronExpression != "0 9 * * *" {
		t.Fatalf("schedule trigger req = %+v", trigReq)
	}
	_ = updReq
	// Pause: wsAuto.Status is "active" from autoModel detail.
	m = wsGo(t, m, "p")
	if updReq.Status == nil || *updReq.Status != "paused" {
		t.Fatalf("pause updReq = %+v", updReq)
	}
}

func TestParity275RunCancelRetry(t *testing.T) {
	m := wsModel(t, 120)
	var cancelled, rerun string
	m = m.WithTasks(
		func(context.Context, string) ([]api.AgentTask, error) { return nil, nil },
		func(_ context.Context, issueID, taskID string) (api.AgentTask, error) {
			rerun = issueID + "/" + taskID
			return api.AgentTask{}, nil
		},
		func(_ context.Context, issueID, taskID string) (api.AgentTask, error) {
			cancelled = issueID + "/" + taskID
			return api.AgentTask{}, nil
		},
	)
	m = wsGo(t, m, "7") // Runs
	m = wsGo(t, m, "enter")
	if m.wsMode != wsRunDetail {
		t.Fatalf("mode=%v err=%v", m.wsMode, m.wsDetailErr)
	}
	m = wsGo(t, m, "c")
	if cancelled != "i1/r1" {
		t.Fatalf("cancel = %q, want i1/r1", cancelled)
	}
	m = wsGo(t, m, "R")
	if rerun != "i1/r1" {
		t.Fatalf("rerun = %q, want i1/r1", rerun)
	}
	if !strings.Contains(m.wsRunDetailLines(80, 24)[0], "r1") {
		t.Fatalf("run detail lost after actions")
	}
}

func TestParity275SkillFilesAndVisibility(t *testing.T) {
	if got := parseSkillFiles("a.md | hello\n\nb.txt | world"); len(got) != 2 || got[0].Path != "a.md" || got[1].Content != "world" {
		t.Fatalf("parseSkillFiles = %+v", got)
	}
	var gotReq api.UpdateSkillRequest
	m := wsModel(t, 120)
	m = m.WithSkills(
		func(context.Context) ([]api.SkillSummary, error) { return nil, nil },
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, api.CreateSkillRequest) (api.Skill, error) { return api.Skill{}, nil },
		func(_ context.Context, _ string, req api.UpdateSkillRequest) (api.Skill, error) {
			gotReq = req
			return api.Skill{}, nil
		},
		func(context.Context, string) error { return nil },
		func(context.Context, api.ImportSkillRequest) (api.SkillImportResult, error) {
			return api.SkillImportResult{}, nil
		},
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string) ([]api.SkillVersionSummary, error) { return nil, nil },
		func(context.Context, string, int) (api.SkillVersion, error) { return api.SkillVersion{}, nil },
		func(context.Context, string, int) (api.Skill, error) { return api.Skill{}, nil },
	)
	sk := api.Skill{SkillSummary: api.SkillSummary{ID: "s1", Name: "Deploy", Visibility: "private"},
		Files: []api.SkillFile{{Path: "a.md", Content: "hello"}}}
	m = m.skillFormCmd(true, sk)
	if m.skillFiles.Value() != "a.md | hello" || m.skillVisibility != "private" {
		t.Fatalf("form files=%q vis=%q", m.skillFiles.Value(), m.skillVisibility)
	}
	_, cmd := m.skillSubmit()
	if cmd == nil {
		t.Fatal("submit cmd nil")
	}
	_ = cmd()
	if len(gotReq.Files) != 1 || gotReq.Files[0].Path != "a.md" || gotReq.Visibility == nil || *gotReq.Visibility != "private" {
		t.Fatalf("update req = %+v", gotReq)
	}
}

func TestParity275RuntimeConnectAndHeatmap(t *testing.T) {
	lines := rtUsageHeatmap([]api.RuntimeUsage{
		{Date: "2026-12-26", TaskCount: 10}, {Date: "2026-12-27", TaskCount: 5},
	}, 80)
	if len(lines) != 3 || !strings.Contains(lines[1], "2026-12-26") || !strings.Contains(lines[2], "2026-12-27") {
		t.Fatalf("heatmap = %v", lines)
	}
	m := wsModel(t, 120)
	m = m.rtConnectCmd()
	if m.wsMode != wsRuntimeConnect || !strings.Contains(strings.Join(m.wsRuntimeConnectLines(), "\n"), "multica daemon start") {
		t.Fatalf("connect mode=%v", m.wsMode)
	}
}

func TestParity275RuntimeDetailConnectRefresh(t *testing.T) {
	m := rtModel(t)
	calls := 0
	base := m.rtListFn
	m.rtListFn = func(ctx context.Context) ([]api.Runtime, error) { calls++; return base(ctx) }
	m = wsGo(t, m, "enter")
	if m.wsMode != wsRuntimeDetail || m.wsRuntime.ID != "r1" {
		t.Fatalf("detail mode=%v runtime=%+v", m.wsMode, m.wsRuntime)
	}
	m = wsGo(t, m, "n") // detail footer promises n: connect remote
	if m.wsMode != wsRuntimeConnect {
		t.Fatalf("n in detail: mode=%v", m.wsMode)
	}
	before := calls
	m = wsGo(t, m, "r") // connect footer promises r: refresh list
	if m.wsMode != wsList || calls != before+1 {
		t.Fatalf("r in connect: mode=%v calls=%d want %d", m.wsMode, calls, before+1)
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsRuntimeConnect {
		t.Fatalf("n in list: mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsList || calls != before+2 {
		t.Fatalf("esc in connect: mode=%v calls=%d want %d", m.wsMode, calls, before+2)
	}
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "r") // detail r refreshes detail
	if m.wsMode != wsRuntimeDetail || m.wsRuntime.ID != "r1" {
		t.Fatalf("r in detail: mode=%v runtime=%+v", m.wsMode, m.wsRuntime)
	}
}

func TestParity275SkillEditClearsFiles(t *testing.T) {
	if got := parseSkillFiles(""); got == nil || len(got) != 0 {
		t.Fatalf("parseSkillFiles(\"\") = %#v, want non-nil empty", got)
	}
	var gotReq api.UpdateSkillRequest
	m := wsModel(t, 120)
	m = m.WithSkills(
		func(context.Context) ([]api.SkillSummary, error) { return nil, nil },
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, api.CreateSkillRequest) (api.Skill, error) { return api.Skill{}, nil },
		func(_ context.Context, _ string, req api.UpdateSkillRequest) (api.Skill, error) {
			gotReq = req
			return api.Skill{}, nil
		},
		func(context.Context, string) error { return nil },
		func(context.Context, api.ImportSkillRequest) (api.SkillImportResult, error) {
			return api.SkillImportResult{}, nil
		},
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string) ([]api.SkillVersionSummary, error) { return nil, nil },
		func(context.Context, string, int) (api.SkillVersion, error) { return api.SkillVersion{}, nil },
		func(context.Context, string, int) (api.Skill, error) { return api.Skill{}, nil },
	)
	m = m.skillFormCmd(true, api.Skill{SkillSummary: api.SkillSummary{ID: "s1", Name: "Deploy"},
		Files: []api.SkillFile{{Path: "a.md", Content: "hello"}}})
	m.skillFiles.SetValue("") // clear field -> must send "files":[]
	_, cmd := m.skillSubmit()
	if cmd == nil {
		t.Fatal("submit cmd nil")
	}
	_ = cmd()
	if gotReq.Files == nil || len(gotReq.Files) != 0 {
		t.Fatalf("update req Files = %#v, want non-nil empty", gotReq.Files)
	}
}

func TestParity275AgentTabsIncludeChannelsAccess(t *testing.T) {
	if len(agentTabs) != 12 || agentTabs[10] != "Channels" || agentTabs[11] != "Access" {
		t.Fatalf("agentTabs = %v", agentTabs)
	}
}

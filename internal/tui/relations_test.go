package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func relationsModel(t *testing.T) Model {
	t.Helper()
	d := sampleDetail()
	d.Issue.BlockedBy = []api.Blocker{{ID: "5", Identifier: "PRIV-5", Title: "Blocker", Status: "in_progress"}}
	d.Issue.Blocking = []api.Blocker{{ID: "6", Identifier: "PRIV-6", Title: "Waiting", Status: "todo"}}
	pid := "9"
	d.Issue.ParentIssueID = &pid
	m := detailModel(t, d, nil)
	m = m.WithRelations(
		func(context.Context, string) ([]api.Issue, error) {
			return []api.Issue{{ID: "2", Identifier: "PRIV-2", Title: "Child", Status: "todo"}}, nil
		},
		func(context.Context, string) (api.Duplicates, error) {
			return api.Duplicates{DuplicateOf: &api.Issue{ID: "9", Identifier: "PRIV-9", Title: "Orig"}, Duplicates: []api.Issue{{ID: "3", Identifier: "PRIV-3", Title: "Dup", Status: "cancelled"}}}, nil
		},
		func(_ context.Context, _ string, parent *string) (api.Issue, error) {
			if parent != nil {
				m.detailIssue.ParentIssueID = parent
			}
			return api.Issue{}, nil
		},
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
	)
	m = m.WithTasks(
		func(context.Context, string) ([]api.AgentTask, error) {
			return []api.AgentTask{{ID: "t1", AgentID: "a1", Status: "running"}}, nil
		},
		func(_ context.Context, _, taskID string) (api.AgentTask, error) {
			return api.AgentTask{ID: taskID, Status: "queued"}, nil
		},
		func(_ context.Context, _, taskID string) (api.AgentTask, error) {
			return api.AgentTask{ID: taskID, Status: "cancelled"}, nil
		},
	)
	rev := 3
	m = m.WithWakeups(
		func(context.Context, string) ([]api.IssueWakeup, error) {
			return []api.IssueWakeup{{ID: "w1", AgentID: "a1", Instruction: "check", Kind: "every", Enabled: true, Revision: &rev}}, nil
		},
		func(context.Context, string) ([]api.SystemWakeup, error) {
			return []api.SystemWakeup{{ID: "s1", Rule: "child_done", Enabled: true, Timing: "closed", Total: 2, Remaining: 1, Instruction: "wake"}}, nil
		},
		func(context.Context, string, api.IssueWakeupInput) error { return nil },
		func(context.Context, string, string, int) error { return nil },
		func(context.Context, string, string, int) error { return nil },
		func(context.Context, string, string, int) error { return nil },
		func(context.Context, string, string, int) error { return nil },
		func(context.Context, string, string, int) error { return nil },
		func(context.Context, string, string, string, string, int) error { return nil },
		func(context.Context, string, string, api.SystemWakeupInput) error { return nil },
	)
	return m
}

func pressCmd(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	m2, cmd := m.Update(msg)
	if cmd != nil {
		if msg2 := cmd(); msg2 != nil {
			m2, _ = m2.Update(msg2)
		}
	}
	return m2.(Model)
}

func TestRelationsTabRendersAndPick(t *testing.T) {
	m := relationsModel(t)
	// cycle comments -> activity -> relations
	m = pressCmd(t, m, keyMsg{s: "a", text: "a"})
	m = pressCmd(t, m, keyMsg{s: "a", text: "a"})
	if m.detailTab != detailTabRelations {
		t.Fatalf("tab=%d want relations", m.detailTab)
	}
	v := m.renderString()
	for _, want := range []string{"Sub-issue: PRIV-2", "blocker: PRIV-5", "blocking: PRIV-6", "Duplicates: PRIV-3"} {
		if !strings.Contains(v, want) {
			t.Errorf("relations view missing %q\n%s", want, v)
		}
	}
	m = pressCmd(t, m, keyMsg{s: "+", text: "+"})
	if m.pickKind != "blocker" {
		t.Fatalf("pickKind=%q", m.pickKind)
	}
	if !strings.Contains(m.renderString(), "Select blocker:") {
		t.Errorf("pick view missing:\n%s", m.renderString())
	}
	m = pressCmd(t, m, keyMsg{s: "esc"})
	if m.pickKind != "" {
		t.Fatalf("esc should cancel pick")
	}
}

func TestTasksTabRerunAndCancel(t *testing.T) {
	m := relationsModel(t)
	for range 3 {
		m = pressCmd(t, m, keyMsg{s: "a", text: "a"})
	}
	if m.detailTab != detailTabTasks || !strings.Contains(m.renderString(), "Task t1 [running]") {
		t.Fatalf("tasks tab wrong:\n%s", m.renderString())
	}
	m = pressCmd(t, m, keyMsg{s: "R", text: "R"})
	if m.notice != "Task rerun" {
		t.Fatalf("notice=%q", m.notice)
	}
	m = pressCmd(t, m, keyMsg{s: "x", text: "x"})
	if m.notice != "Task cancelled" {
		t.Fatalf("notice=%q", m.notice)
	}
}

func TestWakeupsTabToggleTriggerAndSystem(t *testing.T) {
	m := relationsModel(t)
	for range 4 {
		m = pressCmd(t, m, keyMsg{s: "a", text: "a"})
	}
	if m.detailTab != detailTabWakeups || !strings.Contains(m.renderString(), "Wakeup w1 [enabled]") || !strings.Contains(m.renderString(), "System child_done") {
		t.Fatalf("wakeups tab wrong:\n%s", m.renderString())
	}
	m = pressCmd(t, m, keyMsg{s: "x", text: "x"})
	if m.notice != "Wakeup disabled" {
		t.Fatalf("notice=%q", m.notice)
	}
	m = pressCmd(t, m, keyMsg{s: "T", text: "T"})
	if m.notice != "Wakeup triggered" {
		t.Fatalf("notice=%q", m.notice)
	}
	m = pressCmd(t, m, keyMsg{s: "j", text: "j"})
	m = pressCmd(t, m, keyMsg{s: "x", text: "x"})
	if m.notice != "System wakeup toggled" {
		t.Fatalf("notice=%q", m.notice)
	}
}

func TestPlanForParentSetsParentIssueID(t *testing.T) {
	m := relationsModel(t)
	m2, _ := m.openPlanForParent("1")
	req := m2.plan.request()
	if req.ParentIssueID == nil || *req.ParentIssueID != "1" {
		t.Fatalf("ParentIssueID=%v", req.ParentIssueID)
	}
}

func TestWakeupFormOpensAndCyclesKind(t *testing.T) {
	m := relationsModel(t)
	m.assignees = []api.Assignee{{ID: "a1", Type: "agent", Label: "Agent One"}}
	for range 4 {
		m = pressCmd(t, m, keyMsg{s: "a", text: "a"})
	}
	m = pressCmd(t, m, keyMsg{s: "n", text: "n"})
	if !m.wakeForm {
		t.Fatalf("wakeForm not open")
	}
	// Tab to kind, j cycles to "at".
	m = pressCmd(t, m, keyMsg{s: "tab"})
	m = pressCmd(t, m, keyMsg{s: "tab"})
	if m.wakeFormFocus != 2 {
		t.Fatalf("focus=%d want 2", m.wakeFormFocus)
	}
	m = pressCmd(t, m, keyMsg{s: "j", text: "j"})
	if wakeupKinds[m.wakeFormKind] != "at" {
		t.Fatalf("kind=%s want at", wakeupKinds[m.wakeFormKind])
	}
}

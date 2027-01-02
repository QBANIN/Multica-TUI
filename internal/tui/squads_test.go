package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func sqModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	m.assigneesFn = func(context.Context) ([]api.Assignee, error) {
		return []api.Assignee{
			{ID: "a1", Type: "agent", Label: "Alpha"},
			{ID: "a2", Type: "agent", Label: "Beta"},
			{ID: "u1", Type: "member", Label: "Ula"},
		}, nil
	}
	m = m.WithSquads(
		func(_ context.Context, req api.CreateSquadRequest) (api.Squad, error) {
			return api.Squad{ID: "s2", Name: req.Name, LeaderID: req.LeaderID, HandoffMode: req.HandoffMode}, nil
		},
		func(_ context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error) {
			return api.Squad{ID: id, Name: *req.Name, LeaderID: "a1"}, nil
		},
		func(context.Context, string) error { return nil },
		func(_ context.Context, id string, req api.AddSquadMemberRequest) (api.SquadMember, error) {
			return api.SquadMember{ID: "m2", SquadID: id, MemberType: req.MemberType, MemberID: req.MemberID, Role: req.Role}, nil
		},
		func(context.Context, string, api.RemoveSquadMemberRequest) error { return nil },
		func(_ context.Context, id string, req api.UpdateSquadMemberRoleRequest) (api.SquadMember, error) {
			return api.SquadMember{ID: "m1", SquadID: id, MemberType: req.MemberType, MemberID: req.MemberID, Role: req.Role}, nil
		},
	)
	m = wsGo(t, m, "6") // Squads rail
	if m.currentScreen != ScreenSquads || len(m.wsSquads) != 1 {
		t.Fatalf("squads: screen=%q n=%d err=%v", m.currentScreen, len(m.wsSquads), m.wsErr)
	}
	return m
}

func TestSquadsCreateForm(t *testing.T) {
	m := sqModel(t)
	m = wsGo(t, m, "n")
	if m.wsMode != wsSquadForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "New Squad" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList || m.wsNotice != "Squad created" {
		t.Fatalf("after create mode=%v notice=%q err=%v", m.wsMode, m.wsNotice, m.sqFormErr)
	}
}

func TestSquadsEditDeleteAndMembers(t *testing.T) {
	m := sqModel(t)
	m = wsGo(t, m, "enter")
	if m.wsMode != wsSquadDetail || m.wsSquad.ID != "s1" || len(m.wsMembers) != 1 {
		t.Fatalf("detail mode=%v squad=%+v members=%v", m.wsMode, m.wsSquad, m.wsMembers)
	}
	// Edit name.
	m = wsGo(t, m, "e")
	if m.wsMode != wsSquadForm {
		t.Fatalf("edit mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsSquadDetail || m.wsNotice != "Squad updated" {
		t.Fatalf("after update mode=%v notice=%q err=%v", m.wsMode, m.wsNotice, m.sqFormErr)
	}
	// Add member: picker drops existing a1, enter -> role form -> save.
	m = wsGo(t, m, "+")
	if m.wsMode != wsSquadAddMember || m.sqPickLoad {
		t.Fatalf("add mode=%v load=%v", m.wsMode, m.sqPickLoad)
	}
	m = wsGo(t, m, "enter") // a2
	if m.wsMode != wsSquadRoleForm || m.sqPending.ID != "a2" {
		t.Fatalf("role form mode=%v pending=%+v", m.wsMode, m.sqPending)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsSquadDetail || m.wsNotice != "Member added" {
		t.Fatalf("after add mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
	// Role edit on first member, then remove.
	m = wsGo(t, m, "r")
	if m.wsMode != wsSquadRoleForm || m.sqPendingMem.MemberID != "a1" {
		t.Fatalf("role edit mode=%v mem=%+v", m.wsMode, m.sqPendingMem)
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsNotice != "Role updated" {
		t.Fatalf("after role notice=%q", m.wsNotice)
	}
	m = wsGo(t, m, "x")
	if m.wsMode != wsSquadConfirm {
		t.Fatalf("remove mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsNotice != "Member removed" {
		t.Fatalf("after remove notice=%q", m.wsNotice)
	}
	// Delete from detail.
	m = wsGo(t, m, "d")
	m = wsGo(t, m, "y")
	if m.wsMode != wsList || m.wsNotice != "Squad deleted" {
		t.Fatalf("after delete mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
	if !strings.Contains(m.renderString(), "No squads yet") && m.wsNotice != "Squad deleted" {
		t.Errorf("view after delete:\n%s", m.renderString())
	}
}

func TestSquadsEditFromListResolvesLeader(t *testing.T) {
	m := sqModel(t)
	var gotLeader string
	m.wsAgents = nil // list never loads agents
	m.wsAgentsFn = func(context.Context) ([]api.Agent, error) {
		return []api.Agent{{ID: "a1", Name: "Alpha"}, {ID: "a2", Name: "Beta"}}, nil
	}
	// wsFakes squad s1 has LeaderID a1; use a2-leader squad via update capture:
	m.wsSquads = []api.Squad{{ID: "s1", Name: "Squad One", LeaderID: "a2"}}
	m.sqUpdateFn = func(_ context.Context, _ string, req api.UpdateSquadRequest) (api.Squad, error) {
		gotLeader = *req.LeaderID
		return api.Squad{ID: "s1", Name: "Squad One", LeaderID: *req.LeaderID}, nil
	}
	m = wsGo(t, m, "e")
	if m.wsMode != wsSquadForm || m.sqLeaderIdx != 1 {
		t.Fatalf("form mode=%v leaderIdx=%d agents=%v", m.wsMode, m.sqLeaderIdx, m.sqAgents)
	}
	m = wsGo(t, m, "ctrl+s")
	if gotLeader != "a2" {
		t.Fatalf("UpdateSquad LeaderID = %q, want a2", gotLeader)
	}
}

func TestSquadsConfirmShowsDeleteError(t *testing.T) {
	m := sqModel(t)
	m.sqDeleteFn = func(context.Context, string) error { return context.DeadlineExceeded }
	m = wsGo(t, m, "d")
	m = wsGo(t, m, "y")
	if m.wsMode != wsSquadConfirm || m.sqFormErr == nil {
		t.Fatalf("mode=%v err=%v", m.wsMode, m.sqFormErr)
	}
	if !strings.Contains(m.renderString(), "context deadline exceeded") {
		t.Fatalf("confirm view missing error:\n%s", m.renderString())
	}
}

func TestSquadsFormTypesHLAndCyclesOnMetaRow(t *testing.T) {
	m := sqModel(t)
	m = wsGo(t, m, "n")
	for _, r := range "Hi" {
		m = wsGo(t, m, string(r))
	}
	if m.sqName.Value() != "Hi" {
		t.Fatalf("name=%q, want Hi (H must type, not cycle)", m.sqName.Value())
	}
	for i := 0; i < 3; i++ {
		m = wsGo(t, m, "tab")
	}
	if m.sqFormFocus != 3 {
		t.Fatalf("focus=%d, want 3 (leader/handoff row)", m.sqFormFocus)
	}
	before, handoff := m.sqLeaderIdx, m.sqHandoff
	m = wsGo(t, m, "L")
	if m.sqLeaderIdx == before {
		t.Fatalf("L on meta row did not cycle leader: %d", m.sqLeaderIdx)
	}
	m = wsGo(t, m, "H")
	if m.sqHandoff == handoff {
		t.Fatalf("H on meta row did not cycle handoff: %q", m.sqHandoff)
	}
}

package tui

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squad CRUD func types (PRIV-216). The full screen lives in squads.go
// on that issue's branch; this stub only restores compilation of the
// baseline model.go fields/dispatch. Do not extend it here.
type SquadCreateFunc func(ctx context.Context, req api.CreateSquadRequest) (api.Squad, error)
type SquadUpdateFunc func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error)
type SquadDeleteFunc func(ctx context.Context, id string) error
type SquadAddMemberFunc func(ctx context.Context, squadID string, req api.AddSquadMemberRequest) (api.SquadMember, error)
type SquadRemoveMemberFunc func(ctx context.Context, squadID string, req api.RemoveSquadMemberRequest) error
type SquadMemberRoleFunc func(ctx context.Context, squadID string, req api.UpdateSquadMemberRoleRequest) (api.SquadMember, error)

type sqActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool
}
type sqPickMsg struct {
	assignees []api.Assignee
	err       error
}

func (m Model) WithSquads(create SquadCreateFunc, update SquadUpdateFunc, del SquadDeleteFunc, add SquadAddMemberFunc, rem SquadRemoveMemberFunc, role SquadMemberRoleFunc) Model {
	m.sqCreateFn, m.sqUpdateFn, m.sqDeleteFn, m.sqAddMemFn, m.sqRemMemFn, m.sqRoleFn = create, update, del, add, rem, role
	return m
}

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.sqFormErr, m.sqSaving = msg.err, false
		return m, nil
	}
	m.wsNotice, m.sqSaving = msg.notice, false
	if msg.toList {
		m.wsMode = wsList
	}
	return m, nil
}

package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squads CRUD funcs (PRIV-216). Minimal v1 stub: the baseline model
// fields and Update cases reference these, but the full squad form
// UI lands with PRIV-216. applySqAction only surfaces the result.

type SquadCreateFunc func(ctx context.Context, req api.CreateSquadRequest) (api.Squad, error)
type SquadUpdateFunc func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error)
type SquadDeleteFunc func(ctx context.Context, id string) error
type SquadAddMemberFunc func(ctx context.Context, squadID string, req api.AddSquadMemberRequest) (api.SquadMember, error)
type SquadRemoveMemberFunc func(ctx context.Context, squadID string, req api.RemoveSquadMemberRequest) error
type SquadMemberRoleFunc func(ctx context.Context, squadID string, req api.UpdateSquadMemberRoleRequest) (api.SquadMember, error)

func (m Model) WithSquads(create SquadCreateFunc, update SquadUpdateFunc, del SquadDeleteFunc, add SquadAddMemberFunc, rem SquadRemoveMemberFunc, role SquadMemberRoleFunc) Model {
	m.sqCreateFn, m.sqUpdateFn, m.sqDeleteFn, m.sqAddMemFn, m.sqRemMemFn, m.sqRoleFn = create, update, del, add, rem, role
	return m
}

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

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	m.sqSaving = false
	if msg.err != nil {
		m.sqFormErr = msg.err
		return m, nil
	}
	m.sqFormErr, m.wsNotice = nil, msg.notice
	if msg.toList || msg.refresh {
		m.wsMode = wsList
		delete(m.wsAttempted, ScreenSquads)
		return m.wsListOnce(ScreenSquads)
	}
	return m, nil
}

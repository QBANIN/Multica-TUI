package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squad CRUD func types (PRIV-216). The squad screen UI lives on the
// PRIV-216 branch; this file only restores the model fields from the
// 9ca398f baseline, whose squads.go was never committed.
type SquadCreateFunc func(ctx context.Context, req api.CreateSquadRequest) (api.Squad, error)
type SquadUpdateFunc func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error)
type SquadDeleteFunc func(ctx context.Context, id string) error
type SquadAddMemberFunc func(ctx context.Context, squadID string, memberType, memberID, role string) (api.SquadMember, error)
type SquadRemoveMemberFunc func(ctx context.Context, squadID, memberID string) error
type SquadMemberRoleFunc func(ctx context.Context, squadID, memberID, role string) (api.SquadMember, error)

type sqActionMsg struct {
	err             error
	notice          string
	toList, refresh bool
}
type sqPickMsg struct {
	assignees []api.Assignee
	err       error
}

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.sqFormErr = msg.err
	}
	if msg.toList {
		m.wsMode = wsList
	}
	return m, nil
}

func (m Model) WithSquads(create SquadCreateFunc, update SquadUpdateFunc, del SquadDeleteFunc, add SquadAddMemberFunc, rem SquadRemoveMemberFunc, role SquadMemberRoleFunc) Model {
	m.sqCreateFn, m.sqUpdateFn, m.sqDeleteFn, m.sqAddMemFn, m.sqRemMemFn, m.sqRoleFn = create, update, del, add, rem, role
	return m
}

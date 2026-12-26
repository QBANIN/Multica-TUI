package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squads CRUD types (PRIV-216). The full squads screen lands on its own
// branch; this baseline file only supplies the types/messages the shell
// already references so the tree builds. PRIV-239 adds nothing here.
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
	err    error
	notice string
}
type sqPickMsg struct {
	assignees []api.Assignee
	err       error
}

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.sqFormErr, m.sqSaving = msg.err, false
		return m, nil
	}
	m.sqSaving = false
	if msg.notice != "" {
		m.notice = msg.notice
	}
	return m, m.wsListCmd(ScreenSquads)
}

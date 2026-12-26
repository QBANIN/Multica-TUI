package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Minimal stub so the baseline model fields compile: the full Squads
// CRUD screen lives in PRIV-216 (squads.go there). Do not extend here.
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

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.sqFormErr = msg.err
		return m, nil
	}
	m.wsNotice = msg.notice
	m.wsMode = wsList
	return m, m.wsListCmd(ScreenSquads)
}

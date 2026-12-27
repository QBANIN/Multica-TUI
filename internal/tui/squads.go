package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Baseline repair: the baseline commit added the squads-CRUD fields to
// Model (internal/tui/model.go) but not the squads.go screen they belong
// to (PRIV-216, landed later on main). This stub defines only what
// model.go references so the package builds; the full screen is out of
// scope for PRIV-281 (CLI CRUD) and is not wired into navigation here.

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
	}
	m.wsNotice = msg.notice
	return m, nil
}

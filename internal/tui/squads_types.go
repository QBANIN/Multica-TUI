package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squad CRUD func types (PRIV-216 screen lives on its own branch; the
// Model fields in model.go reference these so the baseline compiles).
type SquadCreateFunc func(ctx context.Context, req api.CreateSquadRequest) (api.Squad, error)
type SquadUpdateFunc func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error)
type SquadDeleteFunc func(ctx context.Context, id string) error
type SquadAddMemberFunc func(ctx context.Context, squadID string, req api.AddSquadMemberRequest) (api.SquadMember, error)
type SquadRemoveMemberFunc func(ctx context.Context, squadID string, req api.RemoveSquadMemberRequest) error
type sqActionMsg struct{ err error }
type sqPickMsg struct {
	assignees []api.Assignee
	err       error
}

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) { return m, nil }

type SquadMemberRoleFunc func(ctx context.Context, squadID string, req api.UpdateSquadMemberRoleRequest) (api.SquadMember, error)

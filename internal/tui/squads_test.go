package tui

import (
	"context"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestSquadsCreateFormAndSubmit(t *testing.T) {
	var created api.CreateSquadRequest
	m := wsModel(t, 120)
	m = m.WithSquads(
		func(_ context.Context, req api.CreateSquadRequest) (api.Squad, error) {
			created = req
			return api.Squad{ID: "s2", Name: req.Name}, nil
		},
		func(context.Context, string, api.UpdateSquadRequest) (api.Squad, error) { return api.Squad{}, nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string, api.AddSquadMemberRequest) (api.SquadMember, error) {
			return api.SquadMember{}, nil
		},
		func(context.Context, string, api.RemoveSquadMemberRequest) error { return nil },
		func(context.Context, string, api.UpdateSquadMemberRoleRequest) (api.SquadMember, error) {
			return api.SquadMember{}, nil
		},
	)
	m = wsGo(t, m, "6")
	if m.currentScreen != ScreenSquads || len(m.wsSquads) != 1 {
		t.Fatalf("screen=%q squads=%v err=%v", m.currentScreen, m.wsSquads, m.wsErr)
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsSquadForm {
		t.Fatalf("mode=%v, want wsSquadForm", m.wsMode)
	}
	m = wsGo(t, m, "Diag")
	m = wsGo(t, m, "ctrl+s")
	if created.Name != "Diag" {
		t.Fatalf("created=%+v", created)
	}
	if m.wsMode != wsList {
		t.Fatalf("mode=%v", m.wsMode)
	}
}

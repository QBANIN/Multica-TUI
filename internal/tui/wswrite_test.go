package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestAgentCreateEditDeleteConfirm(t *testing.T) {
	a, ar, sq, mem, rn, rm, cs, cm, chatSend := wsFakes()
	var created []string
	var updated []string
	var deleted []string
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil,
		a, ar, sq, mem, rn, rm, cs, cm, chatSend, nil, nil, nil,
		func(ctx context.Context, name, runtimeID string) (api.Agent, error) {
			created = append(created, name+"@"+runtimeID)
			return api.Agent{ID: "a3", Name: name}, nil
		},
		func(ctx context.Context, id, name string) (api.Agent, error) {
			updated = append(updated, id+"="+name)
			return api.Agent{ID: id, Name: name}, nil
		},
		func(ctx context.Context, id string) error {
			deleted = append(deleted, id)
			return nil
		},
		nil, nil, nil, nil, nil, nil, nil, nil, "https://api.multica.ai")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m.wsRuntimes = []api.Runtime{{ID: "rt-1"}}
	m = wsGo(t, m, "6") // Agents
	if m.currentScreen != ScreenAgents || len(m.wsAgents) != 2 {
		t.Fatalf("setup: screen=%q agents=%d err=%v", m.currentScreen, len(m.wsAgents), m.wsErr)
	}

	// n: create, esc cancels without calling the API.
	m, _ = send(t, m, "n")
	if m.wsMode != wsCreate {
		t.Fatalf("n: mode=%v, want wsCreate", m.wsMode)
	}
	m, _ = send(t, m, "esc")
	if m.wsMode != wsList || len(created) != 0 {
		t.Fatalf("esc: mode=%v created=%v", m.wsMode, created)
	}

	// n + enter: create with first runtime as binding.
	m, _ = send(t, m, "n")
	m.wsComposer.SetValue("Gamma")
	m, cmd := send(t, m, "enter")
	m = drain(t, m, cmd)
	if len(created) != 1 || created[0] != "Gamma@rt-1" {
		t.Fatalf("create calls=%v, want [Gamma@rt-1]", created)
	}
	if m.wsMode != wsList {
		t.Fatalf("after create: mode=%v", m.wsMode)
	}

	// e: edit prefilled from cursor row, enter updates.
	m, _ = send(t, m, "e")
	if m.wsMode != wsEdit || m.wsComposer.Value() != "Alpha" {
		t.Fatalf("e: mode=%v composer=%q", m.wsMode, m.wsComposer.Value())
	}
	m.wsComposer.SetValue("Alpha2")
	m, cmd = send(t, m, "enter")
	m = drain(t, m, cmd)
	if len(updated) != 1 || updated[0] != "a1=Alpha2" {
		t.Fatalf("update calls=%v, want [a1=Alpha2]", updated)
	}

	// d: confirm with n cancels; d + y deletes.
	m, _ = send(t, m, "d")
	if m.wsMode != wsDeleteConfirm {
		t.Fatalf("d: mode=%v, want wsDeleteConfirm", m.wsMode)
	}
	m, _ = send(t, m, "n")
	if m.wsMode != wsList || len(deleted) != 0 {
		t.Fatalf("d/n: mode=%v deleted=%v", m.wsMode, deleted)
	}
	m, _ = send(t, m, "d")
	m, cmd = send(t, m, "y")
	m = drain(t, m, cmd)
	if len(deleted) != 1 || deleted[0] != "a1" {
		t.Fatalf("delete calls=%v, want [a1]", deleted)
	}
}

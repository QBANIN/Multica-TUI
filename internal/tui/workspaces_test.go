package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func wsListModel(t *testing.T) Model {
	t.Helper()
	ws := []api.Workspace{
		{ID: "ws-1", Name: "Acme", Slug: "acme", IssuePrefix: "ACME"},
		{ID: "ws-2", Name: "Beta", Slug: "beta", IssuePrefix: "BETA"},
	}
	var deleted, left []string
	m := wsModel(t, 120)
	m.currentWorkspaceID = "ws-1"
	m = m.WithWorkspaces(
		func(context.Context) ([]api.Workspace, error) { return ws, nil },
		func(_ context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error) {
			return api.Workspace{ID: id, Name: *req.Name}, nil
		},
		func(_ context.Context, id string) error { deleted = append(deleted, id); return nil },
		func(_ context.Context, id string) error { left = append(left, id); return nil },
		func(m Model, id string) (Model, tea.Cmd) {
			m.currentWorkspaceID = id
			return m, nil
		},
	)
	_ = deleted
	_ = left
	m = wsGo(t, m, "w")
	if m.currentScreen != ScreenWorkspaces {
		t.Fatalf("screen = %q err=%v", m.currentScreen, m.wsErr)
	}
	if len(m.wsWorkspaces) != 2 {
		t.Fatalf("workspaces = %v err=%v", m.wsWorkspaces, m.wsErr)
	}
	if v := m.View(); !strings.Contains(v, "Acme") || !strings.Contains(v, "current") {
		t.Errorf("view missing workspace/current:\n%s", v)
	}
	return m
}

func TestWorkspacesEditAndSwitch(t *testing.T) {
	m := wsListModel(t)
	// Edit ws-1, rename, save.
	m = wsGo(t, m, "e")
	if m.wsMode != wsWSForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	// Clear name field: select-all via ctrl+a is textarea-specific; use backspace loop.
	for range m.wsName.Value() {
		m = wsGo(t, m, "backspace")
	}
	for _, r := range "Acme Renamed" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList || m.wsFormErr != nil {
		t.Fatalf("after save mode=%v err=%v notice=%q", m.wsMode, m.wsFormErr, m.wsNotice)
	}
	// Switch to ws-2.
	m = wsGo(t, m, "down")
	m = wsGo(t, m, "enter")
	if m.currentWorkspaceID != "ws-2" {
		t.Fatalf("current = %q", m.currentWorkspaceID)
	}
}

func TestWorkspacesDeleteAndLeaveConfirm(t *testing.T) {
	m := wsListModel(t)
	m = wsGo(t, m, "down") // ws-2
	m = wsGo(t, m, "d")
	if m.wsMode != wsWSConfirm || m.wsConfirm != "delete" {
		t.Fatalf("mode=%v confirm=%q", m.wsMode, m.wsConfirm)
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsList {
		t.Fatalf("after cancel mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "l")
	if m.wsMode != wsWSConfirm || m.wsConfirm != "leave" {
		t.Fatalf("mode=%v confirm=%q", m.wsMode, m.wsConfirm)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsList || m.wsNotice != "Workspace left" {
		t.Fatalf("after leave mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
}

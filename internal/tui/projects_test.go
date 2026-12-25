package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func projModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	projects := []api.Project{{ID: "p1", Title: "Alpha", Status: "planned", Priority: "high", IssueCount: 1, DoneCount: 0}}
	m = m.WithProjects(
		func(context.Context) ([]api.Project, error) { return projects, nil },
		func(context.Context, string) (api.Project, error) { return projects[0], nil },
		func(_ context.Context, req api.CreateProjectRequest) (api.Project, error) {
			return api.Project{ID: "p2", Title: req.Title, Status: req.Status}, nil
		},
		func(context.Context, string, api.UpdateProjectRequest) (api.Project, error) { return projects[0], nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string) (api.Project, error) { return projects[0], nil },
		func(context.Context, string) (api.Project, error) { return projects[0], nil },
		func(context.Context, string) ([]api.Issue, error) {
			return []api.Issue{{ID: "i1", Identifier: "PRIV-1", Title: "First", Status: "todo"}}, nil
		},
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
	)
	// railScreens: Projects is the 8th rail entry (key "8").
	m = wsGo(t, m, "8")
	if m.currentScreen != ScreenProjects {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	return m
}

func TestProjectsListDetailArchive(t *testing.T) {
	m := projModel(t)
	if len(m.wsProjects) != 1 {
		t.Fatalf("projects = %v err=%v", m.wsProjects, m.wsErr)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsProjectDetail || m.wsProject.Title != "Alpha" || len(m.wsProjectIssues) != 1 {
		t.Fatalf("detail mode=%v project=%+v issues=%v", m.wsMode, m.wsProject, m.wsProjectIssues)
	}
	if v := m.View(); !strings.Contains(v, "First") {
		t.Errorf("detail view missing issue:\n%s", v)
	}
	// Archive via confirm.
	m = wsGo(t, m, "a")
	if m.wsMode != wsProjectConfirm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsProjectDetail {
		t.Fatalf("after archive mode = %v notice=%q", m.wsMode, m.wsNotice)
	}
}

func TestProjectsCreateForm(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "n")
	if m.wsMode != wsProjectForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "NewProj" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList {
		t.Fatalf("after create mode = %v err=%v", m.wsMode, m.projFormErr)
	}
}

func TestProjectsEmptyTitle(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "n")
	m = wsGo(t, m, "ctrl+s")
	if m.projFormErr == nil {
		t.Fatal("empty title should error")
	}
	_ = tea.KeyMsg{}
}

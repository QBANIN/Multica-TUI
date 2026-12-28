package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func globalModel(t *testing.T) Model {
	t.Helper()
	m := loadedModel(t, sampleIssues(), nil)
	m = m.WithGlobalSearch(func(context.Context, string) ([]api.SearchIssueResult, []api.SearchProjectResult, []api.SearchDocResult, error) {
		return []api.SearchIssueResult{{Issue: api.Issue{ID: "1", Identifier: "PRIV-1", Title: "First issue", Status: "todo"}}},
			[]api.SearchProjectResult{{Project: api.Project{ID: "p1", Title: "Alpha", Status: "planned"}}},
			[]api.SearchDocResult{{ID: "d1", Title: "Runbook", MatchSource: "title"}}, nil
	})
	m = m.WithProjects(
		func(context.Context) ([]api.Project, error) { return nil, nil },
		func(context.Context, string) (api.Project, error) { return api.Project{ID: "p1", Title: "Alpha"}, nil },
		func(_ context.Context, req api.CreateProjectRequest) (api.Project, error) {
			return api.Project{ID: "p2", Title: req.Title}, nil
		},
		nil, nil, nil, nil,
		func(context.Context, string) ([]api.Issue, error) { return nil, nil },
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	return m
}

func TestGlobalActionsNewProject(t *testing.T) {
	m := globalModel(t)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "ctrl+n")
	if m.overlay != overlayGlobalActions || !strings.Contains(m.View(), "New project") {
		t.Fatalf("menu overlay=%v view:\n%s", m.overlay, m.View())
	}
	m, _ = send(t, m, "down")
	m, cmd := send(t, m, "enter")
	m = drain(t, m, cmd)
	if m.currentScreen != ScreenProjects || m.wsMode != wsProjectForm {
		t.Fatalf("screen=%q mode=%v (want Projects form)", m.currentScreen, m.wsMode)
	}
}

func TestGlobalActionsNewIssue(t *testing.T) {
	m := globalModel(t)
	m, _ = send(t, m, "ctrl+n")
	m, _ = send(t, m, "enter") // first action
	if m.view != viewPlan {
		t.Fatalf("view = %v (want plan/new issue)", m.view)
	}
}

func TestGlobalSearchAllKinds(t *testing.T) {
	m := globalModel(t)
	m, _ = send(t, m, "ctrl+k")
	if m.overlay != overlayGlobalSearch {
		t.Fatalf("overlay = %v", m.overlay)
	}
	m, cmd := send(t, m, "h")
	m = drain(t, m, cmd)
	if len(m.gsIssues) != 1 || len(m.gsProjects) != 1 || len(m.gsDocs) != 1 {
		t.Fatalf("results = %d/%d/%d err=%v", len(m.gsIssues), len(m.gsProjects), len(m.gsDocs), m.gsErr)
	}
	v := m.View()
	for _, want := range []string{"PRIV-1", "Alpha", "Runbook"} {
		if !strings.Contains(v, want) {
			t.Errorf("search view missing %q:\n%s", want, v)
		}
	}
	// Enter opens the issue hit.
	m, _ = send(t, m, "enter")
	if m.currentScreen != ScreenIssueDetail || m.detailID != "1" {
		t.Fatalf("enter issue: screen=%q id=%q", m.currentScreen, m.detailID)
	}
}

func TestGlobalSearchProjectHit(t *testing.T) {
	m := globalModel(t)
	m, _ = send(t, m, "ctrl+k")
	m, cmd := send(t, m, "h")
	m = drain(t, m, cmd)
	m, _ = send(t, m, "down") // issue -> project
	m, cmd = send(t, m, "enter")
	m = drain(t, m, cmd)
	if m.currentScreen != ScreenProjects || m.wsMode != wsProjectDetail || m.wsProject.Title != "Alpha" {
		t.Fatalf("screen=%q mode=%v project=%+v", m.gsMeta(), m.wsMode, m.wsProject)
	}
}

func (m Model) gsMeta() string { return string(m.currentScreen) }

func TestGlobalOverlayVisibleInDetail(t *testing.T) {
	m := detailModel(t, Detail{Issue: sampleIssues()[0]}, nil)
	m = m.WithGlobalSearch(func(context.Context, string) ([]api.SearchIssueResult, []api.SearchProjectResult, []api.SearchDocResult, error) {
		return nil, nil, nil, nil
	})
	m, _ = send(t, m, "ctrl+k")
	if m.overlay != overlayGlobalSearch || !strings.Contains(m.View(), "Type to search") {
		t.Fatalf("detail ctrl+k: overlay=%v\n%s", m.overlay, m.View())
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "ctrl+n")
	if m.overlay != overlayGlobalActions || !strings.Contains(m.View(), "Global actions") {
		t.Fatalf("detail ctrl+n: overlay=%v\n%s", m.overlay, m.View())
	}
}

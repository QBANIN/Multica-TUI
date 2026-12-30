package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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
	if m.overlay != overlayGlobalActions || !strings.Contains(m.renderString(), "New project") {
		t.Fatalf("menu overlay=%v view:\n%s", m.overlay, m.renderString())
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
	v := m.renderString()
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

func TestGlobalSearchFilterNarrowsByType(t *testing.T) {
	m := globalModel(t)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "ctrl+k")
	m, cmd := send(t, m, "h")
	m = drain(t, m, cmd)
	if len(m.globalRows()) != 4 { // 3 results + only "Help" matches query "h" among commands
		t.Fatalf("all rows = %d (%v)", len(m.globalRows()), m.globalRows())
	}
	m, _ = send(t, m, "tab") // issues only
	if m.gsFilter != gsFilterIssues || len(m.globalRows()) != 1 || !strings.Contains(m.globalRows()[0], "PRIV-1") {
		t.Fatalf("issues filter = %v rows=%v", m.gsFilter, m.globalRows())
	}
	m, _ = send(t, m, "tab") // projects only
	if len(m.globalRows()) != 1 || !strings.Contains(m.globalRows()[0], "Alpha") {
		t.Fatalf("projects filter rows=%v", m.globalRows())
	}
	m, _ = send(t, m, "shift+tab") // back to issues
	if m.gsFilter != gsFilterIssues {
		t.Fatalf("shift+tab filter = %v", m.gsFilter)
	}
}

func TestGlobalSearchCommandsFilterAndEnter(t *testing.T) {
	m := globalModel(t)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "ctrl+k")
	for range 4 {
		m, _ = send(t, m, "tab") // all -> ... -> commands
	}
	if m.gsFilter != gsFilterCommands || len(m.globalRows()) != 4 {
		t.Fatalf("commands filter = %v rows=%v", m.gsFilter, m.globalRows())
	}
	m, _ = send(t, m, "down") // New project
	m, cmd := send(t, m, "enter")
	m = drain(t, m, cmd)
	if m.currentScreen != ScreenProjects || m.wsMode != wsProjectForm {
		t.Fatalf("command enter: screen=%q mode=%v", m.currentScreen, m.wsMode)
	}
}

func (m Model) gsMeta() string { return string(m.currentScreen) }

func TestGlobalOverlayVisibleInDetail(t *testing.T) {
	m := detailModel(t, Detail{Issue: sampleIssues()[0]}, nil)
	m = m.WithGlobalSearch(func(context.Context, string) ([]api.SearchIssueResult, []api.SearchProjectResult, []api.SearchDocResult, error) {
		return nil, nil, nil, nil
	})
	m, _ = send(t, m, "ctrl+k")
	if m.overlay != overlayGlobalSearch || !strings.Contains(m.renderString(), "Type to search") {
		t.Fatalf("detail ctrl+k: overlay=%v\n%s", m.overlay, m.renderString())
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "ctrl+n")
	if m.overlay != overlayGlobalActions || !strings.Contains(m.renderString(), "Global actions") {
		t.Fatalf("detail ctrl+n: overlay=%v\n%s", m.overlay, m.renderString())
	}
}

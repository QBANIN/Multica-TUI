package tui

import (
	"context"
	"errors"
	"os"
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

func TestProjectsConfirmCancelFromListStaysList(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "d")
	if m.wsMode != wsProjectConfirm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsList {
		t.Fatalf("cancel from list mode = %v, want wsList", m.wsMode)
	}
}

func TestProjectsConfirmCancelFromDetailReturnsDetail(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "a")
	m = wsGo(t, m, "esc")
	if m.wsMode != wsProjectDetail {
		t.Fatalf("cancel from detail mode = %v, want wsProjectDetail", m.wsMode)
	}
}

func TestProjectsArchiveErrorVisible(t *testing.T) {
	m := projModel(t)
	// Rebuild with failing archive.
	m = wsModel(t, 120)
	m = m.WithProjects(
		func(context.Context) ([]api.Project, error) {
			return []api.Project{{ID: "p1", Title: "Alpha", Status: "planned"}}, nil
		},
		func(context.Context, string) (api.Project, error) {
			return api.Project{ID: "p1", Title: "Alpha", Status: "planned"}, nil
		},
		func(context.Context, api.CreateProjectRequest) (api.Project, error) { return api.Project{}, nil },
		func(context.Context, string, api.UpdateProjectRequest) (api.Project, error) {
			return api.Project{}, nil
		},
		func(context.Context, string) error { return nil },
		func(context.Context, string) (api.Project, error) { return api.Project{}, errors.New("boom") },
		func(context.Context, string) (api.Project, error) { return api.Project{}, nil },
		func(context.Context, string) ([]api.Issue, error) { return nil, nil },
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
	)
	m = wsGo(t, m, "8")
	m = wsGo(t, m, "a")
	m = wsGo(t, m, "y")
	if !strings.Contains(m.View(), "boom") {
		t.Fatalf("archive error not visible:\n%s", m.View())
	}
}

func TestProjectsAddIssue(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "+")
	if m.wsMode != wsProjectAddIssue || len(m.projAddIssues) == 0 {
		t.Fatalf("add-issue mode=%v issues=%v", m.wsMode, m.projAddIssues)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsProjectDetail {
		t.Fatalf("after add mode = %v", m.wsMode)
	}
}

func TestProjectsEditForm(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "e")
	if m.wsMode != wsProjectForm || !m.projFormEdit || m.projTitle.Value() != "Alpha" {
		t.Fatalf("edit form mode=%v edit=%v title=%q", m.wsMode, m.projFormEdit, m.projTitle.Value())
	}
}

func TestProjectsGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := projModel(t)
	got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
	path := "testdata/golden/projects-list.txt"
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (run -update): %v", path, err)
	}
	if got+"\n" != string(want) {
		t.Errorf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

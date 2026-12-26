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
		func(context.Context, string) ([]api.ProjectMember, error) {
			return []api.ProjectMember{{ProjectID: "p1", UserID: "u1", Name: "Ann", Email: "ann@example.com"}}, nil
		},
		func(_ context.Context, _ string, ids []string) ([]api.ProjectMember, error) {
			return []api.ProjectMember{{ProjectID: "p1", UserID: ids[0], Name: "Bob", Email: "bob@example.com"}}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context) ([]api.WorkspaceMember, error) {
			return []api.WorkspaceMember{{UserID: "u1", Name: "Ann", Email: "ann@example.com"}, {UserID: "u2", Name: "Bob", Email: "bob@example.com"}}, nil
		},
		func(context.Context, string) ([]api.ProjectResource, error) {
			return []api.ProjectResource{{ID: "r1", ProjectID: "p1", ResourceType: "github_repo", ResourceRef: map[string]any{"url": "https://github.com/x/y"}}}, nil
		},
		func(_ context.Context, _ string, req api.CreateProjectResourceRequest) (api.ProjectResource, error) {
			return api.ProjectResource{ID: "r2", ResourceType: req.ResourceType, ResourceRef: req.ResourceRef}, nil
		},
		func(context.Context, string, string, api.UpdateProjectResourceRequest) (api.ProjectResource, error) {
			return api.ProjectResource{}, nil
		},
		func(context.Context, string, string) error { return nil },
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

func TestProjectMembersAddRemove(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "enter") // detail loads members+resources
	if len(m.wsProjectMembers) != 1 || len(m.wsProjectResources) != 1 {
		t.Fatalf("detail members=%v resources=%v", m.wsProjectMembers, m.wsProjectResources)
	}
	m = wsGo(t, m, "m")
	if m.wsMode != wsProjectMembers {
		t.Fatalf("mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "a") // add picker: Ann already member, only Bob
	if m.wsMode != wsProjectAddMember || len(m.projAddCandidates()) != 1 || m.projAddCandidates()[0].Name != "Bob" {
		t.Fatalf("add mode=%v candidates=%v", m.wsMode, m.projAddCandidates())
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsProjectMembers {
		t.Fatalf("after add mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "d")
	if m.wsMode != wsProjectConfirm || m.projConfirm != "remove-member" {
		t.Fatalf("confirm mode=%v action=%q", m.wsMode, m.projConfirm)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsProjectMembers {
		t.Fatalf("after remove mode=%v", m.wsMode)
	}
}

func TestProjectResourcesCreateEditDelete(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "r")
	if m.wsMode != wsProjectResources || len(m.wsProjectResources) != 1 {
		t.Fatalf("mode=%v resources=%v", m.wsMode, m.wsProjectResources)
	}
	// Create a local_directory resource (needs daemon_id).
	m = wsGo(t, m, "n")
	if m.wsMode != wsProjectResourceForm {
		t.Fatalf("form mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "T") // cycle to local_directory
	for _, r := range "/home/qba/repo" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "tab")
	for _, r := range "daemon-1" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsProjectResources || m.projFormErr != nil {
		t.Fatalf("after create mode=%v err=%v", m.wsMode, m.projFormErr)
	}
	// Edit existing (cursor 0) then delete it.
	m = wsGo(t, m, "e")
	if m.projResFormEdit != true || m.projResValue.Value() != "https://github.com/x/y" {
		t.Fatalf("edit form edit=%v value=%q", m.projResFormEdit, m.projResValue.Value())
	}
	m = wsGo(t, m, "esc")
	m = wsGo(t, m, "d")
	if m.projConfirm != "delete-resource" {
		t.Fatalf("confirm=%q", m.projConfirm)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsProjectResources {
		t.Fatalf("after delete mode=%v", m.wsMode)
	}
}

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestProjectDetailAndWrite(t *testing.T) {
	m := wsModel(t, 120)
	edited := ""
	m = m.WithProjects(
		func(context.Context) ([]api.Project, error) {
			return []api.Project{{ID: "p1", Title: "Launch", Status: "active", Priority: "high"}}, nil
		},
		func(_ context.Context, id string) (api.Project, error) {
			return api.Project{ID: id, Title: "Launch", Status: "active", Priority: "high", IssueCount: 3, DoneCount: 1}, nil
		},
		nil,
		func(_ context.Context, id string, req api.UpdateProjectRequest) (api.Project, error) {
			edited = id + ":" + *req.Title
			return api.Project{ID: id, Title: *req.Title}, nil
		},
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	m, cmd := m.gotoScreen(ScreenProjects)
	m = drain(t, m, cmd)
	m, cmd = m.wsEnter()
	m = drain(t, m, cmd)
	if m.wsMode != wsProjectDetail || m.wsProject.ID != "p1" {
		t.Fatalf("project detail: mode=%v %+v", m.wsMode, m.wsProject)
	}
	if v := m.renderString(); !strings.Contains(v, "Launch") {
		t.Errorf("project detail view:\n%s", v)
	}
	// ws write path: edit via wsSubmitWrite
	m2 := m
	m2.wsUpdateProjectFn = func(_ context.Context, id, title string) (api.Project, error) {
		edited = id + ":" + title
		return api.Project{ID: id, Title: title}, nil
	}
	m2.wsMode, m2.wsWriteID = wsEdit, "p1"
	m2.wsComposer.SetValue("Renamed")
	m3, cmd := m2.wsSubmitWrite()
	drain(t, m3, cmd)
	if edited != "p1:Renamed" {
		t.Fatalf("edit = %q", edited)
	}
}

func TestRuntimeDetail(t *testing.T) {
	m := wsModel(t, 120)
	rt := api.Runtime{ID: "r1", Name: "mac.local", Provider: "claude", Status: "online"}
	m = m.WithRuntimes(
		func(context.Context) ([]api.Runtime, error) { return []api.Runtime{rt}, nil },
		func(_ context.Context, id string) (api.Runtime, error) { return rt, nil },
		nil, nil, nil, nil, nil, nil)
	m, cmd := m.gotoScreen(ScreenRuntimes)
	m = drain(t, m, cmd)
	m, cmd = m.wsEnter()
	m = drain(t, m, cmd)
	if m.wsMode != wsRuntimeDetail || m.wsRuntime.ID != "r1" {
		t.Fatalf("runtime detail: mode=%v %+v", m.wsMode, m.wsRuntime)
	}
	if v := m.renderString(); !strings.Contains(v, "claude") {
		t.Errorf("runtime detail view:\n%s", v)
	}
}

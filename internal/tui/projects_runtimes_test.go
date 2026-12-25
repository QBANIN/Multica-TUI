package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestProjectDetailAndWrite(t *testing.T) {
	m := wsModel(t, 120)
	m.wsProjectsFn = func(context.Context) ([]api.Project, error) {
		return []api.Project{{ID: "p1", Title: "Launch", Status: "active", Priority: "high"}}, nil
	}
	m.wsGetProjectFn = func(_ context.Context, id string) (api.Project, error) {
		return api.Project{ID: id, Title: "Launch", Status: "active", Priority: "high", IssueCount: 3, DoneCount: 1}, nil
	}
	edited := ""
	m.wsUpdateProjectFn = func(_ context.Context, id, title string) (api.Project, error) {
		edited = id + ":" + title
		return api.Project{ID: id, Title: title}, nil
	}
	m.wsDeleteProjectFn = func(context.Context, string) error { return nil }
	m.currentScreen = ScreenProjects
	m2, cmd := m.wsEnterScreen()
	m2 = drain(t, m2, cmd)
	m2, cmd = m2.wsEnter()
	m2 = drain(t, m2, cmd)
	if m2.wsMode != wsProjectDetail || m2.wsProjectDetail.IssueCount != 3 {
		t.Fatalf("project detail: mode=%v %+v", m2.wsMode, m2.wsProjectDetail)
	}
	if !strings.Contains(m2.renderString(), "3 (1 done)") {
		t.Errorf("project detail view:\n%s", m2.renderString())
	}
	// edit via write mode (cursor name comes from the list)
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
	m.wsRuntimesFn = func(context.Context) ([]api.Runtime, error) { return []api.Runtime{rt}, nil }

	m.currentScreen = ScreenRuntimes
	m2, cmd := m.wsEnterScreen()
	m2 = drain(t, m2, cmd)
	m2, cmd = m2.wsEnter()
	if m2.wsMode != wsRuntimeDetail || m2.wsRuntimeDetail.ID != "r1" {
		t.Fatalf("runtime detail: mode=%v %+v", m2.wsMode, m2.wsRuntimeDetail)
	}
	if !strings.Contains(m2.renderString(), "claude") {
		t.Errorf("runtime detail view:\n%s", m2.renderString())
	}
}

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestProjectsRuntimesAutopilotsLists(t *testing.T) {
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "https://api.multica.ai")
	m = m.WithProjects(func(ctx context.Context) ([]api.Project, error) {
		return []api.Project{{ID: "p1", Title: "Launch", Status: "active", Priority: "high"}}, nil
	}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	m = m.WithRuntimes(func(ctx context.Context) ([]api.Runtime, error) {
		return []api.Runtime{{ID: "r1", Name: "mac", Status: "online", Provider: "claude"}}, nil
	}, nil, nil, nil, nil, nil, nil, nil)
	m = m.WithAutopilots(func(ctx context.Context, status string) ([]api.Autopilot, error) {
		return []api.Autopilot{{ID: "a1", Title: "Daily", Status: "active", AssigneeType: "agent"}}, nil
	}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	m.width, m.height = 120, 24
	checks := []struct {
		screen ScreenID
		want   string
	}{
		{ScreenProjects, "Launch"},
		{ScreenRuntimes, "mac"},
		{ScreenAutopilots, "Daily"},
	}
	for _, c := range checks {
		mm := m
		mm.currentScreen = c.screen
		mm, cmd := mm.wsEnterScreen()
		if cmd == nil {
			t.Fatalf("%s: no fetch cmd", c.screen)
		}
		msg := cmd().(wsLoadedMsg)
		if msg.err != nil {
			t.Fatalf("%s: %v", c.screen, msg.err)
		}
		mm, _ = mm.applyWSLoaded(msg)
		if mm.wsListCount() != 1 {
			t.Fatalf("%s: count=%d", c.screen, mm.wsListCount())
		}
		if v := mm.renderString(); !strings.Contains(v, c.want) {
			t.Fatalf("%s render missing %s:\n%s", c.screen, c.want, v)
		}
	}
}

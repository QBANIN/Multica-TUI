package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func appsModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 79) // <80: down moves cursor, not rail
	ov := api.AppsOverview{
		CanManage: true, CatalogMode: "curated",
		Team:         []api.AppConnection{{ID: "c1", ToolkitSlug: "github", Status: "active", ConnectedAt: "2026-12-25T00:00:00Z"}},
		Personal:     []api.AppConnection{{ID: "c2", ToolkitSlug: "slack", Status: "active", ConnectedAt: "2026-12-25T00:00:00Z"}},
		AgentApps:    []api.AgentApp{{AgentID: "a1", ToolkitSlug: "github", AccountScope: "team", Level: "full"}},
		TeamRequests: []api.AppTeamRequest{{ToolkitSlug: "notion", RequestedBy: []string{"u1"}, AskedBy: []string{"u1"}, LastRequestedAt: "2026-12-25T00:00:00Z"}},
	}
	catalog := []api.AppCatalogEntry{
		{Slug: "github", Name: "GitHub", Category: "Code", Curated: true, ConnectMethod: "oauth", Allowed: true},
		{Slug: "slack", Name: "Slack", Category: "Chat", Allowed: true},
		{Slug: "notion", Name: "Notion", Category: "Docs", Allowed: true},
	}
	var connected, requested, dismissed []string
	m = m.WithApps(
		func(context.Context) (api.AppsOverview, error) { return ov, nil },
		func(context.Context, bool) ([]api.AppCatalogEntry, error) { return catalog, nil },
		func(_ context.Context, slug string) (string, error) {
			connected = append(connected, "team:"+slug)
			return "https://composio.example/team", nil
		},
		func(_ context.Context, slug string) (string, error) {
			connected = append(connected, "personal:"+slug)
			return "https://composio.example/personal", nil
		},
		func(context.Context, string) error { ov.Team = nil; return nil },
		func(_ context.Context, slug, _ string) error { requested = append(requested, slug); return nil },
		func(_ context.Context, slug string) error { dismissed = append(dismissed, slug); return nil },
	)
	m, cmd := m.gotoScreen(ScreenApps)
	m = drain(t, m, cmd)
	if m.currentScreen != ScreenApps {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	if len(m.wsAppCatalog) != 3 || len(m.wsApps.Team) != 1 {
		t.Fatalf("apps loaded: catalog=%v ov=%+v err=%v", m.wsAppCatalog, m.wsApps, m.wsErr)
	}
	_ = connected
	_ = requested
	_ = dismissed
	return m
}

func TestAppsListAndDetail(t *testing.T) {
	m := appsModel(t)
	v := m.renderString()
	for _, want := range []string{"GitHub", "team connected", "Slack", "personal connected", "Notion", "team requested"} {
		if !strings.Contains(v, want) {
			t.Errorf("apps list missing %q:\n%s", want, v)
		}
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAppDetail || m.wsAppSlug != "github" {
		t.Fatalf("detail mode=%v slug=%q", m.wsMode, m.wsAppSlug)
	}
	v = m.renderString()
	for _, want := range []string{"Team accounts:", "c1", "Agents using this app:", "a1", "C connect team", "d disconnect team"} {
		if !strings.Contains(v, want) {
			t.Errorf("detail missing %q:\n%s", want, v)
		}
	}
}

func TestAppsConnectPersonal(t *testing.T) {
	t.Setenv("MULTICATUI_OPEN", "true") // openURLCmd no-op
	m := appsModel(t)
	m = wsGo(t, m, "c")
	if m.wsNotice != "Opened connect link for github" {
		t.Fatalf("notice = %q err=%v", m.wsNotice, m.appErr)
	}
}

func TestAppsDisconnectConfirm(t *testing.T) {
	m := appsModel(t)
	m = wsGo(t, m, "d")
	if m.wsMode != wsAppConfirm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsList || m.wsNotice != "Disconnected team account for github" {
		t.Fatalf("after disconnect mode=%v notice=%q err=%v", m.wsMode, m.wsNotice, m.appErr)
	}
}

func TestAppsRequestAndDismiss(t *testing.T) {
	m := appsModel(t)
	m = wsGo(t, m, "down")
	m = wsGo(t, m, "down") // notion
	m = wsGo(t, m, "r")
	if m.wsNotice != "Team request sent for notion" {
		t.Fatalf("request notice = %q err=%v", m.wsNotice, m.appErr)
	}
	m = wsGo(t, m, "x")
	if m.wsNotice != "Team request withdrawn for notion" {
		t.Fatalf("dismiss notice = %q err=%v", m.wsNotice, m.appErr)
	}
}

func TestAppsSearchFilter(t *testing.T) {
	m := appsModel(t)
	if len(m.wsFilteredApps()) != 3 {
		t.Fatalf("rows = %d", len(m.wsFilteredApps()))
	}
	m.wsSearch = "slack"
	if f := m.wsFilteredApps(); len(f) != 1 || f[0].Slug != "slack" {
		t.Fatalf("filtered = %+v", f)
	}
}

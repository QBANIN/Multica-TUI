package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestAppsEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/apps":
			_, _ = w.Write([]byte(`{"catalog_mode":"curated","can_manage":true,"team":[{"id":"c1","toolkit_slug":"github","status":"active","connected_at":"2026-12-25T00:00:00Z"}],"personal":[],"agent_apps":[{"agent_id":"a1","toolkit_slug":"github","account_scope":"team","level":"full"}],"team_requests":[{"toolkit_slug":"slack","requested_by":["u1"],"asked_by":["u1"],"agent_ids":[],"last_requested_at":"2026-12-25T00:00:00Z"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/apps/catalog":
			_, _ = w.Write([]byte(`{"catalog_mode":"curated","apps":[{"slug":"github","name":"GitHub","curated":true,"allowed":true},{"slug":"slack","name":"Slack","curated":false,"allowed":true}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/apps/team/connect":
			_, _ = w.Write([]byte(`{"redirect_url":"https://composio.example/connect/team"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/apps/personal/connect":
			_, _ = w.Write([]byte(`{"redirect_url":"https://composio.example/connect/personal"}`))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/apps/team/connections/"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/apps/team/requests":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/apps/team/requests":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	ov, err := c.GetAppsOverview(ctx)
	if err != nil || !ov.CanManage || len(ov.Team) != 1 || ov.Team[0].ToolkitSlug != "github" || len(ov.TeamRequests) != 1 || len(ov.AgentApps) != 1 {
		t.Fatalf("GetAppsOverview = %+v err=%v", ov, err)
	}
	apps, err := c.ListAppCatalog(ctx, true)
	if err != nil || len(apps) != 2 || apps[0].Name != "GitHub" || !apps[0].Curated {
		t.Fatalf("ListAppCatalog = %+v err=%v", apps, err)
	}
	url, err := c.ConnectTeamApp(ctx, "github")
	if err != nil || url != "https://composio.example/connect/team" {
		t.Fatalf("ConnectTeamApp = %q err=%v", url, err)
	}
	url, err = c.ConnectPersonalApp(ctx, "slack")
	if err != nil || url != "https://composio.example/connect/personal" {
		t.Fatalf("ConnectPersonalApp = %q err=%v", url, err)
	}
	if err := c.DisconnectTeamApp(ctx, "c1"); err != nil {
		t.Fatalf("DisconnectTeamApp err=%v", err)
	}
	if err := c.RequestTeamApp(ctx, "slack", ""); err != nil {
		t.Fatalf("RequestTeamApp err=%v", err)
	}
	if err := c.DismissTeamAppRequest(ctx, "slack"); err != nil {
		t.Fatalf("DismissTeamAppRequest err=%v", err)
	}
	want := []string{
		"GET /api/apps?",
		"GET /api/apps/catalog?view=all",
		"POST /api/apps/team/connect?",
		"POST /api/apps/personal/connect?",
		"DELETE /api/apps/team/connections/c1?",
		"POST /api/apps/team/requests?",
		"DELETE /api/apps/team/requests?toolkit_slug=slack",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("requests = %v", got)
	}
}

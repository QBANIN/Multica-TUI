package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/notify"
)

// TestMenuTourEmptyWorkspaceNoRequests (PRIV-350 regression): with no
// workspace set, a full left-menu tour must issue no HTTP requests at
// all and fire no API-error notifications, and the keyboard must
// still navigate afterwards. The stub 400s everything without an
// X-Workspace-ID header, exactly like the real server.
func TestMenuTourEmptyWorkspaceNoRequests(t *testing.T) {
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		if r.Header.Get("X-Workspace-ID") == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"workspace_id or workspace_slug is required"}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	c, err := api.New(config.Config{ServerURL: srv.URL, Token: "tok"})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	m := wsModel(t, 120)
	m.wsAgentsFn = c.ListAgents
	m.wsSquadsFn = c.ListSquads
	m.wsRunsFn = c.ListRuns
	m.wsSessionsFn = c.ListChatSessions
	m.projListFn = func(ctx context.Context) ([]api.Project, error) { return c.ListProjects(ctx, true) }
	m.fetch = func(ctx context.Context) ([]api.Issue, error) { return c.ListIssues(ctx, api.DefaultIssueLimit) }
	m.inboxListFn = c.ListInbox
	fake := &notify.FakeBackend{}
	m.notifBackend = fake
	m.notifCfg = config.DefaultNotifications()
	m.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

	m.loading = false // Init (the only fetchCmd issuer) is not run in tests; "r" below exercises it.
	// Full left-menu tour: Agents, Squads, Runs, Chat, Projects, Home.
	for _, key := range []string{"5", "6", "7", "4", "8", "2", "r", "3", "1"} {
		m = wsGo(t, m, key)
	}
	if len(hits) != 0 {
		t.Fatalf("HTTP requests with empty workspace: %v, want none", hits)
	}
	if len(fake.Calls) != 0 {
		t.Fatalf("notifications: %v, want none", fake.Calls)
	}
	// Keyboard still works after the tour.
	m = wsGo(t, m, "5")
	if m.currentScreen != ScreenAgents {
		t.Fatalf("after tour: screen=%q, want agents (keyboard stuck?)", m.currentScreen)
	}
	if len(hits) != 0 {
		t.Fatalf("re-entry issued requests: %v", hits)
	}
}

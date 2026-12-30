package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func codeModel(t *testing.T) Model {
	t.Helper()
	ws := api.Workspace{ID: "ws-1", Name: "W", Settings: map[string]any{}, Repos: []api.WorkspaceRepo{{URL: "https://github.com/a/b"}}}
	updated := ws
	m := wsModel(t, 120)
	m = m.WithCode(
		func(context.Context) (api.Workspace, error) { return ws, nil },
		func(_ context.Context, _ string, req api.UpdateWorkspaceRequest) (api.Workspace, error) {
			if req.Settings != nil {
				updated.Settings = req.Settings
			}
			if req.Repos != nil {
				updated.Repos = *req.Repos
			}
			return updated, nil
		},
		func(context.Context, string) (api.GitHubInstallationsResponse, error) {
			return api.GitHubInstallationsResponse{Installations: []api.GitHubInstallation{{ID: "i1", AccountLogin: "acme", AccountType: "Organization"}}, Configured: true, RepositoryBrowseConfigured: true, CanManage: true}, nil
		},
		func(context.Context, string, string) (api.GitHubConnectResponse, error) {
			return api.GitHubConnectResponse{URL: "https://github.com/apps/x"}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context, string, string) (api.GitHubRepositoriesResponse, error) {
			return api.GitHubRepositoriesResponse{Repositories: []api.GitHubRepository{{ID: 7, FullName: "a/c", CloneURL: "https://github.com/a/c.git"}}}, nil
		},
		func(context.Context, string) (api.VCSConnectionsResponse, error) {
			return api.VCSConnectionsResponse{Connections: []api.VCSConnection{{ID: "v1", Provider: api.VCSGitea, InstanceURL: "g.example", AccountLogin: "me"}}}, nil
		},
		func(context.Context, string, api.ConnectVCSRequest) (api.ConnectVCSResponse, error) {
			return api.ConnectVCSResponse{WebhookSecret: "sec"}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context, string, string) (api.ConnectVCSResponse, error) {
			return api.ConnectVCSResponse{WebhookSecret: "rot"}, nil
		},
		func(context.Context, string) ([]api.PluginInstallation, error) {
			return []api.PluginInstallation{{ID: "p1", Name: "Demo", Version: "1.0", Enabled: true}}, nil
		},
	)
	m2, cmd := m.gotoScreen(ScreenCode)
	return drain(t, m2, cmd)
}

func TestCodeListToggleIdentity(t *testing.T) {
	m := codeModel(t)
	if m.currentScreen != ScreenCode || m.wsMode != wsCode {
		t.Fatalf("screen=%q mode=%v err=%v", m.currentScreen, m.wsMode, m.wsErr)
	}
	v := m.renderString()
	for _, want := range []string{"acme", "https://github.com/a/b", "gitea", "Demo"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
	// First row toggles github_enabled.
	m = wsGo(t, m, "enter")
	if m.wsWorkspace.Settings["github_enabled"] != false {
		t.Fatalf("github_enabled = %v", m.wsWorkspace.Settings["github_enabled"])
	}
	// Walk to Agent git identity row and toggle to bot.
	for _, r := range m.codeRows() {
		if r.kind == "gh-identity" {
			m.wsCursor = indexOfCodeRow(m.codeRows(), r)
			break
		}
	}
	m = wsGo(t, m, "enter")
	if m.wsWorkspace.Settings["agent_git_identity_mode"] != "bot" {
		t.Fatalf("identity = %v", m.wsWorkspace.Settings["agent_git_identity_mode"])
	}
}

func indexOfCodeRow(rows []codeRow, want codeRow) int {
	for i, r := range rows {
		if r.kind == want.kind {
			return i
		}
	}
	return 0
}

func TestCodeVCSFormAndRepoAdd(t *testing.T) {
	m := codeModel(t)
	m = wsGo(t, m, "n") // connect VCS form
	if m.wsMode != wsCodeForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "g.example" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "tab")
	for _, r := range "k3y" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if !strings.Contains(m.wsNotice, "sec") {
		t.Fatalf("notice = %q err=%v", m.wsNotice, m.codeErr)
	}
	// Add a repository via form.
	m.wsCursor = indexOfCodeRow(m.codeRows(), codeRow{kind: "repo-add"})
	m = wsGo(t, m, "enter")
	for _, r := range "example.com/x/y" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	found := false
	for _, r := range m.wsWorkspace.Repos {
		if r.URL == "example.com/x/y" {
			found = true
		}
	}
	if !found {
		t.Fatalf("repos = %+v", m.wsWorkspace.Repos)
	}
}

func TestCodeRotateWebhook(t *testing.T) {
	m := codeModel(t)
	m.wsCursor = indexOfCodeRow(m.codeRows(), codeRow{kind: "vcs-rotate"})
	m = wsGo(t, m, "enter")
	if !strings.Contains(m.wsNotice, "rot") {
		t.Fatalf("notice = %q err=%v", m.wsNotice, m.codeErr)
	}
}

func TestCodeCursorKeys(t *testing.T) {
	m := codeModel(t)
	m = wsGo(t, m, "down")
	if m.wsCursor != 1 {
		t.Fatalf("down cursor = %d", m.wsCursor)
	}
	m = wsGo(t, m, "j")
	if m.wsCursor != 2 {
		t.Fatalf("j cursor = %d", m.wsCursor)
	}
	m = wsGo(t, m, "up")
	m = wsGo(t, m, "k")
	if m.wsCursor != 0 {
		t.Fatalf("up/k cursor = %d", m.wsCursor)
	}
	m = wsGo(t, m, "up") // clamp
	if m.wsCursor != 0 {
		t.Fatalf("clamp cursor = %d", m.wsCursor)
	}
}

func TestCodeRefreshTwice(t *testing.T) {
	m := codeModel(t)
	m = wsGo(t, m, "r")
	if m.wsRefreshing {
		t.Fatalf("wsRefreshing after first r = true")
	}
	m = wsGo(t, m, "r")
	if m.wsWorkspace.ID != "ws-1" {
		t.Fatalf("second r lost workspace: %+v", m.wsWorkspace)
	}
}

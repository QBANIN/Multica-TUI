package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestCodeEndpoints(t *testing.T) {
	var got []string
	var patchBody []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPatch {
			patchBody, _ = io.ReadAll(r.Body)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/workspaces":
			_, _ = w.Write([]byte(`[{"id":"ws-1","name":"W","settings":{"github_enabled":false,"agent_git_identity_mode":"bot"},"repos":[{"url":"https://github.com/a/b"}]}]`))
		case strings.HasSuffix(r.URL.Path, "/github/installations"):
			_, _ = w.Write([]byte(`{"installations":[{"id":"i1","account_login":"acme","account_type":"Organization"}],"configured":true,"repository_browse_configured":true,"can_manage":true}`))
		case strings.HasSuffix(r.URL.Path, "/github/connect"):
			_, _ = w.Write([]byte(`{"url":"https://github.com/apps/x","configured":true}`))
		case strings.HasSuffix(r.URL.Path, "/repositories"):
			_, _ = w.Write([]byte(`{"repositories":[{"id":7,"full_name":"a/b","clone_url":"https://github.com/a/b.git","default_branch":"main"}],"total_count":1}`))
		case strings.HasSuffix(r.URL.Path, "/vcs/connections"):
			if r.Method == http.MethodPost {
				_, _ = w.Write([]byte(`{"id":"v1","provider":"gitea","instance_url":"https://g.example","account_login":"me","webhook_secret":"s3cr3t"}`))
			} else {
				_, _ = w.Write([]byte(`{"connections":[{"id":"v1","provider":"gitea","instance_url":"https://g.example","account_login":"me"}],"available":true,"configured":true,"can_manage":true}`))
			}
		case strings.HasSuffix(r.URL.Path, "/rotate-webhook"):
			_, _ = w.Write([]byte(`{"id":"v1","webhook_secret":"new"}`))
		case strings.HasSuffix(r.URL.Path, "/plugins"):
			_, _ = w.Write([]byte(`{"plugins":[{"id":"p1","name":"Demo","version":"1.0","enabled":true}]}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/workspaces/ws-1":
			_, _ = w.Write([]byte(`{"id":"ws-1","name":"W","settings":{"github_enabled":true}}`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	ws, err := c.CurrentWorkspace(ctx)
	if err != nil || ws.Name != "W" || len(ws.Repos) != 1 {
		t.Fatalf("CurrentWorkspace = %+v err=%v", ws, err)
	}
	if fs := ws.GitHubSettings(); fs.Enabled || fs.AgentGitIdentityMode != "bot" || fs.PRSidebar {
		t.Fatalf("GitHubSettings = %+v", fs)
	}
	if ws.PRMergeStatus() != "done" {
		t.Fatalf("PRMergeStatus = %q", ws.PRMergeStatus())
	}
	gh, err := c.ListGitHubInstallations(ctx, "ws-1")
	if err != nil || len(gh.Installations) != 1 || !gh.CanManage {
		t.Fatalf("ListGitHubInstallations = %+v err=%v", gh, err)
	}
	conn, err := c.GitHubConnectURL(ctx, "ws-1", "existing")
	if err != nil || conn.URL == "" {
		t.Fatalf("GitHubConnectURL = %+v err=%v", conn, err)
	}
	repos, err := c.ListGitHubInstallationRepositories(ctx, "ws-1", "i1")
	if err != nil || len(repos.Repositories) != 1 || repos.Repositories[0].ID != 7 {
		t.Fatalf("ListGitHubInstallationRepositories = %+v err=%v", repos, err)
	}
	vcs, err := c.ListVCSConnections(ctx, "ws-1")
	if err != nil || len(vcs.Connections) != 1 || vcs.Connections[0].Provider != VCSGitea {
		t.Fatalf("ListVCSConnections = %+v err=%v", vcs, err)
	}
	created, err := c.ConnectVCS(ctx, "ws-1", ConnectVCSRequest{Provider: VCSGitea, InstanceURL: "https://g.example", AccessToken: "t"})
	if err != nil || created.WebhookSecret != "s3cr3t" {
		t.Fatalf("ConnectVCS = %+v err=%v", created, err)
	}
	rot, err := c.RotateVCSWebhook(ctx, "ws-1", "v1")
	if err != nil || rot.WebhookSecret != "new" {
		t.Fatalf("RotateVCSWebhook = %+v err=%v", rot, err)
	}
	plugs, err := c.ListPlugins(ctx, "ws-1")
	if err != nil || len(plugs) != 1 || plugs[0].Name != "Demo" {
		t.Fatalf("ListPlugins = %+v err=%v", plugs, err)
	}
	empty := []WorkspaceRepo{}
	if _, err := c.UpdateWorkspace(ctx, "ws-1", UpdateWorkspaceRequest{Repos: &empty}); err != nil {
		t.Fatalf("UpdateWorkspace empty repos err=%v", err)
	}
	if !strings.Contains(string(patchBody), `"repos":[]`) {
		t.Fatalf("empty repos patch body = %s", patchBody)
	}
	upd, err := c.UpdateWorkspace(ctx, "ws-1", UpdateWorkspaceRequest{Settings: map[string]any{"github_enabled": true}})
	if err != nil || upd.Settings["github_enabled"] != true {
		t.Fatalf("UpdateWorkspace = %+v err=%v", upd, err)
	}
	if err := c.DeleteGitHubInstallation(ctx, "ws-1", "i1"); err != nil {
		t.Fatalf("DeleteGitHubInstallation err=%v", err)
	}
	if err := c.DeleteVCSConnection(ctx, "ws-1", "v1"); err != nil {
		t.Fatalf("DeleteVCSConnection err=%v", err)
	}
	_ = got
}

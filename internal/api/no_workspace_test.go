package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

// TestNoWorkspaceSkipsTopLevelLists: every top-level list endpoint
// resolves the workspace from the X-Workspace-ID header, so with no
// workspace set each must issue no request at all (PRIV-350 audit).
func TestNoWorkspaceSkipsTopLevelLists(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	}, config.Config{Token: "tok"})
	ctx := context.Background()
	check := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s err = %v, want nil", name, err)
		}
	}
	_, err := c.ListSkills(ctx)
	check("ListSkills", err)
	_, err = c.ListAppCatalog(ctx, false)
	check("ListAppCatalog", err)
	_, err = c.ListMcpOAuthGrants(ctx)
	check("ListMcpOAuthGrants", err)
	_, err = c.ListWorkspaceSystemWakeups(ctx)
	check("ListWorkspaceSystemWakeups", err)
	_, err = c.ListAutopilots(ctx, "")
	check("ListAutopilots", err)
	_, err = c.ListDocTree(ctx)
	check("ListDocTree", err)
	_, err = c.ListIssueWorkflows(ctx)
	check("ListIssueWorkflows", err)
	_, err = c.ListChatPinnedAgents(ctx)
	check("ListChatPinnedAgents", err)
	_, err = c.ListMyChatWakeups(ctx)
	check("ListMyChatWakeups", err)
	_, err = c.ListPendingChatTasks(ctx)
	check("ListPendingChatTasks", err)
	_, err = c.ListNotifications(ctx)
	check("ListNotifications", err)
	_, err = c.ListMembers(ctx)
	check("ListMembers", err)
	_, err = c.ListWorkspaceInvitations(ctx)
	check("ListWorkspaceInvitations", err)
	_, err = c.ListMyInvitations(ctx)
	check("ListMyInvitations", err)
	_, err = c.ListShareLinks(ctx)
	check("ListShareLinks", err)
	_, err = c.ListAgentTemplates(ctx)
	check("ListAgentTemplates", err)
	_, err = c.ListPins(ctx)
	check("ListPins", err)
	_, err = c.ListRuntimeProfiles(ctx)
	check("ListRuntimeProfiles", err)
	_, err = c.ListRuntimes(ctx)
	check("ListRuntimes", err)
	_, err = c.ListLabels(ctx, "issue")
	check("ListLabels", err)
	_, err = c.ListIssueStatuses(ctx, false)
	check("ListIssueStatuses", err)
	_, err = c.ListProperties(ctx, false)
	check("ListProperties", err)
	_, err = c.ListMcpCallLogs(ctx)
	check("ListMcpCallLogs", err)
	_, err = c.ListPersonalAccessTokens(ctx)
	check("ListPersonalAccessTokens", err)
	_, err = c.ListApiKeys(ctx)
	check("ListApiKeys", err)
	_, err = c.ListProjectFolders(ctx)
	check("ListProjectFolders", err)
	_, err = c.ListSecretFindings(ctx, "")
	check("ListSecretFindings", err)
	_, err = c.ListQuickActions(ctx, false)
	check("ListQuickActions", err)
	_, err = c.ListSkillSummaries(ctx)
	check("ListSkillSummaries", err)
	if calls != 0 {
		t.Fatalf("HTTP calls = %d, want 0", calls)
	}
}

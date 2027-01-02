package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestSettingsExtraEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/workspaces/ws-1/slack/installations":
			_, _ = w.Write([]byte(`{"installations":[{"id":"s1","agent_id":"a1","status":"active","bot_username":"bot"}]}`))
		case r.URL.Path == "/api/workspaces/ws-1/slack/installations/s1":
			w.WriteHeader(http.StatusNoContent)
		case strings.Contains(r.URL.Path, "/slack/install/byo"):
			_, _ = w.Write([]byte(`{"id":"s2","status":"active"}`))
		case r.URL.Path == "/api/quick-actions":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"quick_actions":[{"id":"q1","name":"Ship","assignee_type":"agent","assignee_id":"a1","prompt":"go"}]}`))
			} else {
				_, _ = w.Write([]byte(`{"id":"q2","name":"New","assignee_type":"agent"}`))
			}
		case r.URL.Path == "/api/quick-actions/q1":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/issues/i1/quick-actions/q1/run":
			_, _ = w.Write([]byte(`{"id":"c1","body":"done"}`))
		case r.URL.Path == "/api/workspaces/ws-1/plugins":
			_, _ = w.Write([]byte(`{"plugins":[{"id":"p1","name":"Plug","enabled":true}]}`))
		case r.URL.Path == "/api/workspaces/ws-1/plugins/p1/invocations":
			_, _ = w.Write([]byte(`{"invocations":[{"id":"inv1","status":"ok"}]}`))
		case r.URL.Path == "/api/workspaces/ws-1/plugins/p1":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/workspaces/ws-1/mcp-servers":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`[{"id":"m1","name":"srv","transport":"stdio"}]`))
			} else {
				_, _ = w.Write([]byte(`{"id":"m2","name":"new"}`))
			}
		case r.URL.Path == "/api/workspaces/ws-1/mcp-servers/m1":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/oauth/mcp/grants":
			_, _ = w.Write([]byte(`[{"id":"g1","client_id":"c1","client_name":"Cli"}]`))
		case r.URL.Path == "/api/oauth/mcp/grants/g1":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/oauth/mcp/authorize":
			_, _ = w.Write([]byte(`{"redirect_to":"https://x/cb?code=1"}`))
		case r.URL.Path == "/api/mcp/logs":
			_, _ = w.Write([]byte(`{"logs":[{"id":"l1","client_name":"Cli","action":"read","status":"ok"}]}`))
		case r.URL.Path == "/api/tokens":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`[{"id":"t1","name":"ci","prefix":"mul_"}]`))
			} else {
				_, _ = w.Write([]byte(`{"id":"t2","name":"new","token":"mul_secret"}`))
			}
		case r.URL.Path == "/api/tokens/t1":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/cli-token":
			_, _ = w.Write([]byte(`{"token":"cli_1"}`))
		case r.URL.Path == "/api/cloud-subscriptions/summary":
			_, _ = w.Write([]byte(`{"billing_interval":"monthly","human_members":2,"entitlement":{"plan":"pro"}}`))
		case r.URL.Path == "/api/cloud-billing/balance":
			_, _ = w.Write([]byte(`{"balance":12.5,"currency":"usd"}`))
		case r.URL.Path == "/api/cloud-subscriptions/checkout-sessions":
			_, _ = w.Write([]byte(`{"request_id":"r1","session_id":"s1","url":"https://pay/x"}`))
		case r.URL.Path == "/api/cloud-subscriptions/portal-sessions":
			_, _ = w.Write([]byte(`{"request_id":"r2","session_id":"s2","url":"https://portal/x"}`))
		case r.URL.Path == "/api/secret-scan/settings" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"mode":"notify"}`))
		case r.URL.Path == "/api/secret-scan/settings":
			_, _ = w.Write([]byte(`{"mode":"block"}`))
		case r.URL.Path == "/api/secret-scan/findings":
			_, _ = w.Write([]byte(`{"findings":[{"id":"f1","rule":"ghp","masked":"ghp_•••","status":"open"}],"counts":{"open":1}}`))
		case r.URL.Path == "/api/secret-scan/findings/redact":
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/secret-scan/findings/dismiss":
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/project-folders" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"folders":[{"id":"f1","name":"Core","parent_id":null}],"filed":[]}`))
		case r.URL.Path == "/api/project-folders" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":"f2","name":"New"}`))
		case r.URL.Path == "/api/project-folders/f1":
			if r.Method == http.MethodPatch {
				_, _ = w.Write([]byte(`{"id":"f1","name":"Renamed"}`))
			} else {
				w.WriteHeader(http.StatusNoContent)
			}
		case r.URL.Path == "/api/project-folders/f1/move":
			_, _ = w.Write([]byte(`{"id":"f1","name":"Core"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	ch, err := c.ListChannelInstallations(ctx, "ws-1", "slack")
	if err != nil || len(ch) != 1 || ch[0].Provider != "slack" || ch[0].BotUsername != "bot" {
		t.Fatalf("channels = %+v err=%v", ch, err)
	}
	if err := c.DeleteChannelInstallation(ctx, "ws-1", "slack", "s1"); err != nil {
		t.Fatal(err)
	}
	inst, err := c.RegisterSlackBYO(ctx, "ws-1", "a1", "xoxb-1", "xapp-1")
	if err != nil || inst.ID != "s2" {
		t.Fatalf("RegisterSlackBYO = %+v err=%v", inst, err)
	}
	qa, err := c.ListQuickActions(ctx, false)
	if err != nil || len(qa) != 1 || qa[0].Name != "Ship" {
		t.Fatalf("ListQuickActions = %+v err=%v", qa, err)
	}
	if _, err := c.CreateQuickAction(ctx, CreateQuickActionRequest{Name: "New", AssigneeType: "agent"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteQuickAction(ctx, "q1"); err != nil {
		t.Fatal(err)
	}
	if cm, err := c.RunQuickAction(ctx, "i1", "q1"); err != nil || cm.ID != "c1" {
		t.Fatalf("RunQuickAction = %+v err=%v", cm, err)
	}
	pl, err := c.ListPlugins(ctx, "ws-1")
	if err != nil || len(pl) != 1 || pl[0].Name != "Plug" {
		t.Fatalf("plugins = %+v err=%v", pl, err)
	}
	if inv, err := c.ListPluginInvocations(ctx, "ws-1", "p1"); err != nil || len(inv) != 1 {
		t.Fatalf("invocations = %+v err=%v", inv, err)
	}
	if err := c.UninstallPlugin(ctx, "ws-1", "p1"); err != nil {
		t.Fatal(err)
	}
	ms, err := c.ListWorkspaceMcpServers(ctx, "ws-1")
	if err != nil || len(ms) != 1 || ms[0].Name != "srv" {
		t.Fatalf("mcp servers = %+v err=%v", ms, err)
	}
	if _, err := c.CreateWorkspaceMcpServer(ctx, "ws-1", "new", map[string]any{"url": "https://mcp/x"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteWorkspaceMcpServer(ctx, "ws-1", "m1"); err != nil {
		t.Fatal(err)
	}
	gr, err := c.ListMcpOAuthGrants(ctx)
	if err != nil || len(gr) != 1 || gr[0].ClientID != "c1" {
		t.Fatalf("grants = %+v err=%v", gr, err)
	}
	if err := c.RevokeMcpOAuthGrant(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	if auth, err := c.AuthorizeMcpOAuth(ctx, AuthorizeMcpOAuthRequest{ClientID: "c1", RedirectURI: "https://x/cb", Access: "rw"}); err != nil || auth.RedirectTo != "https://x/cb?code=1" {
		t.Fatalf("AuthorizeMcpOAuth = %+v err=%v", auth, err)
	}
	if logs, err := c.ListMcpCallLogs(ctx); err != nil || len(logs) != 1 {
		t.Fatalf("logs = %+v err=%v", logs, err)
	}
	toks, err := c.ListPersonalAccessTokens(ctx)
	if err != nil || len(toks) != 1 {
		t.Fatalf("tokens = %+v err=%v", toks, err)
	}
	if tok, err := c.CreatePersonalAccessToken(ctx, CreatePersonalAccessTokenRequest{Name: "new"}); err != nil || tok.Token != "mul_secret" {
		t.Fatalf("CreatePAT = %+v err=%v", tok, err)
	}
	if err := c.RevokePersonalAccessToken(ctx, "t1"); err != nil {
		t.Fatal(err)
	}
	if tok, err := c.IssueCliToken(ctx); err != nil || tok != "cli_1" {
		t.Fatalf("IssueCliToken = %q err=%v", tok, err)
	}
	sum, err := c.GetWorkspaceSubscriptionSummary(ctx)
	if err != nil || sum == nil || sum.Entitlement.Plan != "pro" || sum.HumanMembers != 2 {
		t.Fatalf("summary = %+v err=%v", sum, err)
	}
	if bal, err := c.GetCloudBillingBalance(ctx); err != nil || bal.Balance != 12.5 {
		t.Fatalf("balance = %+v err=%v", bal, err)
	}
	if co, err := c.CreateWorkspaceSubscriptionCheckout(ctx, "pro", "monthly"); err != nil || co.URL != "https://pay/x" {
		t.Fatalf("checkout = %+v err=%v", co, err)
	}
	if po, err := c.CreateWorkspaceSubscriptionPortal(ctx); err != nil || po.URL != "https://portal/x" {
		t.Fatalf("portal = %+v err=%v", po, err)
	}
	if st, err := c.GetSecretScanSettings(ctx); err != nil || st.Mode != "notify" {
		t.Fatalf("scan settings = %+v err=%v", st, err)
	}
	if st, err := c.SetSecretScanMode(ctx, "block"); err != nil || st.Mode != "block" {
		t.Fatalf("set mode = %+v err=%v", st, err)
	}
	if fl, err := c.ListSecretFindings(ctx, "open"); err != nil || len(fl.Findings) != 1 || fl.Counts.Open != 1 {
		t.Fatalf("findings = %+v err=%v", fl, err)
	}
	if err := c.RedactSecretFindings(ctx, []string{"f1"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DismissSecretFindings(ctx, []string{"f1"}); err != nil {
		t.Fatal(err)
	}
	folders, err := c.ListProjectFolders(ctx)
	if err != nil || len(folders.Folders) != 1 || folders.Folders[0].Name != "Core" {
		t.Fatalf("folders = %+v err=%v", folders, err)
	}
	if _, err := c.CreateProjectFolder(ctx, "New", nil); err != nil {
		t.Fatal(err)
	}
	if f, err := c.RenameProjectFolder(ctx, "f1", "Renamed"); err != nil || f.Name != "Renamed" {
		t.Fatalf("rename = %+v err=%v", f, err)
	}
	if _, err := c.MoveProjectFolder(ctx, "f1", nil); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteProjectFolder(ctx, "f1"); err != nil {
		t.Fatal(err)
	}
}

func TestPriv287ApiKeysFilteredByScopes(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/tokens" && r.URL.Path != "/api/tokens/k1" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[{"id":"t1","name":"Personal","scopes":["full"]},{"id":"k1","name":"Key","scopes":["mcp:read","mcp:write"]}]`))
		} else {
			_, _ = w.Write([]byte(`{"id":"k2","name":"New","token":"sec","scopes":["mcp:read"]}`))
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	keys, err := c.ListApiKeys(ctx)
	if err != nil || len(keys) != 1 || keys[0].ID != "k1" {
		t.Fatalf("ListApiKeys = %+v err=%v", keys, err)
	}
	k, err := c.CreateApiKey(ctx, CreatePersonalAccessTokenRequest{Name: "New", Scopes: []string{"mcp:read"}})
	if err != nil || k.Token != "sec" {
		t.Fatalf("CreateApiKey = %+v err=%v", k, err)
	}
	if err := c.RevokeApiKey(ctx, "k1"); err != nil {
		t.Fatalf("RevokeApiKey: %v", err)
	}
	if (PersonalAccessToken{Scopes: []string{"mcp:read"}}).IsApiKey() != true ||
		(PersonalAccessToken{Scopes: []string{"full"}}).IsApiKey() != false ||
		(PersonalAccessToken{}).IsApiKey() != false {
		t.Fatalf("IsApiKey")
	}
}

func TestPriv287IsApiKeyRequiresMcpScopes(t *testing.T) {
	if (PersonalAccessToken{Scopes: []string{"admin"}}).IsApiKey() {
		t.Fatalf("non-mcp scope classified as API key")
	}
	if (PersonalAccessToken{Scopes: []string{"mcp:read", "full"}}).IsApiKey() {
		t.Fatalf("full scope classified as API key")
	}
}

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

// Settings extras (PRIV-239, matrix rows 89, 92–97). Endpoints verified
// against upstream multica-ai/multica packages/core/api/client.ts
// (listSlackInstallations:7572, listPersonalAccessTokens:5369,
// authorizeMcpOAuth:5402, createWorkspaceSubscriptionCheckout:3570,
// runQuickAction:6514, listWorkspaceMcpServers:4785,
// listPluginInstallations:4767) and packages/ee/{secret-scanning,
// project-folders}/data.ts. Decodes are tolerant (loose schemas
// upstream): unknown fields are ignored, missing ones stay zero.

// ChannelProviders are the settings Channels tab providers, in WebUI order.
var ChannelProviders = []string{"slack", "lark", "dingtalk", "wecom", "telegram", "weixin"}

// ChannelInstallation mirrors the per-provider installation schemas
// (id/agent_id/status/installed_at plus provider extras).
type ChannelInstallation struct {
	ID              string `json:"id"`
	Provider        string `json:"-"` // filled by ListChannelInstallations
	WorkspaceID     string `json:"workspace_id"`
	AgentID         string `json:"agent_id"`
	Status          string `json:"status"`
	InstalledAt     string `json:"installed_at"`
	BotUsername     string `json:"bot_username"`
	BotName         string `json:"bot_name"`
	AppID           string `json:"app_id"`
	BotID           string `json:"bot_id"`
	BotOpenID       string `json:"bot_open_id"`
	InstallerUserID string `json:"installer_user_id"`
}

// ListChannelInstallations fetches one provider's installations
// (GET /api/workspaces/{ws}/{provider}/installations).
func (c *Client) ListChannelInstallations(ctx context.Context, workspaceID, provider string) ([]ChannelInstallation, error) {
	var env struct {
		Installations []ChannelInstallation `json:"installations"`
	}
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/"+url.PathEscape(provider)+"/installations", &env); err != nil {
		return nil, err
	}
	for i := range env.Installations {
		env.Installations[i].Provider = provider
	}
	if env.Installations == nil {
		env.Installations = []ChannelInstallation{}
	}
	return env.Installations, nil
}

// DeleteChannelInstallation removes one installation.
func (c *Client) DeleteChannelInstallation(ctx context.Context, workspaceID, provider, id string) error {
	return c.DeleteJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/"+url.PathEscape(provider)+"/installations/"+url.PathEscape(id), nil)
}

// RegisterSlackBYO installs a Slack app by bot/app tokens
// (POST .../slack/install/byo?agent_id=).
func (c *Client) RegisterSlackBYO(ctx context.Context, workspaceID, agentID, botToken, appToken string) (ChannelInstallation, error) {
	var inst ChannelInstallation
	body := map[string]string{"bot_token": botToken, "app_token": appToken}
	path := "/api/workspaces/" + url.PathEscape(workspaceID) + "/slack/install/byo?agent_id=" + url.QueryEscape(agentID)
	if err := c.PostJSON(ctx, path, body, &inst); err != nil {
		return ChannelInstallation{}, err
	}
	inst.Provider = "slack"
	return inst, nil
}

// RegisterDingTalkBYO installs a DingTalk Stream-mode robot by
// AppKey/AppSecret (POST .../dingtalk/install/byo?agent_id=).
func (c *Client) RegisterDingTalkBYO(ctx context.Context, workspaceID, agentID, appKey, appSecret string) (ChannelInstallation, error) {
	var inst ChannelInstallation
	body := map[string]string{"app_key": appKey, "app_secret": appSecret}
	path := "/api/workspaces/" + url.PathEscape(workspaceID) + "/dingtalk/install/byo?agent_id=" + url.QueryEscape(agentID)
	if err := c.PostJSON(ctx, path, body, &inst); err != nil {
		return ChannelInstallation{}, err
	}
	inst.Provider = "dingtalk"
	return inst, nil
}

// QuickAction mirrors upstream QuickActionSchema.
type QuickAction struct {
	ID           string  `json:"id"`
	WorkspaceID  string  `json:"workspace_id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	AssigneeType string  `json:"assignee_type"`
	AssigneeID   string  `json:"assignee_id"`
	Prompt       string  `json:"prompt"`
	Visibility   string  `json:"visibility"`
	Status       string  `json:"status"`
	UseCount     int     `json:"use_count"`
	LastUsedAt   *string `json:"last_used_at"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

// CreateQuickActionRequest mirrors upstream createQuickAction data.
type CreateQuickActionRequest struct {
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	AssigneeType string `json:"assignee_type"`
	AssigneeID   string `json:"assignee_id"`
	Prompt       string `json:"prompt,omitempty"`
	Visibility   string `json:"visibility,omitempty"`
}

// ListQuickActions fetches quick actions (GET /api/quick-actions).
func (c *Client) ListQuickActions(ctx context.Context, includeArchived bool) ([]QuickAction, error) {
	path := "/api/quick-actions"
	if includeArchived {
		path += "?include_archived=true"
	}
	var env struct {
		QuickActions []QuickAction `json:"quick_actions"`
	}
	if err := c.GetJSON(ctx, path, &env); err != nil {
		return nil, err
	}
	if env.QuickActions == nil {
		env.QuickActions = []QuickAction{}
	}
	return env.QuickActions, nil
}

// CreateQuickAction creates a quick action.
func (c *Client) CreateQuickAction(ctx context.Context, req CreateQuickActionRequest) (QuickAction, error) {
	var qa QuickAction
	if err := c.PostJSON(ctx, "/api/quick-actions", req, &qa); err != nil {
		return QuickAction{}, err
	}
	return qa, nil
}

// UpdateQuickAction patches a quick action (PATCH).
func (c *Client) UpdateQuickAction(ctx context.Context, id string, req CreateQuickActionRequest) (QuickAction, error) {
	var qa QuickAction
	if err := c.PatchJSON(ctx, "/api/quick-actions/"+url.PathEscape(id), req, &qa); err != nil {
		return QuickAction{}, err
	}
	return qa, nil
}

// DeleteQuickAction deletes a quick action.
func (c *Client) DeleteQuickAction(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/quick-actions/"+url.PathEscape(id), nil)
}

// RunQuickAction runs a quick action on an issue, returning the Comment.
func (c *Client) RunQuickAction(ctx context.Context, issueID, quickActionID string) (Comment, error) {
	var cm Comment
	if err := c.PostJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/quick-actions/"+url.PathEscape(quickActionID)+"/run", nil, &cm); err != nil {
		return Comment{}, err
	}
	return cm, nil
}

// PluginInstallation mirrors upstream PluginInstallationSchema (subset).
type PluginInstallation struct {
	ID            string   `json:"id"`
	PluginKey     string   `json:"plugin_key"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Version       string   `json:"version"`
	Enabled       bool     `json:"enabled"`
	GrantedScopes []string `json:"granted_scopes"`
	CreatedAt     string   `json:"created_at"`
}

// ListPluginInstallations fetches workspace plugins.
func (c *Client) ListPluginInstallations(ctx context.Context, workspaceID string) ([]PluginInstallation, error) {
	var env struct {
		Plugins []PluginInstallation `json:"plugins"`
	}
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/plugins", &env); err != nil {
		return nil, err
	}
	if env.Plugins == nil {
		env.Plugins = []PluginInstallation{}
	}
	return env.Plugins, nil
}

// UninstallPlugin removes a plugin installation.
func (c *Client) UninstallPlugin(ctx context.Context, workspaceID, id string) error {
	return c.DeleteJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/plugins/"+url.PathEscape(id), nil)
}

// PluginInvocation mirrors one plugin invocation (subset).
type PluginInvocation struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// ListPluginInvocations fetches a plugin's invocations (its logs).
func (c *Client) ListPluginInvocations(ctx context.Context, workspaceID, installationID string) ([]PluginInvocation, error) {
	var env struct {
		Invocations []PluginInvocation `json:"invocations"`
	}
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/plugins/"+url.PathEscape(installationID)+"/invocations", &env); err != nil {
		return nil, err
	}
	if env.Invocations == nil {
		env.Invocations = []PluginInvocation{}
	}
	return env.Invocations, nil
}

// WorkspaceMcpServer mirrors upstream WorkspaceMcpServerSchema.
type WorkspaceMcpServer struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Transport   string `json:"transport"`
	Enabled     *bool  `json:"enabled"`
	AgentCount  *int   `json:"agent_count"`
	CreatedAt   string `json:"created_at"`
}

// ListWorkspaceMcpServers fetches the workspace MCP server library.
func (c *Client) ListWorkspaceMcpServers(ctx context.Context, workspaceID string) ([]WorkspaceMcpServer, error) {
	var servers []WorkspaceMcpServer
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/mcp-servers", &servers); err != nil {
		return nil, err
	}
	if servers == nil {
		servers = []WorkspaceMcpServer{}
	}
	return servers, nil
}

// CreateWorkspaceMcpServer adds a server to the library (name + config).
func (c *Client) CreateWorkspaceMcpServer(ctx context.Context, workspaceID, name string, config map[string]any) (WorkspaceMcpServer, error) {
	var srv WorkspaceMcpServer
	body := map[string]any{"name": name, "config": config}
	if err := c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/mcp-servers", body, &srv); err != nil {
		return WorkspaceMcpServer{}, err
	}
	return srv, nil
}

// UpdateWorkspaceMcpServer patches a server (PUT).
func (c *Client) UpdateWorkspaceMcpServer(ctx context.Context, workspaceID, id, name string, config map[string]any) (WorkspaceMcpServer, error) {
	var srv WorkspaceMcpServer
	body := map[string]any{}
	if name != "" {
		body["name"] = name
	}
	if config != nil {
		body["config"] = config
	}
	if err := c.PutJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/mcp-servers/"+url.PathEscape(id), body, &srv); err != nil {
		return WorkspaceMcpServer{}, err
	}
	return srv, nil
}

// DeleteWorkspaceMcpServer removes a server from the library.
func (c *Client) DeleteWorkspaceMcpServer(ctx context.Context, workspaceID, id string) error {
	return c.DeleteJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/mcp-servers/"+url.PathEscape(id), nil)
}

// McpOAuthGrant mirrors upstream McpOAuthGrantSchema.
type McpOAuthGrant struct {
	ID          string   `json:"id"`
	ClientID    string   `json:"client_id"`
	ClientName  string   `json:"client_name"`
	WorkspaceID string   `json:"workspace_id"`
	Scopes      []string `json:"scopes"`
	LastUsedAt  *string  `json:"last_used_at"`
	CreatedAt   string   `json:"created_at"`
}

// ListMcpOAuthGrants fetches MCP OAuth grants (GET /api/oauth/mcp/grants).
func (c *Client) ListMcpOAuthGrants(ctx context.Context) ([]McpOAuthGrant, error) {
	var grants []McpOAuthGrant
	if err := c.GetJSON(ctx, "/api/oauth/mcp/grants", &grants); err != nil {
		return nil, err
	}
	if grants == nil {
		grants = []McpOAuthGrant{}
	}
	return grants, nil
}

// RevokeMcpOAuthGrant revokes one grant.
func (c *Client) RevokeMcpOAuthGrant(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/oauth/mcp/grants/"+url.PathEscape(id), nil)
}

// AuthorizeMcpOAuthRequest mirrors upstream authorizeMcpOAuth data.
type AuthorizeMcpOAuthRequest struct {
	ClientID    string   `json:"client_id"`
	RedirectURI string   `json:"redirect_uri"`
	Resource    string   `json:"resource,omitempty"`
	Scope       string   `json:"scope,omitempty"`
	Code        string   `json:"code,omitempty"`
	Scopes      []string `json:"scopes,omitempty"`
}

// AuthorizeMcpOAuthResponse mirrors the authorize response.
type AuthorizeMcpOAuthResponse struct {
	RedirectURI string `json:"redirect_uri"`
	Code        string `json:"code"`
}

// AuthorizeMcpOAuth authorizes a Multica MCP OAuth client.
func (c *Client) AuthorizeMcpOAuth(ctx context.Context, req AuthorizeMcpOAuthRequest) (AuthorizeMcpOAuthResponse, error) {
	var resp AuthorizeMcpOAuthResponse
	if err := c.PostJSON(ctx, "/api/oauth/mcp/authorize", req, &resp); err != nil {
		return AuthorizeMcpOAuthResponse{}, err
	}
	return resp, nil
}

// McpCallLog mirrors one entry of GET /api/mcp/logs.
type McpCallLog struct {
	ID         string `json:"id"`
	ClientName string `json:"client_name"`
	AuthType   string `json:"auth_type"`
	Action     string `json:"action"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
}

// ListMcpCallLogs fetches MCP call logs (GET /api/mcp/logs).
func (c *Client) ListMcpCallLogs(ctx context.Context) ([]McpCallLog, error) {
	var env struct {
		Logs []McpCallLog `json:"logs"`
	}
	if err := c.GetJSON(ctx, "/api/mcp/logs", &env); err != nil {
		return nil, err
	}
	if env.Logs == nil {
		env.Logs = []McpCallLog{}
	}
	return env.Logs, nil
}

// PersonalAccessToken mirrors upstream /api/tokens entries.
type PersonalAccessToken struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	Token      string  `json:"token"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
	ExpiresAt  *string `json:"expires_at"`
}

// CreatePersonalAccessTokenRequest mirrors upstream create data.
type CreatePersonalAccessTokenRequest struct {
	Name          string `json:"name"`
	ExpiresInDays *int   `json:"expires_in_days,omitempty"`
}

// ListPersonalAccessTokens fetches PATs (GET /api/tokens).
func (c *Client) ListPersonalAccessTokens(ctx context.Context) ([]PersonalAccessToken, error) {
	var toks []PersonalAccessToken
	if err := c.GetJSON(ctx, "/api/tokens", &toks); err != nil {
		return nil, err
	}
	if toks == nil {
		toks = []PersonalAccessToken{}
	}
	return toks, nil
}

// CreatePersonalAccessToken creates a PAT; the response carries the
// secret token value, shown once.
func (c *Client) CreatePersonalAccessToken(ctx context.Context, req CreatePersonalAccessTokenRequest) (PersonalAccessToken, error) {
	var tok PersonalAccessToken
	if err := c.PostJSON(ctx, "/api/tokens", req, &tok); err != nil {
		return PersonalAccessToken{}, err
	}
	return tok, nil
}

// RevokePersonalAccessToken deletes one PAT.
func (c *Client) RevokePersonalAccessToken(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/tokens/"+url.PathEscape(id), nil)
}

// IssueCliToken mints a CLI token (POST /api/cli-token).
func (c *Client) IssueCliToken(ctx context.Context) (string, error) {
	var resp struct {
		Token string `json:"token"`
	}
	if err := c.PostJSON(ctx, "/api/cli-token", nil, &resp); err != nil {
		return "", err
	}
	return resp.Token, nil
}

// SubscriptionSummary mirrors the fields the TUI renders of
// GET /api/cloud-subscriptions/summary.
type SubscriptionSummary struct {
	BillingInterval string `json:"billing_interval"`
	HumanMembers    int    `json:"human_members"`
	Entitlement     struct {
		Plan string `json:"plan"`
	} `json:"entitlement"`
	SeatCapacity *struct {
		Purchased int `json:"purchased"`
		Used      int `json:"used"`
	} `json:"seat_capacity"`
}

// GetWorkspaceSubscriptionSummary fetches the subscription summary.
func (c *Client) GetWorkspaceSubscriptionSummary(ctx context.Context) (*SubscriptionSummary, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/cloud-subscriptions/summary", &raw); err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var s SubscriptionSummary
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("decode subscription summary: %w", err)
	}
	return &s, nil
}

// BillingBalance mirrors GET /api/cloud-billing/balance (subset).
type BillingBalance struct {
	Balance  float64 `json:"balance"`
	Currency string  `json:"currency"`
}

// GetCloudBillingBalance fetches the cloud billing balance.
func (c *Client) GetCloudBillingBalance(ctx context.Context) (BillingBalance, error) {
	var b BillingBalance
	if err := c.GetJSON(ctx, "/api/cloud-billing/balance", &b); err != nil {
		return BillingBalance{}, err
	}
	return b, nil
}

// SubscriptionCheckout mirrors the checkout-session response.
type SubscriptionCheckout struct {
	RequestID string `json:"request_id"`
	SessionID string `json:"session_id"`
	URL       string `json:"url"`
}

// CreateWorkspaceSubscriptionCheckout starts a checkout session.
func (c *Client) CreateWorkspaceSubscriptionCheckout(ctx context.Context, plan, interval string) (SubscriptionCheckout, error) {
	var out SubscriptionCheckout
	body := map[string]any{"plan": plan, "interval": interval, "idempotency_key": fmt.Sprintf("tui-%d-%s-%s", time.Now().UnixNano(), plan, interval)}
	if err := c.PostJSON(ctx, "/api/cloud-subscriptions/checkout-sessions", body, &out); err != nil {
		return SubscriptionCheckout{}, err
	}
	return out, nil
}

// CreateWorkspaceSubscriptionPortal opens the billing portal.
func (c *Client) CreateWorkspaceSubscriptionPortal(ctx context.Context) (SubscriptionCheckout, error) {
	var out SubscriptionCheckout
	if err := c.PostJSON(ctx, "/api/cloud-subscriptions/portal-sessions", nil, &out); err != nil {
		return SubscriptionCheckout{}, err
	}
	return out, nil
}

// SecretScanSettings mirrors packages/ee/secret-scanning ScanSettings.
type SecretScanSettings struct {
	Mode string `json:"mode"`
}

// SecretFinding mirrors one EE secret-scanning finding.
type SecretFinding struct {
	ID          string `json:"id"`
	IssueID     string `json:"issue_id"`
	IssueIdent  string `json:"issue_identifier"`
	IssueTitle  string `json:"issue_title"`
	CommentID   string `json:"comment_id"`
	Rule        string `json:"rule"`
	Masked      string `json:"masked"`
	Fingerprint string `json:"fingerprint"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
}

// SecretFindings mirrors the EE findings list envelope.
type SecretFindings struct {
	Findings []SecretFinding `json:"findings"`
	Counts   struct {
		Open      int `json:"open"`
		Redacted  int `json:"redacted"`
		Dismissed int `json:"dismissed"`
	} `json:"counts"`
	NextCursor *string `json:"next_cursor"`
}

// GetSecretScanSettings fetches EE scan settings.
func (c *Client) GetSecretScanSettings(ctx context.Context) (SecretScanSettings, error) {
	var s SecretScanSettings
	if err := c.GetJSON(ctx, "/api/secret-scan/settings", &s); err != nil {
		return SecretScanSettings{}, err
	}
	return s, nil
}

// SetSecretScanMode sets the scan mode (PUT /api/secret-scan/settings).
func (c *Client) SetSecretScanMode(ctx context.Context, mode string) (SecretScanSettings, error) {
	var s SecretScanSettings
	if err := c.PutJSON(ctx, "/api/secret-scan/settings", SecretScanSettings{Mode: mode}, &s); err != nil {
		return SecretScanSettings{}, err
	}
	return s, nil
}

// ListSecretFindings lists EE findings by status.
func (c *Client) ListSecretFindings(ctx context.Context, status string) (SecretFindings, error) {
	var out SecretFindings
	if err := c.GetJSON(ctx, "/api/secret-scan/findings?status="+url.QueryEscape(status), &out); err != nil {
		return SecretFindings{}, err
	}
	if out.Findings == nil {
		out.Findings = []SecretFinding{}
	}
	return out, nil
}

// RedactSecretFindings redacts findings (POST .../findings/redact).
func (c *Client) RedactSecretFindings(ctx context.Context, ids []string) error {
	return c.PostJSON(ctx, "/api/secret-scan/findings/redact", map[string]any{"finding_ids": ids}, nil)
}

// DismissSecretFindings dismisses findings (POST .../findings/dismiss).
func (c *Client) DismissSecretFindings(ctx context.Context, ids []string) error {
	return c.PostJSON(ctx, "/api/secret-scan/findings/dismiss", map[string]any{"finding_ids": ids}, nil)
}

// ProjectFolder mirrors packages/ee/project-folders ProjectFolder.
type ProjectFolder struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parent_id"`
}

// ProjectFolderList mirrors the EE folder list envelope.
type ProjectFolderList struct {
	Folders []ProjectFolder `json:"folders"`
	Filed   []struct {
		ProjectID string `json:"project_id"`
		FolderID  string `json:"folder_id"`
	} `json:"filed"`
}

// ListProjectFolders fetches EE project folders.
func (c *Client) ListProjectFolders(ctx context.Context) (ProjectFolderList, error) {
	var out ProjectFolderList
	if err := c.GetJSON(ctx, "/api/project-folders", &out); err != nil {
		return ProjectFolderList{}, err
	}
	if out.Folders == nil {
		out.Folders = []ProjectFolder{}
	}
	return out, nil
}

// CreateProjectFolder creates a folder (parentID nil = top level).
func (c *Client) CreateProjectFolder(ctx context.Context, name string, parentID *string) (ProjectFolder, error) {
	var f ProjectFolder
	if err := c.PostJSON(ctx, "/api/project-folders", map[string]any{"name": name, "parent_id": parentID}, &f); err != nil {
		return ProjectFolder{}, err
	}
	return f, nil
}

// RenameProjectFolder renames a folder (PATCH).
func (c *Client) RenameProjectFolder(ctx context.Context, id, name string) (ProjectFolder, error) {
	var f ProjectFolder
	if err := c.PatchJSON(ctx, "/api/project-folders/"+url.PathEscape(id), map[string]any{"name": name}, &f); err != nil {
		return ProjectFolder{}, err
	}
	return f, nil
}

// MoveProjectFolder moves a folder (parentID nil = top level).
func (c *Client) MoveProjectFolder(ctx context.Context, id string, parentID *string) (ProjectFolder, error) {
	var f ProjectFolder
	if err := c.PostJSON(ctx, "/api/project-folders/"+url.PathEscape(id)+"/move", map[string]any{"parent_id": parentID}, &f); err != nil {
		return ProjectFolder{}, err
	}
	return f, nil
}

// DeleteProjectFolder deletes a folder.
func (c *Client) DeleteProjectFolder(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/project-folders/"+url.PathEscape(id), nil)
}

// FileProjectInFolder files a project in a folder (folderID nil = unfile).
func (c *Client) FileProjectInFolder(ctx context.Context, projectID, folderID *string) error {
	body := map[string]any{"project_id": projectID, "folder_id": folderID}
	return c.PostJSON(ctx, "/api/project-folders/file", body, nil)
}

package api

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Code settings (PRIV-234, matrix row #88): upstream code-tab.tsx —
// GitHub installations, workspace repos, VCS (Forgejo/Gitea/GitLab)
// connections, git identity via workspace settings, plugins.
// Endpoints verified against multica-ai/multica packages/core/api/client.ts
// and packages/core/types/{workspace,github,vcs,plugin}.ts.

type WorkspaceRepo struct {
	URL         string   `json:"url"`
	Description string   `json:"description,omitempty"`
	SparsePaths []string `json:"sparse_paths,omitempty"`
}

type Workspace struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Slug        string          `json:"slug"`
	Description *string         `json:"description"`
	Context     *string         `json:"context"`
	Settings    map[string]any  `json:"settings"`
	Repos       []WorkspaceRepo `json:"repos"`
	IssuePrefix string          `json:"issue_prefix"`
	AvatarURL   *string         `json:"avatar_url"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}

// ListWorkspaces fetches GET /api/workspaces (bare array upstream).
func (c *Client) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	var ws []Workspace
	if err := c.GetJSON(ctx, "/api/workspaces", &ws); err != nil {
		return nil, err
	}
	return ws, nil
}

// CurrentWorkspace picks the client's workspace from ListWorkspaces;
// falls back to the first entry when no workspace ID is configured.
func (c *Client) CurrentWorkspace(ctx context.Context) (Workspace, error) {
	ws, err := c.ListWorkspaces(ctx)
	if err != nil {
		return Workspace{}, err
	}
	for _, w := range ws {
		if w.ID == c.WorkspaceID {
			return w, nil
		}
	}
	if len(ws) > 0 {
		return ws[0], nil
	}
	return Workspace{}, fmt.Errorf("no workspaces returned")
}

// UpdateWorkspaceRequest mirrors upstream updateWorkspace; only set
// fields are sent (omitempty), settings/repo slices replace wholesale.
type UpdateWorkspaceRequest struct {
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description,omitempty"`
	Context     string          `json:"context,omitempty"`
	Settings    map[string]any  `json:"settings,omitempty"`
	Repos       []WorkspaceRepo `json:"repos,omitempty"`
	IssuePrefix string          `json:"issue_prefix,omitempty"`
	AvatarURL   string          `json:"avatar_url,omitempty"`
}

func (c *Client) UpdateWorkspace(ctx context.Context, id string, req UpdateWorkspaceRequest) (Workspace, error) {
	var w Workspace
	err := c.PatchJSON(ctx, "/api/workspaces/"+url.PathEscape(id), req, &w)
	return w, err
}

// GitHubSettings mirrors packages/core/github/settings.ts deriveGitHubSettings:
// every flag defaults to true, agent_git_identity_mode to "host".
type GitHubSettings struct {
	Enabled              bool
	PRSidebar            bool
	CoAuthor             bool
	AutoLinkPRs          bool
	AgentGitIdentityMode string
}

func (w Workspace) GitHubSettings() GitHubSettings {
	s := w.Settings
	enabled := s == nil || s["github_enabled"] != false
	mode := "host"
	if s != nil && s["agent_git_identity_mode"] == "bot" {
		mode = "bot"
	}
	flag := func(key string) bool { return s == nil || s[key] != false }
	return GitHubSettings{
		Enabled: enabled, PRSidebar: enabled && flag("github_pr_sidebar_enabled"),
		CoAuthor:             enabled && flag("co_authored_by_enabled"),
		AutoLinkPRs:          enabled && flag("github_auto_link_prs_enabled"),
		AgentGitIdentityMode: mode,
	}
}

// PRMergeStatus mirrors derivePRMergeStatus: default "done", legacy
// pr_auto_complete_enabled=false → "none".
func (w Workspace) PRMergeStatus() string {
	if w.Settings != nil {
		if v, ok := w.Settings["pr_merge_status"].(string); ok && strings.TrimSpace(v) != "" {
			return strings.ToLower(strings.TrimSpace(v))
		}
		if v, ok := w.Settings["pr_auto_complete_enabled"].(bool); ok && !v {
			return "none"
		}
	}
	return "done"
}

type GitHubInstallation struct {
	ID                 string   `json:"id"`
	WorkspaceID        string   `json:"workspace_id"`
	InstallationID     *int64   `json:"installation_id"`
	AccountLogin       string   `json:"account_login"`
	AccountType        string   `json:"account_type"`
	AccountAvatarURL   *string  `json:"account_avatar_url"`
	CreatedAt          string   `json:"created_at"`
	ConnectedBy        string   `json:"connected_by"`
	MissingPermissions []string `json:"missing_permissions"`
	PermissionsURL     string   `json:"permissions_url"`
}

type GitHubInstallationsResponse struct {
	Installations              []GitHubInstallation `json:"installations"`
	Configured                 bool                 `json:"configured"`
	RepositoryBrowseConfigured bool                 `json:"repository_browse_configured"`
	CanManage                  bool                 `json:"can_manage"`
}

func (c *Client) ListGitHubInstallations(ctx context.Context, workspaceID string) (GitHubInstallationsResponse, error) {
	var r GitHubInstallationsResponse
	err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/github/installations", &r)
	return r, err
}

type GitHubConnectResponse struct {
	ConnectionID string `json:"connection_id"`
	URL          string `json:"url"`
	Configured   bool   `json:"configured"`
}

// GitHubConnectURL fetches GET .../github/connect (mode existing|install).
func (c *Client) GitHubConnectURL(ctx context.Context, workspaceID, mode string) (GitHubConnectResponse, error) {
	path := "/api/workspaces/" + url.PathEscape(workspaceID) + "/github/connect"
	if mode == "existing" || mode == "install" {
		path += "?mode=" + url.QueryEscape(mode)
	}
	var r GitHubConnectResponse
	err := c.GetJSON(ctx, path, &r)
	return r, err
}

func (c *Client) DeleteGitHubInstallation(ctx context.Context, workspaceID, installationID string) error {
	return c.DeleteJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/github/installations/"+url.PathEscape(installationID), nil)
}

type GitHubRepository struct {
	ID            int64   `json:"id"`
	FullName      string  `json:"full_name"`
	HTMLURL       string  `json:"html_url"`
	CloneURL      string  `json:"clone_url"`
	Description   *string `json:"description"`
	Private       bool    `json:"private"`
	Archived      bool    `json:"archived"`
	DefaultBranch string  `json:"default_branch"`
}

type GitHubRepositoriesResponse struct {
	RepositorySelection string             `json:"repository_selection"`
	Repositories        []GitHubRepository `json:"repositories"`
	TotalCount          int                `json:"total_count"`
	NextPage            *int               `json:"next_page"`
}

func (c *Client) ListGitHubInstallationRepositories(ctx context.Context, workspaceID, installationID string) (GitHubRepositoriesResponse, error) {
	var r GitHubRepositoriesResponse
	err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/github/installations/"+url.PathEscape(installationID)+"/repositories", &r)
	return r, err
}

type VCSProvider string

const (
	VCSForgejo VCSProvider = "forgejo"
	VCSGitea   VCSProvider = "gitea"
	VCSGitLab  VCSProvider = "gitlab"
)

var VCSProviders = []VCSProvider{VCSForgejo, VCSGitea, VCSGitLab}

type VCSConnection struct {
	ID           string      `json:"id"`
	WorkspaceID  string      `json:"workspace_id"`
	Provider     VCSProvider `json:"provider"`
	InstanceURL  string      `json:"instance_url"`
	AccountLogin string      `json:"account_login"`
	WebhookURL   string      `json:"webhook_url"`
	WebhookPath  string      `json:"webhook_path"`
	CreatedAt    string      `json:"created_at"`
}

type VCSConnectionsResponse struct {
	Connections []VCSConnection `json:"connections"`
	Available   *bool           `json:"available"`
	Configured  *bool           `json:"configured"`
	CanManage   *bool           `json:"can_manage"`
}

type ConnectVCSRequest struct {
	Provider    VCSProvider `json:"provider"`
	InstanceURL string      `json:"instance_url"`
	AccessToken string      `json:"access_token"`
}

type ConnectVCSResponse struct {
	VCSConnection
	WebhookSecret string `json:"webhook_secret"`
}

func (c *Client) ListVCSConnections(ctx context.Context, workspaceID string) (VCSConnectionsResponse, error) {
	var r VCSConnectionsResponse
	err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/vcs/connections", &r)
	return r, err
}

func (c *Client) ConnectVCS(ctx context.Context, workspaceID string, req ConnectVCSRequest) (ConnectVCSResponse, error) {
	var r ConnectVCSResponse
	err := c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/vcs/connections", req, &r)
	return r, err
}

func (c *Client) DeleteVCSConnection(ctx context.Context, workspaceID, connectionID string) error {
	return c.DeleteJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/vcs/connections/"+url.PathEscape(connectionID), nil)
}

func (c *Client) RotateVCSWebhook(ctx context.Context, workspaceID, connectionID string) (ConnectVCSResponse, error) {
	var r ConnectVCSResponse
	err := c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/vcs/connections/"+url.PathEscape(connectionID)+"/rotate-webhook", nil, &r)
	return r, err
}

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

type PluginListResponse struct {
	Plugins []PluginInstallation `json:"plugins"`
}

// ListPlugins fetches GET /api/workspaces/{id}/plugins; 404 (older
// backends) yields an empty list, matching upstream listPluginInstallations.
func (c *Client) ListPlugins(ctx context.Context, workspaceID string) ([]PluginInstallation, error) {
	var r PluginListResponse
	err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(workspaceID)+"/plugins", &r)
	if IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.Plugins, nil
}

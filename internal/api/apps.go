package api

import (
	"context"
	"net/url"
)

// Apps (Composio integrations), matrix row #82. Endpoints mirror the
// upstream Connected Apps v2 handlers (server/internal/handler/
// connected_apps.go, cmd/server/router.go /api/apps).

// AppConnection is one team or personal account (AppConnectionResponse).
type AppConnection struct {
	ID             string  `json:"id"`
	ToolkitSlug    string  `json:"toolkit_slug"`
	Status         string  `json:"status"`
	ConnectedBy    *string `json:"connected_by,omitempty"`
	ConnectedAt    string  `json:"connected_at"`
	LastUsedAt     *string `json:"last_used_at"`
	ActionsBlocked bool    `json:"actions_blocked"`
}

// AgentApp is one app attached to an agent (AgentAppResponse).
type AgentApp struct {
	AgentID      string `json:"agent_id"`
	ToolkitSlug  string `json:"toolkit_slug"`
	AccountScope string `json:"account_scope"`
	Level        string `json:"level"`
}

// AppTeamRequest is one app members asked admins to connect as a team
// account (AppTeamRequestResponse).
type AppTeamRequest struct {
	ToolkitSlug     string   `json:"toolkit_slug"`
	RequestedBy     []string `json:"requested_by"`
	AskedBy         []string `json:"asked_by"`
	AgentIDs        []string `json:"agent_ids"`
	LastRequestedAt string   `json:"last_requested_at"`
}

// AppsOverview backs GET /api/apps (AppsOverviewResponse).
type AppsOverview struct {
	CatalogMode     string           `json:"catalog_mode"`
	AllowedToolkits []string         `json:"allowed_toolkits"`
	CanManage       bool             `json:"can_manage"`
	Team            []AppConnection  `json:"team"`
	Personal        []AppConnection  `json:"personal"`
	AgentApps       []AgentApp       `json:"agent_apps"`
	TeamRequests    []AppTeamRequest `json:"team_requests"`
}

// AppCatalogEntry is one app in the add-app dialog (AppCatalogEntry).
type AppCatalogEntry struct {
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	Logo             string `json:"logo,omitempty"`
	Category         string `json:"category,omitempty"`
	CategoryID       string `json:"category_id,omitempty"`
	Curated          bool   `json:"curated"`
	RecommendedScope string `json:"recommended_scope,omitempty"`
	ConnectMethod    string `json:"connect_method,omitempty"`
	Provider         string `json:"provider,omitempty"`
	Allowed          bool   `json:"allowed"`
}

// ConnectInitResponse is the hosted Composio Connect Link to open.
type ConnectInitResponse struct {
	RedirectURL string `json:"redirect_url"`
}

// ConnectRequest starts a team or personal connect (appSlugRequest).
type ConnectRequest struct {
	ToolkitSlug string `json:"toolkit_slug"`
	ReturnTo    string `json:"return_to,omitempty"`
}

// RequestTeamRequest asks admins for a team account (POST /api/apps/team/requests).
type RequestTeamRequest struct {
	ToolkitSlug string `json:"toolkit_slug"`
	AgentID     string `json:"agent_id,omitempty"`
}

// GetAppsOverview fetches team/personal accounts, agent apps and pending
// team requests (upstream GetAppsOverview).
func (c *Client) GetAppsOverview(ctx context.Context) (AppsOverview, error) {
	var ov AppsOverview
	if err := c.GetJSON(ctx, "/api/apps", &ov); err != nil {
		return AppsOverview{}, err
	}
	if ov.Team == nil {
		ov.Team = []AppConnection{}
	}
	if ov.Personal == nil {
		ov.Personal = []AppConnection{}
	}
	if ov.AgentApps == nil {
		ov.AgentApps = []AgentApp{}
	}
	if ov.TeamRequests == nil {
		ov.TeamRequests = []AppTeamRequest{}
	}
	return ov, nil
}

// ListAppCatalog fetches connectable apps (upstream ListAppCatalog).
// viewAll asks admins for every app, including ones the workspace
// catalog leaves out (marked Allowed=false).
func (c *Client) ListAppCatalog(ctx context.Context, viewAll bool) ([]AppCatalogEntry, error) {
	if c.WorkspaceID == "" {
		return []AppCatalogEntry{}, nil // workspace resolves from the header (PRIV-350)
	}
	path := "/api/apps/catalog"
	if viewAll {
		path += "?view=all"
	}
	var resp struct {
		CatalogMode string            `json:"catalog_mode"`
		Apps        []AppCatalogEntry `json:"apps"`
	}
	if err := c.GetJSON(ctx, path, &resp); err != nil {
		return nil, err
	}
	if resp.Apps == nil {
		return []AppCatalogEntry{}, nil
	}
	return resp.Apps, nil
}

// ConnectTeamApp starts connecting the workspace's team account for slug
// (admins only) and returns the hosted Connect Link URL.
func (c *Client) ConnectTeamApp(ctx context.Context, slug string) (string, error) {
	var init ConnectInitResponse
	if err := c.PostJSON(ctx, "/api/apps/team/connect", ConnectRequest{ToolkitSlug: slug}, &init); err != nil {
		return "", err
	}
	return init.RedirectURL, nil
}

// ConnectPersonalApp starts connecting the caller's own account for slug
// and returns the hosted Connect Link URL.
func (c *Client) ConnectPersonalApp(ctx context.Context, slug string) (string, error) {
	var init ConnectInitResponse
	if err := c.PostJSON(ctx, "/api/apps/personal/connect", ConnectRequest{ToolkitSlug: slug}, &init); err != nil {
		return "", err
	}
	return init.RedirectURL, nil
}

// DisconnectTeamApp revokes a team account by connection id (admins only).
func (c *Client) DisconnectTeamApp(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/apps/team/connections/"+url.PathEscape(id), nil)
}

// RequestTeamApp asks admins to connect a team account for slug.
func (c *Client) RequestTeamApp(ctx context.Context, slug, agentID string) error {
	return c.PostJSON(ctx, "/api/apps/team/requests", RequestTeamRequest{ToolkitSlug: slug, AgentID: agentID}, nil)
}

// DismissTeamAppRequest withdraws a member's ask, or (admins) declines
// every pending request for slug.
func (c *Client) DismissTeamAppRequest(ctx context.Context, slug string) error {
	return c.DeleteJSON(ctx, "/api/apps/team/requests?toolkit_slug="+url.QueryEscape(slug), nil)
}

// ConnectionSlugs returns the distinct toolkit slugs of team and
// personal connections, team first.
func (o AppsOverview) ConnectionSlugs() []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range o.Team {
		if !seen[c.ToolkitSlug] {
			seen[c.ToolkitSlug] = true
			out = append(out, c.ToolkitSlug)
		}
	}
	for _, c := range o.Personal {
		if !seen[c.ToolkitSlug] {
			seen[c.ToolkitSlug] = true
			out = append(out, c.ToolkitSlug)
		}
	}
	return out
}

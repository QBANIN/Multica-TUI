package api

import (
	"context"
	"encoding/json"
	"net/url"
)

// Workspace mirrors upstream WorkspaceResponse
// (server/internal/handler/workspace.go). Only fields the TUI renders
// or edits are decoded.
type Workspace struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Slug        string          `json:"slug"`
	Description *string         `json:"description"`
	Context     *string         `json:"context"`
	IssuePrefix string          `json:"issue_prefix"`
	Settings    map[string]any  `json:"settings"`
	Repos       []WorkspaceRepo `json:"repos"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}

// CreateWorkspaceRequest mirrors upstream CreateWorkspaceRequest. Name
// and slug are required upstream; slug must match
// ^[a-z0-9]+(-[a-z0-9]+)*$ and issue_prefix defaults from the slug.
type CreateWorkspaceRequest struct {
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description,omitempty"`
	Context     *string `json:"context,omitempty"`
	IssuePrefix *string `json:"issue_prefix,omitempty"`
}

// UpdateWorkspaceRequest mirrors upstream UpdateWorkspaceRequest. Nil
// fields are omitted so unset fields stay untouched upstream.
type UpdateWorkspaceRequest struct {
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	Context     *string          `json:"context,omitempty"`
	IssuePrefix *string          `json:"issue_prefix,omitempty"`
	Settings    map[string]any   `json:"settings,omitempty"`
	Repos       *[]WorkspaceRepo `json:"repos,omitempty"`
	AvatarURL   string           `json:"avatar_url,omitempty"`
}

// CreateWorkspace creates a workspace (upstream createWorkspace,
// POST /api/workspaces).
func (c *Client) CreateWorkspace(ctx context.Context, req CreateWorkspaceRequest) (Workspace, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/workspaces", req, &raw); err != nil {
		return Workspace{}, err
	}
	var ws Workspace
	if err := json.Unmarshal(raw, &ws); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// ListWorkspaces fetches the caller's workspaces (GET /api/workspaces).
func (c *Client) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	var out []Workspace
	if err := c.GetListJSON(ctx, "/api/workspaces", "workspaces", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Workspace{}
	}
	return out, nil
}

// GetWorkspace fetches one workspace (GET /api/workspaces/{id}).
func (c *Client) GetWorkspace(ctx context.Context, id string) (Workspace, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(id), &raw); err != nil {
		return Workspace{}, err
	}
	var ws Workspace
	if err := json.Unmarshal(raw, &ws); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// UpdateWorkspace updates a workspace (upstream updateWorkspace, PUT;
// admin/owner only).
func (c *Client) UpdateWorkspace(ctx context.Context, id string, req UpdateWorkspaceRequest) (Workspace, error) {
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/workspaces/"+url.PathEscape(id), req, &raw); err != nil {
		return Workspace{}, err
	}
	var ws Workspace
	if err := json.Unmarshal(raw, &ws); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// DeleteWorkspace deletes a workspace (upstream deleteWorkspace;
// owner only, 204).
func (c *Client) DeleteWorkspace(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/workspaces/"+url.PathEscape(id), nil)
}

// LeaveWorkspace leaves a workspace (upstream leaveWorkspace, 204).
func (c *Client) LeaveWorkspace(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(id)+"/leave", nil, nil)
}

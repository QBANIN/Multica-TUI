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
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	Context     *string `json:"context"`
	IssuePrefix string  `json:"issue_prefix"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// UpdateWorkspaceRequest mirrors upstream UpdateWorkspaceRequest. Nil
// fields are omitted so unset fields stay untouched upstream.
type UpdateWorkspaceRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Context     *string `json:"context,omitempty"`
	IssuePrefix *string `json:"issue_prefix,omitempty"`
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
	if err := c.PutJSON(ctx, "/api/workspaces/"+url.PathEscape(id), req, &raw); err != nil {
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

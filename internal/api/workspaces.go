package api

import (
	"context"
	"encoding/json"
)

// Workspace mirrors upstream WorkspaceResponse
// (server/internal/handler/workspace.go). Only fields the TUI renders
// are decoded.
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

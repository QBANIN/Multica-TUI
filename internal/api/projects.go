package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Project mirrors upstream ProjectSchema (packages/core/api/schemas.ts).
// Only fields the TUI renders/sets are decoded.
type Project struct {
	ID            string  `json:"id"`
	WorkspaceID   string  `json:"workspace_id"`
	Title         string  `json:"title"`
	Visibility    string  `json:"visibility"`
	Description   *string `json:"description"`
	Icon          *string `json:"icon"`
	Status        string  `json:"status"`
	Priority      string  `json:"priority"`
	LeadType      *string `json:"lead_type"`
	LeadID        *string `json:"lead_id"`
	StartDate     *string `json:"start_date"`
	DueDate       *string `json:"due_date"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	IssueCount    int     `json:"issue_count"`
	DoneCount     int     `json:"done_count"`
	ResourceCount int     `json:"resource_count"`
	ArchivedAt    *string `json:"archived_at"`
}

// Archived reports whether the project is archived (upstream isProjectArchived).
func (p Project) Archived() bool { return p.ArchivedAt != nil && *p.ArchivedAt != "" }

// ProjectStatuses / ProjectPriorities are the upstream enum values.
var ProjectStatuses = []string{"planned", "in_progress", "paused", "completed", "cancelled"}
var ProjectPriorities = []string{"none", "low", "medium", "high", "urgent"}

// CreateProjectRequest mirrors upstream CreateProjectRequest.
type CreateProjectRequest struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Status      string `json:"status,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Visibility  string `json:"visibility,omitempty"`
}

// UpdateProjectRequest mirrors upstream UpdateProjectRequest; nil fields
// are omitted so unset fields stay untouched upstream.
type UpdateProjectRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	Visibility  *string `json:"visibility,omitempty"`
	Icon        *string `json:"icon,omitempty"`
}

func StrPtr(s string) *string { return &s }

// ListProjects fetches projects (upstream listProjects). includeArchived
// sends include_archived=true so archived projects can be restored.
func (c *Client) ListProjects(ctx context.Context, includeArchived bool) ([]Project, error) {
	if c.WorkspaceID == "" {
		return []Project{}, nil // projects resolve workspace from the header
	}
	path := "/api/projects"
	if includeArchived {
		path += "?include_archived=true"
	}
	var projects []Project
	if err := c.GetListJSON(ctx, path, "projects", &projects); err != nil {
		return nil, err
	}
	if projects == nil {
		projects = []Project{}
	}
	return projects, nil
}

// GetProject fetches one project (upstream getProject).
func (c *Client) GetProject(ctx context.Context, id string) (Project, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/projects/"+url.PathEscape(id), &raw); err != nil {
		return Project{}, err
	}
	return decodeProject(raw)
}

// CreateProject creates a project (upstream createProject).
func (c *Client) CreateProject(ctx context.Context, req CreateProjectRequest) (Project, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/projects", req, &raw); err != nil {
		return Project{}, err
	}
	return decodeProject(raw)
}

// UpdateProject updates a project (upstream updateProject, PUT).
func (c *Client) UpdateProject(ctx context.Context, id string, req UpdateProjectRequest) (Project, error) {
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/projects/"+url.PathEscape(id), req, &raw); err != nil {
		return Project{}, err
	}
	return decodeProject(raw)
}

// DeleteProject deletes a project (upstream deleteProject).
func (c *Client) DeleteProject(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/projects/"+url.PathEscape(id), nil)
}

// ArchiveProject archives a project (upstream archiveProject).
func (c *Client) ArchiveProject(ctx context.Context, id string) (Project, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/projects/"+url.PathEscape(id)+"/archive", nil, &raw); err != nil {
		return Project{}, err
	}
	return decodeProject(raw)
}

// RestoreProject restores an archived project (upstream restoreProject).
func (c *Client) RestoreProject(ctx context.Context, id string) (Project, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/projects/"+url.PathEscape(id)+"/restore", nil, &raw); err != nil {
		return Project{}, err
	}
	return decodeProject(raw)
}

// ListProjectIssues fetches issues filed in a project (upstream
// GET /api/issues?project_id=).
func (c *Client) ListProjectIssues(ctx context.Context, projectID string, limit int) ([]Issue, error) {
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	path := "/api/issues?project_id=" + url.QueryEscape(projectID) + "&limit=" + fmt.Sprint(limit)
	var issues []Issue
	if err := c.GetListJSON(ctx, path, "issues", &issues); err != nil {
		return nil, err
	}
	if issues == nil {
		issues = []Issue{}
	}
	return issues, nil
}

// UpdateIssueFields PUTs arbitrary fields to /api/issues/{id}.
func (c *Client) UpdateIssueFields(ctx context.Context, id string, fields map[string]any) (Issue, error) {
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/issues/"+url.PathEscape(id), fields, &raw); err != nil {
		return Issue{}, err
	}
	return decodeIssue(raw)
}

// SetIssueProject adds an issue to a project (upstream project-add-issue
// modal → updateIssue with project_id).
func (c *Client) SetIssueProject(ctx context.Context, issueID, projectID string) (Issue, error) {
	return c.UpdateIssueFields(ctx, issueID, map[string]any{"project_id": projectID})
}

// RemoveIssueFromProject unassigns an issue from its project.
func (c *Client) RemoveIssueFromProject(ctx context.Context, issueID string) (Issue, error) {
	return c.UpdateIssueFields(ctx, issueID, map[string]any{"project_id": nil})
}

func decodeProject(raw json.RawMessage) (Project, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Project *Project `json:"project"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Project != nil {
			return *env.Project, nil
		}
	}
	var p Project
	if err := json.Unmarshal(raw, &p); err != nil {
		return Project{}, fmt.Errorf("decode project response: %w", err)
	}
	return p, nil
}

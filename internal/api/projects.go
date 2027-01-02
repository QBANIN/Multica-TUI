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
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	Title       string  `json:"title"`
	Visibility  string  `json:"visibility"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	LeadType    *string `json:"lead_type"`
	LeadID      *string `json:"lead_id"`
	// Check-in (proactive wakeups): upstream ProjectSchema checkin_*.
	CheckinEnabled         *bool             `json:"checkin_enabled,omitempty"`
	CheckinIntervalSeconds *int              `json:"checkin_interval_seconds,omitempty"`
	CheckinPausedReason    *string           `json:"checkin_paused_reason,omitempty"`
	CheckinLastCheckedAt   *string           `json:"checkin_last_checked_at,omitempty"`
	CheckinLastOutcome     *string           `json:"checkin_last_outcome,omitempty"`
	CheckinLastNote        *string           `json:"checkin_last_note,omitempty"`
	CheckinNextAt          *string           `json:"checkin_next_at,omitempty"`
	CheckinDailyTime       *CheckinDailyTime `json:"checkin_daily_time,omitempty"`
	StartDate              *string           `json:"start_date"`
	DueDate                *string           `json:"due_date"`
	CreatedAt              string            `json:"created_at"`
	UpdatedAt              string            `json:"updated_at"`
	IssueCount             int               `json:"issue_count"`
	DoneCount              int               `json:"done_count"`
	ResourceCount          int               `json:"resource_count"`
	ArchivedAt             *string           `json:"archived_at"`
}

// Archived reports whether the project is archived (upstream isProjectArchived).
func (p Project) Archived() bool { return p.ArchivedAt != nil && *p.ArchivedAt != "" }

// ProjectStatuses / ProjectPriorities are the upstream enum values.
var ProjectStatuses = []string{"planned", "in_progress", "paused", "completed", "cancelled"}
var ProjectPriorities = []string{"none", "low", "medium", "high", "urgent"}

// CheckinDailyTime is the wall-clock time of a daily check-in
// (upstream CheckinDailyTime).
type CheckinDailyTime struct {
	Time     string `json:"time"`
	Timezone string `json:"timezone"`
}

// ProjectCheckinStatus mirrors upstream ProjectCheckinStatus
// (GET/POST /api/projects/{id}/checkin[/run]).
type ProjectCheckinStatus struct {
	Instructions        string `json:"instructions,omitempty"`
	DefaultInstructions string `json:"default_instructions,omitempty"`
	Quiet               bool   `json:"quiet"`
	QuietBoundary       string `json:"quiet_boundary,omitempty"`
	Status              string `json:"status"`
	Manual              bool   `json:"manual"`
	FailureReason       string `json:"failure_reason,omitempty"`
	At                  string `json:"at,omitempty"`
	MessageID           string `json:"message_id,omitempty"`
	Brief               string `json:"brief,omitempty"`
	NextAt              string `json:"next_at,omitempty"`
	Overdue             bool   `json:"overdue"`
}

// CheckinIntervals are the upstream cadences (project-checkin-control).
var CheckinIntervals = []int{1800, 3600, 14400, 86400}

func CheckinIntervalLabel(seconds int) string {
	switch seconds {
	case 1800:
		return "30m"
	case 3600:
		return "1h"
	case 14400:
		return "4h"
	case 86400:
		return "daily"
	}
	return fmt.Sprintf("%ds", seconds)
}

// CreateProjectRequest mirrors upstream CreateProjectRequest.
type CreateProjectRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	Icon        string  `json:"icon,omitempty"`
	Status      string  `json:"status,omitempty"`
	Priority    string  `json:"priority,omitempty"`
	Visibility  string  `json:"visibility,omitempty"`
	LeadType    *string `json:"lead_type,omitempty"`
	LeadID      *string `json:"lead_id,omitempty"`
}

// UpdateProjectRequest mirrors upstream UpdateProjectRequest; nil fields
// are omitted so unset fields stay untouched upstream. ClearLead sends
// explicit lead_type/lead_id nulls (omitempty cannot express that).
type UpdateProjectRequest struct {
	Title                  *string `json:"title,omitempty"`
	Description            *string `json:"description,omitempty"`
	Status                 *string `json:"status,omitempty"`
	Priority               *string `json:"priority,omitempty"`
	Visibility             *string `json:"visibility,omitempty"`
	Icon                   *string `json:"icon,omitempty"`
	LeadType               *string `json:"lead_type,omitempty"`
	LeadID                 *string `json:"lead_id,omitempty"`
	ClearLead              bool    `json:"-"`
	CheckinEnabled         *bool   `json:"checkin_enabled,omitempty"`
	CheckinIntervalSeconds *int    `json:"checkin_interval_seconds,omitempty"`
}

func StrPtr(s string) *string { return &s }
func BoolPtr(b bool) *bool    { return &b }
func IntPtr(n int) *int       { return &n }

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
	if req.ClearLead {
		body, _ := json.Marshal(req)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		m["lead_type"], m["lead_id"] = nil, nil
		if err := c.PutJSON(ctx, "/api/projects/"+url.PathEscape(id), m, &raw); err != nil {
			return Project{}, err
		}
		return decodeProject(raw)
	}
	if err := c.PutJSON(ctx, "/api/projects/"+url.PathEscape(id), req, &raw); err != nil {
		return Project{}, err
	}
	return decodeProject(raw)
}

// GetProjectCheckin fetches the check-in status (GET /api/projects/{id}/checkin).
func (c *Client) GetProjectCheckin(ctx context.Context, id string) (ProjectCheckinStatus, error) {
	var s ProjectCheckinStatus
	if err := c.GetJSON(ctx, "/api/projects/"+url.PathEscape(id)+"/checkin", &s); err != nil {
		return ProjectCheckinStatus{}, err
	}
	return s, nil
}

// RunProjectCheckin runs a manual check-in (POST /api/projects/{id}/checkin/run).
func (c *Client) RunProjectCheckin(ctx context.Context, id string) (ProjectCheckinStatus, error) {
	var s ProjectCheckinStatus
	if err := c.PostJSON(ctx, "/api/projects/"+url.PathEscape(id)+"/checkin/run", nil, &s); err != nil {
		return ProjectCheckinStatus{}, err
	}
	return s, nil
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

// ProjectMember mirrors upstream ProjectMemberSchema.
type ProjectMember struct {
	ProjectID string  `json:"project_id"`
	UserID    string  `json:"user_id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	AvatarURL *string `json:"avatar_url"`
}

// WorkspaceMember mirrors upstream MemberWithUser (fields the picker needs).
type WorkspaceMember struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	UserID      string  `json:"user_id"`
	Role        string  `json:"role"`
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	AvatarURL   *string `json:"avatar_url"`
}

// ListProjectMembers fetches project members (upstream getProjectMembers).
func (c *Client) ListProjectMembers(ctx context.Context, projectID string) ([]ProjectMember, error) {
	var env struct {
		Members []ProjectMember `json:"members"`
	}
	if err := c.GetJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/members", &env); err != nil {
		return nil, err
	}
	if env.Members == nil {
		env.Members = []ProjectMember{}
	}
	return env.Members, nil
}

// AddProjectMembers adds members (upstream addProjectMembers, POST user_ids).
func (c *Client) AddProjectMembers(ctx context.Context, projectID string, userIDs []string) ([]ProjectMember, error) {
	var env struct {
		Members []ProjectMember `json:"members"`
	}
	if err := c.PostJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/members", map[string]any{"user_ids": userIDs}, &env); err != nil {
		return nil, err
	}
	if env.Members == nil {
		env.Members = []ProjectMember{}
	}
	return env.Members, nil
}

// RemoveProjectMember removes a member (upstream removeProjectMember).
func (c *Client) RemoveProjectMember(ctx context.Context, projectID, userID string) error {
	return c.DeleteJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/members/"+url.PathEscape(userID), nil)
}

// ListWorkspaceMembers fetches workspace members (upstream listMembers).
func (c *Client) ListWorkspaceMembers(ctx context.Context) ([]WorkspaceMember, error) {
	if c.WorkspaceID == "" {
		return []WorkspaceMember{}, nil
	}
	var members []WorkspaceMember
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(c.WorkspaceID)+"/members", &members); err != nil {
		return nil, err
	}
	if members == nil {
		members = []WorkspaceMember{}
	}
	return members, nil
}

// ProjectResource mirrors upstream ProjectResource (packages/core/types/project.ts).
type ProjectResource struct {
	ID           string         `json:"id"`
	ProjectID    string         `json:"project_id"`
	WorkspaceID  string         `json:"workspace_id"`
	ResourceType string         `json:"resource_type"`
	ResourceRef  map[string]any `json:"resource_ref"`
	Label        *string        `json:"label"`
	Position     int            `json:"position"`
	CreatedAt    string         `json:"created_at"`
	CreatedBy    *string        `json:"created_by"`
}

// ProjectResourceTypes are the upstream resource_type values.
var ProjectResourceTypes = []string{"github_repo", "local_directory"}

// CreateProjectResourceRequest mirrors upstream CreateProjectResourceRequest.
type CreateProjectResourceRequest struct {
	ResourceType string         `json:"resource_type"`
	ResourceRef  map[string]any `json:"resource_ref"`
	Label        *string        `json:"label,omitempty"`
	Position     *int           `json:"position,omitempty"`
}

// UpdateProjectResourceRequest mirrors upstream UpdateProjectResourceRequest
// (partial; resource_type is immutable upstream).
type UpdateProjectResourceRequest struct {
	ResourceRef map[string]any `json:"resource_ref,omitempty"`
	Label       *string        `json:"label,omitempty"`
	ClearLabel  bool           `json:"-"` // encode label:null explicitly (upstream allows it)
	Position    *int           `json:"position,omitempty"`
}

// ListProjectResources fetches resources (upstream listProjectResources).
func (c *Client) ListProjectResources(ctx context.Context, projectID string) ([]ProjectResource, error) {
	var env struct {
		Resources []ProjectResource `json:"resources"`
	}
	if err := c.GetJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/resources", &env); err != nil {
		return nil, err
	}
	if env.Resources == nil {
		env.Resources = []ProjectResource{}
	}
	return env.Resources, nil
}

// CreateProjectResource creates a resource (upstream createProjectResource).
func (c *Client) CreateProjectResource(ctx context.Context, projectID string, req CreateProjectResourceRequest) (ProjectResource, error) {
	var r ProjectResource
	if err := c.PostJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/resources", req, &r); err != nil {
		return ProjectResource{}, err
	}
	return r, nil
}

// UpdateProjectResource updates a resource (upstream updateProjectResource, PUT).
func (c *Client) UpdateProjectResource(ctx context.Context, projectID, resourceID string, req UpdateProjectResourceRequest) (ProjectResource, error) {
	var r ProjectResource
	if !req.ClearLabel {
		if err := c.PutJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/resources/"+url.PathEscape(resourceID), req, &r); err != nil {
			return ProjectResource{}, err
		}
		return r, nil
	}
	body := map[string]any{"label": nil}
	if req.ResourceRef != nil {
		body["resource_ref"] = req.ResourceRef
	}
	if req.Position != nil {
		body["position"] = *req.Position
	}
	if err := c.PutJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/resources/"+url.PathEscape(resourceID), body, &r); err != nil {
		return ProjectResource{}, err
	}
	return r, nil
}

// DeleteProjectResource deletes a resource (upstream deleteProjectResource).
func (c *Client) DeleteProjectResource(ctx context.Context, projectID, resourceID string) error {
	return c.DeleteJSON(ctx, "/api/projects/"+url.PathEscape(projectID)+"/resources/"+url.PathEscape(resourceID), nil)
}

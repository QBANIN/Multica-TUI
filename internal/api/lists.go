package api

import (
	"context"
	"net/url"
	"strconv"
)

// Upstream: server/cmd/server/router.go + handler response structs.
// ListProjects: bare array, workspace via X-Workspace-ID header (Client).
// ListAutopilots / ListSkills / ListAgentRuntimes / ListMembers: bare arrays.
// ListMembers uses /api/workspaces/{id}/members (ListMembersWithUser).

type Project struct {
	ID            string  `json:"id"`
	WorkspaceID   string  `json:"workspace_id"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	Status        string  `json:"status"`
	Priority      string  `json:"priority"`
	DueDate       *string `json:"due_date"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	IssueCount    int     `json:"issue_count,omitempty"`
	DoneCount     int     `json:"done_count,omitempty"`
	ResourceCount int     `json:"resource_count,omitempty"`
}

func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	var out []Project
	if err := c.GetListJSON(ctx, "/api/projects", "projects", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Project{}
	}
	return out, nil
}

type Runtime struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	Name        string  `json:"name"`
	CustomName  *string `json:"custom_name"`
	RuntimeMode string  `json:"runtime_mode"`
	Provider    string  `json:"provider"`
	Status      string  `json:"status"`
	DeviceInfo  string  `json:"device_info"`
	OwnerID     *string `json:"owner_id"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func (r Runtime) DisplayName() string {
	if r.CustomName != nil && *r.CustomName != "" {
		return *r.CustomName
	}
	if r.Name != "" {
		return r.Name
	}
	return r.ID
}

func (c *Client) ListRuntimes(ctx context.Context) ([]Runtime, error) {
	var out []Runtime
	if err := c.GetListJSON(ctx, "/api/runtimes", "runtimes", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Runtime{}
	}
	return out, nil
}

type Autopilot struct {
	ID            string  `json:"id"`
	WorkspaceID   string  `json:"workspace_id"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	AssigneeType  string  `json:"assignee_type"`
	AssigneeID    string  `json:"assignee_id"`
	Status        string  `json:"status"`
	ExecutionMode string  `json:"execution_mode"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
}

func (c *Client) ListAutopilots(ctx context.Context) ([]Autopilot, error) {
	var out []Autopilot
	if err := c.GetListJSON(ctx, "/api/autopilots", "autopilots", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Autopilot{}
	}
	return out, nil
}

type Member struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	UserID      string  `json:"user_id"`
	Role        string  `json:"role"`
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	AvatarURL   *string `json:"avatar_url"`
	CreatedAt   string  `json:"created_at"`
}

func (c *Client) ListMembers(ctx context.Context) ([]Member, error) {
	if c.WorkspaceID == "" {
		return []Member{}, nil
	}
	path := "/api/workspaces/" + url.PathEscape(c.WorkspaceID) + "/members"
	var out []Member
	if err := c.GetListJSON(ctx, path, "members", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Member{}
	}
	return out, nil
}

type Skill struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

func (c *Client) ListSkills(ctx context.Context) ([]Skill, error) {
	var out []Skill
	if err := c.GetListJSON(ctx, "/api/skills", "skills", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Skill{}
	}
	return out, nil
}

type UsageDaily struct {
	Date             string `json:"date"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	InputTokens      int64  `json:"input_tokens"`
	OutputTokens     int64  `json:"output_tokens"`
	CacheReadTokens  int64  `json:"cache_read_tokens"`
	CacheWriteTokens int64  `json:"cache_write_tokens"`
	CostUSDTicks     int64  `json:"cost_usd_ticks"`
}

func (u UsageDaily) TotalTokens() int64 {
	return u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheWriteTokens
}

// CostUSD converts 1e-10 USD ticks to dollars.
func (u UsageDaily) CostUSD() float64 { return float64(u.CostUSDTicks) / 1e10 }

func (c *Client) GetUsageDaily(ctx context.Context, sinceDays int) ([]UsageDaily, error) {
	path := "/api/dashboard/usage/daily"
	if sinceDays > 0 {
		path += "?since_days=" + strconv.Itoa(sinceDays)
	}
	var out []UsageDaily
	if err := c.GetListJSON(ctx, path, "usage", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []UsageDaily{}
	}
	return out, nil
}

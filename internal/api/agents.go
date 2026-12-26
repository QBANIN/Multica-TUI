package api

import (
	"context"
	"net/url"
)

// Agents CRUD (PRIV-215, matrix rows 50/52): upstream
// packages/core/api/client.ts createAgent/updateAgent/archiveAgent/
// restoreAgent/cancelAgentTasks/createAgentBuilderSession/listRuntimes.
// Only fields the TUI renders/sets are decoded.

type CreateAgentRequest struct {
	Name               string `json:"name"`
	Description        string `json:"description,omitempty"`
	Instructions       string `json:"instructions,omitempty"`
	RuntimeID          string `json:"runtime_id"`
	Model              string `json:"model,omitempty"`
	Visibility         string `json:"visibility,omitempty"`
	PermissionMode     string `json:"permission_mode,omitempty"`
	MaxConcurrentTasks int    `json:"max_concurrent_tasks,omitempty"`
	Template           string `json:"template,omitempty"`
}

type UpdateAgentRequest struct {
	Name               *string `json:"name,omitempty"`
	Description        *string `json:"description,omitempty"`
	Instructions       *string `json:"instructions,omitempty"`
	RuntimeID          *string `json:"runtime_id,omitempty"`
	Model              *string `json:"model,omitempty"`
	Visibility         *string `json:"visibility,omitempty"`
	PermissionMode     *string `json:"permission_mode,omitempty"`
	MaxConcurrentTasks *int    `json:"max_concurrent_tasks,omitempty"`
	Status             *string `json:"status,omitempty"`
}

var AgentVisibilities = []string{"workspace", "private"}
var AgentPermissionModes = []string{"private", "public_to"}
var AgentStatuses = []string{"idle", "working", "blocked", "error", "offline"}

// Runtime is one runtime as returned by GET /api/runtimes (upstream
// AgentRuntimeSchema). Only picker fields are decoded.
type Runtime struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Provider    string `json:"provider"`
	Status      string `json:"status"`
	RuntimeMode string `json:"runtime_mode"`
}

// Label is the picker text for a runtime.
func (r Runtime) Label() string {
	if r.Name != "" {
		return r.Name
	}
	return r.ID
}

func (c *Client) CreateAgent(ctx context.Context, req CreateAgentRequest) (Agent, error) {
	var a Agent
	if err := c.PostJSON(ctx, "/api/agents", req, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

func (c *Client) UpdateAgent(ctx context.Context, id string, req UpdateAgentRequest) (Agent, error) {
	var a Agent
	if err := c.PutJSON(ctx, "/api/agents/"+url.PathEscape(id), req, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

func (c *Client) ArchiveAgent(ctx context.Context, id string) (Agent, error) {
	var a Agent
	if err := c.PostJSON(ctx, "/api/agents/"+url.PathEscape(id)+"/archive", nil, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

func (c *Client) RestoreAgent(ctx context.Context, id string) (Agent, error) {
	var a Agent
	if err := c.PostJSON(ctx, "/api/agents/"+url.PathEscape(id)+"/restore", nil, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

// CancelAgentTasks bulk-cancels every active task of the agent.
type CancelTasksResponse struct {
	Cancelled int `json:"cancelled"`
}

func (c *Client) CancelAgentTasks(ctx context.Context, id string) (CancelTasksResponse, error) {
	var r CancelTasksResponse
	if err := c.PostJSON(ctx, "/api/agents/"+url.PathEscape(id)+"/cancel-tasks", nil, &r); err != nil {
		return CancelTasksResponse{}, err
	}
	return r, nil
}

func (c *Client) ListRuntimes(ctx context.Context) ([]Runtime, error) {
	path := "/api/runtimes"
	if c.WorkspaceID != "" {
		path += "?workspace_id=" + url.QueryEscape(c.WorkspaceID)
	}
	var runtimes []Runtime
	if err := c.GetListJSON(ctx, path, "runtimes", &runtimes); err != nil {
		return nil, err
	}
	if runtimes == nil {
		runtimes = []Runtime{}
	}
	return runtimes, nil
}

// AgentBuilderSession is the AI-creation session created by
// POST /api/agent-builder/sessions (upstream createAgentBuilderSession).
type AgentBuilderSession struct {
	SessionID      string `json:"session_id"`
	BuilderAgentID string `json:"builder_agent_id"`
	RuntimeID      string `json:"runtime_id"`
}

func (c *Client) CreateAgentBuilderSession(ctx context.Context, runtimeID, model string) (AgentBuilderSession, error) {
	body := map[string]any{"runtime_id": runtimeID}
	if model != "" {
		body["model"] = model
	}
	var s AgentBuilderSession
	if err := c.PostJSON(ctx, "/api/agent-builder/sessions", body, &s); err != nil {
		return AgentBuilderSession{}, err
	}
	return s, nil
}

package api

import (
	"context"
	"encoding/json"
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
	Name               *string         `json:"name,omitempty"`
	Description        *string         `json:"description,omitempty"`
	Instructions       *string         `json:"instructions,omitempty"`
	RuntimeID          *string         `json:"runtime_id,omitempty"`
	Model              *string         `json:"model,omitempty"`
	Visibility         *string         `json:"visibility,omitempty"`
	PermissionMode     *string         `json:"permission_mode,omitempty"`
	MaxConcurrentTasks *int            `json:"max_concurrent_tasks,omitempty"`
	Status             *string         `json:"status,omitempty"`
	RuntimeConfig      json.RawMessage `json:"runtime_config,omitempty"`
	CustomArgs         []string        `json:"custom_args,omitempty"`
	MCPConfig          json.RawMessage `json:"mcp_config,omitempty"`
}

var AgentVisibilities = []string{"workspace", "private"}
var AgentPermissionModes = []string{"private", "public_to"}
var AgentStatuses = []string{"idle", "working", "blocked", "error", "offline"}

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

type AgentSkillSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
	Restricted  bool   `json:"restricted"`
}

// IsEnabled treats a missing enabled flag as enabled (upstream contract).
func (s AgentSkillSummary) IsEnabled() bool { return s.Enabled == nil || *s.Enabled }

// GetAgentDetail fetches one agent with instructions, skills and config.
func (c *Client) GetAgentDetail(ctx context.Context, id string) (Agent, error) {
	var a Agent
	if err := c.GetJSON(ctx, "/api/agents/"+url.PathEscape(id), &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

// UpdateAgent PUTs a partial agent (upstream UpdateAgentRequest).
// custom_env is intentionally absent: env flows through UpdateAgentEnv.

type AgentEnv struct {
	AgentID   string            `json:"agent_id"`
	CustomEnv map[string]string `json:"custom_env"`
}

// GetAgentEnv reads the agent's plaintext custom_env (owner/admin only upstream).
func (c *Client) GetAgentEnv(ctx context.Context, id string) (AgentEnv, error) {
	var e AgentEnv
	if err := c.GetJSON(ctx, "/api/agents/"+url.PathEscape(id)+"/env", &e); err != nil {
		return AgentEnv{}, err
	}
	if e.CustomEnv == nil {
		e.CustomEnv = map[string]string{}
	}
	return e, nil
}

// UpdateAgentEnv replaces custom_env wholesale; "****" values are
// preserved server-side (upstream UpdateAgentEnvRequest).
func (c *Client) UpdateAgentEnv(ctx context.Context, id string, env map[string]string) (AgentEnv, error) {
	var e AgentEnv
	if err := c.PutJSON(ctx, "/api/agents/"+url.PathEscape(id)+"/env", map[string]any{"custom_env": env}, &e); err != nil {
		return AgentEnv{}, err
	}
	if e.CustomEnv == nil {
		e.CustomEnv = map[string]string{}
	}
	return e, nil
}

// ListAgentSkills fetches the agent's bound skills with enabled flags.
func (c *Client) ListAgentSkills(ctx context.Context, agentID string) ([]AgentSkillSummary, error) {
	var skills []AgentSkillSummary
	if err := c.GetListJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/skills", "skills", &skills); err != nil {
		return nil, err
	}
	if skills == nil {
		skills = []AgentSkillSummary{}
	}
	return skills, nil
}

// ListSkills fetches the workspace skill catalog (for adding skills).
func (c *Client) ListSkills(ctx context.Context) ([]AgentSkillSummary, error) {
	if c.WorkspaceID == "" {
		return []AgentSkillSummary{}, nil // workspace resolves from the header (PRIV-350)
	}
	var skills []AgentSkillSummary
	if err := c.GetListJSON(ctx, "/api/skills", "skills", &skills); err != nil {
		return nil, err
	}
	if skills == nil {
		skills = []AgentSkillSummary{}
	}
	return skills, nil
}

// SetAgentSkills replaces the agent's skill set wholesale (PUT).
func (c *Client) SetAgentSkills(ctx context.Context, agentID string, skillIDs []string) error {
	return c.PutJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/skills", map[string]any{"skill_ids": skillIDs}, nil)
}

// AddAgentSkills incrementally attaches skills (POST .../skills/add).
func (c *Client) AddAgentSkills(ctx context.Context, agentID string, skillIDs []string) error {
	return c.PostJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/skills/add", map[string]any{"skill_ids": skillIDs}, nil)
}

// SetAgentSkillEnabled toggles one bound skill.
func (c *Client) SetAgentSkillEnabled(ctx context.Context, agentID, skillID string, enabled bool) error {
	return c.PutJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/skills/"+url.PathEscape(skillID)+"/enabled", map[string]any{"enabled": enabled}, nil)
}

// RemoveAgentSkill detaches one skill.
func (c *Client) RemoveAgentSkill(ctx context.Context, agentID, skillID string) error {
	return c.DeleteJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/skills/"+url.PathEscape(skillID), nil)
}

// ListAgentApps fetches the agent's Composio app mounts.
func (c *Client) ListAgentApps(ctx context.Context, agentID string) ([]AgentApp, error) {
	var env struct {
		Apps []AgentApp `json:"apps"`
	}
	if err := c.GetJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/apps", &env); err != nil {
		return nil, err
	}
	if env.Apps == nil {
		env.Apps = []AgentApp{}
	}
	return env.Apps, nil
}

// UpdateAgentApps replaces the agent's app mounts wholesale (PUT).
func (c *Client) UpdateAgentApps(ctx context.Context, agentID string, apps []AgentApp) ([]AgentApp, error) {
	var env struct {
		Apps []AgentApp `json:"apps"`
	}
	if err := c.PutJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/apps", map[string]any{"apps": apps}, &env); err != nil {
		return nil, err
	}
	if env.Apps == nil {
		env.Apps = []AgentApp{}
	}
	return env.Apps, nil
}

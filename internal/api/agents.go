package api

import (
	"context"
	"encoding/json"

	"net/url"
)

// Agent detail fields (PRIV-226, rows 51/53/54/55). Populated only by
// GetAgentDetail (GET /api/agents/{id}); list rows omit instructions,
// skills and the config blobs (upstream AgentDetail, packages/core/types/agent.ts).
// Extended on the existing Agent struct so wsAgent stays one type.

// AgentSkillSummary is one entry of AgentDetail.skills /
// GET /api/agents/{id}/skills (SkillSummary + enabled).
type AgentSkillSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
	Restricted  bool   `json:"restricted"`
}

// IsEnabled treats a missing enabled flag as enabled (upstream contract).
func (s AgentSkillSummary) IsEnabled() bool { return s.Enabled == nil || *s.Enabled }

type AgentApp struct {
	AgentID      string `json:"agent_id"`
	ToolkitSlug  string `json:"toolkit_slug"`
	AccountScope string `json:"account_scope"` // team | personal
	Level        string `json:"level"`         // read | confirm_writes | write
}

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
type UpdateAgentRequest struct {
	Name          *string         `json:"name,omitempty"`
	Description   *string         `json:"description,omitempty"`
	Instructions  *string         `json:"instructions,omitempty"`
	Model         *string         `json:"model,omitempty"`
	RuntimeID     *string         `json:"runtime_id,omitempty"`
	RuntimeConfig json.RawMessage `json:"runtime_config,omitempty"`
	CustomArgs    []string        `json:"custom_args,omitempty"`
	MCPConfig     json.RawMessage `json:"mcp_config,omitempty"`
}

func (c *Client) UpdateAgent(ctx context.Context, id string, req UpdateAgentRequest) (Agent, error) {
	var a Agent
	if err := c.PutJSON(ctx, "/api/agents/"+url.PathEscape(id), req, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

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

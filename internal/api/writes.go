package api

import (
	"context"
	"net/url"
)

// Writes for agents, squads, autopilots (upstream handler request shapes).
// Agent create requires a runtime_id; squad create requires leader_id.

func (c *Client) CreateAgent(ctx context.Context, name, runtimeID string) (Agent, error) {
	var a Agent
	body := map[string]any{"name": name, "runtime_id": runtimeID}
	if err := c.PostJSON(ctx, "/api/agents", body, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

func (c *Client) UpdateAgent(ctx context.Context, id, name string) (Agent, error) {
	var a Agent
	if err := c.PutJSON(ctx, "/api/agents/"+url.PathEscape(id), map[string]any{"name": name}, &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

func (c *Client) DeleteAgent(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/agents/"+url.PathEscape(id), nil)
}

func (c *Client) CreateSquad(ctx context.Context, name, leaderID string) (Squad, error) {
	var s Squad
	if err := c.PostJSON(ctx, "/api/squads", map[string]any{"name": name, "leader_id": leaderID}, &s); err != nil {
		return Squad{}, err
	}
	return s, nil
}

func (c *Client) UpdateSquad(ctx context.Context, id, name string) (Squad, error) {
	var s Squad
	if err := c.PutJSON(ctx, "/api/squads/"+url.PathEscape(id), map[string]any{"name": name}, &s); err != nil {
		return Squad{}, err
	}
	return s, nil
}

func (c *Client) DeleteSquad(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/squads/"+url.PathEscape(id), nil)
}

func (c *Client) CreateAutopilot(ctx context.Context, title, assigneeID string) (Autopilot, error) {
	var a Autopilot
	if err := c.PostJSON(ctx, "/api/autopilots", map[string]any{"title": title, "assignee_id": assigneeID, "assignee_type": "agent", "execution_mode": "manual"}, &a); err != nil {
		return Autopilot{}, err
	}
	return a, nil
}

func (c *Client) UpdateAutopilot(ctx context.Context, id, title string) (Autopilot, error) {
	var a Autopilot
	if err := c.PatchJSON(ctx, "/api/autopilots/"+url.PathEscape(id), map[string]any{"title": title}, &a); err != nil {
		return Autopilot{}, err
	}
	return a, nil
}

func (c *Client) DeleteAutopilot(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/autopilots/"+url.PathEscape(id), nil)
}

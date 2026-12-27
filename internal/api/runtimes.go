package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// Runtime mirrors upstream AgentRuntimeSchema (packages/core/runtimes/schema.ts).
type Runtime struct {
	ID                string          `json:"id"`
	WorkspaceID       string          `json:"workspace_id"`
	DaemonID          *string         `json:"daemon_id"`
	Name              string          `json:"name"`
	CustomName        *string         `json:"custom_name"`
	RuntimeMode       string          `json:"runtime_mode"`
	Provider          string          `json:"provider"`
	LaunchHeader      string          `json:"launch_header"`
	Status            string          `json:"status"`
	DeviceInfo        string          `json:"device_info"`
	Metadata          json.RawMessage `json:"metadata"`
	OwnerID           *string         `json:"owner_id"`
	Visibility        string          `json:"visibility"`
	SharedWith        []string        `json:"shared_with"`
	ProfileID         *string         `json:"profile_id"`
	MaxConcurrentTask *int            `json:"max_concurrent_tasks"`
	LastSeenAt        *string         `json:"last_seen_at"`
	CreatedAt         string          `json:"created_at"`
	UpdatedAt         string          `json:"updated_at"`
}

// DisplayName prefers custom_name, falling back to name (upstream).
func (r Runtime) DisplayName() string {
	if r.CustomName != nil && *r.CustomName != "" {
		return *r.CustomName
	}
	if r.Name != "" {
		return r.Name
	}
	return r.ID
}

func (r Runtime) Online() bool { return r.Status == "online" }

// RuntimeVisibilities are the upstream updateRuntime visibility values.
var RuntimeVisibilities = []string{"private", "public"}

// UpdateRuntimeRequest mirrors upstream updateRuntime patch. Nil fields are
// omitted; ClearMaxConcurrent sends an explicit null (removes the cap).
type UpdateRuntimeRequest struct {
	Visibility         *string   `json:"-"`
	SharedWith         *[]string `json:"-"`
	CustomName         *string   `json:"-"`
	ApplyToMachine     *bool     `json:"-"`
	MaxConcurrentTask  *int      `json:"-"`
	ClearMaxConcurrent bool      `json:"-"`
}

func (req UpdateRuntimeRequest) toMap() map[string]any {
	m := map[string]any{}
	if req.Visibility != nil {
		m["visibility"] = *req.Visibility
	}
	if req.SharedWith != nil {
		m["shared_with"] = *req.SharedWith
	}
	if req.CustomName != nil {
		m["custom_name"] = *req.CustomName
	}
	if req.ApplyToMachine != nil {
		m["apply_to_machine"] = *req.ApplyToMachine
	}
	if req.ClearMaxConcurrent {
		m["max_concurrent_tasks"] = nil
	} else if req.MaxConcurrentTask != nil {
		m["max_concurrent_tasks"] = *req.MaxConcurrentTask
	}
	return m
}

// DeleteRuntimeResult mirrors the unbind-agents-and-delete response.
type DeleteRuntimeResult struct {
	Status           string `json:"status"`
	AgentsUnbound    int    `json:"agents_unbound"`
	AgentsArchived   int    `json:"agents_archived"`
	TasksCancelled   int    `json:"tasks_cancelled"`
	AutopilotsPaused int    `json:"autopilots_paused"`
}

// RuntimeUsage is one (date, provider, model) bucket of
// GET /api/runtimes/{id}/usage (upstream RuntimeUsage).
type RuntimeUsage struct {
	RuntimeID        string `json:"runtime_id"`
	AgentID          string `json:"agent_id"`
	Date             string `json:"date"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	InputTokens      int    `json:"input_tokens"`
	OutputTokens     int    `json:"output_tokens"`
	CacheReadTokens  int    `json:"cache_read_tokens"`
	CacheWriteTokens int    `json:"cache_write_tokens"`
	CostUSDTicks     *int   `json:"cost_usd_ticks"`
	TaskCount        int    `json:"task_count"`
}

// RuntimeRateLimitWindow is one plan window of GET .../rate-limits.
type RuntimeRateLimitWindow struct {
	Kind          string   `json:"kind"`
	Label         *string  `json:"label"`
	UsedPercent   *float64 `json:"used_percent"`
	WindowMinutes int      `json:"window_minutes"`
	ResetsAt      *string  `json:"resets_at"`
	Status        string   `json:"status"`
}

// RuntimeRateLimits is the rate_limits payload (null when unreported).
type RuntimeRateLimits struct {
	PlanType   string                   `json:"plan_type"`
	Status     string                   `json:"status"`
	Windows    []RuntimeRateLimitWindow `json:"windows"`
	ObservedAt string                   `json:"observed_at"`
}

// ListRuntimes fetches runtimes (upstream listRuntimes).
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

// GetRuntime returns one runtime. Upstream has no GET /api/runtimes/{id}
// (detail pages resolve from listRuntimes), so find it in the list.
func (c *Client) GetRuntime(ctx context.Context, id string) (Runtime, error) {
	all, err := c.ListRuntimes(ctx)
	if err != nil {
		return Runtime{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return Runtime{}, fmt.Errorf("runtime %q not found", id)
}

// UpdateRuntime patches a runtime (upstream updateRuntime, PATCH).
func (c *Client) UpdateRuntime(ctx context.Context, id string, req UpdateRuntimeRequest) (Runtime, error) {
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/runtimes/"+url.PathEscape(id), req.toMap(), &raw); err != nil {
		return Runtime{}, err
	}
	return decodeRuntime(raw)
}

// DeleteRuntime strictly deletes a runtime (upstream deleteRuntime). A 409
// with code runtime_has_active_agents means active agents are bound;
// parse ActiveAgentsConflict for the ids.
func (c *Client) DeleteRuntime(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/runtimes/"+url.PathEscape(id), nil)
}

// UnbindAgentsAndDeleteRuntime deletes, unbinding the confirmed active
// agents first (upstream unbindAgentsAndDeleteRuntime).
func (c *Client) UnbindAgentsAndDeleteRuntime(ctx context.Context, id string, expectedActiveAgentIDs []string) (DeleteRuntimeResult, error) {
	var res DeleteRuntimeResult
	if err := c.PostJSON(ctx, "/api/runtimes/"+url.PathEscape(id)+"/unbind-agents-and-delete",
		map[string]any{"expected_active_agent_ids": expectedActiveAgentIDs}, &res); err != nil {
		return DeleteRuntimeResult{}, err
	}
	return res, nil
}

// GetRuntimeUsage fetches daily usage buckets (upstream getRuntimeUsage).
func (c *Client) GetRuntimeUsage(ctx context.Context, id string, days int) ([]RuntimeUsage, error) {
	if days <= 0 {
		days = 30
	}
	var usage []RuntimeUsage
	if err := c.GetListJSON(ctx, "/api/runtimes/"+url.PathEscape(id)+"/usage?days="+strconv.Itoa(days), "usage", &usage); err != nil {
		return nil, err
	}
	if usage == nil {
		usage = []RuntimeUsage{}
	}
	return usage, nil
}

// GetRuntimeUsageByAgent fetches per-agent usage (upstream getRuntimeUsageByAgent).
func (c *Client) GetRuntimeUsageByAgent(ctx context.Context, id string, days int) ([]RuntimeUsage, error) {
	if days <= 0 {
		days = 30
	}
	var usage []RuntimeUsage
	if err := c.GetListJSON(ctx, "/api/runtimes/"+url.PathEscape(id)+"/usage/by-agent?days="+strconv.Itoa(days), "usage", &usage); err != nil {
		return nil, err
	}
	if usage == nil {
		usage = []RuntimeUsage{}
	}
	return usage, nil
}

// GetRuntimeRateLimits fetches plan rate limits (upstream getRuntimeRateLimits).
func (c *Client) GetRuntimeRateLimits(ctx context.Context, id string) (*RuntimeRateLimits, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/runtimes/"+url.PathEscape(id)+"/rate-limits", &raw); err != nil {
		return nil, err
	}
	var env struct {
		RateLimits *RuntimeRateLimits `json:"rate_limits"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(raw), &env); err != nil {
		return nil, fmt.Errorf("decode rate-limits response: %w", err)
	}
	return env.RateLimits, nil
}

// ActiveAgentsConflict parses a structured 409 body
// ({code, active_agents:[{id,name,...}]}) from a DeleteRuntime or
// UnbindAgentsAndDeleteRuntime error.
func ActiveAgentsConflict(err error) (code string, ids []string, names []string, ok bool) {
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != 409 {
		return "", nil, nil, false
	}
	var body struct {
		Code         string `json:"code"`
		ActiveAgents []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"active_agents"`
	}
	if json.Unmarshal([]byte(ae.Body), &body) != nil ||
		(body.Code != "runtime_has_active_agents" && body.Code != "runtime_delete_plan_changed") {
		return "", nil, nil, false
	}
	for _, a := range body.ActiveAgents {
		ids = append(ids, a.ID)
		names = append(names, a.Name)
	}
	return body.Code, ids, names, true
}

func decodeRuntime(raw json.RawMessage) (Runtime, error) {
	var r Runtime
	if err := json.Unmarshal(bytes.TrimSpace(raw), &r); err != nil {
		return Runtime{}, fmt.Errorf("decode runtime response: %w", err)
	}
	return r, nil
}

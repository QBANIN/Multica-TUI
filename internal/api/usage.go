package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Dashboard usage types mirror upstream packages/core/api/schemas.ts
// (DashboardUsage*Schema, StorageUsageSchema, AppCallUsageSchema).
// Only fields the TUI renders are decoded.

type UsageDaily struct {
	Date             string   `json:"date"`
	Provider         string   `json:"provider"`
	Model            string   `json:"model"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	CostUSDTicks     *float64 `json:"cost_usd_ticks"`
	TaskCount        int64    `json:"task_count"`
}

type UsageByAgent struct {
	AgentID          string   `json:"agent_id"`
	Provider         string   `json:"provider"`
	Model            string   `json:"model"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	CostUSDTicks     *float64 `json:"cost_usd_ticks"`
	TaskCount        int64    `json:"task_count"`
}

type UsageBySquad struct {
	UsageByAgent
	SquadID string `json:"squad_id"`
}

type StorageUsage struct {
	Action     string `json:"action"`
	UsedBytes  *int64 `json:"used_bytes"`
	LimitBytes *int64 `json:"limit_bytes"`
	Reached    *bool  `json:"reached"`
}

type AppCallMember struct {
	UserID *string `json:"user_id"`
	Calls  int64   `json:"calls"`
}

type AppCallUsage struct {
	Action  string          `json:"action"`
	Used    *int64          `json:"used"`
	Limit   *int64          `json:"limit"`
	Reached *bool           `json:"reached"`
	ResetAt *string         `json:"reset_at"`
	Members []AppCallMember `json:"members"`
}

func dashboardDaysQuery(days int) string {
	if days <= 0 {
		days = 30
	}
	return "?days=" + strconv.Itoa(days)
}

func (c *Client) UsageDaily(ctx context.Context, days int) ([]UsageDaily, error) {
	var out []UsageDaily
	if err := c.GetJSON(ctx, "/api/dashboard/usage/daily"+dashboardDaysQuery(days), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []UsageDaily{}
	}
	return out, nil
}

func (c *Client) UsageByAgent(ctx context.Context, days int) ([]UsageByAgent, error) {
	var out []UsageByAgent
	if err := c.GetJSON(ctx, "/api/dashboard/usage/by-agent"+dashboardDaysQuery(days), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []UsageByAgent{}
	}
	return out, nil
}

func (c *Client) UsageBySquad(ctx context.Context, days int) ([]UsageBySquad, error) {
	var out []UsageBySquad
	if err := c.GetJSON(ctx, "/api/dashboard/usage/by-squad"+dashboardDaysQuery(days), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []UsageBySquad{}
	}
	return out, nil
}

func (c *Client) StorageUsage(ctx context.Context) (StorageUsage, error) {
	var out StorageUsage
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(c.WorkspaceID)+"/storage-usage", &out); err != nil {
		return StorageUsage{}, err
	}
	return out, nil
}

func (c *Client) AppCallUsage(ctx context.Context) (AppCallUsage, error) {
	var out AppCallUsage
	if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(c.WorkspaceID)+"/app-call-usage", &out); err != nil {
		return AppCallUsage{}, err
	}
	return out, nil
}

// UsageAll fetches every dashboard-usage endpoint in one call, stopping
// at the first error (the screen shows it and retries with r).
func (c *Client) UsageAll(ctx context.Context, days int) (daily []UsageDaily, byAgent []UsageByAgent, bySquad []UsageBySquad, storage StorageUsage, appCalls AppCallUsage, err error) {
	if daily, err = c.UsageDaily(ctx, days); err != nil {
		return nil, nil, nil, StorageUsage{}, AppCallUsage{}, fmt.Errorf("usage daily: %w", err)
	}
	if byAgent, err = c.UsageByAgent(ctx, days); err != nil {
		return nil, nil, nil, StorageUsage{}, AppCallUsage{}, fmt.Errorf("usage by agent: %w", err)
	}
	if bySquad, err = c.UsageBySquad(ctx, days); err != nil {
		return nil, nil, nil, StorageUsage{}, AppCallUsage{}, fmt.Errorf("usage by squad: %w", err)
	}
	if storage, err = c.StorageUsage(ctx); err != nil {
		return nil, nil, nil, StorageUsage{}, AppCallUsage{}, fmt.Errorf("storage usage: %w", err)
	}
	if appCalls, err = c.AppCallUsage(ctx); err != nil {
		return nil, nil, nil, StorageUsage{}, AppCallUsage{}, fmt.Errorf("app call usage: %w", err)
	}
	return daily, byAgent, bySquad, storage, appCalls, nil
}

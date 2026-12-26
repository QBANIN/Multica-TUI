package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// IssueWakeup is one wakeup rule for an issue (upstream IssueWakeup).
type IssueWakeup struct {
	ID              string   `json:"id"`
	IssueID         string   `json:"issue_id"`
	AgentID         string   `json:"agent_id"`
	AgentName       string   `json:"agent_name"`
	Instruction     string   `json:"instruction"`
	Kind            string   `json:"kind"` // event, at, every, cron
	Mode            string   `json:"mode"` // once, continuous
	EventTypes      []string `json:"event_types"`
	IntervalSeconds *int     `json:"interval_seconds"`
	CronExpression  *string  `json:"cron_expression"`
	Timezone        string   `json:"timezone"`
	NextFireAt      *string  `json:"next_fire_at"`
	Enabled         bool     `json:"enabled"`
	Revision        *int     `json:"revision"`
	LastTaskID      *string  `json:"last_task_id"`
	LastError       *string  `json:"last_error"`
	CreatedAt       *string  `json:"created_at"`
}

func (w IssueWakeup) revision() int {
	if w.Revision == nil {
		return 0
	}
	return *w.Revision
}

// SystemWakeup is the platform child_done rule (upstream SystemWakeup).
type SystemWakeup struct {
	ID          string `json:"id"`
	Revision    int    `json:"revision"`
	Rule        string `json:"rule"` // child_done
	Enabled     bool   `json:"enabled"`
	Instruction string `json:"instruction"`
	Timing      string `json:"timing"` // closed, delivered
	Total       int    `json:"total"`
	Remaining   int    `json:"remaining"`
}

// IssueWakeupInput is POST /api/issues/{id}/wakeups (upstream
// IssueWakeupInput). Value carries the kind-specific trigger:
// interval seconds for "every", RFC3339 for "at", cron expr for
// "cron", comma-separated event types for "event".
type IssueWakeupInput struct {
	AgentID         string   `json:"agent_id"`
	Instruction     string   `json:"instruction"`
	Kind            string   `json:"kind"`
	EventTypes      []string `json:"event_types,omitempty"`
	IntervalSeconds *int     `json:"interval_seconds,omitempty"`
	CronExpression  *string  `json:"cron_expression,omitempty"`
	At              *string  `json:"at,omitempty"`
	Timezone        string   `json:"timezone,omitempty"`
}

// SystemWakeupInput is PUT .../system-wakeups/{rule}.
type SystemWakeupInput struct {
	Enabled     *bool   `json:"enabled,omitempty"`
	Instruction *string `json:"instruction,omitempty"`
	Timing      *string `json:"timing,omitempty"`
}

func decodeWakeupArray(raw json.RawMessage, out any, what string) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if err := json.Unmarshal(trimmed, out); err != nil {
		return fmt.Errorf("decode %s response: %w", what, err)
	}
	return nil
}

// ListIssueWakeups fetches GET /api/issues/{id}/wakeups.
func (c *Client) ListIssueWakeups(ctx context.Context, issueID string) ([]IssueWakeup, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/wakeups", &raw); err != nil {
		return nil, err
	}
	var ws []IssueWakeup
	if err := decodeWakeupArray(raw, &ws, "wakeups"); err != nil {
		return nil, err
	}
	if ws == nil {
		return []IssueWakeup{}, nil
	}
	return ws, nil
}

// ListIssueSystemWakeups fetches GET /api/issues/{id}/system-wakeups.
func (c *Client) ListIssueSystemWakeups(ctx context.Context, issueID string) ([]SystemWakeup, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/system-wakeups", &raw); err != nil {
		return nil, err
	}
	var ws []SystemWakeup
	if err := decodeWakeupArray(raw, &ws, "system wakeups"); err != nil {
		return nil, err
	}
	if ws == nil {
		return []SystemWakeup{}, nil
	}
	return ws, nil
}

// CreateIssueWakeup posts POST /api/issues/{id}/wakeups.
func (c *Client) CreateIssueWakeup(ctx context.Context, issueID string, in IssueWakeupInput) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/wakeups", in, nil)
}

// EnableIssueWakeup posts .../wakeups/{id}/enable with revision.
func (c *Client) EnableIssueWakeup(ctx context.Context, issueID, wakeupID string, revision int) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/wakeups/" + url.PathEscape(wakeupID) + "/enable"
	return c.PostJSON(ctx, p, map[string]any{"revision": revision}, nil)
}

// DisableIssueWakeup posts .../wakeups/{id}/disable.
func (c *Client) DisableIssueWakeup(ctx context.Context, issueID, wakeupID string) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/wakeups/" + url.PathEscape(wakeupID) + "/disable"
	return c.PostJSON(ctx, p, map[string]any{}, nil)
}

// RestoreIssueWakeup posts .../wakeups/{id}/restore with revision.
func (c *Client) RestoreIssueWakeup(ctx context.Context, issueID, wakeupID string, revision int) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/wakeups/" + url.PathEscape(wakeupID) + "/restore"
	return c.PostJSON(ctx, p, map[string]any{"revision": revision}, nil)
}

// TriggerIssueWakeup posts .../wakeups/{id}/trigger.
func (c *Client) TriggerIssueWakeup(ctx context.Context, issueID, wakeupID string) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/wakeups/" + url.PathEscape(wakeupID) + "/trigger"
	return c.PostJSON(ctx, p, map[string]any{}, nil)
}

// DeleteIssueWakeup deletes .../wakeups/{id}.
func (c *Client) DeleteIssueWakeup(ctx context.Context, issueID, wakeupID string) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/wakeups/" + url.PathEscape(wakeupID)
	return c.DeleteJSON(ctx, p, nil)
}

// EditIssueWakeupInstruction patches .../wakeups/{id}/instruction.
func (c *Client) EditIssueWakeupInstruction(ctx context.Context, issueID, wakeupID, instruction, expected string, revision int) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/wakeups/" + url.PathEscape(wakeupID) + "/instruction"
	return c.PatchJSON(ctx, p, map[string]any{
		"instruction": instruction, "expected_instruction": expected, "revision": revision,
	}, nil)
}

// UpdateIssueSystemWakeup PUTs .../system-wakeups/{rule}.
func (c *Client) UpdateIssueSystemWakeup(ctx context.Context, issueID, rule string, in SystemWakeupInput) error {
	p := "/api/issues/" + url.PathEscape(issueID) + "/system-wakeups/" + url.PathEscape(rule)
	return c.PutJSON(ctx, p, in, nil)
}

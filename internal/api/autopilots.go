package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Autopilot mirrors upstream Autopilot (packages/core/types/autopilot.ts).
// List-only derived fields (trigger_kinds, next_run_at, schedules) are
// absent on detail/create/update responses; decode tolerates that.
type Autopilot struct {
	ID                 string              `json:"id"`
	WorkspaceID        string              `json:"workspace_id"`
	Title              string              `json:"title"`
	Description        *string             `json:"description"`
	ProjectID          *string             `json:"project_id"`
	AssigneeType       string              `json:"assignee_type"`
	AssigneeID         string              `json:"assignee_id"`
	Status             string              `json:"status"`
	PauseReason        *string             `json:"pause_reason"`
	ExecutionMode      string              `json:"execution_mode"`
	IssueTitleTemplate *string             `json:"issue_title_template"`
	CreatedByType      string              `json:"created_by_type"`
	CreatedByID        string              `json:"created_by_id"`
	LastRunAt          *string             `json:"last_run_at"`
	CreatedAt          string              `json:"created_at"`
	UpdatedAt          string              `json:"updated_at"`
	TriggerKinds       []string            `json:"trigger_kinds"`
	NextRunAt          *string             `json:"next_run_at"`
	LastRunStatus      *string             `json:"last_run_status"`
	Schedules          []AutopilotSchedule `json:"schedules"`
	CanWrite           *bool               `json:"can_write"`
}

type AutopilotSchedule struct {
	CronExpression string `json:"cron_expression"`
	Timezone       string `json:"timezone"`
}

// AutopilotTrigger mirrors upstream AutopilotTrigger.
type AutopilotTrigger struct {
	ID             string  `json:"id"`
	AutopilotID    string  `json:"autopilot_id"`
	Kind           string  `json:"kind"`
	Enabled        bool    `json:"enabled"`
	CronExpression *string `json:"cron_expression"`
	Timezone       *string `json:"timezone"`
	NextRunAt      *string `json:"next_run_at"`
	WebhookToken   *string `json:"webhook_token"`
	WebhookPath    *string `json:"webhook_path"`
	WebhookURL     *string `json:"webhook_url"`
	Label          *string `json:"label"`
	LastFiredAt    *string `json:"last_fired_at"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

// AutopilotRun mirrors upstream AutopilotRun.
type AutopilotRun struct {
	ID            string  `json:"id"`
	AutopilotID   string  `json:"autopilot_id"`
	TriggerID     *string `json:"trigger_id"`
	Source        string  `json:"source"`
	Status        string  `json:"status"`
	IssueID       *string `json:"issue_id"`
	TaskID        *string `json:"task_id"`
	TriggeredAt   string  `json:"triggered_at"`
	CompletedAt   *string `json:"completed_at"`
	FailureReason *string `json:"failure_reason"`
	ReasonCode    string  `json:"reason_code"`
	CreatedAt     string  `json:"created_at"`
}

// WorkspaceSystemWakeup mirrors upstream WorkspaceSystemWakeup
// (GET /api/system-wakeups; only rule "child_done" exists).
type WorkspaceSystemWakeup struct {
	Rule               string  `json:"rule"`
	Enabled            bool    `json:"enabled"`
	Timing             *string `json:"timing"`
	Instruction        string  `json:"instruction"`
	BuiltinInstruction string  `json:"builtin_instruction"`
	Customized         int     `json:"customized"`
}

// AutopilotStatuses / AutopilotExecutionModes are the upstream enums.
var AutopilotStatuses = []string{"active", "paused", "archived"}
var AutopilotExecutionModes = []string{"create_issue", "run_only"}

// CreateAutopilotRequest mirrors upstream CreateAutopilotRequest.
type CreateAutopilotRequest struct {
	Title              string  `json:"title"`
	Description        string  `json:"description,omitempty"`
	ProjectID          *string `json:"project_id,omitempty"`
	AssigneeType       string  `json:"assignee_type,omitempty"`
	AssigneeID         string  `json:"assignee_id"`
	ExecutionMode      string  `json:"execution_mode"`
	IssueTitleTemplate string  `json:"issue_title_template,omitempty"`
}

// UpdateAutopilotRequest mirrors upstream UpdateAutopilotRequest; nil
// fields are omitted so unset fields stay untouched upstream.
type UpdateAutopilotRequest struct {
	Title              *string `json:"title,omitempty"`
	Description        *string `json:"description,omitempty"`
	ProjectID          *string `json:"project_id,omitempty"`
	AssigneeType       *string `json:"assignee_type,omitempty"`
	AssigneeID         *string `json:"assignee_id,omitempty"`
	Status             *string `json:"status,omitempty"`
	ExecutionMode      *string `json:"execution_mode,omitempty"`
	IssueTitleTemplate *string `json:"issue_title_template,omitempty"`
}

// CreateAutopilotTriggerRequest mirrors upstream CreateAutopilotTriggerRequest.
type CreateAutopilotTriggerRequest struct {
	Kind           string `json:"kind"`
	CronExpression string `json:"cron_expression,omitempty"`
	Timezone       string `json:"timezone,omitempty"`
	Label          string `json:"label,omitempty"`
}

// ListAutopilots fetches autopilots (upstream listAutopilots). Empty
// status omits the filter.
func (c *Client) ListAutopilots(ctx context.Context, status string) ([]Autopilot, error) {
	path := "/api/autopilots"
	if status != "" {
		path += "?status=" + url.QueryEscape(status)
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	return decodeAutopilotList(raw)
}

// GetAutopilot fetches one autopilot with its triggers (upstream getAutopilot).
func (c *Client) GetAutopilot(ctx context.Context, id string) (Autopilot, []AutopilotTrigger, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/autopilots/"+url.PathEscape(id), &raw); err != nil {
		return Autopilot{}, nil, err
	}
	var env struct {
		Autopilot *Autopilot         `json:"autopilot"`
		Triggers  []AutopilotTrigger `json:"triggers"`
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Autopilot != nil {
			if env.Triggers == nil {
				env.Triggers = []AutopilotTrigger{}
			}
			return *env.Autopilot, env.Triggers, nil
		}
	}
	var a Autopilot
	if err := json.Unmarshal(raw, &a); err != nil {
		return Autopilot{}, nil, fmt.Errorf("decode autopilot response: %w", err)
	}
	return a, []AutopilotTrigger{}, nil
}

// CreateAutopilot creates an autopilot (upstream createAutopilot).
func (c *Client) CreateAutopilot(ctx context.Context, req CreateAutopilotRequest) (Autopilot, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/autopilots", req, &raw); err != nil {
		return Autopilot{}, err
	}
	return decodeAutopilot(raw)
}

// UpdateAutopilot updates an autopilot (upstream updateAutopilot, PATCH).
func (c *Client) UpdateAutopilot(ctx context.Context, id string, req UpdateAutopilotRequest) (Autopilot, error) {
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/autopilots/"+url.PathEscape(id), req, &raw); err != nil {
		return Autopilot{}, err
	}
	return decodeAutopilot(raw)
}

// DeleteAutopilot deletes an autopilot (upstream deleteAutopilot).
func (c *Client) DeleteAutopilot(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/autopilots/"+url.PathEscape(id), nil)
}

// CreateAutopilotTrigger creates a trigger (upstream createAutopilotTrigger).
func (c *Client) CreateAutopilotTrigger(ctx context.Context, autopilotID string, req CreateAutopilotTriggerRequest) (AutopilotTrigger, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/autopilots/"+url.PathEscape(autopilotID)+"/triggers", req, &raw); err != nil {
		return AutopilotTrigger{}, err
	}
	return decodeTrigger(raw)
}

// DeleteAutopilotTrigger deletes a trigger (upstream deleteAutopilotTrigger).
func (c *Client) DeleteAutopilotTrigger(ctx context.Context, autopilotID, triggerID string) error {
	return c.DeleteJSON(ctx, "/api/autopilots/"+url.PathEscape(autopilotID)+"/triggers/"+url.PathEscape(triggerID), nil)
}

// ListAutopilotRuns fetches runs (upstream listAutopilotRuns). limit <= 0
// omits the limit.
func (c *Client) ListAutopilotRuns(ctx context.Context, id string, limit int) ([]AutopilotRun, error) {
	path := "/api/autopilots/" + url.PathEscape(id) + "/runs"
	if limit > 0 {
		path += "?limit=" + fmt.Sprint(limit)
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	var env struct {
		Runs []AutopilotRun `json:"runs"`
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &env); err == nil {
			if env.Runs == nil {
				env.Runs = []AutopilotRun{}
			}
			return env.Runs, nil
		}
	}
	var runs []AutopilotRun
	if err := json.Unmarshal(raw, &runs); err != nil {
		return nil, fmt.Errorf("decode autopilot runs response: %w", err)
	}
	if runs == nil {
		runs = []AutopilotRun{}
	}
	return runs, nil
}

// GetAutopilotRun fetches one run (upstream getAutopilotRun).
func (c *Client) GetAutopilotRun(ctx context.Context, autopilotID, runID string) (AutopilotRun, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/autopilots/"+url.PathEscape(autopilotID)+"/runs/"+url.PathEscape(runID), &raw); err != nil {
		return AutopilotRun{}, err
	}
	return decodeRun(raw)
}

// TriggerAutopilot runs the autopilot now (upstream triggerAutopilot).
func (c *Client) TriggerAutopilot(ctx context.Context, id string) (AutopilotRun, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/autopilots/"+url.PathEscape(id)+"/trigger", nil, &raw); err != nil {
		return AutopilotRun{}, err
	}
	return decodeRun(raw)
}

// ListWorkspaceSystemWakeups fetches workspace system wakeups
// (upstream listWorkspaceSystemWakeups).
func (c *Client) ListWorkspaceSystemWakeups(ctx context.Context) ([]WorkspaceSystemWakeup, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/system-wakeups", &raw); err != nil {
		return nil, err
	}
	var ws []WorkspaceSystemWakeup
	if err := json.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("decode system wakeups response: %w", err)
	}
	if ws == nil {
		ws = []WorkspaceSystemWakeup{}
	}
	return ws, nil
}

func decodeAutopilotList(raw json.RawMessage) ([]Autopilot, error) {
	var env struct {
		Autopilots []Autopilot `json:"autopilots"`
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &env); err == nil {
			if env.Autopilots == nil {
				env.Autopilots = []Autopilot{}
			}
			return env.Autopilots, nil
		}
	}
	var list []Autopilot
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("decode autopilot list response: %w", err)
	}
	if list == nil {
		list = []Autopilot{}
	}
	return list, nil
}

func decodeAutopilot(raw json.RawMessage) (Autopilot, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Autopilot *Autopilot `json:"autopilot"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Autopilot != nil {
			return *env.Autopilot, nil
		}
	}
	var a Autopilot
	if err := json.Unmarshal(raw, &a); err != nil {
		return Autopilot{}, fmt.Errorf("decode autopilot response: %w", err)
	}
	return a, nil
}

func decodeTrigger(raw json.RawMessage) (AutopilotTrigger, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Trigger *AutopilotTrigger `json:"trigger"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Trigger != nil {
			return *env.Trigger, nil
		}
	}
	var t AutopilotTrigger
	if err := json.Unmarshal(raw, &t); err != nil {
		return AutopilotTrigger{}, fmt.Errorf("decode trigger response: %w", err)
	}
	return t, nil
}

func decodeRun(raw json.RawMessage) (AutopilotRun, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Run *AutopilotRun `json:"run"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Run != nil {
			return *env.Run, nil
		}
	}
	var r AutopilotRun
	if err := json.Unmarshal(raw, &r); err != nil {
		return AutopilotRun{}, fmt.Errorf("decode autopilot run response: %w", err)
	}
	return r, nil
}

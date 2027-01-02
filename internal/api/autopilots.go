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
	ID                 string                `json:"id"`
	WorkspaceID        string                `json:"workspace_id"`
	Title              string                `json:"title"`
	Description        *string               `json:"description"`
	ProjectID          *string               `json:"project_id"`
	AssigneeType       string                `json:"assignee_type"`
	AssigneeID         string                `json:"assignee_id"`
	Status             string                `json:"status"`
	PauseReason        *string               `json:"pause_reason"`
	ExecutionMode      string                `json:"execution_mode"`
	IssueTitleTemplate *string               `json:"issue_title_template"`
	CreatedByType      string                `json:"created_by_type"`
	CreatedByID        string                `json:"created_by_id"`
	LastRunAt          *string               `json:"last_run_at"`
	CreatedAt          string                `json:"created_at"`
	UpdatedAt          string                `json:"updated_at"`
	TriggerKinds       []string              `json:"trigger_kinds"`
	NextRunAt          *string               `json:"next_run_at"`
	LastRunStatus      *string               `json:"last_run_status"`
	Schedules          []AutopilotSchedule   `json:"schedules"`
	Subscribers        []AutopilotSubscriber `json:"subscribers,omitempty"`
	CanWrite           *bool                 `json:"can_write"`
}

// AutopilotSubscriber mirrors upstream AutopilotSubscriber (detail only;
// the list endpoint returns []). Members-only for now.
type AutopilotSubscriber struct {
	UserType  string `json:"user_type"`
	UserID    string `json:"user_id"`
	CreatedAt string `json:"created_at"`
}

// AutopilotSubscriberInput mirrors upstream AutopilotSubscriberInput.
type AutopilotSubscriberInput struct {
	UserType string `json:"user_type"`
	UserID   string `json:"user_id"`
}

// WebhookDelivery mirrors upstream WebhookDelivery (list shape; detail-only
// raw_body/selected_headers/response_body are omitted).
type WebhookDelivery struct {
	ID                     string  `json:"id"`
	WorkspaceID            string  `json:"workspace_id"`
	AutopilotID            string  `json:"autopilot_id"`
	TriggerID              string  `json:"trigger_id"`
	Provider               string  `json:"provider"`
	Event                  string  `json:"event"`
	DedupeKey              *string `json:"dedupe_key"`
	DedupeSource           *string `json:"dedupe_source"`
	SignatureStatus        string  `json:"signature_status"`
	Status                 string  `json:"status"`
	AttemptCount           int     `json:"attempt_count"`
	DispatchAttempts       int     `json:"dispatch_attempts"`
	AvailableAt            string  `json:"available_at"`
	ContentType            *string `json:"content_type"`
	ResponseStatus         *int    `json:"response_status"`
	AutopilotRunID         *string `json:"autopilot_run_id"`
	ReplayedFromDeliveryID *string `json:"replayed_from_delivery_id"`
	Error                  *string `json:"error"`
	ReasonCode             *string `json:"reason_code"`
	ReplayIdempotencyKey   *string `json:"replay_idempotency_key"`
	ReceivedAt             string  `json:"received_at"`
	LastAttemptAt          string  `json:"last_attempt_at"`
	CreatedAt              string  `json:"created_at"`
}

// AutopilotTemplate mirrors one entry of upstream
// packages/views/autopilots/components/autopilot-templates.ts — a
// client-side catalog (no server endpoint). Applying a template prefills
// the create form and adds its schedule trigger after creation.
type AutopilotTemplate struct {
	ID       string
	Title    string // English title from upstream locales/en/autopilots.json
	Summary  string
	Prompt   string
	Cron     string // schedule trigger cron expression
	Schedule string // human-readable schedule, e.g. "daily 09:00"
}

// AutopilotTemplates returns the upstream template catalog.
func AutopilotTemplates() []AutopilotTemplate {
	return []AutopilotTemplate{
		{
			ID: "daily_news", Title: "Daily news digest",
			Summary: "Search and summarize today's news for the team",
			Prompt:  "1. Search the web for news and announcements published today only (strictly today's date)\n2. Filter for topics relevant to our team and industry\n3. For each item, write a short summary including: title, source, key takeaways\n4. Compile everything into a single digest post\n5. Post the digest as a comment on this issue and @mention all workspace members",
			Cron:    "0 9 * * *", Schedule: "daily 09:00",
		},
		{
			ID: "pr_review", Title: "PR review reminder",
			Summary: "Flag stale pull requests that need review",
			Prompt:  "1. List all open pull requests in the repository\n2. Identify PRs that have been open for more than 24 hours without a review\n3. For each stale PR, note the author, age, and a one-line summary of the change\n4. Post a comment on this issue listing all stale PRs with links\n5. @mention the team to remind them to review",
			Cron:    "0 10 * * 1-5", Schedule: "weekdays 10:00",
		},
		{
			ID: "bug_triage", Title: "Bug triage",
			Summary: "Assess and prioritize new bug reports",
			Prompt:  "1. List all backlog issues that have not been prioritized\n2. For each issue, read the description and any attached logs or screenshots\n3. Assess severity (critical / high / medium / low) based on user impact and scope\n4. Set the priority field on the issue accordingly\n5. Add a comment explaining your assessment and suggested next steps",
			Cron:    "0 9 * * 1-5", Schedule: "weekdays 09:00",
		},
		{
			ID: "weekly_progress", Title: "Weekly progress report",
			Summary: "Compile a weekly summary of team progress",
			Prompt:  "1. Gather all issues completed (status \"done\") in the past 7 days\n2. Gather all issues currently in progress\n3. Identify any blocked issues and their blockers\n4. Calculate key metrics: issues closed, issues opened, net change\n5. Write a structured weekly report with sections: Completed, In Progress, Blocked, Metrics\n6. Post the report as a comment on this issue",
			Cron:    "0 17 * * 1", Schedule: "Mondays 17:00",
		},
		{
			ID: "dependency_audit", Title: "Dependency audit",
			Summary: "Scan for security vulnerabilities and outdated packages",
			Prompt:  "1. Run dependency audit tools on the project (npm audit, go vuln check, etc.)\n2. Identify any packages with known security vulnerabilities\n3. List outdated packages that are more than 2 major versions behind\n4. For each finding, note the severity, affected package, and recommended fix\n5. Post a summary report as a comment with actionable items",
			Cron:    "0 8 * * 1", Schedule: "Mondays 08:00",
		},
		{
			ID: "documentation_check", Title: "Documentation check",
			Summary: "Review recent changes for documentation gaps",
			Prompt:  "1. List all code changes merged in the past 7 days (via git log)\n2. For each significant change, check if related documentation was updated\n3. Identify any new APIs, config options, or features missing documentation\n4. Create a list of documentation gaps with file paths and suggested content\n5. Post the findings as a comment on this issue",
			Cron:    "0 14 * * 1", Schedule: "Mondays 14:00",
		},
	}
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
	Title              string                     `json:"title"`
	Description        string                     `json:"description,omitempty"`
	ProjectID          *string                    `json:"project_id,omitempty"`
	AssigneeType       string                     `json:"assignee_type,omitempty"`
	AssigneeID         string                     `json:"assignee_id"`
	ExecutionMode      string                     `json:"execution_mode"`
	IssueTitleTemplate string                     `json:"issue_title_template,omitempty"`
	Subscribers        []AutopilotSubscriberInput `json:"subscribers,omitempty"`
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
	// When present, fully replaces the autopilot's subscriber template;
	// nil leaves it untouched. Pointer so an explicit empty slice clears.
	Subscribers *[]AutopilotSubscriberInput `json:"subscribers,omitempty"`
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
	if c.WorkspaceID == "" {
		return []Autopilot{}, nil // workspace resolves from the header (PRIV-350)
	}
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

// ListAutopilotDeliveries fetches webhook deliveries for an autopilot
// (upstream listAutopilotDeliveries). limit <= 0 omits the limit.
func (c *Client) ListAutopilotDeliveries(ctx context.Context, id string, limit int) ([]WebhookDelivery, error) {
	path := "/api/autopilots/" + url.PathEscape(id) + "/deliveries"
	if limit > 0 {
		path += "?limit=" + fmt.Sprint(limit)
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	var env struct {
		Deliveries []WebhookDelivery `json:"deliveries"`
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &env); err == nil {
			if env.Deliveries == nil {
				env.Deliveries = []WebhookDelivery{}
			}
			return env.Deliveries, nil
		}
	}
	var deliveries []WebhookDelivery
	if err := json.Unmarshal(raw, &deliveries); err != nil {
		return nil, fmt.Errorf("decode autopilot deliveries response: %w", err)
	}
	if deliveries == nil {
		deliveries = []WebhookDelivery{}
	}
	return deliveries, nil
}

// ListWorkspaceSystemWakeups fetches workspace system wakeups
// (upstream listWorkspaceSystemWakeups).
func (c *Client) ListWorkspaceSystemWakeups(ctx context.Context) ([]WorkspaceSystemWakeup, error) {
	if c.WorkspaceID == "" {
		return []WorkspaceSystemWakeup{}, nil // workspace resolves from the header (PRIV-350)
	}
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

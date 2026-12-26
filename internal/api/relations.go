package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Blocker is one entry of Issue.BlockedBy / Issue.Blocking
// (upstream IssueBlocker). Via distinguishes manual edges from
// stage-derived ones.
type Blocker struct {
	ID         string `json:"id"`
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Via        string `json:"via"`
	Closed     bool   `json:"closed"`
}

// DuplicateOf is the original an issue duplicates (upstream
// IssueDuplicateOf).
type DuplicateOf struct {
	ID         string `json:"id"`
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Status     string `json:"status"`
}

// SetParent sets or clears (nil) the parent issue.
func (c *Client) SetParent(ctx context.Context, id string, parentID *string) (Issue, error) {
	var v any
	if parentID != nil {
		v = *parentID
	}
	return c.UpdateIssueFields(ctx, id, map[string]any{"parent_issue_id": v})
}

// AddBlocker makes this issue wait for target (blocked_by += target).
func (c *Client) AddBlocker(ctx context.Context, id, target string) (Issue, error) {
	return c.UpdateIssueFields(ctx, id, map[string]any{"blocked_by": []string{target}})
}

// RemoveBlocker drops target from this issue's blocked_by.
func (c *Client) RemoveBlocker(ctx context.Context, id, target string) (Issue, error) {
	return c.UpdateIssueFields(ctx, id, map[string]any{"remove_blocked_by": []string{target}})
}

// AddBlocking makes target wait for this issue (writes on target).
func (c *Client) AddBlocking(ctx context.Context, id, target string) (Issue, error) {
	return c.AddBlocker(ctx, target, id)
}

// RemoveBlocking drops this issue from target's blocked_by.
func (c *Client) RemoveBlocking(ctx context.Context, id, target string) (Issue, error) {
	return c.RemoveBlocker(ctx, target, id)
}

// MarkDuplicate marks this issue a duplicate of original.
func (c *Client) MarkDuplicate(ctx context.Context, id, original string) (Issue, error) {
	return c.UpdateIssueFields(ctx, id, map[string]any{"duplicate_of_issue_id": original})
}

// Duplicates is GET /api/issues/{id}/duplicates.
type Duplicates struct {
	DuplicateOf *Issue  `json:"duplicate_of"`
	Duplicates  []Issue `json:"duplicates"`
}

// ListIssueDuplicates fetches the original and the issues
// duplicating this one. Tolerates bare arrays / nulls.
func (c *Client) ListIssueDuplicates(ctx context.Context, id string) (Duplicates, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/duplicates", &raw); err != nil {
		return Duplicates{}, err
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '[' {
		var dup []Issue
		if err := json.Unmarshal(trimmed, &dup); err != nil {
			return Duplicates{}, fmt.Errorf("decode duplicates response: %w", err)
		}
		return Duplicates{Duplicates: dup}, nil
	}
	var d Duplicates
	if err := json.Unmarshal(raw, &d); err != nil {
		return Duplicates{}, fmt.Errorf("decode duplicates response: %w", err)
	}
	if d.Duplicates == nil {
		d.Duplicates = []Issue{}
	}
	return d, nil
}

// ListChildIssues fetches direct sub-issues. Tolerates
// {"issues": [...]} or a bare array.
func (c *Client) ListChildIssues(ctx context.Context, id string) ([]Issue, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/children", &raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []Issue{}, nil
	}
	if trimmed[0] == '[' {
		var issues []Issue
		if err := json.Unmarshal(trimmed, &issues); err != nil {
			return nil, fmt.Errorf("decode children response: %w", err)
		}
		if issues == nil {
			issues = []Issue{}
		}
		return issues, nil
	}
	var env struct {
		Issues []Issue `json:"issues"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, fmt.Errorf("decode children response: %w", err)
	}
	if env.Issues == nil {
		return []Issue{}, nil
	}
	return env.Issues, nil
}

// AgentTask is one run of an agent on an issue (upstream AgentTask).
type AgentTask struct {
	ID          string  `json:"id"`
	AgentID     string  `json:"agent_id"`
	IssueID     string  `json:"issue_id"`
	Status      string  `json:"status"`
	StartedAt   *string `json:"started_at"`
	CreatedAt   string  `json:"created_at"`
	CompletedAt *string `json:"completed_at"`
	Error       *string `json:"error"`
}

// ListIssueTasks fetches GET /api/issues/{id}/task-runs.
func (c *Client) ListIssueTasks(ctx context.Context, issueID string) ([]AgentTask, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/task-runs", &raw); err != nil {
		return nil, err
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '[' {
		var tasks []AgentTask
		if err := json.Unmarshal(trimmed, &tasks); err != nil {
			return nil, fmt.Errorf("decode task-runs response: %w", err)
		}
		if tasks == nil {
			tasks = []AgentTask{}
		}
		return tasks, nil
	}
	var env struct {
		Tasks []AgentTask `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("decode task-runs response: %w", err)
	}
	if env.Tasks == nil {
		return []AgentTask{}, nil
	}
	return env.Tasks, nil
}

// RerunIssue reruns an issue's agent task (upstream rerunIssue).
// Empty taskID reruns without pinning a task.
func (c *Client) RerunIssue(ctx context.Context, issueID, taskID string) (AgentTask, error) {
	body := map[string]any{}
	if taskID != "" {
		body["task_id"] = taskID
	}
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/rerun", body, &raw); err != nil {
		return AgentTask{}, err
	}
	var t AgentTask
	if err := json.Unmarshal(raw, &t); err != nil {
		return AgentTask{}, fmt.Errorf("decode rerun response: %w", err)
	}
	return t, nil
}

// CancelTask cancels one issue task (upstream cancelTask).
func (c *Client) CancelTask(ctx context.Context, issueID, taskID string) (AgentTask, error) {
	var raw json.RawMessage
	path := "/api/issues/" + url.PathEscape(issueID) + "/tasks/" + url.PathEscape(taskID) + "/cancel"
	if err := c.PostJSON(ctx, path, map[string]any{}, &raw); err != nil {
		return AgentTask{}, err
	}
	var t AgentTask
	if err := json.Unmarshal(raw, &t); err != nil {
		return AgentTask{}, fmt.Errorf("decode cancel response: %w", err)
	}
	return t, nil
}

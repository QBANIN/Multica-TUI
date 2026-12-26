package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Issue extras (PRIV-237, matrix rows 31-39, 42): read state,
// subscribe/unsubscribe, reactions, deliverables, saved views,
// workflows/handoff, and table export. Paths mirror
// packages/core/api/client.ts in multica-ai/multica.

type Reaction struct {
	ID        string `json:"id"`
	ActorType string `json:"actor_type"`
	ActorID   string `json:"actor_id"`
	Emoji     string `json:"emoji"`
	CreatedAt string `json:"created_at"`
}

type IssueReaction struct {
	Reaction
	IssueID string `json:"issue_id"`
}

type Subscriber struct {
	IssueID   string `json:"issue_id"`
	UserType  string `json:"user_type"`
	UserID    string `json:"user_id"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
	Delivery  string `json:"delivery"`
}

func (c *Client) MarkIssueRead(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/read", map[string]any{}, nil)
}
func (c *Client) MarkIssueUnread(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/unread", map[string]any{}, nil)
}
func (c *Client) SubscribeToIssue(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/subscribe", map[string]any{}, nil)
}
func (c *Client) UnsubscribeFromIssue(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/unsubscribe", map[string]any{}, nil)
}
func (c *Client) UnsubscribeFromIssueSubtree(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/unsubscribe/subtree", map[string]any{}, nil)
}
func (c *Client) ListIssueSubscribers(ctx context.Context, id string) ([]Subscriber, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/subscribers", &raw); err != nil {
		return nil, err
	}
	return decodeListT[Subscriber](raw)
}

func (c *Client) AddIssueReaction(ctx context.Context, id, emoji string) (IssueReaction, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/reactions", map[string]string{"emoji": emoji}, &raw); err != nil {
		return IssueReaction{}, err
	}
	var r IssueReaction
	if err := json.Unmarshal(raw, &r); err != nil {
		return IssueReaction{}, fmt.Errorf("decode reaction: %w", err)
	}
	return r, nil
}
func (c *Client) RemoveIssueReaction(ctx context.Context, id, emoji string) error {
	return c.DeleteWithBodyJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/reactions", map[string]string{"emoji": emoji}, nil)
}
func (c *Client) ListIssueReactions(ctx context.Context, id string) ([]IssueReaction, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/reactions", &raw); err != nil {
		return nil, err
	}
	return decodeListT[IssueReaction](raw)
}
func (c *Client) AddCommentReaction(ctx context.Context, commentID, emoji string) (Reaction, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/comments/"+url.PathEscape(commentID)+"/reactions", map[string]string{"emoji": emoji}, &raw); err != nil {
		return Reaction{}, err
	}
	var r Reaction
	if err := json.Unmarshal(raw, &r); err != nil {
		return Reaction{}, fmt.Errorf("decode reaction: %w", err)
	}
	return r, nil
}
func (c *Client) RemoveCommentReaction(ctx context.Context, commentID, emoji string) error {
	return c.DeleteWithBodyJSON(ctx, "/api/comments/"+url.PathEscape(commentID)+"/reactions", map[string]string{"emoji": emoji}, nil)
}
func (c *Client) ListCommentReactions(ctx context.Context, commentID string) ([]Reaction, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/comments/"+url.PathEscape(commentID)+"/reactions", &raw); err != nil {
		return nil, err
	}
	return decodeListT[Reaction](raw)
}

// decodeList tolerates a bare array or an envelope carrying the slice
// under any of the given keys.
func decodeListT[T any](raw json.RawMessage) ([]T, error) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return []T{}, nil
	}
	if t[0] == '[' {
		var out []T
		if err := json.Unmarshal(t, &out); err != nil {
			return nil, fmt.Errorf("decode list: %w", err)
		}
		if out == nil {
			out = []T{}
		}
		return out, nil
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(t, &env); err != nil {
		return nil, fmt.Errorf("decode list envelope: %w", err)
	}
	for _, k := range []string{"issues", "comments", "subscribers", "reactions", "views", "workflows", "items"} {
		if v, ok := env[k]; ok && len(bytes.TrimSpace(v)) > 0 && bytes.TrimSpace(v)[0] == '[' {
			var out []T
			if err := json.Unmarshal(v, &out); err != nil {
				return nil, fmt.Errorf("decode %s: %w", k, err)
			}
			return out, nil
		}
	}
	return []T{}, nil
}

// --- Saved views (row 37) ---

type IssueView struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	ScopeType    string         `json:"scope_type"`
	ScopeID      *string        `json:"scope_id"`
	ScopeVariant *string        `json:"scope_variant"`
	Visibility   string         `json:"visibility"`
	Query        map[string]any `json:"query"`
	Display      map[string]any `json:"display"`
	Revision     int            `json:"revision"`
	OwnerID      string         `json:"owner_id"`
	WorkspaceID  string         `json:"workspace_id"`
	CreatedAt    string         `json:"created_at"`
	UpdatedAt    string         `json:"updated_at"`
}

type CreateIssueViewRequest struct {
	Name       string         `json:"name"`
	ScopeType  string         `json:"scope_type"`
	ScopeID    *string        `json:"scope_id,omitempty"`
	Visibility string         `json:"visibility,omitempty"`
	Query      map[string]any `json:"query,omitempty"`
	Display    map[string]any `json:"display,omitempty"`
}

func (c *Client) ListIssueViews(ctx context.Context, scopeType string) ([]IssueView, error) {
	path := "/api/issue-views?scope_type=" + url.QueryEscape(scopeType)
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	return decodeListT[IssueView](raw)
}
func (c *Client) CreateIssueView(ctx context.Context, req CreateIssueViewRequest) (IssueView, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issue-views", req, &raw); err != nil {
		return IssueView{}, err
	}
	var v IssueView
	if err := json.Unmarshal(raw, &v); err != nil {
		return IssueView{}, fmt.Errorf("decode view: %w", err)
	}
	return v, nil
}
func (c *Client) UpdateIssueView(ctx context.Context, id string, req map[string]any) (IssueView, error) {
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/issue-views/"+url.PathEscape(id), req, &raw); err != nil {
		return IssueView{}, err
	}
	var v IssueView
	if err := json.Unmarshal(raw, &v); err != nil {
		return IssueView{}, fmt.Errorf("decode view: %w", err)
	}
	return v, nil
}
func (c *Client) DeleteIssueView(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/issue-views/"+url.PathEscape(id), nil)
}

// --- Workflows / handoff (row 38) ---

type WorkflowHandler struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}
type WorkflowStep struct {
	StatusKey     string          `json:"status_key"`
	Handler       WorkflowHandler `json:"handler"`
	Instructions  string          `json:"instructions"`
	NextStatusKey string          `json:"next_status_key,omitempty"`
	BackStatusKey string          `json:"back_status_key,omitempty"`
	RouteByInstr  bool            `json:"route_by_instructions,omitempty"`
}
type IssueWorkflow struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	IsDefault   bool           `json:"is_default"`
	OwnerID     *string        `json:"owner_id"`
	Steps       []WorkflowStep `json:"steps"`
	ProjectIDs  []string       `json:"project_ids"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
}

func (c *Client) ListIssueWorkflows(ctx context.Context) ([]IssueWorkflow, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issue-workflows", &raw); err != nil {
		return nil, err
	}
	// Envelope {"workflows":[...],"total":N} or bare array.
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '{' {
		var env struct {
			Workflows []IssueWorkflow `json:"workflows"`
		}
		if err := json.Unmarshal(raw, &env); err == nil {
			return env.Workflows, nil
		}
	}
	var out []IssueWorkflow
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode workflows: %w", err)
	}
	return out, nil
}
func (c *Client) CreateIssueWorkflow(ctx context.Context, name, desc string, steps []WorkflowStep) (IssueWorkflow, error) {
	body := map[string]any{"name": name, "description": desc, "steps": steps}
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issue-workflows", body, &raw); err != nil {
		return IssueWorkflow{}, err
	}
	var w IssueWorkflow
	if err := json.Unmarshal(raw, &w); err != nil {
		return IssueWorkflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	return w, nil
}
func (c *Client) UpdateIssueWorkflow(ctx context.Context, id, name, desc string, steps []WorkflowStep) (IssueWorkflow, error) {
	body := map[string]any{"name": name, "description": desc, "steps": steps, "dry_run": false}
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/issue-workflows/"+url.PathEscape(id), body, &raw); err != nil {
		return IssueWorkflow{}, err
	}
	var w IssueWorkflow
	if err := json.Unmarshal(raw, &w); err != nil {
		return IssueWorkflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	return w, nil
}
func (c *Client) DeleteIssueWorkflow(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/issue-workflows/"+url.PathEscape(id), nil)
}

// SetWorkflowHandoff PUTs one column's handoff (row 38).
func (c *Client) SetWorkflowHandoff(ctx context.Context, workflowID, statusKey string, h WorkflowHandler, instructions string) (IssueWorkflow, error) {
	body := map[string]any{"handler": h, "instructions": instructions}
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/issue-workflows/"+url.PathEscape(workflowID)+"/handoffs/"+url.PathEscape(statusKey), body, &raw); err != nil {
		return IssueWorkflow{}, err
	}
	var w IssueWorkflow
	if err := json.Unmarshal(raw, &w); err != nil {
		return IssueWorkflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	return w, nil
}
func (c *Client) PreviewWorkflowHandoff(ctx context.Context, issueID, status string) (map[string]any, error) {
	path := "/api/issues/" + url.PathEscape(issueID) + "/workflow-handoff?status=" + url.QueryEscape(status)
	var out map[string]any
	if err := c.GetJSON(ctx, path, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ExportIssues writes the current issue list as CSV (row 39). The WebUI
// export pages through listIssueTableRows; the TUI exports the loaded
// page (already fetched), which is the same data the user sees.
func ExportIssuesCSV(issues []Issue) string {
	var b strings.Builder
	b.WriteString("id,identifier,title,status,priority,assignee_id,assignee_type,updated_at\n")
	for _, is := range issues {
		assignee := ""
		if is.AssigneeID != nil {
			assignee = *is.AssigneeID
		}
		fields := []string{is.ID, is.Identifier, is.Title, is.Status, is.Priority, assignee, is.AssigneeType, is.UpdatedAt}
		for i, f := range fields {
			if i > 0 {
				b.WriteByte(',')
			}
			if strings.ContainsAny(f, ",\"\n") {
				b.WriteByte('"')
				b.WriteString(strings.ReplaceAll(f, `"`, `""`))
				b.WriteByte('"')
			} else {
				b.WriteString(f)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

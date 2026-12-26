package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// DefaultIssueLimit is the page size for ListIssues: the server caps
// /api/issues at 100 anyway, and M3 renders a single page.
const DefaultIssueLimit = 100

// Issue is one workspace issue as returned by GET /api/issues. Only the
// fields the M3 list needs are decoded; the rest of the server payload is
// ignored. Status is the raw API value (todo, in_progress, …) — no mapping.
type Issue struct {
	ID           string       `json:"id"`
	Identifier   string       `json:"identifier"`
	Title        string       `json:"title"`
	Description  string       `json:"description"`
	Status       string       `json:"status"`
	Priority     string       `json:"priority"`
	AssigneeID   *string      `json:"assignee_id"`
	AssigneeType string       `json:"assignee_type"`
	UpdatedAt    string       `json:"updated_at"`
	Attachments  []Attachment `json:"attachments"`
	ProjectID    *string      `json:"project_id"`
}

// ListIssues fetches the first page of workspace issues. limit <= 0 uses
// DefaultIssueLimit. The response is decoded tolerantly: a bare JSON array
// or an envelope with an "issues" field ({"issues": [...], "total": N}).
func (c *Client) ListIssues(ctx context.Context, limit int) ([]Issue, error) {
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	path := "/api/issues?limit=" + strconv.Itoa(limit)
	if c.WorkspaceID != "" {
		path += "&workspace_id=" + url.QueryEscape(c.WorkspaceID)
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []Issue{}, nil
	}
	if trimmed[0] == '[' {
		var issues []Issue
		if err := json.Unmarshal(trimmed, &issues); err != nil {
			return nil, fmt.Errorf("decode /api/issues response: %w", err)
		}
		return issues, nil
	}
	var envelope struct {
		Issues []Issue `json:"issues"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, fmt.Errorf("decode /api/issues response: %w", err)
	}
	if envelope.Issues == nil {
		return []Issue{}, nil
	}
	return envelope.Issues, nil
}

// GetIssue fetches one issue by ID. Tolerates a bare Issue or an
// envelope with an "issue" field.
func (c *Client) GetIssue(ctx context.Context, id string) (Issue, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id), &raw); err != nil {
		return Issue{}, err
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Issue *Issue `json:"issue"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Issue != nil {
			return *env.Issue, nil
		}
	}
	var iss Issue
	if err := json.Unmarshal(raw, &iss); err != nil {
		return Issue{}, fmt.Errorf("decode /api/issues/%s response: %w", id, err)
	}
	return iss, nil
}

// DeleteIssue deletes one issue (DELETE /api/issues/{id}).
func (c *Client) DeleteIssue(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/issues/"+url.PathEscape(id), nil)
}

// Comment is one comment as returned by the issues comments endpoints.
type Comment struct {
	ID          string       `json:"id"`
	AuthorID    string       `json:"author_id"`
	Author      string       `json:"author"`
	Body        string       `json:"body"`
	Content     string       `json:"content"`
	ResolvedAt  *string      `json:"resolved_at"`
	PinnedAt    *string      `json:"pinned_at"`
	UpdatedAt   string       `json:"updated_at"`
	CreatedAt   string       `json:"created_at"`
	Attachments []Attachment `json:"attachments"`
}

// UnmarshalJSON fills Body from the server's "content" field when the
// payload carries no "body" (upstream CommentResponse).
func (cm *Comment) UnmarshalJSON(data []byte) error {
	type Alias Comment
	var a Alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	if a.Body == "" && a.Content != "" {
		a.Body = a.Content
	}
	*cm = Comment(a)
	return nil
}

// Resolved reports whether the server marked the comment resolved.
func (cm Comment) Resolved() bool { return cm.ResolvedAt != nil && *cm.ResolvedAt != "" }

// Pinned reports whether the server marked the comment pinned.
func (cm Comment) Pinned() bool { return cm.PinnedAt != nil && *cm.PinnedAt != "" }

// AuthorDisplay returns the author identifier the API gave, preferring
// author_id over author.
func (cm Comment) AuthorDisplay() string {
	if cm.AuthorID != "" {
		return cm.AuthorID
	}
	return cm.Author
}

// ListComments fetches comments for an issue. Tolerates a bare array or
// an envelope with a "comments" field.
func (c *Client) ListComments(ctx context.Context, issueID string, limit int) ([]Comment, error) {
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	path := "/api/issues/" + url.PathEscape(issueID) + "/comments?limit=" + strconv.Itoa(limit)
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []Comment{}, nil
	}
	if trimmed[0] == '[' {
		var comments []Comment
		if err := json.Unmarshal(trimmed, &comments); err != nil {
			return nil, fmt.Errorf("decode comments response: %w", err)
		}
		if comments == nil {
			comments = []Comment{}
		}
		return comments, nil
	}
	var env struct {
		Comments []Comment `json:"comments"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, fmt.Errorf("decode comments response: %w", err)
	}
	if env.Comments == nil {
		return []Comment{}, nil
	}
	return env.Comments, nil
}

// PostComment posts a comment and returns the created one. Tolerates a
// bare Comment or an envelope with a "comment" field.
func (c *Client) PostComment(ctx context.Context, issueID, body string) (Comment, error) {
	path := "/api/issues/" + url.PathEscape(issueID) + "/comments"
	var raw json.RawMessage
	if err := c.PostJSON(ctx, path, map[string]string{"body": body}, &raw); err != nil {
		return Comment{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Comment *Comment `json:"comment"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Comment != nil {
			return *env.Comment, nil
		}
	}
	var cm Comment
	if err := json.Unmarshal(raw, &cm); err != nil {
		return Comment{}, fmt.Errorf("decode post comment response: %w", err)
	}
	return cm, nil
}

// SetCommentResolved resolves (true) or unresolves (false) a comment:
// POST/DELETE /api/comments/{id}/resolve (upstream client.ts resolveComment).
func (c *Client) SetCommentResolved(ctx context.Context, id string, resolved bool) (Comment, error) {
	path := "/api/comments/" + url.PathEscape(id) + "/resolve"
	var raw json.RawMessage
	var err error
	if resolved {
		err = c.PostJSON(ctx, path, nil, &raw)
	} else {
		err = c.DeleteJSON(ctx, path, &raw)
	}
	if err != nil {
		return Comment{}, err
	}
	var cm Comment
	if err := json.Unmarshal(raw, &cm); err != nil {
		return Comment{}, fmt.Errorf("decode resolve comment response: %w", err)
	}
	return cm, nil
}

// SetCommentPinned pins (true) or unpins (false) a comment:
// POST/DELETE /api/comments/{id}/pin (upstream client.ts pinComment).
func (c *Client) SetCommentPinned(ctx context.Context, id string, pinned bool) (Comment, error) {
	path := "/api/comments/" + url.PathEscape(id) + "/pin"
	var raw json.RawMessage
	var err error
	if pinned {
		err = c.PostJSON(ctx, path, nil, &raw)
	} else {
		err = c.DeleteJSON(ctx, path, &raw)
	}
	if err != nil {
		return Comment{}, err
	}
	var cm Comment
	if err := json.Unmarshal(raw, &cm); err != nil {
		return Comment{}, fmt.Errorf("decode pin comment response: %w", err)
	}
	return cm, nil
}

// RestoreComment returns a comment to its open, unpinned state by
// unresolving then unpinning it (both server calls are idempotent).
// There is no single restore endpoint upstream.
func (c *Client) RestoreComment(ctx context.Context, id string) (Comment, error) {
	if _, err := c.SetCommentResolved(ctx, id, false); err != nil {
		return Comment{}, err
	}
	return c.SetCommentPinned(ctx, id, false)
}

// ActivityEntry is one entry of the issue activity feed. Only fields the
// API exposes are decoded; Body falls back to Text.
type ActivityEntry struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	ActorID   string `json:"actor_id"`
	Body      string `json:"body"`
	TextValue string `json:"text"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Text returns Body or Text, whichever the API set.
func (a ActivityEntry) Text() string {
	if a.Body != "" {
		return a.Body
	}
	return a.TextValue
}

// ListActivity fetches the issue activity feed. A 404 (no such endpoint)
// is returned as an error for the caller to render as unavailable.
func (c *Client) ListActivity(ctx context.Context, issueID string, limit int) ([]ActivityEntry, error) {
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	path := "/api/issues/" + url.PathEscape(issueID) + "/activity?limit=" + strconv.Itoa(limit)
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []ActivityEntry{}, nil
	}
	if trimmed[0] == '[' {
		var entries []ActivityEntry
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return nil, fmt.Errorf("decode activity response: %w", err)
		}
		if entries == nil {
			entries = []ActivityEntry{}
		}
		return entries, nil
	}
	var env struct {
		Activity []ActivityEntry `json:"activity"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, fmt.Errorf("decode activity response: %w", err)
	}
	if env.Activity == nil {
		return []ActivityEntry{}, nil
	}
	return env.Activity, nil
}

// Priorities are the canonical API priority values, in ascending cycle order.
var Priorities = []string{"none", "low", "medium", "high", "urgent"}

// CreateIssueRequest mirrors upstream POST /api/issues. Assignee is omitted
// when both AssigneeID and AssigneeType are nil.
type CreateIssueRequest struct {
	Title        string  `json:"title"`
	Description  *string `json:"description,omitempty"`
	Status       string  `json:"status"`
	Priority     string  `json:"priority"`
	AssigneeID   *string `json:"assignee_id,omitempty"`
	AssigneeType *string `json:"assignee_type,omitempty"`
	ProjectID    *string `json:"project_id"`
}

// CreateIssue creates an issue. Tolerates a bare Issue or an "issue" envelope.
func (c *Client) CreateIssue(ctx context.Context, req CreateIssueRequest) (Issue, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues", req, &raw); err != nil {
		return Issue{}, err
	}
	return decodeIssue(raw)
}

// UpdateIssue mirrors upstream PUT /api/issues/{id} (not PATCH). All three
// fields are always sent; a nil assignee sends explicit nulls to unassign.
func (c *Client) UpdateIssue(ctx context.Context, id string, status, priority string, assigneeID *string, assigneeType string) (Issue, error) {
	body := map[string]any{"status": status, "priority": priority}
	if assigneeID == nil {
		body["assignee_id"] = nil
		body["assignee_type"] = nil
	} else {
		body["assignee_id"] = *assigneeID
		body["assignee_type"] = assigneeType
	}
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/issues/"+url.PathEscape(id), body, &raw); err != nil {
		return Issue{}, err
	}
	return decodeIssue(raw)
}

func decodeIssue(raw json.RawMessage) (Issue, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Issue *Issue `json:"issue"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Issue != nil {
			return *env.Issue, nil
		}
	}
	var iss Issue
	if err := json.Unmarshal(raw, &iss); err != nil {
		return Issue{}, fmt.Errorf("decode issue response: %w", err)
	}
	return iss, nil
}

// Assignee is one selectable assignee: a workspace member or an agent.
// Type is "member" or "agent" (upstream assignee_type values).
type Assignee struct {
	ID    string
	Type  string
	Label string
}

// ListAssignees fetches members (GET /api/workspaces/{id}/members) and
// agents (GET /api/agents?workspace_id=), as upstream cmd_issue does.
// A failed member fetch is fatal only if agents also fail; callers that
// tolerate a partial list get the successful half plus a joined error.
func (c *Client) ListAssignees(ctx context.Context) ([]Assignee, error) {
	var out []Assignee
	var errs []error
	if c.WorkspaceID != "" {
		var members []struct {
			UserID string `json:"user_id"`
			Name   string `json:"name"`
		}
		if err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(c.WorkspaceID)+"/members", &members); err != nil {
			errs = append(errs, err)
		} else {
			for _, m := range members {
				if m.UserID != "" {
					out = append(out, Assignee{ID: m.UserID, Type: "member", Label: m.Name})
				}
			}
		}
	}
	var agents []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	agentPath := "/api/agents"
	if c.WorkspaceID != "" {
		agentPath += "?workspace_id=" + url.QueryEscape(c.WorkspaceID)
	}
	if err := c.GetJSON(ctx, agentPath, &agents); err != nil {
		errs = append(errs, err)
	} else {
		for _, a := range agents {
			if a.ID != "" {
				out = append(out, Assignee{ID: a.ID, Type: "agent", Label: a.Name})
			}
		}
	}
	if len(errs) > 0 {
		return out, errs[0] // partial list + error: banner shows, form stays usable
	}
	return out, nil
}

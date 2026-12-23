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
	ID          string  `json:"id"`
	Identifier  string  `json:"identifier"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	AssigneeID  *string `json:"assignee_id"`
	UpdatedAt   string  `json:"updated_at"`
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

// Comment is one comment as returned by the issues comments endpoints.
type Comment struct {
	ID        string `json:"id"`
	AuthorID  string `json:"author_id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updated_at"`
	CreatedAt string `json:"created_at"`
}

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

// CreateIssueRequest is the body of POST /api/issues. Assignee and
// project fields are omitted when unset (v1 plan form: Unassigned,
// no project).
type CreateIssueRequest struct {
	Title        string  `json:"title"`
	Description  string  `json:"description,omitempty"`
	Status       string  `json:"status,omitempty"`
	Priority     string  `json:"priority,omitempty"`
	AssigneeType string  `json:"assignee_type,omitempty"`
	AssigneeID   *string `json:"assignee_id,omitempty"`
	ProjectID    string  `json:"project_id,omitempty"`
}

// CreateIssue creates an issue and returns it. Tolerates a bare Issue
// or an envelope with an "issue" field.
func (c *Client) CreateIssue(ctx context.Context, req CreateIssueRequest) (Issue, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues", req, &raw); err != nil {
		return Issue{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Issue *Issue `json:"issue"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Issue != nil {
			return *env.Issue, nil
		}
	}
	var iss Issue
	if err := json.Unmarshal(raw, &iss); err != nil {
		return Issue{}, fmt.Errorf("decode create issue response: %w", err)
	}
	return iss, nil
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

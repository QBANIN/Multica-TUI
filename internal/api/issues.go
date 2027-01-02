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
	ID            string          `json:"id"`
	Identifier    string          `json:"identifier"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Status        string          `json:"status"`
	Priority      string          `json:"priority"`
	AssigneeID    *string         `json:"assignee_id"`
	AssigneeType  string          `json:"assignee_type"`
	UpdatedAt     string          `json:"updated_at"`
	Read          bool            `json:"read"`
	Subscribed    bool            `json:"subscribed"`
	Reactions     []IssueReaction `json:"reactions"`
	Attachments   []Attachment    `json:"attachments"`
	ProjectID     *string         `json:"project_id"`
	ParentIssueID *string         `json:"parent_issue_id"`
	BlockedBy     []Blocker       `json:"blocked_by"`
	Blocking      []Blocker       `json:"blocking"`
	BlockedCount  int             `json:"blocked_count"`
	DuplicateOf   *DuplicateOf    `json:"duplicate_of"`
	CreatorID     string          `json:"creator_id"`
	Stage         *int            `json:"stage"`
	StartDate     *string         `json:"start_date"`
	DueDate       *string         `json:"due_date"`
	Properties    map[string]any  `json:"properties"`
	Labels        []Label         `json:"labels"`
}

type ListQuery struct {
	Limit, Offset int
	Status        string
	AssigneeID    string
	CreatorID     string
	InvolvesUser  string
	Sort          string
	Direction     string
}

func (c *Client) ListIssues(ctx context.Context, limit int) ([]Issue, error) {
	if c.WorkspaceID == "" {
		return []Issue{}, nil // issues resolve workspace from the header (PRIV-350)
	}
	return c.ListIssuesQuery(ctx, ListQuery{Limit: limit})
}

// ListIssuesQuery fetches one page of workspace issues with q's filters.
// Response decoding is tolerant: bare array or {"issues": [...]} envelope.
func (c *Client) ListIssuesQuery(ctx context.Context, q ListQuery) ([]Issue, error) {
	if q.Limit <= 0 {
		q.Limit = DefaultIssueLimit
	}
	vals := url.Values{}
	vals.Set("limit", strconv.Itoa(q.Limit))
	if q.Offset > 0 {
		vals.Set("offset", strconv.Itoa(q.Offset))
	}
	if q.Status != "" {
		vals.Set("status", q.Status)
	}
	if q.AssigneeID != "" {
		vals.Set("assignee_id", q.AssigneeID)
	}
	if q.CreatorID != "" {
		vals.Set("creator_id", q.CreatorID)
	}
	if q.InvolvesUser != "" {
		vals.Set("involves_user_id", q.InvolvesUser)
	}
	if q.Sort != "" {
		vals.Set("sort", q.Sort)
	}
	if q.Direction != "" {
		vals.Set("direction", q.Direction)
	}
	if c.WorkspaceID != "" {
		vals.Set("workspace_id", c.WorkspaceID)
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues?"+vals.Encode(), &raw); err != nil {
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
	Reactions   []Reaction   `json:"reactions"`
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
	Title         string   `json:"title"`
	Description   *string  `json:"description,omitempty"`
	Status        string   `json:"status"`
	Priority      string   `json:"priority"`
	AssigneeID    *string  `json:"assignee_id,omitempty"`
	AssigneeType  *string  `json:"assignee_type,omitempty"`
	ProjectID     *string  `json:"project_id"`
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
	ParentIssueID *string  `json:"parent_issue_id,omitempty"`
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
func (c *Client) UpdateIssue(ctx context.Context, id string, status, priority string, assigneeID *string, assigneeType string, startDate, dueDate *string, stage *int) (Issue, error) {
	body := map[string]any{"status": status, "priority": priority}
	if assigneeID == nil {
		body["assignee_id"] = nil
		body["assignee_type"] = nil
	} else {
		body["assignee_id"] = *assigneeID
		body["assignee_type"] = assigneeType
	}
	if startDate == nil {
		body["start_date"] = nil
	} else {
		body["start_date"] = *startDate
	}
	if dueDate == nil {
		body["due_date"] = nil
	} else {
		body["due_date"] = *dueDate
	}
	if stage == nil {
		body["stage"] = nil
	} else {
		body["stage"] = *stage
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
	// No workspace: /api/agents without workspace_id is a guaranteed
	// 400, so skip it (as ListAgents does) instead of erroring.
	if c.WorkspaceID != "" {
		agentPath := "/api/agents?workspace_id=" + url.QueryEscape(c.WorkspaceID)
		var agents []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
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
	}
	if len(errs) > 0 {
		return out, errs[0] // partial list + error: banner shows, form stays usable
	}
	return out, nil
}

// User is the current authenticated user (GET /api/me).
type User struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	Email              string  `json:"email"`
	AvatarURL          *string `json:"avatar_url"`
	ProfileDescription string  `json:"profile_description"`
	Timezone           *string `json:"timezone"`
	Language           *string `json:"language"`
	GitHubLogin        *string `json:"github_login"`
	GitHubNoreplyEmail *string `json:"github_noreply_email"`
	GitName            *string `json:"git_name"`
	GitEmail           *string `json:"git_email"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
	OnboardedAt        *string `json:"onboarded_at"`
}

func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	if err := c.GetJSON(ctx, "/api/me", &u); err != nil {
		return User{}, err
	}
	return u, nil
}

// MoveIssue reorders one issue via POST /api/issues/{id}/move (upstream
// MoveIssueRequest): before/after are neighbour issue IDs, nil = list end.
func (c *Client) MoveIssue(ctx context.Context, id string, before, after *string) (Issue, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/move", map[string]any{
		"before_id": before, "after_id": after,
	}, &raw); err != nil {
		return Issue{}, err
	}
	return decodeIssue(raw)
}

// BatchDeleteIssues deletes many issues at once (POST /api/issues/batch-delete).
func (c *Client) BatchDeleteIssues(ctx context.Context, ids []string) (int, error) {
	var resp struct {
		Deleted int `json:"deleted"`
	}
	if err := c.PostJSON(ctx, "/api/issues/batch-delete", map[string]any{"issue_ids": ids}, &resp); err != nil {
		return 0, err
	}
	return resp.Deleted, nil
}

// QuickCreateRequest mirrors upstream POST /api/issues/quick-create:
// the prompt is dispatched to an agent/squad, returning a task id.
type QuickCreateRequest struct {
	Prompt      string  `json:"prompt"`
	AgentID     *string `json:"agent_id,omitempty"`
	SquadID     *string `json:"squad_id,omitempty"`
	Priority    string  `json:"priority,omitempty"`
	ProjectID   *string `json:"project_id,omitempty"`
	ParentIssue *string `json:"parent_issue_id,omitempty"`
}

func (c *Client) QuickCreateIssue(ctx context.Context, req QuickCreateRequest) (string, error) {
	var resp struct {
		TaskID string `json:"task_id"`
	}
	if err := c.PostJSON(ctx, "/api/issues/quick-create", req, &resp); err != nil {
		return "", err
	}
	return resp.TaskID, nil
}

// UpdateComment edits a comment (PUT /api/comments/{id}, upstream `content`).
func (c *Client) UpdateComment(ctx context.Context, id, content string) (Comment, error) {
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/comments/"+url.PathEscape(id), map[string]string{"content": content}, &raw); err != nil {
		return Comment{}, err
	}
	var cm Comment
	if err := json.Unmarshal(raw, &cm); err != nil {
		return Comment{}, fmt.Errorf("decode update comment response: %w", err)
	}
	return cm, nil
}

// DeleteComment removes a comment (DELETE /api/comments/{id}).
func (c *Client) DeleteComment(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/comments/"+url.PathEscape(id), nil)
}


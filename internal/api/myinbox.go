package api

import (
	"context"
	"net/url"
)

// Upstream: GET /api/me (handler.GetMe), GET /api/inbox/ (handler.ListInbox,
// bare array, recipient = current member), GET /api/issues?assignee_id=
// (handler.ListIssues).

type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	if err := c.GetJSON(ctx, "/api/me", &u); err != nil {
		return User{}, err
	}
	return u, nil
}

// ListMyIssues fetches issues assigned to the current member
// (assignee_id = GetMe().ID, assignee_types=member). Empty ID = no issues.
func (c *Client) ListMyIssues(ctx context.Context, limit int) ([]Issue, error) {
	me, err := c.GetMe(ctx)
	if err != nil {
		return nil, err
	}
	if me.ID == "" {
		return []Issue{}, nil
	}
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	extra := "assignee_id=" + url.QueryEscape(me.ID) + "&assignee_types=member"
	return c.listIssues(ctx, limit, extra)
}

// InboxItem is one notification as returned by GET /api/inbox/.
type InboxItem struct {
	ID            string  `json:"id"`
	Type          string  `json:"type"`
	IssueID       *string `json:"issue_id"`
	Title         string  `json:"title"`
	Body          *string `json:"body"`
	Read          bool    `json:"read"`
	Archived      bool    `json:"archived"`
	CreatedAt     string  `json:"created_at"`
	IssueStatus   *string `json:"issue_status"`
	IssuePriority *string `json:"issue_priority"`
	ActorID       *string `json:"actor_id"`
}

func (c *Client) ListInbox(ctx context.Context) ([]InboxItem, error) {
	var out []InboxItem
	if err := c.GetListJSON(ctx, "/api/inbox/", "inbox", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []InboxItem{}
	}
	return out, nil
}

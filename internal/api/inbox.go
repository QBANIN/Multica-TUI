package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

// InboxItem mirrors upstream InboxItem (packages/core/types/inbox.ts).
// Only fields the TUI renders/sets are decoded.
type InboxItem struct {
	ID              string  `json:"id"`
	Type            string  `json:"type"`
	Severity        string  `json:"severity"`
	IssueID         *string `json:"issue_id"`
	IssueIdentifier *string `json:"issue_identifier"`
	IssueTitle      *string `json:"issue_title"`
	IssueStatus     *string `json:"issue_status"`
	Title           string  `json:"title"`
	Body            *string `json:"body"`
	Read            bool    `json:"read"`
	Archived        bool    `json:"archived"`
	CreatedAt       string  `json:"created_at"`
	SnoozedUntil    *string `json:"snoozed_until"`
}

// Unread reports whether the item still needs attention.
func (it InboxItem) Unread() bool { return !it.Read }

// DisplayTitle prefers the live issue title over the notification snapshot.
func (it InboxItem) DisplayTitle() string {
	if it.IssueTitle != nil && *it.IssueTitle != "" {
		return *it.IssueTitle
	}
	return it.Title
}

// IssueRef returns the issue identifier (or id) linked from the item, "" if none.
func (it InboxItem) IssueRef() string {
	if it.IssueIdentifier != nil && *it.IssueIdentifier != "" {
		return *it.IssueIdentifier
	}
	if it.IssueID != nil {
		return *it.IssueID
	}
	return ""
}

// ListInbox fetches the active inbox (upstream listInbox, GET /api/inbox).
// Tolerates a bare array or an {"inbox": [...]} envelope.
func (c *Client) ListInbox(ctx context.Context) ([]InboxItem, error) {
	if c.WorkspaceID == "" {
		return []InboxItem{}, nil // inbox resolves workspace from the header (PRIV-350)
	}
	var items []InboxItem
	if err := c.GetListJSON(ctx, "/api/inbox", "inbox", &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []InboxItem{}
	}
	return items, nil
}

// ListNotifications is an alias for ListInbox: upstream has one inbox
// endpoint; notifications are its items.
func (c *Client) ListNotifications(ctx context.Context) ([]InboxItem, error) {
	if c.WorkspaceID == "" {
		return []InboxItem{}, nil // workspace resolves from the header (PRIV-350)
	}
	return c.ListInbox(ctx)
}

// MarkInboxRead marks one item read (POST /api/inbox/{id}/read).
// Upstream returns {"count": N}; a bare item or {"item": ...} is also accepted.
func (c *Client) MarkInboxRead(ctx context.Context, id string) (InboxItem, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/inbox/"+url.PathEscape(id)+"/read", nil, &raw); err != nil {
		return InboxItem{}, err
	}
	return decodeInboxItem(raw)
}

// MarkInboxUnread marks one item unread (POST /api/inbox/{id}/unread).
func (c *Client) MarkInboxUnread(ctx context.Context, id string) (InboxItem, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/inbox/"+url.PathEscape(id)+"/unread", nil, &raw); err != nil {
		return InboxItem{}, err
	}
	return decodeInboxItem(raw)
}

// ArchiveInbox archives one item (POST /api/inbox/{id}/archive).
func (c *Client) ArchiveInbox(ctx context.Context, id string) (InboxItem, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/inbox/"+url.PathEscape(id)+"/archive", nil, &raw); err != nil {
		return InboxItem{}, err
	}
	return decodeInboxItem(raw)
}

// SnoozeInbox snoozes one item's issue until `until` (POST /api/inbox/{id}/snooze).
func (c *Client) SnoozeInbox(ctx context.Context, id string, until time.Time) error {
	body := map[string]string{"until": until.UTC().Format(time.RFC3339)}
	return c.PostJSON(ctx, "/api/inbox/"+url.PathEscape(id)+"/snooze", body, nil)
}

// UnsnoozeInbox ends the snooze on one item (POST /api/inbox/{id}/unsnooze).
func (c *Client) UnsnoozeInbox(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/inbox/"+url.PathEscape(id)+"/unsnooze",
		map[string]bool{"read": false}, nil)
}

// MarkAllInboxRead marks every inbox item read (POST /api/inbox/mark-all-read).
func (c *Client) MarkAllInboxRead(ctx context.Context) error {
	return c.PostJSON(ctx, "/api/inbox/mark-all-read", nil, nil)
}

func decodeInboxItem(raw json.RawMessage) (InboxItem, error) {
	if len(bytes.TrimSpace(raw)) == 0 { // 204 / empty body: action succeeded
		return InboxItem{}, nil
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Item *InboxItem `json:"item"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Item != nil {
			return *env.Item, nil
		}
	}
	var it InboxItem
	if err := json.Unmarshal(raw, &it); err != nil {
		return InboxItem{}, fmt.Errorf("decode inbox item response: %w", err)
	}
	return it, nil
}

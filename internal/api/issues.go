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
	ID         string  `json:"id"`
	Identifier string  `json:"identifier"`
	Title      string  `json:"title"`
	Status     string  `json:"status"`
	Priority   string  `json:"priority"`
	AssigneeID *string `json:"assignee_id"`
	UpdatedAt  string  `json:"updated_at"`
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

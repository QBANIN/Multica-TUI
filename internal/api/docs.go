package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// Doc is one workspace knowledge-base document as returned by
// GET /api/docs. Content is the document body (Markdown upstream);
// ParentID/FolderID are pointers because top-level docs have neither.
type Doc struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	ParentID    *string `json:"parent_id"`
	FolderID    *string `json:"folder_id"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// ListDocs fetches workspace docs (bare array or a {"docs": [...]} envelope).
// limit <= 0 uses DefaultIssueLimit; workspace_id is sent only when the
// client has one, matching ListIssues/ListAgents.
func (c *Client) ListDocs(ctx context.Context, limit int) ([]Doc, error) {
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	path := "/api/docs?limit=" + strconv.Itoa(limit)
	if c.WorkspaceID != "" {
		path += "&workspace_id=" + url.QueryEscape(c.WorkspaceID)
	}
	var docs []Doc
	if err := c.GetListJSON(ctx, path, "docs", &docs); err != nil {
		return nil, err
	}
	if docs == nil {
		docs = []Doc{}
	}
	return docs, nil
}

// GetDoc fetches one doc by ID. Tolerates a bare Doc or a {"doc": ...}
// envelope, matching GetIssue/GetProject.
func (c *Client) GetDoc(ctx context.Context, id string) (Doc, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/docs/"+url.PathEscape(id), &raw); err != nil {
		return Doc{}, err
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Doc *Doc `json:"doc"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Doc != nil {
			return *env.Doc, nil
		}
	}
	var doc Doc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Doc{}, fmt.Errorf("decode /api/docs/%s response: %w", id, err)
	}
	return doc, nil
}

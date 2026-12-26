package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Docs mirror upstream packages/core/types/doc.ts (PRIV-229, matrix
// rows #78–80). Only fields the TUI renders/sets are decoded.

type DocSummary struct {
	ID            string   `json:"id"`
	WorkspaceID   string   `json:"workspace_id"`
	FolderID      *string  `json:"folder_id"`
	Title         string   `json:"title"`
	Position      *float64 `json:"position"`
	Revision      int      `json:"revision"`
	VersionCount  int      `json:"version_count"`
	Visibility    string   `json:"visibility"`
	OwnerID       *string  `json:"owner_id"`
	CreatedByType string   `json:"created_by_type"`
	CreatedByID   string   `json:"created_by_id"`
	UpdatedByType string   `json:"updated_by_type"`
	UpdatedByID   string   `json:"updated_by_id"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

type Doc struct {
	DocSummary
	Content string `json:"content"`
}

type DocFolder struct {
	ID            string   `json:"id"`
	WorkspaceID   string   `json:"workspace_id"`
	ParentID      *string  `json:"parent_id"`
	Title         string   `json:"title"`
	Position      *float64 `json:"position"`
	Visibility    string   `json:"visibility"`
	OwnerID       *string  `json:"owner_id"`
	CreatedByType string   `json:"created_by_type"`
	CreatedByID   string   `json:"created_by_id"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

// DocTree is GET /api/docs (upstream listDocTree): folders and docs
// separately, nested by parent_id / folder_id, ordered by position.
type DocTree struct {
	Folders []DocFolder  `json:"folders"`
	Docs    []DocSummary `json:"docs"`
}

type DocComment struct {
	ID             string  `json:"id"`
	DocID          string  `json:"doc_id"`
	ParentID       *string `json:"parent_id"`
	AuthorType     string  `json:"author_type"`
	AuthorID       string  `json:"author_id"`
	Content        string  `json:"content"`
	AnchorQuote    string  `json:"anchor_quote"`
	AnchorPrefix   string  `json:"anchor_prefix"`
	AnchorSuffix   string  `json:"anchor_suffix"`
	ResolvedAt     *string `json:"resolved_at"`
	ResolvedByType *string `json:"resolved_by_type"`
	ResolvedByID   *string `json:"resolved_by_id"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

func (d DocSummary) Pos() *float64    { return d.Position }
func (d DocSummary) DocTitle() string { return d.Title }
func (f DocFolder) Pos() *float64     { return f.Position }
func (f DocFolder) DocTitle() string  { return f.Title }

func (c DocComment) Resolved() bool { return c.ResolvedAt != nil && *c.ResolvedAt != "" }

type DocVersion struct {
	DocID          string  `json:"doc_id"`
	Number         int     `json:"number"`
	Title          string  `json:"title"`
	AuthorType     string  `json:"author_type"`
	AuthorID       string  `json:"author_id"`
	Message        string  `json:"message"`
	Action         string  `json:"action"`
	ActionRef      *int    `json:"action_ref"`
	TaskID         *string `json:"task_id"`
	IssueID        *string `json:"issue_id"`
	DocThreadID    *string `json:"doc_thread_id"`
	DocThreadQuote *string `json:"doc_thread_quote"`
	Contributors   []struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"contributors"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	Content   string `json:"content,omitempty"`
}

type SearchDocResult struct {
	DocSummary
	MatchSource    string  `json:"match_source"`
	MatchedSnippet *string `json:"matched_snippet"`
}

type CreateDocRequest struct {
	Title      string  `json:"title"`
	Content    string  `json:"content,omitempty"`
	FolderID   *string `json:"folder_id,omitempty"`
	Visibility string  `json:"visibility,omitempty"`
	Message    string  `json:"message,omitempty"`
}

type UpdateDocRequest struct {
	BaseRevision int     `json:"base_revision"`
	Title        *string `json:"title,omitempty"`
	Content      *string `json:"content,omitempty"`
	Message      string  `json:"message,omitempty"`
	Action       string  `json:"action,omitempty"`
	ActionRef    *int    `json:"action_ref,omitempty"`
}

type CreateDocCommentRequest struct {
	Content      string  `json:"content"`
	ParentID     *string `json:"parent_id,omitempty"`
	AnchorQuote  *string `json:"anchor_quote,omitempty"`
	AnchorPrefix string  `json:"anchor_prefix,omitempty"`
	AnchorSuffix string  `json:"anchor_suffix,omitempty"`
}

type CreateDocFolderRequest struct {
	Title      string  `json:"title"`
	ParentID   *string `json:"parent_id,omitempty"`
	Visibility string  `json:"visibility,omitempty"`
}

type ReorderDocTreeRequest struct {
	Kind       string   `json:"kind"` // "folder" | "doc"
	ParentID   *string  `json:"parent_id"`
	Visibility string   `json:"visibility,omitempty"`
	OrderedIDs []string `json:"ordered_ids"`
}

// ListDocTree fetches the workspace doc tree (upstream listDocTree).
func (c *Client) ListDocTree(ctx context.Context) (DocTree, error) {
	var tree DocTree
	if err := c.GetJSON(ctx, "/api/docs", &tree); err != nil {
		return DocTree{}, err
	}
	if tree.Folders == nil {
		tree.Folders = []DocFolder{}
	}
	if tree.Docs == nil {
		tree.Docs = []DocSummary{}
	}
	return tree, nil
}

// SearchDocs searches doc titles/content (upstream searchDocs, row #22).
func (c *Client) SearchDocs(ctx context.Context, q string, limit int) ([]SearchDocResult, error) {
	qp := url.Values{"q": {q}}
	if limit > 0 {
		qp.Set("limit", fmt.Sprint(limit))
	}
	var env struct {
		Docs []SearchDocResult `json:"docs"`
	}
	if err := c.GetJSON(ctx, "/api/docs/search?"+qp.Encode(), &env); err != nil {
		return nil, err
	}
	if env.Docs == nil {
		return []SearchDocResult{}, nil
	}
	return env.Docs, nil
}

func (c *Client) GetDoc(ctx context.Context, id string) (Doc, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/docs/"+url.PathEscape(id), &raw); err != nil {
		return Doc{}, err
	}
	return decodeDoc(raw)
}

func (c *Client) CreateDoc(ctx context.Context, req CreateDocRequest) (Doc, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/docs", req, &raw); err != nil {
		return Doc{}, err
	}
	return decodeDoc(raw)
}

func (c *Client) UpdateDoc(ctx context.Context, id string, req UpdateDocRequest) (Doc, error) {
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/docs/"+url.PathEscape(id), req, &raw); err != nil {
		return Doc{}, err
	}
	return decodeDoc(raw)
}

// MoveDoc moves a doc into folderID (nil = root) (upstream moveDoc).
func (c *Client) MoveDoc(ctx context.Context, id string, folderID *string) (DocSummary, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/docs/"+url.PathEscape(id)+"/move", map[string]any{"folder_id": folderID}, &raw); err != nil {
		return DocSummary{}, err
	}
	return decodeDocSummary(raw)
}

func (c *Client) DeleteDoc(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/docs/"+url.PathEscape(id), nil)
}

func (c *Client) ListDocComments(ctx context.Context, docID string) ([]DocComment, error) {
	var env struct {
		Comments []DocComment `json:"comments"`
	}
	if err := c.GetJSON(ctx, "/api/docs/"+url.PathEscape(docID)+"/comments", &env); err != nil {
		return nil, err
	}
	if env.Comments == nil {
		return []DocComment{}, nil
	}
	return env.Comments, nil
}

func (c *Client) CreateDocComment(ctx context.Context, docID string, req CreateDocCommentRequest) (DocComment, error) {
	var out DocComment
	if err := c.PostJSON(ctx, "/api/docs/"+url.PathEscape(docID)+"/comments", req, &out); err != nil {
		return DocComment{}, err
	}
	return out, nil
}

// SetDocCommentResolved resolves (true) or reopens (false) a comment.
func (c *Client) SetDocCommentResolved(ctx context.Context, docID, commentID string, resolved bool) (DocComment, error) {
	verb := "reopen"
	if resolved {
		verb = "resolve"
	}
	var out DocComment
	err := c.PostJSON(ctx, "/api/docs/"+url.PathEscape(docID)+"/comments/"+url.PathEscape(commentID)+"/"+verb, nil, &out)
	return out, err
}

func (c *Client) DeleteDocComment(ctx context.Context, docID, commentID string) error {
	return c.DeleteJSON(ctx, "/api/docs/"+url.PathEscape(docID)+"/comments/"+url.PathEscape(commentID), nil)
}

func (c *Client) ListDocVersions(ctx context.Context, id string) ([]DocVersion, error) {
	var env struct {
		Versions []DocVersion `json:"versions"`
	}
	if err := c.GetJSON(ctx, "/api/docs/"+url.PathEscape(id)+"/versions", &env); err != nil {
		return nil, err
	}
	if env.Versions == nil {
		return []DocVersion{}, nil
	}
	return env.Versions, nil
}

func (c *Client) GetDocVersion(ctx context.Context, id string, number int) (DocVersion, error) {
	var out DocVersion
	if err := c.GetJSON(ctx, fmt.Sprintf("/api/docs/%s/versions/%d", url.PathEscape(id), number), &out); err != nil {
		return DocVersion{}, err
	}
	return out, nil
}

func (c *Client) CreateDocFolder(ctx context.Context, req CreateDocFolderRequest) (DocFolder, error) {
	var out DocFolder
	if err := c.PostJSON(ctx, "/api/doc-folders", req, &out); err != nil {
		return DocFolder{}, err
	}
	return out, nil
}

func (c *Client) RenameDocFolder(ctx context.Context, id, title string) (DocFolder, error) {
	var out DocFolder
	if err := c.PatchJSON(ctx, "/api/doc-folders/"+url.PathEscape(id), map[string]any{"title": title}, &out); err != nil {
		return DocFolder{}, err
	}
	return out, nil
}

// MoveDocFolder moves a folder under parentID (nil = root).
func (c *Client) MoveDocFolder(ctx context.Context, id string, parentID *string) (DocFolder, error) {
	var out DocFolder
	if err := c.PostJSON(ctx, "/api/doc-folders/"+url.PathEscape(id)+"/move", map[string]any{"parent_id": parentID}, &out); err != nil {
		return DocFolder{}, err
	}
	return out, nil
}

func (c *Client) DeleteDocFolder(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/doc-folders/"+url.PathEscape(id), nil)
}

func (c *Client) ReorderDocTree(ctx context.Context, req ReorderDocTreeRequest) error {
	return c.PostJSON(ctx, "/api/docs/reorder", req, nil)
}

func decodeDoc(raw json.RawMessage) (Doc, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Doc *Doc `json:"doc"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Doc != nil {
			return *env.Doc, nil
		}
	}
	var d Doc
	if err := json.Unmarshal(raw, &d); err != nil {
		return Doc{}, fmt.Errorf("decode doc response: %w", err)
	}
	return d, nil
}

func decodeDocSummary(raw json.RawMessage) (DocSummary, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Doc *DocSummary `json:"doc"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Doc != nil {
			return *env.Doc, nil
		}
	}
	var d DocSummary
	if err := json.Unmarshal(raw, &d); err != nil {
		return DocSummary{}, fmt.Errorf("decode doc response: %w", err)
	}
	return d, nil
}

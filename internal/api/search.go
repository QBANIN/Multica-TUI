package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Global search (PRIV-223, matrix row 22): upstream searchIssues /
// searchProjects / searchDocs in packages/core/api/client.ts.
// All take q + optional limit/offset; responses are envelopes.

type SearchIssueResult struct {
	Issue
	MatchSource    string `json:"match_source"`
	MatchedSnippet string `json:"matched_snippet,omitempty"`
}

type SearchProjectResult struct {
	Project
	MatchSource    string  `json:"match_source"`
	MatchedSnippet *string `json:"matched_snippet,omitempty"`
}

// SearchDocResult is one /api/docs/search hit (handler/doc_search.go).
// Only the fields the global search renders are decoded.
type SearchDocResult struct {
	ID             string  `json:"id"`
	WorkspaceID    string  `json:"workspace_id"`
	FolderID       *string `json:"folder_id"`
	Title          string  `json:"title"`
	Visibility     string  `json:"visibility"`
	UpdatedAt      string  `json:"updated_at"`
	MatchSource    string  `json:"match_source"`
	MatchedSnippet *string `json:"matched_snippet,omitempty"`
}

// DefaultSearchLimit caps each global-search section.
const DefaultSearchLimit = 10

func searchPath(base, q string, limit int) string {
	if limit <= 0 {
		limit = DefaultSearchLimit
	}
	return base + "?q=" + url.QueryEscape(q) + "&limit=" + strconv.Itoa(limit)
}

func (c *Client) SearchIssues(ctx context.Context, q string, limit int) ([]SearchIssueResult, error) {
	var env struct {
		Issues []SearchIssueResult `json:"issues"`
	}
	if err := c.GetJSON(ctx, searchPath("/api/issues/search", q, limit), &env); err != nil {
		return nil, err
	}
	if env.Issues == nil {
		return []SearchIssueResult{}, nil
	}
	return env.Issues, nil
}

func (c *Client) SearchProjects(ctx context.Context, q string, limit int) ([]SearchProjectResult, error) {
	var env struct {
		Projects []SearchProjectResult `json:"projects"`
	}
	if err := c.GetJSON(ctx, searchPath("/api/projects/search", q, limit)+"&include_archived=true", &env); err != nil {
		return nil, err
	}
	if env.Projects == nil {
		return []SearchProjectResult{}, nil
	}
	return env.Projects, nil
}

func (c *Client) SearchDocs(ctx context.Context, q string, limit int) ([]SearchDocResult, error) {
	var env struct {
		Docs []SearchDocResult `json:"docs"`
	}
	if err := c.GetJSON(ctx, searchPath("/api/docs/search", q, limit), &env); err != nil {
		return nil, err
	}
	if env.Docs == nil {
		return []SearchDocResult{}, nil
	}
	return env.Docs, nil
}

// SearchAll runs the three searches sequentially (small caps, no
// goroutine churn); the first error wins.
func (c *Client) SearchAll(ctx context.Context, q string, limit int) ([]SearchIssueResult, []SearchProjectResult, []SearchDocResult, error) {
	issues, err := c.SearchIssues(ctx, q, limit)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("search issues: %w", err)
	}
	projects, err := c.SearchProjects(ctx, q, limit)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("search projects: %w", err)
	}
	docs, err := c.SearchDocs(ctx, q, limit)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("search docs: %w", err)
	}
	return issues, projects, docs, nil
}

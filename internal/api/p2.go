package api

import (
	"context"
	"net/url"
)

// P2 parity (PRIV-288): issue pull-request chips, squad activity,
// agent-template catalog, builder conversation, chat context.

// PullRequest is one linked PR shown as a chip in issue detail.
type PullRequest struct {
	ID        string `json:"id"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
	State     string `json:"state"`
	URL       string `json:"url"`
	Branch    string `json:"branch"`
	AuthorID  string `json:"author_id"`
	UpdatedAt string `json:"updated_at"`
}

func (c *Client) IssuePullRequests(ctx context.Context, issueID string) ([]PullRequest, error) {
	var out []PullRequest
	if err := c.GetListJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/pull-requests", "pull_requests", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []PullRequest{}
	}
	return out, nil
}

// ListSquadActivity fetches the squad activity feed (GET /api/squads/:id/activity).
func (c *Client) ListSquadActivity(ctx context.Context, squadID string) ([]ActivityEntry, error) {
	var out []ActivityEntry
	if err := c.GetListJSON(ctx, "/api/squads/"+url.PathEscape(squadID)+"/activity", "activity", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ActivityEntry{}
	}
	return out, nil
}

// AgentTemplate is one catalog entry from GET /api/agent-templates.
// The catalog is fetched, never hardcoded, when the endpoint exists.
type AgentTemplate struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Instructions string `json:"instructions"`
}

func (c *Client) ListAgentTemplates(ctx context.Context) ([]AgentTemplate, error) {
	var out []AgentTemplate
	if err := c.GetListJSON(ctx, "/api/agent-templates", "templates", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []AgentTemplate{}
	}
	return out, nil
}

// AgentBuilderSend posts one user turn to a builder conversation.
func (c *Client) AgentBuilderSend(ctx context.Context, sessionID, body string) (ChatMessage, error) {
	var msg ChatMessage
	if err := c.PostJSON(ctx, "/api/agent-builder/sessions/"+url.PathEscape(sessionID)+"/messages", map[string]string{"content": body}, &msg); err != nil {
		return ChatMessage{}, err
	}
	return msg, nil
}

func (c *Client) AgentBuilderMessages(ctx context.Context, sessionID string) ([]ChatMessage, error) {
	var out []ChatMessage
	if err := c.GetListJSON(ctx, "/api/agent-builder/sessions/"+url.PathEscape(sessionID)+"/messages", "messages", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ChatMessage{}
	}
	return out, nil
}

// SendChatMessageWithContext sends a chat message with an optional quote
// (message id) and project context, as the WebUI composer does.
func (c *Client) SendChatMessageWithContext(ctx context.Context, sessionID, body, quoteID, projectID string) error {
	payload := map[string]string{"content": body}
	if quoteID != "" {
		payload["quote_id"] = quoteID
	}
	if projectID != "" {
		payload["project_id"] = projectID
	}
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/messages", payload, nil)
}

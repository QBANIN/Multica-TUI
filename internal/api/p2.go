package api

import (
	"context"
	"fmt"
	"net/url"
)

// P2 parity (PRIV-289), endpoints verified against upstream
// multica-ai/multica packages/core/api/client.ts: previewWorkspacePlanChange
// (:3674), changeWorkspacePlan (:3695), cancelScheduledWorkspacePlanChange
// (:3721), startWorkspaceTrial (:3734), createDocCollabTicket (:1297).

// SubscriptionTrial mirrors the trial block of the subscription summary.
type SubscriptionTrial struct {
	Kind   string `json:"kind"`    // "active" | "expired" | …
	EndsAt string `json:"ends_at"` // RFC3339
}

// PlanChangePreview mirrors POST /api/cloud-subscriptions/plan-changes/preview.
type PlanChangePreview struct {
	Plan               string  `json:"plan"`
	EffectiveAt        string  `json:"effective_at"`
	ProrationAmount    float64 `json:"proration_amount"`
	Currency           string  `json:"currency"`
	ExpectedVersion    int     `json:"expected_subscription_version"`
	QuotedAt           string  `json:"quoted_at"`
	ScheduledPlan      string  `json:"scheduled_plan"`
	ScheduledEffective string  `json:"scheduled_effective_at"`
}

// ChangePlanResponse mirrors POST /api/cloud-subscriptions/plan-changes.
type ChangePlanResponse struct {
	Plan    string               `json:"plan"`
	Summary *SubscriptionSummary `json:"summary,omitempty"`
}

// PreviewPlanChange quotes changing the workspace plan.
func (c *Client) PreviewPlanChange(ctx context.Context, plan string) (PlanChangePreview, error) {
	var out PlanChangePreview
	body := map[string]any{"plan": plan, "accept_period_end": true}
	if err := c.PostJSON(ctx, "/api/cloud-subscriptions/plan-changes/preview", body, &out); err != nil {
		return PlanChangePreview{}, err
	}
	return out, nil
}

// ChangePlan applies a previously previewed plan change. idempotencyKey
// is sent both in the body and the Idempotency-Key header (upstream).
func (c *Client) ChangePlan(ctx context.Context, plan, idempotencyKey string, preview PlanChangePreview) (ChangePlanResponse, error) {
	var out ChangePlanResponse
	body := map[string]any{
		"plan":                          plan,
		"idempotency_key":               idempotencyKey,
		"expected_subscription_version": preview.ExpectedVersion,
		"quoted_at":                     preview.QuotedAt,
		"accepted_proration_amount":     preview.ProrationAmount,
		"currency":                      preview.Currency,
	}
	if preview.EffectiveAt != "" {
		body["effective_at"] = preview.EffectiveAt
	}
	if err := c.PostJSONHeader(ctx, "/api/cloud-subscriptions/plan-changes", body, &out, map[string]string{"Idempotency-Key": idempotencyKey}); err != nil {
		return ChangePlanResponse{}, err
	}
	return out, nil
}

// CancelScheduledPlanChange drops a scheduled (period-end) plan change.
func (c *Client) CancelScheduledPlanChange(ctx context.Context) error {
	return c.DeleteJSON(ctx, "/api/cloud-subscriptions/plan-changes/scheduled", nil)
}

// StartTrial starts the Business trial (triggerSource, e.g. "tui").
// Returns the fresh subscription summary.
func (c *Client) StartTrial(ctx context.Context, triggerSource string) (*SubscriptionSummary, error) {
	path := "/api/cloud-subscriptions/trial"
	if triggerSource != "" {
		path += "?trigger_source=" + url.QueryEscape(triggerSource)
	}
	var raw struct {
		Summary *SubscriptionSummary `json:"summary,omitempty"`
	}
	if err := c.PostJSON(ctx, path, nil, &raw); err != nil {
		return nil, err
	}
	if raw.Summary != nil {
		return raw.Summary, nil
	}
	return c.GetWorkspaceSubscriptionSummary(ctx)
}

// DocCollabTicket mirrors POST /api/docs/{id}/collab-ticket: whether the
// live (Yjs/WebSocket) editing session is enabled for the doc. The TUI
// polls it for presence; live editing itself stays WebUI-only.
type DocCollabTicket struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url,omitempty"`
	Ticket  string `json:"ticket,omitempty"`
	Expires string `json:"expires_at,omitempty"`
}

// DocCollabTicket asks the server whether live editing is on for a doc.
func (c *Client) DocCollabTicket(ctx context.Context, id string) (DocCollabTicket, error) {
	var out DocCollabTicket
	if err := c.PostJSON(ctx, "/api/docs/"+url.PathEscape(id)+"/collab-ticket", nil, &out); err != nil {
		return DocCollabTicket{}, fmt.Errorf("doc collab ticket: %w", err)
	}
	return out, nil
}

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
	if c.WorkspaceID == "" {
		return []AgentTemplate{}, nil // workspace resolves from the header (PRIV-350)
	}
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

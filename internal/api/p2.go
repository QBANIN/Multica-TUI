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

package api

import (
	"context"
	"net/url"
)

// Pin mirrors upstream PinnedItem (packages/core/types/pin.ts): metadata
// only — title/status are derived from the pinned issue/project.
type Pin struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	UserID      string `json:"user_id"`
	ItemType    string `json:"item_type"` // issue | project | view
	ItemID      string `json:"item_id"`
	Position    int    `json:"position"`
	CreatedAt   string `json:"created_at"`
}

type CreatePinRequest struct {
	ItemType string `json:"item_type"`
	ItemID   string `json:"item_id"`
}

type ReorderItem struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
}

type ReorderPinsRequest struct {
	Items []ReorderItem `json:"items"`
}

// ListPins fetches pins (upstream listPins, include=view opt-in).
func (c *Client) ListPins(ctx context.Context) ([]Pin, error) {
	if c.WorkspaceID == "" {
		return []Pin{}, nil // workspace resolves from the header (PRIV-350)
	}
	var pins []Pin
	if err := c.GetJSON(ctx, "/api/pins?include=view", &pins); err != nil {
		return nil, err
	}
	if pins == nil {
		pins = []Pin{}
	}
	return pins, nil
}

func (c *Client) CreatePin(ctx context.Context, req CreatePinRequest) (Pin, error) {
	var p Pin
	if err := c.PostJSON(ctx, "/api/pins", req, &p); err != nil {
		return Pin{}, err
	}
	return p, nil
}

func (c *Client) DeletePin(ctx context.Context, itemType, itemID string) error {
	return c.DeleteJSON(ctx, "/api/pins/"+url.PathEscape(itemType)+"/"+url.PathEscape(itemID), nil)
}

func (c *Client) ReorderPins(ctx context.Context, req ReorderPinsRequest) error {
	return c.PutJSON(ctx, "/api/pins/reorder", req, nil)
}

type Feedback struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
}

type CreateFeedbackRequest struct {
	Message     string `json:"message"`
	URL         string `json:"url,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Kind        string `json:"kind,omitempty"` // bug | feature | general | praise
}

// CreateFeedback posts feedback (upstream createFeedback, POST /api/feedback).
func (c *Client) CreateFeedback(ctx context.Context, req CreateFeedbackRequest) (Feedback, error) {
	var f Feedback
	if err := c.PostJSON(ctx, "/api/feedback", req, &f); err != nil {
		return Feedback{}, err
	}
	return f, nil
}

// MarkWhatsNewSeen persists the what's-new dismissal (upstream
// markWhatsNewSeen, POST /api/me/whats-new/seen).
func (c *Client) MarkWhatsNewSeen(ctx context.Context, version string) error {
	return c.PostJSON(ctx, "/api/me/whats-new/seen", map[string]string{"version": version}, nil)
}

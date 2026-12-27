package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Label is one workspace label (upstream LabelSchema). Only the fields
// the issue picker renders are decoded.
type Label struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// ListLabels fetches the issue-label catalog (GET /api/labels?resource_type=issue).
// Tolerates a bare array or a {"labels": [...]} envelope.
func (c *Client) ListLabels(ctx context.Context) ([]Label, error) {
	var labels []Label
	if err := c.GetListJSON(ctx, "/api/labels?resource_type=issue", "labels", &labels); err != nil {
		return nil, err
	}
	if labels == nil {
		labels = []Label{}
	}
	return labels, nil
}

// ListIssueLabels fetches labels attached to one issue (GET /api/issues/{id}/labels).
func (c *Client) ListIssueLabels(ctx context.Context, issueID string) ([]Label, error) {
	var labels []Label
	if err := c.GetListJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/labels", "labels", &labels); err != nil {
		return nil, err
	}
	if labels == nil {
		labels = []Label{}
	}
	return labels, nil
}

// AttachLabel attaches one label to an issue (POST /api/issues/{id}/labels).
func (c *Client) AttachLabel(ctx context.Context, issueID, labelID string) ([]Label, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/labels", map[string]string{"label_id": labelID}, &raw); err != nil {
		return nil, err
	}
	return decodeLabelList(raw)
}

// DetachLabel detaches one label from an issue (DELETE /api/issues/{id}/labels/{labelId}).
func (c *Client) DetachLabel(ctx context.Context, issueID, labelID string) ([]Label, error) {
	var raw json.RawMessage
	if err := c.DeleteJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/labels/"+url.PathEscape(labelID), &raw); err != nil {
		return nil, err
	}
	return decodeLabelList(raw)
}

func decodeLabelList(raw json.RawMessage) ([]Label, error) {
	var labels []Label
	if err := cListJSON(raw, "labels", &labels); err != nil {
		return nil, err
	}
	if labels == nil {
		labels = []Label{}
	}
	return labels, nil
}

// cListJSON decodes a bare array or a {"<key>": [...]} envelope into out.
func cListJSON(raw json.RawMessage, key string, out any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return json.Unmarshal([]byte("[]"), out)
	}
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, out); err != nil {
			return fmt.Errorf("decode labels response: %w", err)
		}
		return nil
	}
	env := map[string]json.RawMessage{}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return fmt.Errorf("decode labels response: %w", err)
	}
	arr, ok := env[key]
	if !ok {
		return json.Unmarshal([]byte("[]"), out)
	}
	if err := json.Unmarshal(arr, out); err != nil {
		return fmt.Errorf("decode labels response: %w", err)
	}
	return nil
}

// SetIssueLabels makes the issue's label set exactly want (by label ID):
// it fetches the current set and only attaches/detaches the difference.
// Returns the final label set as reported by the last mutation (or the
// current set when nothing changed).
func (c *Client) SetIssueLabels(ctx context.Context, issueID string, want []string) ([]Label, error) {
	current, err := c.ListIssueLabels(ctx, issueID)
	if err != nil {
		return nil, err
	}
	have := make(map[string]bool, len(current))
	for _, l := range current {
		have[l.ID] = true
	}
	wantSet := make(map[string]bool, len(want))
	for _, id := range want {
		wantSet[id] = true
	}
	result := current
	for _, id := range want {
		if !have[id] {
			if result, err = c.AttachLabel(ctx, issueID, id); err != nil {
				return result, err
			}
		}
	}
	for _, l := range current {
		if !wantSet[l.ID] {
			if result, err = c.DetachLabel(ctx, issueID, l.ID); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

// PropertyOption is one selectable option of a select/multi_select property.
type PropertyOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PropertyConfig carries the option list for choice-type properties.
type PropertyConfig struct {
	Options []PropertyOption `json:"options"`
}

// IssueProperty is one custom-property definition (upstream IssuePropertySchema).
type IssueProperty struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Type   string         `json:"type"`
	Config PropertyConfig `json:"config"`
}

// ListProperties fetches the custom-property catalog (GET /api/properties).
// Tolerates a bare array or a {"properties": [...]} envelope.
func (c *Client) ListProperties(ctx context.Context) ([]IssueProperty, error) {
	var props []IssueProperty
	if err := c.GetListJSON(ctx, "/api/properties?include_archived=false&include_usage=false", "properties", &props); err != nil {
		return nil, err
	}
	if props == nil {
		props = []IssueProperty{}
	}
	return props, nil
}

// SetIssueProperty sets one custom property on an issue
// (PUT /api/issues/{id}/properties/{propertyId}, body {"value": value}).
// Returns the full property-value bag as reported by the server.
func (c *Client) SetIssueProperty(ctx context.Context, issueID, propertyID string, value any) (map[string]any, error) {
	var resp struct {
		Properties map[string]any `json:"properties"`
	}
	if err := c.PutJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/properties/"+url.PathEscape(propertyID), map[string]any{"value": value}, &resp); err != nil {
		return nil, err
	}
	if resp.Properties == nil {
		resp.Properties = map[string]any{}
	}
	return resp.Properties, nil
}

// UnsetIssueProperty clears one custom property from an issue
// (DELETE /api/issues/{id}/properties/{propertyId}).
func (c *Client) UnsetIssueProperty(ctx context.Context, issueID, propertyID string) (map[string]any, error) {
	var resp struct {
		Properties map[string]any `json:"properties"`
	}
	if err := c.DeleteJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/properties/"+url.PathEscape(propertyID), &resp); err != nil {
		return nil, err
	}
	if resp.Properties == nil {
		resp.Properties = map[string]any{}
	}
	return resp.Properties, nil
}

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Settings endpoints (matrix rows 84, 85, 90, 91), verified against
// upstream packages/core/api/client.ts at rev 5090dcb.

// UpdateMeRequest mirrors upstream UpdateMeRequest; empty string clears
// a field, omitted leaves it untouched.
type UpdateMeRequest struct {
	Name               string `json:"name,omitempty"`
	AvatarURL          string `json:"avatar_url,omitempty"`
	Language           string `json:"language,omitempty"`
	ProfileDescription string `json:"profile_description,omitempty"`
	Timezone           string `json:"timezone,omitempty"`
	GitName            string `json:"git_name,omitempty"`
	GitEmail           string `json:"git_email,omitempty"`
}

// SupportedLocales mirrors upstream SUPPORTED_LOCALES
// (packages/core/i18n/types.ts). The TUI picks from this list instead of
// free text; unknown values are left untouched until the user cycles.
var SupportedLocales = []string{"en", "zh-Hans", "zh-Hant", "ko", "ja", "fr", "es", "ru", "pt-BR"}

func (c *Client) UpdateMe(ctx context.Context, req UpdateMeRequest) (User, error) {
	var u User
	err := c.PatchJSON(ctx, "/api/me", req, &u)
	return u, err
}

// MeGitHubConnectResponse is GET /api/me/github/connect.
type MeGitHubConnectResponse struct {
	URL        string `json:"url"`
	Configured bool   `json:"configured"`
}

func (c *Client) MeGitHubConnectURL(ctx context.Context) (MeGitHubConnectResponse, error) {
	var r MeGitHubConnectResponse
	err := c.GetJSON(ctx, "/api/me/github/connect", &r)
	return r, err
}

func (c *Client) DisconnectGitHub(ctx context.Context) (User, error) {
	var u User
	err := c.DeleteJSON(ctx, "/api/me/github", &u)
	return u, err
}

// DeleteAccount posts POST /api/me/deletion {email, code, workspace_ids_to_delete}.
func (c *Client) DeleteAccount(ctx context.Context, email, code string, workspaceIDs []string) error {
	return c.PostJSON(ctx, "/api/me/deletion", map[string]any{
		"email": email, "code": code, "workspace_ids_to_delete": workspaceIDs,
	}, nil)
}

// TwoFactorStatus is GET /api/me/two-factor.
type TwoFactorStatus struct {
	Available              bool    `json:"available"`
	Enabled                bool    `json:"enabled"`
	EnabledAt              *string `json:"enabled_at"`
	RecoveryCodesRemaining int     `json:"recovery_codes_remaining"`
	TotpAvailable          bool    `json:"totp_available"`
	TotpEnabled            bool    `json:"totp_enabled"`
	PasskeysAvailable      bool    `json:"passkeys_available"`
}

func (c *Client) GetTwoFactorStatus(ctx context.Context) (TwoFactorStatus, error) {
	var s TwoFactorStatus
	err := c.GetJSON(ctx, "/api/me/two-factor", &s)
	return s, err
}

// TotpSetup is POST /api/me/two-factor/totp/setup {email_code|method,code}.
type TotpSetup struct {
	Secret     string `json:"secret"`
	OtpAuthURL string `json:"otpauth_url"`
	ExpiresIn  int    `json:"expires_in"`
}

func (c *Client) SetupTotp(ctx context.Context, emailCode string) (TotpSetup, error) {
	var s TotpSetup
	err := c.PostJSON(ctx, "/api/me/two-factor/totp/setup", map[string]string{"email_code": emailCode}, &s)
	return s, err
}

// ConfirmTotp posts POST /api/me/two-factor/totp/confirm {code} and
// returns the one-time recovery codes.
func (c *Client) ConfirmTotp(ctx context.Context, code string) ([]string, error) {
	var r struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := c.PostJSON(ctx, "/api/me/two-factor/totp/confirm", map[string]string{"code": code}, &r); err != nil {
		return nil, err
	}
	return r.RecoveryCodes, nil
}

// DisableTotp posts POST /api/me/two-factor/disable {method:"totp", code}.
func (c *Client) DisableTotp(ctx context.Context, code string) (TwoFactorStatus, error) {
	var s TwoFactorStatus
	err := c.PostJSON(ctx, "/api/me/two-factor/disable", map[string]string{"method": "totp", "code": code}, &s)
	return s, err
}

// NotificationPreferences is GET/PATCH /api/notification-preferences.
// Values are "all"|"muted" per group; others_issues is "all"|"key_updates".
type NotificationPreferences struct {
	WorkspaceID       string            `json:"workspace_id"`
	Preferences       map[string]string `json:"preferences"`
	AutoArchivePrompt bool              `json:"auto_archive_prompt"`
}

func (c *Client) GetNotificationPreferences(ctx context.Context) (NotificationPreferences, error) {
	var p NotificationPreferences
	err := c.GetJSON(ctx, "/api/notification-preferences", &p)
	return p, err
}

func (c *Client) UpdateNotificationPreferences(ctx context.Context, prefs map[string]string) (NotificationPreferences, error) {
	var p NotificationPreferences
	err := c.PatchJSON(ctx, "/api/notification-preferences", map[string]any{"preferences": prefs}, &p)
	return p, err
}

// NotificationGroups are the toggleable preference keys, in UI order.
var NotificationGroups = []string{
	"assignments", "status_changes", "comments", "squad_handoffs",
	"chat_replies", "mentions", "reactions", "updates", "new_issues",
	"agent_activity", "system_notifications",
}

// Label is one entry of GET /api/labels?resource_type=issue.
type Label struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspace_id"`
	ResourceType string `json:"resource_type"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Color        string `json:"color"`
	UsageCount   int    `json:"usage_count"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type CreateLabelRequest struct {
	ResourceType string `json:"resource_type,omitempty"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Color        string `json:"color"`
}

type UpdateLabelRequest struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`
}

func listResponse[T any](raw []byte, key string) ([]T, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var out []T
		if err := json.Unmarshal(trimmed, &out); err != nil {
			return nil, fmt.Errorf("decode %s response: %w", key, err)
		}
		return out, nil
	}
	var holder map[string]json.RawMessage
	// Envelope key is the plural resource name passed by caller.
	if err := json.Unmarshal(trimmed, &holder); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", key, err)
	}
	msg, ok := holder[key]
	if !ok || len(bytes.TrimSpace(msg)) == 0 {
		return []T{}, nil
	}
	var out []T
	if err := json.Unmarshal(msg, &out); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", key, err)
	}
	return out, nil
}

func (c *Client) ListLabels(ctx context.Context, resourceType string) ([]Label, error) {
	if c.WorkspaceID == "" {
		return []Label{}, nil // workspace resolves from the header (PRIV-350)
	}
	if resourceType == "" {
		resourceType = "issue"
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/labels?resource_type="+url.QueryEscape(resourceType), &raw); err != nil {
		return nil, err
	}
	return listResponse[Label](raw, "labels")
}

func (c *Client) CreateLabel(ctx context.Context, req CreateLabelRequest) (Label, error) {
	var l Label
	err := c.PostJSON(ctx, "/api/labels", req, &l)
	return l, err
}

func (c *Client) UpdateLabel(ctx context.Context, id string, req UpdateLabelRequest) (Label, error) {
	var l Label
	err := c.PutJSON(ctx, "/api/labels/"+url.PathEscape(id), req, &l)
	return l, err
}

func (c *Client) DeleteLabel(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/labels/"+url.PathEscape(id), nil)
}

// IssueStatusEntry is one entry of GET /api/issue-statuses.
type IssueStatusEntry struct {
	ID          string  `json:"id"`
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Color       string  `json:"color"`
	Icon        *string `json:"icon"`
	IsSystem    bool    `json:"is_system"`
	ParksAgent  bool    `json:"parks_agent"`
	Position    int     `json:"position"`
	ArchivedAt  *string `json:"archived_at"`
}

type CreateIssueStatusRequest struct {
	Key         string `json:"key,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category"`
	Color       string `json:"color"`
	Icon        string `json:"icon,omitempty"`
	ParksAgent  bool   `json:"parks_agent,omitempty"`
}

type UpdateIssueStatusRequest struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	Color       string `json:"color,omitempty"`
	Icon        string `json:"icon,omitempty"`
	ParksAgent  *bool  `json:"parks_agent,omitempty"`
}

// IssueStatusCategories are the upstream lifecycle categories.
var IssueStatusCategories = []string{"unstarted", "started", "done", "closed"}

func (c *Client) ListIssueStatuses(ctx context.Context, includeArchived bool) ([]IssueStatusEntry, error) {
	if c.WorkspaceID == "" {
		return []IssueStatusEntry{}, nil // workspace resolves from the header (PRIV-350)
	}
	q := ""
	if includeArchived {
		q = "?include_archived=true"
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issue-statuses"+q, &raw); err != nil {
		return nil, err
	}
	return listResponse[IssueStatusEntry](raw, "statuses")
}

func (c *Client) CreateIssueStatus(ctx context.Context, req CreateIssueStatusRequest) (IssueStatusEntry, error) {
	var s IssueStatusEntry
	err := c.PostJSON(ctx, "/api/issue-statuses", req, &s)
	return s, err
}

func (c *Client) UpdateIssueStatus(ctx context.Context, id string, req UpdateIssueStatusRequest) (IssueStatusEntry, error) {
	var s IssueStatusEntry
	err := c.PatchJSON(ctx, "/api/issue-statuses/"+url.PathEscape(id), req, &s)
	return s, err
}

// ArchiveIssueStatus archives (DELETE) an issue status.
func (c *Client) ArchiveIssueStatus(ctx context.Context, id string) (IssueStatusEntry, error) {
	var s IssueStatusEntry
	err := c.DeleteJSON(ctx, "/api/issue-statuses/"+url.PathEscape(id), &s)
	return s, err
}

// IssueProperty is one entry of GET /api/properties.
type IssueProperty struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Icon        string         `json:"icon"`
	Position    int            `json:"position"`
	Archived    bool           `json:"archived"`
	UsageCount  int            `json:"usage_count"`
	Config      PropertyConfig `json:"config"`
}

// PropertyOption / PropertyConfig: selectable options of choice properties.
type PropertyOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type PropertyConfig struct {
	Options []PropertyOption `json:"options"`
}

type CreatePropertyRequest struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
}

type UpdatePropertyRequest struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Archived    *bool  `json:"archived,omitempty"`
}

// IssuePropertyTypes are the upstream property types.
var IssuePropertyTypes = []string{
	"text", "number", "select", "multi_select", "date", "checkbox",
	"url", "actor", "multi_actor", "multi_text", "multi_url",
}

func (c *Client) ListProperties(ctx context.Context, includeArchived bool) ([]IssueProperty, error) {
	if c.WorkspaceID == "" {
		return []IssueProperty{}, nil // workspace resolves from the header (PRIV-350)
	}
	q := "?include_usage=false"
	if includeArchived {
		q = "?include_archived=true&include_usage=false"
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/properties"+q, &raw); err != nil {
		return nil, err
	}
	return listResponse[IssueProperty](raw, "properties")
}

func (c *Client) CreateProperty(ctx context.Context, req CreatePropertyRequest) (IssueProperty, error) {
	var p IssueProperty
	err := c.PostJSON(ctx, "/api/properties", req, &p)
	return p, err
}

func (c *Client) UpdateProperty(ctx context.Context, id string, req UpdatePropertyRequest) (IssueProperty, error) {
	var p IssueProperty
	err := c.PatchJSON(ctx, "/api/properties/"+url.PathEscape(id), req, &p)
	return p, err
}

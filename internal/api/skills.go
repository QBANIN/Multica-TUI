package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// SkillSummary mirrors upstream SkillSummary (packages/core/types/agent.ts):
// the list shape, intentionally without the SKILL.md content body.
type SkillSummary struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspace_id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Visibility  string   `json:"visibility,omitempty"`
	VisibleTo   []string `json:"visible_to,omitempty"`
	CreatedBy   *string  `json:"created_by"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// Skill is the detail shape (upstream Skill): summary plus content/files.
type Skill struct {
	SkillSummary
	Content string      `json:"content"`
	Files   []SkillFile `json:"files"`
}

// SkillFile is one auxiliary file bundled with a skill.
type SkillFile struct {
	ID        string `json:"id"`
	SkillID   string `json:"skill_id"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// SkillVersionSummary mirrors upstream SkillVersionSummary.
type SkillVersionSummary struct {
	ID                  string  `json:"id"`
	SkillID             string  `json:"skill_id"`
	Version             int     `json:"version"`
	Name                string  `json:"name"`
	Source              string  `json:"source"`
	RestoredFromVersion *int    `json:"restored_from_version"`
	CreatedBy           *string `json:"created_by"`
	CreatedAt           string  `json:"created_at"`
}

// SkillVersion adds the snapshot body to a version summary.
type SkillVersion struct {
	SkillVersionSummary
	Description string `json:"description"`
	Content     string `json:"content"`
	Files       []struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	} `json:"files"`
}

// CreateSkillRequest mirrors upstream CreateSkillRequest.
type CreateSkillRequest struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Content     string           `json:"content,omitempty"`
	Visibility  string           `json:"visibility,omitempty"`
	VisibleTo   []string         `json:"visible_to,omitempty"`
	Files       []SkillFileInput `json:"files,omitempty"`
}

// SkillFileInput is one file in a create/update request.
type SkillFileInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// UpdateSkillRequest mirrors upstream UpdateSkillRequest (PUT, partial).
type UpdateSkillRequest struct {
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	Content     *string          `json:"content,omitempty"`
	Visibility  *string          `json:"visibility,omitempty"`
	VisibleTo   []string         `json:"visible_to,omitempty"`
	Files       []SkillFileInput `json:"files,omitempty"`
}

// ImportSkillRequest is the URL import body (upstream importSkill).
type ImportSkillRequest struct {
	URL string `json:"url"`
}

// SkillImportResult is the envelope of POST /api/skills/import.
type SkillImportResult struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Skill  *Skill `json:"skill,omitempty"`
}

// ListSkillSummaries fetches workspace skills (upstream listSkills).
func (c *Client) ListSkillSummaries(ctx context.Context) ([]SkillSummary, error) {
	if c.WorkspaceID == "" {
		return []SkillSummary{}, nil // workspace resolves from the header (PRIV-350)
	}
	var skills []SkillSummary
	if err := c.GetListJSON(ctx, "/api/skills", "skills", &skills); err != nil {
		return nil, err
	}
	if skills == nil {
		skills = []SkillSummary{}
	}
	return skills, nil
}

// GetSkill fetches one skill with its content (upstream getSkill).
func (c *Client) GetSkill(ctx context.Context, id string) (Skill, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/skills/"+url.PathEscape(id), &raw); err != nil {
		return Skill{}, err
	}
	return decodeSkill(raw)
}

// CreateSkill creates a skill (upstream createSkill).
func (c *Client) CreateSkill(ctx context.Context, req CreateSkillRequest) (Skill, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/skills", req, &raw); err != nil {
		return Skill{}, err
	}
	return decodeSkill(raw)
}

// UpdateSkill updates a skill (upstream updateSkill, PUT).
func (c *Client) UpdateSkill(ctx context.Context, id string, req UpdateSkillRequest) (Skill, error) {
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/skills/"+url.PathEscape(id), req, &raw); err != nil {
		return Skill{}, err
	}
	return decodeSkill(raw)
}

// DeleteSkill deletes a skill (upstream deleteSkill).
func (c *Client) DeleteSkill(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/skills/"+url.PathEscape(id), nil)
}

// ImportSkill imports a skill from a URL (upstream importSkill).
func (c *Client) ImportSkill(ctx context.Context, req ImportSkillRequest) (SkillImportResult, error) {
	var res SkillImportResult
	if err := c.PostJSON(ctx, "/api/skills/import", req, &res); err != nil {
		return SkillImportResult{}, err
	}
	return res, nil
}

// RefreshSkill re-downloads the skill from its stored origin
// (upstream refreshSkill).
func (c *Client) RefreshSkill(ctx context.Context, id string) (Skill, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/skills/"+url.PathEscape(id)+"/refresh", nil, &raw); err != nil {
		return Skill{}, err
	}
	return decodeSkill(raw)
}

// ListSkillVersions fetches version metadata, newest first
// (upstream listSkillVersions).
func (c *Client) ListSkillVersions(ctx context.Context, skillID string) ([]SkillVersionSummary, error) {
	var versions []SkillVersionSummary
	if err := c.GetListJSON(ctx, "/api/skills/"+url.PathEscape(skillID)+"/versions", "versions", &versions); err != nil {
		return nil, err
	}
	if versions == nil {
		versions = []SkillVersionSummary{}
	}
	return versions, nil
}

// GetSkillVersion fetches one version snapshot (upstream getSkillVersion).
func (c *Client) GetSkillVersion(ctx context.Context, skillID string, version int) (SkillVersion, error) {
	var v SkillVersion
	if err := c.GetJSON(ctx, fmt.Sprintf("/api/skills/%s/versions/%d", url.PathEscape(skillID), version), &v); err != nil {
		return SkillVersion{}, err
	}
	return v, nil
}

// RestoreSkillVersion writes a version snapshot back (upstream
// restoreSkillVersion); the server records it as a new latest version.
func (c *Client) RestoreSkillVersion(ctx context.Context, skillID string, version int) (Skill, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, fmt.Sprintf("/api/skills/%s/versions/%d/restore", url.PathEscape(skillID), version), nil, &raw); err != nil {
		return Skill{}, err
	}
	return decodeSkill(raw)
}

func decodeSkill(raw json.RawMessage) (Skill, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Skill *Skill `json:"skill"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Skill != nil {
			return *env.Skill, nil
		}
	}
	var s Skill
	if err := json.Unmarshal(raw, &s); err != nil {
		return Skill{}, fmt.Errorf("decode skill response: %w", err)
	}
	return s, nil
}

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// Squad CRUD + members (PRIV-216, matrix rows 58–59). Mirrors upstream
// packages/core/api/client.ts: createSquad/updateSquad/deleteSquad,
// addSquadMember/removeSquadMember/updateSquadMemberRole.

type CreateSquadRequest struct {
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Instructions string `json:"instructions,omitempty"`
	HandoffMode  string `json:"handoff_mode,omitempty"`
	LeaderID     string `json:"leader_id"`
	AvatarURL    string `json:"avatar_url,omitempty"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Instructions string `json:"instructions,omitempty"`
	HandoffMode  string `json:"handoff_mode,omitempty"`
	LeaderID     string `json:"leader_id"`
	AvatarURL    string `json:"avatar_url,omitempty"`
}

type UpdateSquadRequest struct {
	Name         *string `json:"name,omitempty"`
	Description  *string `json:"description,omitempty"`
	Instructions *string `json:"instructions,omitempty"`
	LeaderID     *string `json:"leader_id,omitempty"`
	AvatarURL    *string `json:"avatar_url,omitempty"`
	HandoffMode  *string `json:"handoff_mode,omitempty"`
}

type AddSquadMemberRequest struct {
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
	Role       string `json:"role,omitempty"`
}

type RemoveSquadMemberRequest struct {
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
}

type UpdateSquadMemberRoleRequest struct {
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
	Role       string `json:"role"`
}

// SquadHandoffModes are the upstream values (packages/core/types/squad.ts).
var SquadHandoffModes = []string{"leader", "direct"}

func (c *Client) CreateSquad(ctx context.Context, req CreateSquadRequest) (Squad, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/squads", req, &raw); err != nil {
		return Squad{}, err
	}
	return decodeSquad(raw)
}

func (c *Client) UpdateSquad(ctx context.Context, id string, req UpdateSquadRequest) (Squad, error) {
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/squads/"+url.PathEscape(id), req, &raw); err != nil {
		return Squad{}, err
	}
	return decodeSquad(raw)
}

func (c *Client) DeleteSquad(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/squads/"+url.PathEscape(id), nil)
}

func (c *Client) AddSquadMember(ctx context.Context, squadID string, req AddSquadMemberRequest) (SquadMember, error) {
	var m SquadMember
	if err := c.PostJSON(ctx, "/api/squads/"+url.PathEscape(squadID)+"/members", req, &m); err != nil {
		return SquadMember{}, err
	}
	return m, nil
}

func (c *Client) RemoveSquadMember(ctx context.Context, squadID string, req RemoveSquadMemberRequest) error {
	return c.DeleteWithBodyJSON(ctx, "/api/squads/"+url.PathEscape(squadID)+"/members", req, nil)
}

func (c *Client) UpdateSquadMemberRole(ctx context.Context, squadID string, req UpdateSquadMemberRoleRequest) (SquadMember, error) {
	var m SquadMember
	if err := c.PatchJSON(ctx, "/api/squads/"+url.PathEscape(squadID)+"/members/role", req, &m); err != nil {
		return SquadMember{}, err
	}
	return m, nil
}

func decodeSquad(raw json.RawMessage) (Squad, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Squad *Squad `json:"squad"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Squad != nil {
			return *env.Squad, nil
		}
	}
	var s Squad
	if err := json.Unmarshal(raw, &s); err != nil {
		return Squad{}, fmt.Errorf("decode squad response: %w", err)
	}
	return s, nil
}

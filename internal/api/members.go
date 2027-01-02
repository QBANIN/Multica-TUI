package api

import (
	"context"
	"encoding/json"
	"net/url"
)

// Workspace members and invitations (PRIV-222, matrix rows #18, #19, #9).
// Shapes mirror upstream packages/core/types/workspace.ts and api.ts,
// endpoints mirror packages/core/api/client.ts.

const guestsCapability = "workspace-guests-v1"

// MemberRoles are the upstream MemberRole values.
var MemberRoles = []string{"owner", "admin", "member", "guest"}

// Member is one row of GET /api/workspaces/{id}/members (MemberWithUser).
type Member struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspace_id"`
	UserID      string   `json:"user_id"`
	Role        string   `json:"role"`
	CreatedAt   string   `json:"created_at"`
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	AvatarURL   *string  `json:"avatar_url"`
	ProjectIDs  []string `json:"project_ids,omitempty"`
}

// Invitation is one row of the invitation endpoints.
type Invitation struct {
	ID            string   `json:"id"`
	WorkspaceID   string   `json:"workspace_id"`
	InviterID     string   `json:"inviter_id"`
	InviteeEmail  string   `json:"invitee_email"`
	InviteeUserID *string  `json:"invitee_user_id"`
	Role          string   `json:"role"`
	Status        string   `json:"status"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
	ExpiresAt     string   `json:"expires_at"`
	InviterName   string   `json:"inviter_name,omitempty"`
	InviterEmail  string   `json:"inviter_email,omitempty"`
	WorkspaceName string   `json:"workspace_name,omitempty"`
	ProjectIDs    []string `json:"project_ids,omitempty"`
}

// ShareLink is one row of GET /api/workspaces/{id}/share-links.
type ShareLink struct {
	ID           string  `json:"id"`
	WorkspaceID  string  `json:"workspace_id"`
	Code         string  `json:"code"`
	CreatedBy    string  `json:"created_by"`
	Role         string  `json:"role"`
	ExpiresAt    *string `json:"expires_at"`
	MaxUses      *int    `json:"max_uses"`
	UseCount     int     `json:"use_count"`
	IsActive     bool    `json:"is_active"`
	CreatedAt    string  `json:"created_at"`
	CreatorName  string  `json:"creator_name,omitempty"`
	CreatorEmail string  `json:"creator_email,omitempty"`
}

// CreateMemberRequest mirrors upstream CreateMemberRequest. POST
// /api/workspaces/{id}/members creates an invitation, not a member.
type CreateMemberRequest struct {
	Email      string   `json:"email"`
	Role       string   `json:"role,omitempty"`
	ProjectIDs []string `json:"project_ids,omitempty"`
}

// UpdateMemberRequest mirrors upstream UpdateMemberRequest.
type UpdateMemberRequest struct {
	Role       string   `json:"role"`
	ProjectIDs []string `json:"project_ids,omitempty"`
}

func (c *Client) wsPath(parts ...string) string {
	p := "/api/workspaces/" + url.PathEscape(c.WorkspaceID)
	for _, s := range parts {
		p += "/" + url.PathEscape(s)
	}
	return p
}

// getListHeader is GetListJSON with the guests capability header.
func (c *Client) getListHeader(ctx context.Context, path, key string, out any) error {
	var raw json.RawMessage
	if err := c.GetJSONWithHeader(ctx, path, map[string]string{"X-Client-Capabilities": guestsCapability}, &raw); err != nil {
		return err
	}
	// Reuse GetListJSON's envelope logic by decoding the same raw bytes.
	return decodeList(raw, key, out)
}

// ListMembers fetches workspace members (upstream listMembers).
func (c *Client) ListMembers(ctx context.Context) ([]Member, error) {
	if c.WorkspaceID == "" {
		return []Member{}, nil // workspace resolves from the header (PRIV-350)
	}
	var members []Member
	if err := c.getListHeader(ctx, c.wsPath("members"), "members", &members); err != nil {
		return nil, err
	}
	if members == nil {
		members = []Member{}
	}
	return members, nil
}

// CreateMember invites one email (upstream createMember).
func (c *Client) CreateMember(ctx context.Context, req CreateMemberRequest) (Invitation, error) {
	var inv Invitation
	if err := c.PostJSON(ctx, c.wsPath("members"), req, &inv); err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// UpdateMember changes a member's role (upstream updateMember, PATCH).
func (c *Client) UpdateMember(ctx context.Context, memberID string, req UpdateMemberRequest) (Member, error) {
	var m Member
	if err := c.PatchJSON(ctx, c.wsPath("members", memberID), req, &m); err != nil {
		return Member{}, err
	}
	return m, nil
}

// SetMemberProjects replaces a member's project access (upstream
// setMemberProjects, PUT .../projects).
func (c *Client) SetMemberProjects(ctx context.Context, memberID string, projectIDs []string) (Member, error) {
	var m Member
	if err := c.PutJSON(ctx, c.wsPath("members", memberID, "projects"), map[string]any{"project_ids": projectIDs}, &m); err != nil {
		return Member{}, err
	}
	return m, nil
}

// DeleteMember removes a member (upstream deleteMember).
func (c *Client) DeleteMember(ctx context.Context, memberID string) error {
	return c.DeleteJSON(ctx, c.wsPath("members", memberID), nil)
}

// LeaveWorkspace leaves the workspace (upstream leaveWorkspace).
func (c *Client) LeaveCurrentWorkspace(ctx context.Context) error {
	return c.PostJSON(ctx, c.wsPath("leave"), nil, nil)
}

// ListWorkspaceInvitations fetches pending workspace invitations
// (upstream listWorkspaceInvitations).
func (c *Client) ListWorkspaceInvitations(ctx context.Context) ([]Invitation, error) {
	if c.WorkspaceID == "" {
		return []Invitation{}, nil // workspace resolves from the header (PRIV-350)
	}
	var invs []Invitation
	if err := c.getListHeader(ctx, c.wsPath("invitations"), "invitations", &invs); err != nil {
		return nil, err
	}
	if invs == nil {
		invs = []Invitation{}
	}
	return invs, nil
}

// RevokeInvitation revokes one workspace invitation.
func (c *Client) RevokeInvitation(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, c.wsPath("invitations", id), nil)
}

// ListMyInvitations fetches invitations addressed to the current user.
func (c *Client) ListMyInvitations(ctx context.Context) ([]Invitation, error) {
	if c.WorkspaceID == "" {
		return []Invitation{}, nil // workspace resolves from the header (PRIV-350)
	}
	var invs []Invitation
	if err := c.GetListJSON(ctx, "/api/invitations", "invitations", &invs); err != nil {
		return nil, err
	}
	if invs == nil {
		invs = []Invitation{}
	}
	return invs, nil
}

// GetInvitation previews one invitation by ID (upstream getInvitation).
func (c *Client) GetInvitation(ctx context.Context, id string) (Invitation, error) {
	var inv Invitation
	if err := c.GetJSON(ctx, "/api/invitations/"+url.PathEscape(id), &inv); err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// AcceptInvitation accepts one invitation (upstream acceptInvitation).
func (c *Client) AcceptInvitation(ctx context.Context, id string) (Member, error) {
	var m Member
	if err := c.PostJSON(ctx, "/api/invitations/"+url.PathEscape(id)+"/accept", nil, &m); err != nil {
		return Member{}, err
	}
	return m, nil
}

// DeclineInvitation declines one invitation (upstream declineInvitation).
func (c *Client) DeclineInvitation(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/invitations/"+url.PathEscape(id)+"/decline", nil, nil)
}

// CreateShareLink mints a join link (upstream createShareLink).
func (c *Client) CreateShareLink(ctx context.Context, role string) (ShareLink, error) {
	var link ShareLink
	if err := c.PostJSON(ctx, c.wsPath("share-links"), map[string]any{"role": role}, &link); err != nil {
		return ShareLink{}, err
	}
	return link, nil
}

// ListShareLinks fetches share links (upstream listShareLinks).
func (c *Client) ListShareLinks(ctx context.Context) ([]ShareLink, error) {
	if c.WorkspaceID == "" {
		return []ShareLink{}, nil // workspace resolves from the header (PRIV-350)
	}
	var links []ShareLink
	if err := c.GetListJSON(ctx, c.wsPath("share-links"), "share_links", &links); err != nil {
		return nil, err
	}
	if links == nil {
		links = []ShareLink{}
	}
	return links, nil
}

// RevokeShareLink revokes one share link (upstream revokeShareLink).
func (c *Client) RevokeShareLink(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, c.wsPath("share-links", id), nil)
}

package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestMembersEndpoints(t *testing.T) {
	var paths, methods []string
	var capHdr, body string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		methods = append(methods, r.Method)
		capHdr = r.Header.Get("X-Client-Capabilities")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/members") {
			b := make([]byte, 64)
			n, _ := r.Body.Read(b)
			body = string(b[:n])
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/workspaces/ws-9/members" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"members":[{"id":"m1","name":"Ann","email":"a@x.io","role":"admin","project_ids":["p1"]}]}`))
		case r.URL.Path == "/api/workspaces/ws-9/members" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":"i1","invitee_email":"b@x.io","role":"member","status":"pending"}`))
		case r.URL.Path == "/api/workspaces/ws-9/members/m1" && r.Method == http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":"m1","name":"Ann","role":"member"}`))
		case r.URL.Path == "/api/workspaces/ws-9/members/m1/projects":
			_, _ = w.Write([]byte(`{"id":"m1","role":"guest","project_ids":["p1","p2"]}`))
		case r.URL.Path == "/api/workspaces/ws-9/members/m1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/workspaces/ws-9/leave":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/workspaces/ws-9/invitations" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[{"id":"i1","invitee_email":"b@x.io","role":"member","status":"pending"}]`))
		case r.URL.Path == "/api/workspaces/ws-9/invitations/i1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/invitations":
			_, _ = w.Write([]byte(`{"invitations":[{"id":"i2","workspace_name":"WS","invitee_email":"me@x.io","status":"pending"}]}`))
		case r.URL.Path == "/api/invitations/i2":
			_, _ = w.Write([]byte(`{"id":"i2","workspace_name":"WS","invitee_email":"me@x.io","role":"member","status":"pending","expires_at":"2027-01-01T00:00:00Z"}`))
		case r.URL.Path == "/api/invitations/i2/accept":
			_, _ = w.Write([]byte(`{"id":"m2","name":"Me","role":"member"}`))
		case r.URL.Path == "/api/invitations/i2/decline":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/workspaces/ws-9/share-links" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"share_links":[{"id":"l1","code":"abc123","role":"member","is_active":true,"use_count":2}]}`))
		case r.URL.Path == "/api/workspaces/ws-9/share-links" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":"l2","code":"xyz","role":"member","is_active":true}`))
		case r.URL.Path == "/api/workspaces/ws-9/share-links/l1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})

	ctx := context.Background()
	ms, err := c.ListMembers(ctx)
	if err != nil || len(ms) != 1 || ms[0].Role != "admin" || len(ms[0].ProjectIDs) != 1 {
		t.Fatalf("members = %+v err=%v", ms, err)
	}
	if capHdr != "workspace-guests-v1" {
		t.Errorf("capability header = %q", capHdr)
	}
	if _, err := c.CreateMember(ctx, CreateMemberRequest{Email: "b@x.io", Role: "member"}); err != nil || !strings.Contains(body, `"email":"b@x.io"`) {
		t.Fatalf("create err=%v body=%s", err, body)
	}
	if m, err := c.UpdateMember(ctx, "m1", UpdateMemberRequest{Role: "member"}); err != nil || m.Role != "member" {
		t.Fatalf("update = %+v err=%v", m, err)
	}
	if m, err := c.SetMemberProjects(ctx, "m1", []string{"p1", "p2"}); err != nil || len(m.ProjectIDs) != 2 {
		t.Fatalf("set projects = %+v err=%v", m, err)
	}
	if err := c.DeleteMember(ctx, "m1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := c.LeaveCurrentWorkspace(ctx); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if invs, err := c.ListWorkspaceInvitations(ctx); err != nil || len(invs) != 1 {
		t.Fatalf("ws invitations = %+v err=%v", invs, err)
	}
	if err := c.RevokeInvitation(ctx, "i1"); err != nil {
		t.Fatalf("revoke invitation: %v", err)
	}
	if invs, err := c.ListMyInvitations(ctx); err != nil || len(invs) != 1 || invs[0].WorkspaceName != "WS" {
		t.Fatalf("my invitations = %+v err=%v", invs, err)
	}
	if inv, err := c.GetInvitation(ctx, "i2"); err != nil || inv.ExpiresAt == "" {
		t.Fatalf("get invitation = %+v err=%v", inv, err)
	}
	if _, err := c.AcceptInvitation(ctx, "i2"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if err := c.DeclineInvitation(ctx, "i2"); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if links, err := c.ListShareLinks(ctx); err != nil || len(links) != 1 || links[0].Code != "abc123" {
		t.Fatalf("share links = %+v err=%v", links, err)
	}
	if l, err := c.CreateShareLink(ctx, "member"); err != nil || l.Code != "xyz" {
		t.Fatalf("create link = %+v err=%v", l, err)
	}
	if err := c.RevokeShareLink(ctx, "l1"); err != nil {
		t.Fatalf("revoke link: %v", err)
	}
	joined := strings.Join(paths, "\n")
	for _, want := range []string{"/api/workspaces/ws-9/members", "/api/workspaces/ws-9/members/m1/projects", "/api/workspaces/ws-9/leave", "/api/invitations/i2/accept", "/api/workspaces/ws-9/share-links/l1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("paths missing %q", want)
		}
	}
	_ = methods
}

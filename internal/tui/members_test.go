package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func memModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	var created api.CreateMemberRequest
	var updated api.UpdateMemberRequest
	var setIDs []string
	m = m.WithMembers(
		func(context.Context) ([]api.Member, error) {
			return []api.Member{
				{ID: "m1", Name: "Ann", Email: "a@x.io", Role: "admin", ProjectIDs: []string{"p1"}},
				{ID: "m2", Name: "Bob", Email: "b@x.io", Role: "member"},
			}, nil
		},
		func(_ context.Context, req api.CreateMemberRequest) (api.Invitation, error) {
			created = req
			return api.Invitation{ID: "i1", InviteeEmail: req.Email, Role: req.Role, Status: "pending"}, nil
		},
		func(_ context.Context, _ string, req api.UpdateMemberRequest) (api.Member, error) {
			updated = req
			return api.Member{ID: "m1", Name: "Ann", Email: "a@x.io", Role: req.Role, ProjectIDs: []string{"p1"}}, nil
		},
		func(_ context.Context, _ string, ids []string) (api.Member, error) {
			setIDs = ids
			return api.Member{ID: "m1", Name: "Ann", Role: "member", ProjectIDs: ids}, nil
		},
		func(context.Context, string) error { return nil },
		func(context.Context) error { return nil },
		func(context.Context) ([]api.Invitation, error) {
			return []api.Invitation{{ID: "i1", InviteeEmail: "c@x.io", Role: "member", Status: "pending"}}, nil
		},
		func(context.Context, string) error { return nil },
		func(context.Context) ([]api.Invitation, error) {
			return []api.Invitation{{ID: "i2", WorkspaceName: "WS", InviteeEmail: "me@x.io", Role: "member", Status: "pending"}}, nil
		},
		func(context.Context, string) (api.Invitation, error) {
			return api.Invitation{ID: "i2", WorkspaceName: "WS", InviteeEmail: "me@x.io", Role: "member", Status: "pending", ExpiresAt: "2027-01-01T00:00:00Z", InviterName: "Ann"}, nil
		},
		func(context.Context, string) (api.Member, error) { return api.Member{ID: "m9", Name: "Me"}, nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string) (api.ShareLink, error) {
			return api.ShareLink{ID: "l2", Code: "newcode", Role: "member", IsActive: true}, nil
		},
		func(context.Context) ([]api.ShareLink, error) {
			return []api.ShareLink{{ID: "l1", Code: "abc123", Role: "member", IsActive: true, UseCount: 2}}, nil
		},
		func(context.Context, string) error { return nil },
	)
	m = m.WithProjects(
		func(context.Context) ([]api.Project, error) {
			return []api.Project{{ID: "p1", Title: "Alpha", Status: "planned"}}, nil
		}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	m2, cmd := m.gotoScreen(ScreenMembers)
	m = drain(t, m2, cmd)
	if m.currentScreen != ScreenMembers {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	if len(m.wsMemList) != 2 || len(m.wsInvitations) != 1 || len(m.wsMyInvitations) != 1 || len(m.wsShareLinks) != 1 {
		t.Fatalf("loaded members=%v invs=%v my=%v links=%v err=%v", m.wsMemList, m.wsInvitations, m.wsMyInvitations, m.wsShareLinks, m.wsErr)
	}
	_ = created
	_ = updated
	_ = setIDs
	return m
}

func TestMembersListDetailAndRole(t *testing.T) {
	m := memModel(t)
	if !strings.Contains(m.renderString(), "Ann") || !strings.Contains(m.renderString(), "[admin]") {
		t.Errorf("list view missing member:\n%s", m.renderString())
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsMemberDetail || m.wsMemDetail.Name != "Ann" {
		t.Fatalf("detail mode=%v member=%+v", m.wsMode, m.wsMemDetail)
	}
	if !strings.Contains(m.renderString(), "projects: Alpha") {
		t.Errorf("detail view missing project name:\n%s", m.renderString())
	}
	m = wsGo(t, m, "e")
	if m.wsMode != wsMemberRole {
		t.Fatalf("role form mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "R") // admin -> member
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsMemberDetail {
		t.Fatalf("after role save mode = %v err=%v", m.wsMode, m.memErr)
	}
	if m.wsMemDetail.Role != "member" {
		t.Fatalf("detail role after save = %q (stale)", m.wsMemDetail.Role)
	}
	// member projects picker
	m = wsGo(t, m, "p")
	if m.wsMode != wsMemberProjects {
		t.Fatalf("projects mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsMemberDetail {
		t.Fatalf("after projects save mode = %v err=%v", m.wsMode, m.memErr)
	}
	if len(m.wsMemDetail.ProjectIDs) != 1 || m.wsMemDetail.ProjectIDs[0] != "p1" {
		t.Fatalf("detail projects after save = %v (stale)", m.wsMemDetail.ProjectIDs)
	}
}

func TestMembersInviteForm(t *testing.T) {
	m := memModel(t)
	m = wsGo(t, m, "n")
	if m.wsMode != wsMemberForm {
		t.Fatalf("invite mode = %v", m.wsMode)
	}
	for _, r := range "new@x.io" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList {
		t.Fatalf("after invite mode = %v err=%v", m.wsMode, m.memErr)
	}
	if !strings.Contains(m.wsNotice, "Invitation sent") {
		t.Errorf("notice = %q", m.wsNotice)
	}
}

func TestMembersTabsInvitationsAndMy(t *testing.T) {
	m := memModel(t)
	m = wsGo(t, m, "a") // invitations
	if m.wsTab != 1 || !strings.Contains(m.renderString(), "c@x.io") {
		t.Fatalf("tab1 tab=%d view:\n%s", m.wsTab, m.renderString())
	}
	m = wsGo(t, m, "a") // my invitations
	if m.wsTab != 2 {
		t.Fatalf("tab = %d", m.wsTab)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsMyInvDetail || !m.memInvMine || m.wsMemInv.WorkspaceName != "WS" {
		t.Fatalf("my inv detail mode=%v mine=%v inv=%+v", m.wsMode, m.memInvMine, m.wsMemInv)
	}
	m = wsGo(t, m, "a") // accept
	if m.wsMode != wsList {
		t.Fatalf("after accept mode = %v err=%v", m.wsMode, m.memErr)
	}
	// share links tab (accept left us on tab 2)
	m = wsGo(t, m, "a")
	if m.wsTab != 3 || !strings.Contains(m.renderString(), "abc123") {
		t.Fatalf("tab3 tab=%d view:\n%s", m.wsTab, m.renderString())
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsShareForm {
		t.Fatalf("share form mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "ctrl+s")
	if !strings.Contains(m.wsNotice, "newcode") {
		t.Errorf("share notice = %q", m.wsNotice)
	}
}

func TestMembersDeleteConfirm(t *testing.T) {
	m := memModel(t)
	m = wsGo(t, m, "d")
	if m.wsMode != wsMemberConfirm {
		t.Fatalf("confirm mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsList {
		t.Fatalf("after delete mode = %v err=%v", m.wsMode, m.memErr)
	}
	_ = keyMsg{}
}

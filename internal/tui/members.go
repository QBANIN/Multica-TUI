package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Members screen (PRIV-222, matrix rows #18, #19, #9): workspace members
// (list/invite/role/remove/member projects), workspace invitations
// (list/revoke) with share links, and my invitations (preview/accept/
// decline). Tabs (a): 0 members, 1 invitations, 2 my invitations, 3 links.

type MembersFunc func(ctx context.Context) ([]api.Member, error)
type CreateMemberFunc func(ctx context.Context, req api.CreateMemberRequest) (api.Invitation, error)
type UpdateMemberFunc func(ctx context.Context, id string, req api.UpdateMemberRequest) (api.Member, error)
type SetMemberProjectsFunc func(ctx context.Context, id string, projectIDs []string) (api.Member, error)
type DeleteMemberFunc func(ctx context.Context, id string) error
type LeaveCurrentWorkspaceFunc func(ctx context.Context) error
type WorkspaceInvitationsFunc func(ctx context.Context) ([]api.Invitation, error)
type RevokeInvitationFunc func(ctx context.Context, id string) error
type MyInvitationsFunc func(ctx context.Context) ([]api.Invitation, error)
type GetInvitationFunc func(ctx context.Context, id string) (api.Invitation, error)
type AcceptInvitationFunc func(ctx context.Context, id string) (api.Member, error)
type DeclineInvitationFunc func(ctx context.Context, id string) error
type CreateShareLinkFunc func(ctx context.Context, role string) (api.ShareLink, error)
type ShareLinksFunc func(ctx context.Context) ([]api.ShareLink, error)
type RevokeShareLinkFunc func(ctx context.Context, id string) error

func (m Model) WithMembers(list MembersFunc, create CreateMemberFunc, update UpdateMemberFunc, setProjects SetMemberProjectsFunc, del DeleteMemberFunc, leave LeaveCurrentWorkspaceFunc, wsInvs WorkspaceInvitationsFunc, revokeInv RevokeInvitationFunc, myInvs MyInvitationsFunc, getInv GetInvitationFunc, accept AcceptInvitationFunc, decline DeclineInvitationFunc, createLink CreateShareLinkFunc, links ShareLinksFunc, revokeLink RevokeShareLinkFunc) Model {
	m.memListFn, m.memCreateFn, m.memUpdateFn, m.memSetProjFn, m.memDeleteFn = list, create, update, setProjects, del
	m.memLeaveFn, m.memWsInvFn, m.memRevokeInvFn, m.memMyInvFn = leave, wsInvs, revokeInv, myInvs
	m.memGetInvFn, m.memAcceptFn, m.memDeclineFn = getInv, accept, decline
	m.memCreateLinkFn, m.memLinksFn, m.memRevokeLinkFn = createLink, links, revokeLink
	return m
}

type memLoadedMsg struct {
	members     []api.Member
	invitations []api.Invitation
	my          []api.Invitation
	links       []api.ShareLink
	projects    []api.Project
	err         error
}
type memInvMsg struct {
	inv api.Invitation
	err error
}
type memActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool
	link    *api.ShareLink
	member  api.Member // returned Member for role/projects refresh
}

func (m Model) memListCmd() tea.Cmd {
	return func() tea.Msg {
		var msg memLoadedMsg
		call := func(err error) bool {
			if msg.err == nil {
				msg.err = err
			}
			return err != nil
		}
		if m.memListFn == nil {
			call(fmt.Errorf("no members function"))
		} else if v, err := m.memListFn(context.Background()); err != nil {
			call(err)
		} else {
			msg.members = v
		}
		if m.memWsInvFn != nil {
			if v, err := m.memWsInvFn(context.Background()); err != nil {
				call(err)
			} else {
				msg.invitations = v
			}
		}
		if m.memMyInvFn != nil {
			if v, err := m.memMyInvFn(context.Background()); err != nil {
				call(err)
			} else {
				msg.my = v
			}
		}
		if m.memLinksFn != nil {
			if v, err := m.memLinksFn(context.Background()); err != nil {
				call(err)
			} else {
				msg.links = v
			}
		}
		if m.projListFn != nil {
			if v, err := m.projListFn(context.Background()); err == nil {
				msg.projects = v
			}
		}
		return msg
	}
}

func (m Model) applyMemLoaded(msg memLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	if msg.err != nil {
		m.wsErr, m.wsErrScreen = msg.err, m.currentScreen
		return m, m.apiErrorCmd("members", msg.err)
	}
	m.wsFetched = true
	if m.wsErrScreen == m.currentScreen {
		m.wsErr = nil
	}
	m.wsMemList, m.wsInvitations, m.wsMyInvitations, m.wsShareLinks = msg.members, msg.invitations, msg.my, msg.links
	if m.wsMemList == nil {
		m.wsMemList = []api.Member{}
	}
	if m.wsInvitations == nil {
		m.wsInvitations = []api.Invitation{}
	}
	if m.wsMyInvitations == nil {
		m.wsMyInvitations = []api.Invitation{}
	}
	if m.wsShareLinks == nil {
		m.wsShareLinks = []api.ShareLink{}
	}
	if msg.projects != nil {
		m.wsProjects = msg.projects
	}
	if m.wsMode == wsMemberDetail {
		m, _ = m.memOpenMember(m.wsMemDetail.ID)
	}
	m.clampWSList()
	return m, nil
}

func (m Model) applyMemAction(msg memActionMsg) (Model, tea.Cmd) {
	m.memSaving = false
	if msg.err != nil {
		m.memErr = msg.err
		return m, nil
	}
	m.memErr, m.wsNotice = nil, msg.notice
	if msg.link != nil {
		m.wsNotice += " code: " + msg.link.Code
	}
	if msg.toList {
		m.wsMode = wsList
		return m, m.memListCmd()
	}
	if msg.refresh {
		if m.wsMode == wsMyInvDetail {
			return m.memOpenInv(m.wsMemInv.ID, m.memInvMine)
		}
		if msg.member.ID != "" {
			for i, mb := range m.wsMemList {
				if mb.ID == msg.member.ID {
					m.wsMemList[i] = msg.member
				}
			}
			if m.wsMemDetail.ID == msg.member.ID {
				m.wsMemDetail = msg.member
			}
		}
		return m.memOpenMember(m.wsMemDetail.ID)
	}
	return m, m.memListCmd()
}

func (m Model) applyMemInv(msg memInvMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr, m.wsMemInv = nil, msg.inv
	return m, nil
}

func (m Model) memOpenMember(id string) (Model, tea.Cmd) {
	for _, mb := range m.wsMemList {
		if mb.ID == id {
			m.wsMode, m.wsMemDetail, m.wsCursor, m.wsScroll = wsMemberDetail, mb, 0, 0
			return m, nil
		}
	}
	return m, nil
}

func (m Model) memOpenInv(id string, mine bool) (Model, tea.Cmd) {
	m.wsMode, m.memInvMine, m.wsDetailID, m.wsDetailLoading = wsMyInvDetail, mine, id, true
	f := m.memGetInvFn
	return m, func() tea.Msg {
		if f == nil {
			return memInvMsg{err: fmt.Errorf("no invitation function")}
		}
		inv, err := f(context.Background(), id)
		return memInvMsg{inv: inv, err: err}
	}
}

func (m Model) memInviteForm() Model {
	nt := textarea.New()
	nt.Placeholder = "Invitee email"
	m.memEmail, m.memRole, m.memPick, m.memPickCursor = &nt, "member", nil, 0
	nt.Focus()
	m.memErr, m.wsMode = nil, wsMemberForm
	m.memEmail = &nt
	return m
}

func (m Model) memRoleForm(mb api.Member) Model {
	m.wsMode, m.memRole, m.memFormID, m.memFormMember = wsMemberRole, mb.Role, mb.ID, mb
	m.memErr = nil
	return m
}

func (m Model) memProjectsForm(mb api.Member) Model {
	m.wsMode, m.memFormID, m.memFormMember, m.memPickCursor = wsMemberProjects, mb.ID, mb, 0
	m.memPick = make([]bool, len(m.wsProjects))
	for i, p := range m.wsProjects {
		for _, id := range mb.ProjectIDs {
			if id == p.ID {
				m.memPick[i] = true
			}
		}
	}
	m.memErr = nil
	return m
}

func (m Model) memSelectedProjects() []string {
	var out []string
	for i, p := range m.wsProjects {
		if i < len(m.memPick) && m.memPick[i] {
			out = append(out, p.ID)
		}
	}
	return out
}

func (m Model) memConfirmCmd(action, id string) (Model, tea.Cmd) {
	m.wsMode, m.memConfirm, m.memConfirmID = wsMemberConfirm, action, id
	return m, nil
}

func (m Model) memDoConfirm() (Model, tea.Cmd) {
	action, id := m.memConfirm, m.memConfirmID
	return m, func() tea.Msg {
		switch action {
		case "delete":
			if m.memDeleteFn == nil {
				return memActionMsg{err: fmt.Errorf("no delete function")}
			}
			if err := m.memDeleteFn(context.Background(), id); err != nil {
				return memActionMsg{err: err}
			}
			return memActionMsg{notice: "Member removed", toList: true}
		case "revoke-inv":
			if m.memRevokeInvFn == nil {
				return memActionMsg{err: fmt.Errorf("no revoke function")}
			}
			if err := m.memRevokeInvFn(context.Background(), id); err != nil {
				return memActionMsg{err: err}
			}
			return memActionMsg{notice: "Invitation revoked", toList: true}
		case "revoke-link":
			if m.memRevokeLinkFn == nil {
				return memActionMsg{err: fmt.Errorf("no revoke function")}
			}
			if err := m.memRevokeLinkFn(context.Background(), id); err != nil {
				return memActionMsg{err: err}
			}
			return memActionMsg{notice: "Share link revoked", toList: true}
		case "decline":
			if m.memDeclineFn == nil {
				return memActionMsg{err: fmt.Errorf("no decline function")}
			}
			if err := m.memDeclineFn(context.Background(), id); err != nil {
				return memActionMsg{err: err}
			}
			return memActionMsg{notice: "Invitation declined", toList: true}
		case "leave":
			if m.memLeaveFn == nil {
				return memActionMsg{err: fmt.Errorf("no leave function")}
			}
			if err := m.memLeaveFn(context.Background()); err != nil {
				return memActionMsg{err: err}
			}
			return memActionMsg{notice: "Left workspace", toList: true}
		}
		return memActionMsg{notice: "Done", toList: true}
	}
}

func (m Model) memSubmitInvite() (Model, tea.Cmd) {
	email := strings.TrimSpace(m.memEmail.Value())
	if email == "" {
		m.memErr = fmt.Errorf("email is required")
		return m, nil
	}
	m.memSaving = true
	req := api.CreateMemberRequest{Email: email, Role: m.memRole}
	if m.memRole == "guest" {
		req.ProjectIDs = m.memSelectedProjects()
	}
	f := m.memCreateFn
	return m, func() tea.Msg {
		if f == nil {
			return memActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := f(context.Background(), req); err != nil {
			return memActionMsg{err: err}
		}
		return memActionMsg{notice: "Invitation sent", toList: true}
	}
}

func (m Model) memSubmitRole() (Model, tea.Cmd) {
	m.memSaving = true
	id, role, mb := m.memFormID, m.memRole, m.memFormMember
	f := m.memUpdateFn
	return m, func() tea.Msg {
		if f == nil {
			return memActionMsg{err: fmt.Errorf("no update function")}
		}
		req := api.UpdateMemberRequest{Role: role}
		if role == "guest" {
			req.ProjectIDs = mb.ProjectIDs
		}
		mb, err := f(context.Background(), id, req)
		if err != nil {
			return memActionMsg{err: err}
		}
		return memActionMsg{notice: "Role updated", refresh: true, member: mb}
	}
}

func (m Model) memSubmitProjects() (Model, tea.Cmd) {
	m.memSaving = true
	id, ids, f := m.memFormID, m.memSelectedProjects(), m.memSetProjFn
	return m, func() tea.Msg {
		if f == nil {
			return memActionMsg{err: fmt.Errorf("no set-projects function")}
		}
		mb, err := f(context.Background(), id, ids)
		if err != nil {
			return memActionMsg{err: err}
		}
		return memActionMsg{notice: "Member projects updated", refresh: true, member: mb}
	}
}

func (m Model) memSubmitShare() (Model, tea.Cmd) {
	m.memSaving = true
	role, f := m.memRole, m.memCreateLinkFn
	return m, func() tea.Msg {
		if f == nil {
			return memActionMsg{err: fmt.Errorf("no create-link function")}
		}
		link, err := f(context.Background(), role)
		if err != nil {
			return memActionMsg{err: err}
		}
		return memActionMsg{notice: "Share link created", toList: true, link: &link}
	}
}

func (m Model) memAccept() (Model, tea.Cmd) {
	m.memSaving = true
	id, f := m.wsMemInv.ID, m.memAcceptFn
	return m, func() tea.Msg {
		if f == nil {
			return memActionMsg{err: fmt.Errorf("no accept function")}
		}
		if _, err := f(context.Background(), id); err != nil {
			return memActionMsg{err: err}
		}
		return memActionMsg{notice: "Invitation accepted", toList: true}
	}
}

// handleMemberKey reports handled=true for keys the members screen owns.
func (m Model) handleMemberKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsMemberForm:
		if m.memSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s":
			m2, c := m.memSubmitInvite()
			return m2, c, true
		case "R":
			m.memRole = cycle(api.MemberRoles, m.memRole, 1)
			return m, nil, true
		case "esc":
			m.wsMode = wsList
			return m, nil, true
		case "up", "down":
			if m.memRole == "guest" && len(m.memPick) == 0 {
				m.memPick = make([]bool, len(m.wsProjects))
			}
			if len(m.wsProjects) == 0 {
				return m, nil, true
			}
			if key == "up" && m.memPickCursor > 0 {
				m.memPickCursor--
			}
			if key == "down" && m.memPickCursor < len(m.wsProjects)-1 {
				m.memPickCursor++
			}
			return m, nil, true
		case " ":
			if m.memRole != "guest" {
				break
			}
			if len(m.wsProjects) > 0 {
				if len(m.memPick) == 0 {
					m.memPick = make([]bool, len(m.wsProjects))
				}
				m.memPick[m.memPickCursor] = !m.memPick[m.memPickCursor]
			}
			return m, nil, true
		}
		var cmd tea.Cmd
		m.memEmail, cmd = updTA(m.memEmail, msg)
		return m, cmd, true
	case wsMemberRole:
		if m.memSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s":
			m2, c := m.memSubmitRole()
			return m2, c, true
		case "R":
			m.memRole = cycle(api.MemberRoles, m.memRole, 1)
			return m, nil, true
		case "esc":
			m2, c := m.memOpenMember(m.memFormID)
			return m2, c, true
		}
		return m, nil, true
	case wsMemberProjects:
		if m.memSaving {
			return m, nil, true
		}
		switch key {
		case "esc":
			m2, c := m.memOpenMember(m.memFormID)
			return m2, c, true
		case "up":
			if m.memPickCursor > 0 {
				m.memPickCursor--
			}
			return m, nil, true
		case "down":
			if m.memPickCursor < len(m.wsProjects)-1 {
				m.memPickCursor++
			}
			return m, nil, true
		case " ":
			if len(m.wsProjects) > 0 {
				m.memPick[m.memPickCursor] = !m.memPick[m.memPickCursor]
			}
			return m, nil, true
		case "enter":
			m2, c := m.memSubmitProjects()
			return m2, c, true
		}
		return m, nil, true
	case wsShareForm:
		if m.memSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s":
			m2, c := m.memSubmitShare()
			return m2, c, true
		case "R":
			m.memRole = cycle(api.MemberRoles, m.memRole, 1)
			return m, nil, true
		case "esc":
			m.wsMode = wsList
			return m, nil, true
		}
		return m, nil, true
	case wsMemberConfirm:
		switch key {
		case "y":
			m2, c := m.memDoConfirm()
			return m2, c, true
		case "n", "esc":
			if m.memConfirmID == m.wsMemDetail.ID && m.wsMemDetail.ID != "" {
				m2, c := m.memOpenMember(m.memConfirmID)
				return m2, c, true
			}
			m.wsMode = wsList
			return m, nil, true
		}
		return m, nil, true
	case wsMemberDetail:
		switch key {
		case "e":
			return m.memRoleForm(m.wsMemDetail), nil, true
		case "p":
			return m.memProjectsForm(m.wsMemDetail), nil, true
		case "d":
			m2, c := m.memConfirmCmd("delete", m.wsMemDetail.ID)
			return m2, c, true
		case "l":
			if m.meID == "" || m.wsMemDetail.UserID == m.meID {
				m2, c := m.memConfirmCmd("leave", m.wsMemDetail.ID)
				return m2, c, true
			}
		}
		return m, nil, false
	case wsMyInvDetail:
		if m.memSaving {
			return m, nil, true
		}
		switch key {
		case "a":
			if m.memInvMine {
				m.memFormID = m.wsMemInv.ID
				m2, c := m.memAccept()
				return m2, c, true
			}
		case "x":
			if m.memInvMine {
				m2, c := m.memConfirmCmd("decline", m.wsMemInv.ID)
				return m2, c, true
			}
			m2, c := m.memConfirmCmd("revoke-inv", m.wsMemInv.ID)
			return m2, c, true
		}
		return m, nil, false
	}
	// List actions.
	switch key {
	case "a":
		m.wsTab = (m.wsTab + 1) % 4
		m.wsCursor, m.wsOffset = 0, 0
		return m, nil, true
	case "n":
		if m.wsTab == 0 {
			return m.memInviteForm(), nil, true
		}
		if m.wsTab == 3 {
			m.wsMode, m.memRole = wsShareForm, "member"
			return m, nil, true
		}
	case "d":
		cur := m.memCursor()
		if cur == "" {
			return m, nil, true
		}
		switch m.wsTab {
		case 0:
			m2, c := m.memConfirmCmd("delete", cur)
			return m2, c, true
		case 1:
			m2, c := m.memConfirmCmd("revoke-inv", cur)
			return m2, c, true
		case 3:
			m2, c := m.memConfirmCmd("revoke-link", cur)
			return m2, c, true
		}
	case "enter":
		switch m.wsTab {
		case 0:
			if f := m.wsFilteredMembers(); m.wsCursor < len(f) {
				m2, c := m.memOpenMember(f[m.wsCursor].ID)
				return m2, c, true
			}
		case 1:
			if f := m.wsFilteredInvitations(); m.wsCursor < len(f) {
				m2, c := m.memOpenInv(f[m.wsCursor].ID, false)
				return m2, c, true
			}
		case 2:
			if f := m.wsFilteredMyInvitations(); m.wsCursor < len(f) {
				m2, c := m.memOpenInv(f[m.wsCursor].ID, true)
				return m2, c, true
			}
		}
	}
	return m, nil, false
}

func (m Model) memCursor() string {
	switch m.wsTab {
	case 0:
		if f := m.wsFilteredMembers(); m.wsCursor < len(f) {
			return f[m.wsCursor].ID
		}
	case 1:
		if f := m.wsFilteredInvitations(); m.wsCursor < len(f) {
			return f[m.wsCursor].ID
		}
	case 2:
		if f := m.wsFilteredMyInvitations(); m.wsCursor < len(f) {
			return f[m.wsCursor].ID
		}
	case 3:
		if f := m.wsFilteredShareLinks(); m.wsCursor < len(f) {
			return f[m.wsCursor].ID
		}
	}
	return ""
}

func memMatch(m Model, vals ...string) bool {
	if m.wsSearch == "" {
		return true
	}
	q := strings.ToLower(m.wsSearch)
	for _, v := range vals {
		if strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	return false
}

func (m Model) wsFilteredMembers() []api.Member {
	var out []api.Member
	for _, mb := range m.wsMemList {
		if memMatch(m, mb.Name, mb.Email, mb.Role) {
			out = append(out, mb)
		}
	}
	return out
}
func (m Model) wsFilteredInvitations() []api.Invitation {
	var out []api.Invitation
	for _, inv := range m.wsInvitations {
		if memMatch(m, inv.InviteeEmail, inv.Role, inv.Status) {
			out = append(out, inv)
		}
	}
	return out
}
func (m Model) wsFilteredMyInvitations() []api.Invitation {
	var out []api.Invitation
	for _, inv := range m.wsMyInvitations {
		if memMatch(m, inv.WorkspaceName, inv.InviteeEmail, inv.Role, inv.Status) {
			out = append(out, inv)
		}
	}
	return out
}
func (m Model) wsFilteredShareLinks() []api.ShareLink {
	var out []api.ShareLink
	for _, l := range m.wsShareLinks {
		if memMatch(m, l.Code, l.Role, l.CreatorName) {
			out = append(out, l)
		}
	}
	return out
}

func (m Model) wsMemTabName() string {
	switch m.wsTab {
	case 1:
		return "Invitations"
	case 2:
		return "My invitations"
	case 3:
		return "Share links"
	}
	return "Members"
}

func (m Model) memProjectNames(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	var names []string
	for _, id := range ids {
		name := id
		for _, p := range m.wsProjects {
			if p.ID == id {
				name = p.Title
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func (m Model) wsMemberRow(mb api.Member, width int) string {
	name := mb.Name
	if name == "" {
		name = mb.Email
	}
	line := fmt.Sprintf("%s · [%s]", name, mb.Role)
	if mb.Email != "" && name != mb.Email {
		line += " · " + mb.Email
	}
	if width >= 100 && len(mb.ProjectIDs) > 0 {
		line += " · projects: " + m.memProjectNames(mb.ProjectIDs)
	}
	return line
}

func wsInvitationRow(inv api.Invitation, width int) string {
	line := fmt.Sprintf("%s · [%s] · %s", inv.InviteeEmail, inv.Role, inv.Status)
	if inv.WorkspaceName != "" {
		line += " · " + inv.WorkspaceName
	}
	if width >= 100 && inv.ExpiresAt != "" {
		line += " · expires " + formatUpdated(inv.ExpiresAt)
	}
	return line
}

func wsShareLinkRow(l api.ShareLink, width int) string {
	state := "active"
	if !l.IsActive {
		state = "revoked"
	}
	line := fmt.Sprintf("%s · [%s] · %s · uses %d", l.Code, l.Role, state, l.UseCount)
	if l.MaxUses != nil {
		line += fmt.Sprintf("/%d", *l.MaxUses)
	}
	if width >= 100 && l.CreatorName != "" {
		line += " · by " + l.CreatorName
	}
	return line
}

func (m Model) wsMemberDetailLines(width, height int) []string {
	mb := m.wsMemDetail
	lines := []string{mb.Name}
	if mb.Email != "" {
		lines = append(lines, mb.Email)
	}
	lines = append(lines, fmt.Sprintf("role: %s · projects: %s", mb.Role, m.memProjectNames(mb.ProjectIDs)))
	if mb.CreatedAt != "" {
		lines = append(lines, "member since "+formatUpdated(mb.CreatedAt))
	}
	lines = append(lines, "", "e change role · p member projects · d remove · l leave · esc back")
	return lines
}

func (m Model) wsMemFormLines() []string {
	lines := []string{"Invite member — " + m.memRole + " (R to cycle role)"}
	lines = append(lines, "> email: "+m.memEmail.Value())
	if m.memRole == "guest" {
		if len(m.wsProjects) == 0 {
			lines = append(lines, "  (no projects loaded — guest gets no project access)")
		} else {
			lines = append(lines, "  guest projects (↑/↓, space to toggle):")
			for i, p := range m.wsProjects {
				mark, cur := "  ", "  "
				if i < len(m.memPick) && m.memPick[i] {
					mark = "[x]"
				}
				if i == m.memPickCursor {
					cur = "> "
				}
				lines = append(lines, cur+mark+" "+p.Title)
			}
		}
	}
	lines = append(lines, "  ctrl+s: send invitation · esc: back")
	if m.memErr != nil {
		lines = append(lines, "  "+m.memErr.Error())
	}
	return lines
}

func (m Model) wsMemRoleLines() []string {
	return []string{
		"Change role — " + m.memRole + " (R to cycle)",
		"  ctrl+s: save · esc: back",
	}
}

func (m Model) wsMemProjectsLines() []string {
	lines := []string{"Member projects (↑/↓, space to toggle, enter to save):"}
	if len(m.wsProjects) == 0 {
		lines = append(lines, "  No projects.")
	}
	for i, p := range m.wsProjects {
		mark, cur := "  ", "  "
		if i < len(m.memPick) && m.memPick[i] {
			mark = "[x]"
		}
		if i == m.memPickCursor {
			cur = "> "
		}
		lines = append(lines, cur+mark+" "+p.Title)
	}
	if m.memErr != nil {
		lines = append(lines, "  "+m.memErr.Error())
	}
	return lines
}

func (m Model) wsShareFormLines() []string {
	return []string{
		"New share link — role " + m.memRole + " (R to cycle)",
		"  ctrl+s: create · esc: back",
	}
}

func (m Model) wsMemConfirmLines() []string {
	verb := map[string]string{
		"delete": "remove member", "revoke-inv": "revoke invitation", "revoke-link": "revoke share link",
		"decline": "decline invitation", "leave": "leave workspace",
	}[m.memConfirm]
	if m.memConfirm == "leave" {
		return []string{fmt.Sprintf("Confirm leave workspace as %q? (y/n)", m.wsMemDetail.Name), "y: yes · n/esc: cancel"}
	}
	return []string{fmt.Sprintf("Confirm %s %q? (y/n)", verb, m.memConfirmID), "y: yes · n/esc: cancel"}
}

func (m Model) wsMyInvDetailLines(width, height int) []string {
	inv := m.wsMemInv
	lines := []string{"Invitation preview"}
	if inv.WorkspaceName != "" {
		lines = append(lines, "workspace: "+inv.WorkspaceName)
	}
	lines = append(lines, fmt.Sprintf("for: %s · role: %s · status: %s", inv.InviteeEmail, inv.Role, inv.Status))
	if inv.InviterName != "" {
		lines = append(lines, "from: "+inv.InviterName)
	}
	if len(inv.ProjectIDs) > 0 {
		lines = append(lines, "projects: "+m.memProjectNames(inv.ProjectIDs))
	}
	if inv.ExpiresAt != "" {
		lines = append(lines, "expires "+formatUpdated(inv.ExpiresAt))
	}
	if m.memInvMine {
		lines = append(lines, "", "a accept · x decline · esc back")
	} else {
		lines = append(lines, "", "x revoke · esc back")
	}
	return lines
}

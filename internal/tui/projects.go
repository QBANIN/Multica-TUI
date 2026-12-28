package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Projects screen (PRIV-214, matrix rows 44–46): list/details, CRUD,
// archive/restore, add issue. Reuses the workspace list machinery
// (wsCursor/wsSearch/wsStatusFilter) with dedicated modes.

type ProjectsFunc func(ctx context.Context) ([]api.Project, error)
type ProjectFunc func(ctx context.Context, id string) (api.Project, error)
type CreateProjectFunc func(ctx context.Context, req api.CreateProjectRequest) (api.Project, error)
type UpdateProjectFunc func(ctx context.Context, id string, req api.UpdateProjectRequest) (api.Project, error)
type DeleteProjectFunc func(ctx context.Context, id string) error
type ArchiveProjectFunc func(ctx context.Context, id string) (api.Project, error)
type RestoreProjectFunc func(ctx context.Context, id string) (api.Project, error)
type ProjectIssuesFunc func(ctx context.Context, projectID string) ([]api.Issue, error)
type SetIssueProjectFunc func(ctx context.Context, issueID, projectID string) (api.Issue, error)
type ProjectMembersFunc func(ctx context.Context, projectID string) ([]api.ProjectMember, error)
type AddProjectMembersFunc func(ctx context.Context, projectID string, userIDs []string) ([]api.ProjectMember, error)
type RemoveProjectMemberFunc func(ctx context.Context, projectID, userID string) error
type WorkspaceMembersFunc func(ctx context.Context) ([]api.WorkspaceMember, error)
type ProjectResourcesFunc func(ctx context.Context, projectID string) ([]api.ProjectResource, error)
type CreateProjectResourceFunc func(ctx context.Context, projectID string, req api.CreateProjectResourceRequest) (api.ProjectResource, error)
type UpdateProjectResourceFunc func(ctx context.Context, projectID, resourceID string, req api.UpdateProjectResourceRequest) (api.ProjectResource, error)
type DeleteProjectResourceFunc func(ctx context.Context, projectID, resourceID string) error

func (m Model) WithProjects(list ProjectsFunc, get ProjectFunc, create CreateProjectFunc, update UpdateProjectFunc, del DeleteProjectFunc, archive ArchiveProjectFunc, restore RestoreProjectFunc, issues ProjectIssuesFunc, setIssue SetIssueProjectFunc, members ProjectMembersFunc, addMembers AddProjectMembersFunc, removeMember RemoveProjectMemberFunc, wsMembers WorkspaceMembersFunc, resources ProjectResourcesFunc, createRes CreateProjectResourceFunc, updateRes UpdateProjectResourceFunc, deleteRes DeleteProjectResourceFunc) Model {
	m.projListFn, m.projGetFn, m.projCreateFn, m.projUpdateFn, m.projDeleteFn = list, get, create, update, del
	m.projArchiveFn, m.projRestoreFn, m.projIssuesFn, m.projSetIssueFn = archive, restore, issues, setIssue
	m.projMembersFn, m.projAddMembersFn, m.projRemoveMemberFn, m.projWSMembersFn = members, addMembers, removeMember, wsMembers
	m.projResourcesFn, m.projCreateResFn, m.projUpdateResFn, m.projDeleteResFn = resources, createRes, updateRes, deleteRes
	return m
}

// WithProjectExtras wires PRIV-287 lead/check-in funcs (separate from
// WithProjects so existing callers are unchanged).
func (m Model) WithProjectExtras(lead func(ctx context.Context) ([]api.WorkspaceMember, []api.Agent, error), checkin func(ctx context.Context, id string) (api.ProjectCheckinStatus, error), run func(ctx context.Context, id string) (api.ProjectCheckinStatus, error)) Model {
	m.projLeadFn, m.projCheckinFn, m.projRunFn = lead, checkin, run
	return m
}

func (m Model) projOpenLead() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.projLeadLoad = wsProjectLead, 0, true
	f := m.projLeadFn
	return m, func() tea.Msg {
		if f == nil {
			return projLeadMsg{err: fmt.Errorf("no lead candidates function")}
		}
		members, agents, err := f(context.Background())
		if err != nil {
			return projLeadMsg{err: err}
		}
		var cands []leadChoice
		for _, mb := range members {
			cands = append(cands, leadChoice{"member", mb.UserID, mb.Name})
		}
		for _, a := range agents {
			if a.ArchivedAt != nil && *a.ArchivedAt != "" {
				continue
			}
			cands = append(cands, leadChoice{"agent", a.ID, a.Name})
		}
		return projLeadMsg{cands: cands}
	}
}

func (m Model) projOpenCheckin() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.projCheckinLoad = wsProjectCheckin, 0, true
	f := m.projCheckinFn
	return m, func() tea.Msg {
		if f == nil {
			return projCheckinMsg{err: fmt.Errorf("no checkin function")}
		}
		st, err := f(context.Background(), m.wsDetailID)
		return projCheckinMsg{status: st, err: err}
	}
}

const (
	wsProjectDetail wsMode = 108 + iota
	wsProjectForm
	wsProjectConfirm
	wsProjectAddIssue
	wsMemberDetail
	wsMemberForm
	wsMemberRole
	wsMemberProjects
	wsMemberConfirm
	wsMyInvDetail
	wsShareForm
	wsProjectMembers // PRIV-225 row 47
	wsProjectAddMember
	wsProjectResources // PRIV-225 row 48
	wsProjectResourceForm
	wsProjectLead    // PRIV-287: lead picker
	wsProjectCheckin // PRIV-287: check-in / wakeups
)

type projLoadedMsg struct {
	projects []api.Project
	err      error
}
type projDetailMsg struct {
	project    api.Project
	issues     []api.Issue
	members    []api.ProjectMember
	resources  []api.ProjectResource
	checkin    api.ProjectCheckinStatus
	checkinErr error
	err        error
}
type projActionMsg struct {
	err         error
	notice      string
	toList      bool
	refresh     bool                      // reload detail
	toMembers   bool                      // reload and open members mode
	toResources bool                      // reload and open resources mode
	checkin     *api.ProjectCheckinStatus // run-checkin result, applied without reload
}
type projMembersMsg struct {
	members []api.ProjectMember
	err     error
}
type projWSMembersMsg struct {
	members []api.WorkspaceMember
	err     error
}
type projResourcesMsg struct {
	resources []api.ProjectResource
	err       error
}
type projIssuesMsg struct {
	issues []api.Issue
	err    error
}
type leadChoice struct {
	typ  string // "member" | "agent"
	id   string
	name string
}
type projLeadMsg struct {
	cands []leadChoice
	err   error
}
type projCheckinMsg struct {
	status api.ProjectCheckinStatus
	err    error
}

func (m Model) wsFilteredProjects() []api.Project {
	var out []api.Project
	for _, p := range m.wsProjects {
		if m.wsStatusFilter != "" && p.Status != m.wsStatusFilter {
			continue
		}
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(p.Title), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (m Model) projListCmd() tea.Cmd {
	f := m.projListFn
	return func() tea.Msg {
		if f == nil {
			return projLoadedMsg{err: fmt.Errorf("no projects function")}
		}
		p, err := f(context.Background())
		return projLoadedMsg{projects: p, err: err}
	}
}

func (m Model) projOpen(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsProjectDetail, id, 0, 0, true
	get, issues, members, resources := m.projGetFn, m.projIssuesFn, m.projMembersFn, m.projResourcesFn
	return m, func() tea.Msg {
		var msg projDetailMsg
		if get == nil {
			msg.err = fmt.Errorf("no project function")
			return msg
		}
		msg.project, msg.err = get(context.Background(), id)
		if msg.err != nil {
			return msg
		}
		if issues != nil {
			msg.issues, _ = issues(context.Background(), id)
		}
		if members != nil {
			msg.members, _ = members(context.Background(), id)
		}
		if resources != nil {
			msg.resources, _ = resources(context.Background(), id)
		}
		if m.projCheckinFn != nil {
			if st, err := m.projCheckinFn(context.Background(), id); err == nil {
				msg.checkin = st
			} else {
				msg.checkinErr = err
			}
		}
		return msg
	}
}

func (m Model) projOpenMembers() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.projMembersLoading = wsProjectMembers, 0, true
	f := m.projMembersFn
	return m, func() tea.Msg {
		if f == nil {
			return projMembersMsg{err: fmt.Errorf("no members function")}
		}
		ms, err := f(context.Background(), m.wsDetailID)
		return projMembersMsg{members: ms, err: err}
	}
}

func (m Model) projOpenResources() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.projResLoading = wsProjectResources, 0, true
	f := m.projResourcesFn
	return m, func() tea.Msg {
		if f == nil {
			return projResourcesMsg{err: fmt.Errorf("no resources function")}
		}
		rs, err := f(context.Background(), m.wsDetailID)
		return projResourcesMsg{resources: rs, err: err}
	}
}

func (m Model) projOpenAddMember() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.projWSLoading = wsProjectAddMember, 0, true
	f := m.projWSMembersFn
	return m, func() tea.Msg {
		if f == nil {
			return projWSMembersMsg{err: fmt.Errorf("no workspace members function")}
		}
		ms, err := f(context.Background())
		return projWSMembersMsg{members: ms, err: err}
	}
}

func (m Model) applyProjLoaded(msg projLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	if msg.err != nil {
		m.wsErr, m.wsErrScreen = msg.err, m.currentScreen
		return m, nil
	}
	m.wsFetched = true
	if m.wsErrScreen == m.currentScreen {
		m.wsErr = nil
	}
	m.wsProjects = msg.projects
	if m.wsProjects == nil {
		m.wsProjects = []api.Project{}
	}
	m.clampWSList()
	return m, nil
}

func (m Model) applyProjDetailMsg(msg projDetailMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	if msg.checkinErr != nil {
		m.wsNotice = "Check-in: " + msg.checkinErr.Error()
	}
	m.wsProject, m.wsProjectIssues, m.projCheckin = msg.project, msg.issues, msg.checkin
	m.wsProjectMembers, m.wsProjectResources = msg.members, msg.resources
	if m.wsProjectMembers == nil {
		m.wsProjectMembers = []api.ProjectMember{}
	}
	if m.wsProjectResources == nil {
		m.wsProjectResources = []api.ProjectResource{}
	}
	return m, nil
}

func (m Model) applyProjAction(msg projActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.projFormErr, m.projSaving = msg.err, false
		return m, nil
	}
	m.wsNotice, m.projSaving = msg.notice, false
	if msg.checkin != nil {
		m.projCheckin = *msg.checkin
		return m, nil // stay on the check-in screen with the fresh status
	}
	if msg.toList {
		m.wsMode, m.wsDetailErr = wsList, nil
		return m, m.wsListCmd(ScreenProjects)
	}
	if msg.toMembers {
		return m.projOpenMembers()
	}
	if msg.toResources {
		return m.projOpenResources()
	}
	if msg.refresh {
		return m.projOpen(m.wsDetailID)
	}
	return m, m.wsListCmd(ScreenProjects)
}

func cycle(vals []string, cur string, delta int) string {
	for i, v := range vals {
		if v == cur {
			return vals[(i+delta+len(vals))%len(vals)]
		}
	}
	if delta < 0 {
		return vals[len(vals)-1]
	}
	return vals[0]
}

func (m Model) projFormCmd(edit bool, p api.Project) Model {
	m.wsMode, m.projFormEdit, m.projFormID, m.projFormFocus, m.projFormErr = wsProjectForm, edit, p.ID, 0, nil
	m.projStatus, m.projPriority = "planned", "none"
	if edit {
		m.projStatus, m.projPriority = p.Status, p.Priority
		if m.projStatus == "" {
			m.projStatus = "planned"
		}
		if m.projPriority == "" {
			m.projPriority = "none"
		}
	}
	nt := textarea.New()
	nt.Placeholder = "Project title"
	nt.SetValue(p.Title)
	nd := textarea.New()
	nd.Placeholder = "Description (optional)"
	if p.Description != nil {
		nd.SetValue(*p.Description)
	}
	m.projTitle, m.projDesc = &nt, &nd
	m.projTitle.Focus()
	return m
}

func (m Model) projSubmit() (Model, tea.Cmd) {
	title := strings.TrimSpace(m.projTitle.Value())
	if title == "" {
		m.projFormErr = fmt.Errorf("title is required")
		return m, nil
	}
	m.projSaving = true
	create, update, edit, id := m.projCreateFn, m.projUpdateFn, m.projFormEdit, m.projFormID
	desc := strings.TrimSpace(m.projDesc.Value())
	status, priority := m.projStatus, m.projPriority
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return projActionMsg{err: fmt.Errorf("no update function")}
			}
			p, err := update(context.Background(), id, api.UpdateProjectRequest{
				Title: api.StrPtr(title), Description: api.StrPtr(desc), Status: api.StrPtr(status), Priority: api.StrPtr(priority),
			})
			if err == nil && p.ID != "" {
				return projActionMsg{notice: "Project updated", refresh: true}
			}
			return projActionMsg{err: err}
		}
		if create == nil {
			return projActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := create(context.Background(), api.CreateProjectRequest{Title: title, Description: desc, Status: status, Priority: priority}); err != nil {
			return projActionMsg{err: err}
		}
		return projActionMsg{notice: "Project created", toList: true}
	}
}

func (m Model) projConfirmCmd(action, target, ret string) (Model, tea.Cmd) {
	m.wsMode, m.projConfirm, m.projConfirmTarget, m.projConfirmReturn = wsProjectConfirm, action, target, ret
	return m, nil
}

func (m Model) projDoConfirm() (Model, tea.Cmd) {
	action, id := m.projConfirm, m.wsDetailID
	del, arch, rest := m.projDeleteFn, m.projArchiveFn, m.projRestoreFn
	return m, func() tea.Msg {
		var err error
		notice := ""
		switch action {
		case "delete":
			if del != nil {
				err = del(context.Background(), id)
			}
			notice = "Project deleted"
		case "archive":
			if arch != nil {
				_, err = arch(context.Background(), id)
			}
			notice = "Project archived"
		case "restore":
			if rest != nil {
				_, err = rest(context.Background(), id)
			}
			notice = "Project restored"
		case "remove-member":
			if m.projRemoveMemberFn != nil {
				err = m.projRemoveMemberFn(context.Background(), id, m.projConfirmTarget)
			}
			notice = "Member removed"
		case "delete-resource":
			if m.projDeleteResFn != nil {
				err = m.projDeleteResFn(context.Background(), id, m.projConfirmTarget)
			}
			notice = "Resource deleted"
		}
		if err != nil {
			return projActionMsg{err: err}
		}
		if action == "delete" {
			return projActionMsg{notice: notice, toList: true}
		}
		if action == "remove-member" {
			return projActionMsg{notice: notice, toMembers: true}
		}
		if action == "delete-resource" {
			return projActionMsg{notice: notice, toResources: true}
		}
		return projActionMsg{notice: notice, refresh: true}
	}
}

func (m Model) projOpenAddIssue() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.projAddLoading = wsProjectAddIssue, 0, true
	f := m.fetch
	return m, func() tea.Msg {
		if f == nil {
			return projIssuesMsg{err: fmt.Errorf("no fetch function")}
		}
		issues, err := f(context.Background())
		return projIssuesMsg{issues: issues, err: err}
	}
}

func (m Model) handleProjectKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsProjectForm:
		if m.projSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			if m.projFormFocus == 0 {
				m.projTitle.Blur()
				m.projDesc.Focus()
				m.projFormFocus = 1
			} else {
				m.projDesc.Blur()
				m.projTitle.Focus()
				m.projFormFocus = 0
			}
			return m, nil, true
		case "ctrl+s":
			{
				m2, c := m.projSubmit()
				return m2, c, true
			}
		case "S":
			if m.projFormFocus == 0 {
				m.projStatus = cycle(api.ProjectStatuses, m.projStatus, 1)
				return m, nil, true
			}
		case "P":
			if m.projFormFocus == 0 {
				m.projPriority = cycle(api.ProjectPriorities, m.projPriority, 1)
				return m, nil, true
			}
		case "esc":
			m.wsMode = wsList
			if m.projFormEdit {
				{
					m2, c := m.projOpen(m.projFormID)
					return m2, c, true
				}
			}
			return m, nil, true
		}
		if m.projFormFocus == 0 {
			var cmd tea.Cmd
			m.projTitle, cmd = updTA(m.projTitle, msg)
			return m, cmd, true
		}
		var cmd tea.Cmd
		m.projDesc, cmd = updTA(m.projDesc, msg)
		return m, cmd, true
	case wsProjectConfirm:
		switch key {
		case "y":
			m.projFormErr = nil
			{
				m2, c := m.projDoConfirm()
				return m2, c, true
			}
		case "n", "esc":
			switch m.projConfirmReturn {
			case "members":
				m2, c := m.projOpenMembers()
				return m2, c, true
			case "resources":
				m2, c := m.projOpenResources()
				return m2, c, true
			}
			if m.projConfirmDetail && m.wsDetailID != "" {
				{
					m2, c := m.projOpen(m.wsDetailID)
					return m2, c, true
				}
			}
			m.wsMode = wsList
		}
		return m, nil, true
	case wsProjectAddIssue:
		if m.projAddLoading {
			return m, nil, true
		}
		switch key {
		case "esc":
			{
				m2, c := m.projOpen(m.wsDetailID)
				return m2, c, true
			}
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
			return m, nil, true
		case "down", "j":
			if m.wsCursor < len(m.projAddIssues)-1 {
				m.wsCursor++
			}
			return m, nil, true
		case "enter":
			if m.wsCursor >= len(m.projAddIssues) {
				return m, nil, true
			}
			issue, pid, set := m.projAddIssues[m.wsCursor], m.wsDetailID, m.projSetIssueFn
			return m, func() tea.Msg {
				if set == nil {
					return projActionMsg{err: fmt.Errorf("no set-issue function")}
				}
				if _, err := set(context.Background(), issue.ID, pid); err != nil {
					return projActionMsg{err: err}
				}
				return projActionMsg{notice: "Issue added to project", refresh: true}
			}, true
		}
	}
	switch m.wsMode {
	case wsProjectMembers:
		if m.projMembersLoading {
			return m, nil, true
		}
		switch key {
		case "esc":
			m2, c := m.projOpen(m.wsDetailID)
			return m2, c, true
		case "up":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down":
			if m.wsCursor < len(m.wsProjectMembers)-1 {
				m.wsCursor++
			}
		case "a":
			m2, c := m.projOpenAddMember()
			return m2, c, true
		case "d":
			if m.wsCursor < len(m.wsProjectMembers) {
				m2, c := m.projConfirmCmd("remove-member", m.wsProjectMembers[m.wsCursor].UserID, "members")
				return m2, c, true
			}
		}
		return m, nil, true
	case wsProjectAddMember:
		if m.projWSLoading {
			return m, nil, true
		}
		cands := m.projAddCandidates()
		switch key {
		case "esc":
			m2, c := m.projOpenMembers()
			return m2, c, true
		case "up":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down":
			if m.wsCursor < len(cands)-1 {
				m.wsCursor++
			}
		case "enter":
			if m.wsCursor >= len(cands) {
				return m, nil, true
			}
			id, f := cands[m.wsCursor].UserID, m.projAddMembersFn
			return m, func() tea.Msg {
				if f == nil {
					return projActionMsg{err: fmt.Errorf("no add-members function")}
				}
				if _, err := f(context.Background(), m.wsDetailID, []string{id}); err != nil {
					return projActionMsg{err: err}
				}
				return projActionMsg{notice: "Member added", toMembers: true}
			}, true
		}
		return m, nil, true
	case wsProjectResources:
		if m.projResLoading {
			return m, nil, true
		}
		switch key {
		case "esc":
			m2, c := m.projOpen(m.wsDetailID)
			return m2, c, true
		case "up":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down":
			if m.wsCursor < len(m.wsProjectResources)-1 {
				m.wsCursor++
			}
		case "n":
			return m.projResFormCmd(false, api.ProjectResource{}), nil, true
		case "e":
			if m.wsCursor < len(m.wsProjectResources) {
				return m.projResFormCmd(true, m.wsProjectResources[m.wsCursor]), nil, true
			}
		case "d":
			if m.wsCursor < len(m.wsProjectResources) {
				m2, c := m.projConfirmCmd("delete-resource", m.wsProjectResources[m.wsCursor].ID, "resources")
				return m2, c, true
			}
		}
		return m, nil, true
	case wsProjectResourceForm:
		return m.handleProjResForm(msg)
	}
	if m.wsMode == wsProjectDetail {
		switch key {
		case "m":
			m2, c := m.projOpenMembers()
			return m2, c, true
		case "r":
			m2, c := m.projOpenResources()
			return m2, c, true
		case "L":
			m2, c := m.projOpenLead()
			return m2, c, true
		case "w":
			m2, c := m.projOpenCheckin()
			return m2, c, true
		}
	}
	switch m.wsMode {
	case wsProjectLead:
		if m.projLeadLoad {
			return m, nil, true
		}
		switch key {
		case "esc":
			m2, c := m.projOpen(m.wsDetailID)
			return m2, c, true
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down", "j":
			if m.wsCursor < len(m.projLeadCands) {
				m.wsCursor++
			}
		case "enter":
			if m.wsCursor > len(m.projLeadCands) {
				return m, nil, true
			}
			id, upd := m.wsDetailID, m.projUpdateFn
			if m.wsCursor == 0 {
				return m, func() tea.Msg {
					if upd == nil {
						return projActionMsg{err: fmt.Errorf("no update function")}
					}
					if _, err := upd(context.Background(), id, api.UpdateProjectRequest{ClearLead: true}); err != nil {
						return projActionMsg{err: err}
					}
					return projActionMsg{notice: "Lead cleared", refresh: true}
				}, true
			}
			ch := m.projLeadCands[m.wsCursor-1]
			return m, func() tea.Msg {
				if upd == nil {
					return projActionMsg{err: fmt.Errorf("no update function")}
				}
				if _, err := upd(context.Background(), id, api.UpdateProjectRequest{LeadType: api.StrPtr(ch.typ), LeadID: api.StrPtr(ch.id)}); err != nil {
					return projActionMsg{err: err}
				}
				return projActionMsg{notice: "Lead set to " + ch.name, refresh: true}
			}, true
		}
		return m, nil, true
	case wsProjectCheckin:
		if m.projCheckinLoad {
			return m, nil, true
		}
		id, upd := m.wsDetailID, m.projUpdateFn
		switch key {
		case "esc":
			m2, c := m.projOpen(m.wsDetailID)
			return m2, c, true
		case " ", "space":
			enabled := true
			if m.wsProject.CheckinEnabled != nil {
				enabled = !*m.wsProject.CheckinEnabled
			}
			return m, func() tea.Msg {
				if upd == nil {
					return projActionMsg{err: fmt.Errorf("no update function")}
				}
				if _, err := upd(context.Background(), id, api.UpdateProjectRequest{CheckinEnabled: api.BoolPtr(enabled)}); err != nil {
					return projActionMsg{err: err}
				}
				return projActionMsg{notice: fmt.Sprintf("Check-in %s", map[bool]string{true: "enabled", false: "disabled"}[enabled]), refresh: true}
			}, true
		case "I":
			cur := 14400
			if m.wsProject.CheckinIntervalSeconds != nil {
				cur = *m.wsProject.CheckinIntervalSeconds
			}
			next := api.CheckinIntervals[0]
			for i, v := range api.CheckinIntervals {
				if v == cur {
					next = api.CheckinIntervals[(i+1)%len(api.CheckinIntervals)]
					break
				}
			}
			return m, func() tea.Msg {
				if upd == nil {
					return projActionMsg{err: fmt.Errorf("no update function")}
				}
				if _, err := upd(context.Background(), id, api.UpdateProjectRequest{CheckinIntervalSeconds: api.IntPtr(next)}); err != nil {
					return projActionMsg{err: err}
				}
				return projActionMsg{notice: "Check-in interval: " + api.CheckinIntervalLabel(next), refresh: true}
			}, true
		case "enter":
			run := m.projRunFn
			return m, func() tea.Msg {
				if run == nil {
					return projActionMsg{err: fmt.Errorf("no run-checkin function")}
				}
				st, err := run(context.Background(), id)
				if err != nil {
					return projActionMsg{err: err}
				}
				return projActionMsg{notice: "Check-in: " + st.Status, checkin: &st}
			}, true
		}
		return m, nil, true
	}
	// List / detail actions.
	cur := m.projCursor()
	switch key {
	case "n":
		if m.wsMode == wsList {
			return m.projFormCmd(false, api.Project{}), nil, true
		}
	case "e":
		if p, ok := cur(); ok {
			return m.projFormCmd(true, p), nil, true
		}
	case "d":
		if p, ok := cur(); ok {
			m.projConfirmDetail = m.wsMode == wsProjectDetail
			m.wsDetailID = p.ID
			{
				m2, c := m.projConfirmCmd("delete", "", "")
				return m2, c, true
			}
		}
	case "a":
		if p, ok := cur(); ok {
			m.projConfirmDetail = m.wsMode == wsProjectDetail
			m.wsDetailID = p.ID
			if p.Archived() {
				{
					m2, c := m.projConfirmCmd("restore", "", "")
					return m2, c, true
				}
			}
			{
				m2, c := m.projConfirmCmd("archive", "", "")
				return m2, c, true
			}
		}
	case "+":
		if p, ok := cur(); ok {
			m.wsDetailID = p.ID
			{
				m2, c := m.projOpenAddIssue()
				return m2, c, true
			}
		}
	}
	return m, nil, false
}

func (m Model) projCursor() func() (api.Project, bool) {
	return func() (api.Project, bool) {
		if m.wsMode == wsProjectDetail {
			return m.wsProject, m.wsProject.ID != ""
		}
		f := m.wsFilteredProjects()
		if m.wsCursor < len(f) {
			return f[m.wsCursor], true
		}
		return api.Project{}, false
	}
}

func (m Model) wsProjectLines(width, height int) []string {
	p := m.wsProject
	var lines []string
	lines = append(lines, p.Title)
	if p.Description != nil && *p.Description != "" {
		lines = append(lines, *p.Description)
	}
	lead := "no lead"
	if p.LeadType != nil && p.LeadID != nil && *p.LeadID != "" {
		lead = *p.LeadType + ":" + *p.LeadID
	}
	if p.LeadType != nil && p.LeadID != nil {
		for _, ch := range m.projLeadCands {
			if ch.id == *p.LeadID && ch.typ == *p.LeadType {
				lead = ch.name + " (" + ch.typ + ")"
			}
		}
	}
	lines = append(lines, "Lead: "+lead)
	checkin := "check-in: off"
	if p.CheckinEnabled != nil && *p.CheckinEnabled {
		interval := 14400
		if p.CheckinIntervalSeconds != nil {
			interval = *p.CheckinIntervalSeconds
		}
		last := "—"
		if p.CheckinLastOutcome != nil && *p.CheckinLastOutcome != "" {
			last = *p.CheckinLastOutcome
		}
		checkin = fmt.Sprintf("check-in: on · %s · last: %s", api.CheckinIntervalLabel(interval), last)
		if p.CheckinPausedReason != nil && *p.CheckinPausedReason != "" {
			checkin += " · paused: " + *p.CheckinPausedReason
		}
	}
	lines = append(lines, checkin)
	meta := fmt.Sprintf("status: %s · priority: %s · %d issues (%d done)", p.Status, p.Priority, p.IssueCount, p.DoneCount)
	if p.Archived() {
		meta += " · ARCHIVED"
	}
	if p.UpdatedAt != "" {
		meta += " · updated " + formatUpdated(p.UpdatedAt)
	}
	lines = append(lines, meta)
	lines = append(lines, "")
	lines = append(lines, "Issues:")
	if len(m.wsProjectIssues) == 0 {
		lines = append(lines, "  No issues yet. Press + to add one.")
	}
	for _, iss := range m.wsProjectIssues {
		lines = append(lines, fmt.Sprintf("  %s %s [%s]", displayIdent(iss), iss.Title, iss.Status))
	}
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("Members (%d) — press m:", len(m.wsProjectMembers)))
	if len(m.wsProjectMembers) == 0 {
		lines = append(lines, "  No members yet.")
	}
	for _, mb := range m.wsProjectMembers {
		lines = append(lines, "  "+mb.Name)
	}
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("Resources (%d) — press r:", len(m.wsProjectResources)))
	if len(m.wsProjectResources) == 0 {
		lines = append(lines, "  No resources yet.")
	}
	for _, r := range m.wsProjectResources {
		lines = append(lines, "  "+projResSummary(r))
	}
	lines = append(lines, "")
	lines = append(lines, "n new · e edit · d delete · a archive/restore · + add issue · m members · r resources · L lead · w check-in · esc back")
	return lines
}

func (m Model) wsProjectFormLines() []string {
	verb := "New project"
	if m.projFormEdit {
		verb = "Edit project"
	}
	lines := []string{verb}
	if m.projFormFocus == 0 {
		lines = append(lines, "> title: "+m.projTitle.Value())
	} else {
		lines = append(lines, "  title: "+m.projTitle.Value())
	}
	if m.projFormFocus == 1 {
		lines = append(lines, "> description: "+m.projDesc.Value())
	} else {
		lines = append(lines, "  description: "+m.projDesc.Value())
	}
	lines = append(lines, fmt.Sprintf("  status: %s (S to cycle) · priority: %s (P to cycle)", m.projStatus, m.projPriority))
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.projFormErr != nil {
		lines = append(lines, "  "+m.projFormErr.Error())
	}
	return lines
}

func (m Model) wsProjectConfirmLines() []string {
	lines := []string{
		fmt.Sprintf("Confirm %s project %q? (y/n)", m.projConfirm, m.wsDetailID),
		"y: yes · n/esc: cancel",
	}
	if m.projFormErr != nil {
		lines = append(lines, "Error: "+m.projFormErr.Error())
	}
	return lines
}

func (m Model) wsProjectAddLines() []string {
	if m.projAddLoading {
		return []string{"Loading issues…"}
	}
	if len(m.projAddIssues) == 0 {
		return []string{"No issues."}
	}
	var lines []string
	for i, iss := range m.projAddIssues {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		in := ""
		if iss.ProjectID != nil && *iss.ProjectID == m.wsDetailID {
			in = " (in this project)"
		}
		lines = append(lines, fmt.Sprintf("%s%s %s [%s]%s", mark, displayIdent(iss), iss.Title, iss.Status, in))
	}
	lines = append(lines, "enter: add · esc: back")
	return lines
}

// PRIV-225: project members (row 47) and resources (row 48).

func (m Model) projAddCandidates() []api.WorkspaceMember {
	in := map[string]bool{}
	for _, mb := range m.wsProjectMembers {
		in[mb.UserID] = true
	}
	var out []api.WorkspaceMember
	for _, wm := range m.projWSMembers {
		if !in[wm.UserID] {
			out = append(out, wm)
		}
	}
	return out
}

func (m Model) wsProjectMembersLines() []string {
	if m.projMembersLoading {
		return []string{"Loading members…"}
	}
	lines := []string{fmt.Sprintf("Members (%d)", len(m.wsProjectMembers))}
	if len(m.wsProjectMembers) == 0 {
		lines = append(lines, "  No members yet. Press a to add one.")
	}
	for i, mb := range m.wsProjectMembers {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		line := fmt.Sprintf("%s%s", mark, mb.Name)
		if mb.Email != "" {
			line += " <" + mb.Email + ">"
		}
		lines = append(lines, line)
	}
	if m.projFormErr != nil {
		lines = append(lines, "  "+m.projFormErr.Error())
	}
	lines = append(lines, "", "a add · d remove · esc back")
	return lines
}

func (m Model) wsProjectAddMemberLines() []string {
	if m.projWSLoading {
		return []string{"Loading workspace members…"}
	}
	cands := m.projAddCandidates()
	lines := []string{"Add member"}
	if len(cands) == 0 {
		lines = append(lines, "  No other workspace members.")
	}
	for i, wm := range cands {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		line := fmt.Sprintf("%s%s", mark, wm.Name)
		if wm.Email != "" {
			line += " <" + wm.Email + ">"
		}
		lines = append(lines, line)
	}
	if m.projFormErr != nil {
		lines = append(lines, "  "+m.projFormErr.Error())
	}
	lines = append(lines, "", "enter: add · esc: back")
	return lines
}

func projResSummary(r api.ProjectResource) string {
	summary := r.ResourceType
	if v, _ := r.ResourceRef["url"].(string); v != "" {
		summary += " " + v
	}
	if v, _ := r.ResourceRef["local_path"].(string); v != "" {
		summary += " " + v
	}
	if r.Label != nil && *r.Label != "" {
		summary += " (" + *r.Label + ")"
	}
	return summary
}

func (m Model) wsProjectResourcesLines() []string {
	if m.projResLoading {
		return []string{"Loading resources…"}
	}
	lines := []string{fmt.Sprintf("Resources (%d)", len(m.wsProjectResources))}
	if len(m.wsProjectResources) == 0 {
		lines = append(lines, "  No resources yet. Press n to add one.")
	}
	for i, r := range m.wsProjectResources {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		lines = append(lines, mark+projResSummary(r))
	}
	if m.projFormErr != nil {
		lines = append(lines, "  "+m.projFormErr.Error())
	}
	lines = append(lines, "", "n new · e edit · d delete · esc back")
	return lines
}

func (m Model) projResFormCmd(edit bool, r api.ProjectResource) Model {
	m.wsMode, m.projResFormEdit, m.projResFormID, m.projResFocus, m.projFormErr = wsProjectResourceForm, edit, r.ID, 0, nil
	m.projResType = r.ResourceType
	if m.projResType == "" {
		m.projResType = "github_repo"
	}
	str := func(k string) string {
		v, _ := r.ResourceRef[k].(string)
		return v
	}
	nt := textarea.New()
	nt.Placeholder = "Repository URL or local path"
	nt.SetValue(str("url"))
	if nt.Value() == "" {
		nt.SetValue(str("local_path"))
	}
	nd := textarea.New()
	nd.Placeholder = "Branch ref or daemon ID"
	nd.SetValue(str("ref"))
	if nd.Value() == "" {
		nd.SetValue(str("daemon_id"))
	}
	nl := textarea.New()
	nl.Placeholder = "Label (optional)"
	if r.Label != nil {
		nl.SetValue(*r.Label)
	}
	m.projResValue, m.projResRef, m.projResLabel = &nt, &nd, &nl
	m.projResValue.Focus()
	return m
}

func (m Model) handleProjResForm(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.projSaving {
		return m, nil, true
	}
	switch key {
	case "tab", "shift+tab":
		m.projResFocus = (m.projResFocus + 1) % 3
		m.projResValue.Blur()
		m.projResRef.Blur()
		m.projResLabel.Blur()
		switch m.projResFocus {
		case 0:
			m.projResValue.Focus()
		case 1:
			m.projResRef.Focus()
		case 2:
			m.projResLabel.Focus()
		}
		return m, nil, true
	case "ctrl+s":
		m2, c := m.projResSubmit()
		return m2, c, true
	case "T":
		if m.projResFocus == 0 {
			m.projResType = cycle(api.ProjectResourceTypes, m.projResType, 1)
			m.projResValue.SetValue("")
			m.projResRef.SetValue("")
			return m, nil, true
		}
	case "esc":
		m2, c := m.projOpenResources()
		return m2, c, true
	}
	switch m.projResFocus {
	case 0:
		var cmd tea.Cmd
		m.projResValue, cmd = updTA(m.projResValue, msg)
		return m, cmd, true
	case 1:
		var cmd tea.Cmd
		m.projResRef, cmd = updTA(m.projResRef, msg)
		return m, cmd, true
	default:
		var cmd tea.Cmd
		m.projResLabel, cmd = updTA(m.projResLabel, msg)
		return m, cmd, true
	}
}

func (m Model) projResSubmit() (Model, tea.Cmd) {
	value := strings.TrimSpace(m.projResValue.Value())
	ref := strings.TrimSpace(m.projResRef.Value())
	label := strings.TrimSpace(m.projResLabel.Value())
	if value == "" {
		m.projFormErr = fmt.Errorf("value is required")
		return m, nil
	}
	if m.projResType == "local_directory" && ref == "" {
		m.projFormErr = fmt.Errorf("daemon ID is required for local_directory")
		return m, nil
	}
	m.projSaving = true
	m.projFormErr = nil
	edit, id, pid, typ := m.projResFormEdit, m.projResFormID, m.wsDetailID, m.projResType
	var refMap map[string]any
	if typ == "github_repo" {
		refMap = map[string]any{"url": value}
		if ref != "" {
			refMap["ref"] = ref
		}
	} else {
		refMap = map[string]any{"local_path": value, "daemon_id": ref}
	}
	var labelPtr *string
	if label != "" {
		labelPtr = &label
	}
	return m, func() tea.Msg {
		if edit {
			if m.projUpdateResFn == nil {
				return projActionMsg{err: fmt.Errorf("no update-resource function")}
			}
			_, err := m.projUpdateResFn(context.Background(), pid, id, api.UpdateProjectResourceRequest{ResourceRef: refMap, Label: labelPtr, ClearLabel: edit && label == ""})
			if err != nil {
				return projActionMsg{err: err}
			}
			return projActionMsg{notice: "Resource updated", toResources: true}
		}
		if m.projCreateResFn == nil {
			return projActionMsg{err: fmt.Errorf("no create-resource function")}
		}
		_, err := m.projCreateResFn(context.Background(), pid, api.CreateProjectResourceRequest{ResourceType: typ, ResourceRef: refMap, Label: labelPtr})
		if err != nil {
			return projActionMsg{err: err}
		}
		return projActionMsg{notice: "Resource added", toResources: true}
	}
}

func (m Model) wsProjectResourceFormLines() []string {
	verb := "New resource"
	if m.projResFormEdit {
		verb = "Edit resource"
	}
	valueLabel, refLabel := "url:", "ref (branch, optional):"
	if m.projResType == "local_directory" {
		valueLabel, refLabel = "local_path:", "daemon_id:"
	}
	lines := []string{verb, fmt.Sprintf("  type: %s (T to cycle)", m.projResType)}
	fields := []struct {
		label string
		val   string
	}{
		{valueLabel, m.projResValue.Value()},
		{refLabel, m.projResRef.Value()},
		{"label:", m.projResLabel.Value()},
	}
	for i, f := range fields {
		mark := "  "
		if i == m.projResFocus {
			mark = "> "
		}
		lines = append(lines, mark+f.label+" "+f.val)
	}
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.projFormErr != nil {
		lines = append(lines, "  "+m.projFormErr.Error())
	}
	return lines
}

func (m Model) wsProjectLeadLines() []string {
	if m.projLeadLoad {
		return []string{"Loading lead candidates…"}
	}
	lines := []string{"Lead picker (members + agents) — Enter selects, first row clears the lead"}
	lines = append(lines, "  No lead")
	for i, ch := range m.projLeadCands {
		mark := "  "
		if i+1 == m.wsCursor {
			mark = "> "
		}
		lines = append(lines, mark+ch.name+" ("+ch.typ+")")
	}
	lines = append(lines, "", "j/k move · enter select · esc back")
	return lines
}

func (m Model) wsProjectCheckinLines() []string {
	if m.projCheckinLoad {
		return []string{"Loading check-in…"}
	}
	p := m.wsProject
	enabled := p.CheckinEnabled != nil && *p.CheckinEnabled
	interval := 14400
	if p.CheckinIntervalSeconds != nil {
		interval = *p.CheckinIntervalSeconds
	}
	lines := []string{
		"Check-in / wakeups",
		fmt.Sprintf("enabled: %v · interval: %s (%ds)", enabled, api.CheckinIntervalLabel(interval), interval),
		fmt.Sprintf("status: %s · manual: %v · overdue: %v", extrasFirst(m.projCheckin.Status, "unknown"), m.projCheckin.Manual, m.projCheckin.Overdue),
	}
	if m.projCheckin.NextAt != "" {
		lines = append(lines, "next: "+m.projCheckin.NextAt)
	}
	if p.CheckinLastOutcome != nil && *p.CheckinLastOutcome != "" {
		lines = append(lines, "last outcome: "+*p.CheckinLastOutcome)
	}
	if p.CheckinLastNote != nil && *p.CheckinLastNote != "" {
		lines = append(lines, "last note: "+*p.CheckinLastNote)
	}
	lines = append(lines, "", "space toggle · I interval · enter run now · esc back")
	return lines
}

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

func (m Model) WithProjects(list ProjectsFunc, get ProjectFunc, create CreateProjectFunc, update UpdateProjectFunc, del DeleteProjectFunc, archive ArchiveProjectFunc, restore RestoreProjectFunc, issues ProjectIssuesFunc, setIssue SetIssueProjectFunc) Model {
	m.projListFn, m.projGetFn, m.projCreateFn, m.projUpdateFn, m.projDeleteFn = list, get, create, update, del
	m.projArchiveFn, m.projRestoreFn, m.projIssuesFn, m.projSetIssueFn = archive, restore, issues, setIssue
	return m
}

const (
	wsProjectDetail wsMode = 100 + iota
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
)

type projLoadedMsg struct {
	projects []api.Project
	err      error
}
type projDetailMsg struct {
	project api.Project
	issues  []api.Issue
	err     error
}
type projActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool // reload detail
}
type projIssuesMsg struct {
	issues []api.Issue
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
	get, issues := m.projGetFn, m.projIssuesFn
	return m, func() tea.Msg {
		var msg projDetailMsg
		if get == nil {
			msg.err = fmt.Errorf("no project function")
			return msg
		}
		msg.project, msg.err = get(context.Background(), id)
		if msg.err == nil && issues != nil {
			msg.issues, msg.err = issues(context.Background(), id)
		}
		return msg
	}
}

func (m Model) applyProjLoaded(msg projLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	if msg.err != nil {
		m.wsErr = msg.err
		return m, nil
	}
	m.wsFetched, m.wsErr = true, nil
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
	m.wsProject, m.wsProjectIssues = msg.project, msg.issues
	return m, nil
}

func (m Model) applyProjAction(msg projActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.projFormErr, m.projSaving = msg.err, false
		return m, nil
	}
	m.wsNotice, m.projSaving = msg.notice, false
	if msg.toList {
		m.wsMode, m.wsDetailErr = wsList, nil
		return m, m.wsListCmd(ScreenProjects)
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
	m.projTitle, m.projDesc = nt, nd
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

func (m Model) projConfirmCmd(action string) (Model, tea.Cmd) {
	m.wsMode, m.projConfirm = wsProjectConfirm, action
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
		}
		if err != nil {
			return projActionMsg{err: err}
		}
		if action == "delete" {
			return projActionMsg{notice: notice, toList: true}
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
			m.projTitle, cmd = m.projTitle.Update(msg)
			return m, cmd, true
		}
		var cmd tea.Cmd
		m.projDesc, cmd = m.projDesc.Update(msg)
		return m, cmd, true
	case wsProjectConfirm:
		switch key {
		case "y":
			{
				m2, c := m.projDoConfirm()
				return m2, c, true
			}
		case "n", "esc":
			if m.wsDetailID != "" {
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
		case "up":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
			return m, nil, true
		case "down":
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
			m.wsDetailID = p.ID
			{
				m2, c := m.projConfirmCmd("delete")
				return m2, c, true
			}
		}
	case "a":
		if p, ok := cur(); ok {
			m.wsDetailID = p.ID
			if p.Archived() {
				{
					m2, c := m.projConfirmCmd("restore")
					return m2, c, true
				}
			}
			{
				m2, c := m.projConfirmCmd("archive")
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
	lines = append(lines, "n new · e edit · d delete · a archive/restore · + add issue · esc back")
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
	return []string{
		fmt.Sprintf("Confirm %s project %q? (y/n)", m.projConfirm, m.wsDetailID),
		"y: yes · n/esc: cancel",
	}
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

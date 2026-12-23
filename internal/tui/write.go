package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

type assigneesLoadedMsg struct {
	assignees []api.Assignee
	err       error
}

type issueCreatedMsg struct {
	issue api.Issue
	err   error
}

type issueUpdatedMsg struct {
	issue api.Issue
	err   error
}

func (m Model) assigneesCmd() tea.Cmd {
	fn := m.assigneesFn
	return func() tea.Msg {
		if fn == nil {
			return assigneesLoadedMsg{}
		}
		a, err := fn(context.Background())
		return assigneesLoadedMsg{assignees: a, err: err}
	}
}

func (m Model) applyAssigneesLoaded(msg assigneesLoadedMsg) (Model, tea.Cmd) {
	m.assignees, m.assigneeErr = msg.assignees, msg.err
	if m.detailMode == detailEdit && m.detailIssue.AssigneeID != nil && *m.detailIssue.AssigneeID != "" {
		found := false
		for i, a := range m.assignees {
			if a.ID == *m.detailIssue.AssigneeID {
				m.editAssignee, found = i+1, true
				break
			}
		}
		if !found {
			m.assignees = append([]api.Assignee{{ID: *m.detailIssue.AssigneeID, Type: m.detailIssue.AssigneeType, Label: *m.detailIssue.AssigneeID}}, m.assignees...)
			m.editAssignee = 1
		}
	}
	if m.formAssignee > len(m.assignees) {
		m.formAssignee = len(m.assignees)
	}
	if m.detailMode == detailEdit && m.editAssignee > len(m.assignees) {
		m.editAssignee = len(m.assignees)
	}
	return m, nil
}

func (m *Model) syncFormSize() {
	w := m.width - 2
	if w < 10 {
		w = 10
	}
	m.formTitle.Width = w
	m.formDesc.SetWidth(w)
	m.formDesc.SetHeight(3)
}

// openCreate resets the form and loads assignees (banner shows a fetch error,
// form still works with Unassigned only).
func (m Model) openCreate() (Model, tea.Cmd) {
	m.view = viewCreate
	m.formTitle.SetValue("")
	m.formDesc.SetValue("")
	m.formFocus, m.formStatus, m.formAssignee, m.formPriority = 0, 0, 0, 0
	m.formSubmitting, m.formDiscard = false, false
	m.formErr = nil
	m.formTitle.Focus()
	m.formDesc.Blur()
	m.syncFormSize()
	return m, m.assigneesCmd()
}

func (m Model) formDirty() bool {
	return strings.TrimSpace(m.formTitle.Value()) != "" || strings.TrimSpace(m.formDesc.Value()) != "" ||
		m.formStatus != 0 || m.formAssignee != 0 || m.formPriority != 0
}

func (m Model) handleCreateKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.formDiscard {
		switch key {
		case "y":
			m.view, m.formDiscard = viewList, false
		default: // n or anything: keep editing
			m.formDiscard = false
		}
		return m, nil
	}
	if m.formSubmitting {
		return m, nil
	}
	switch {
	case matches(Keys.Close, key):
		if m.formDirty() {
			m.formDiscard = true
		} else {
			m.view = viewList
		}
	case matches(Keys.Send, key):
		if strings.TrimSpace(m.formTitle.Value()) == "" {
			m.formErr = errors.New("Title is required.")
			m.formFocus = 0
			m.formTitle.Focus()
			m.formDesc.Blur()
			return m, nil
		}
		m.formErr, m.formSubmitting = nil, true
		return m, m.createCmd()
	case matches(Keys.FormNext, key):
		m.formFocus = (m.formFocus + 1) % 5
		m.focusFormField()
	case matches(Keys.FormPrev, key):
		m.formFocus = (m.formFocus + 4) % 5
		m.focusFormField()
	// Text fields: arrows only — j/k must type in Title/Description.
	case m.formFocus <= 1 && key == "up":
		if m.formFocus == 0 {
			m.formFocus = 4
			m.focusFormField()
		} else {
			var cmd tea.Cmd
			m.formDesc, cmd = m.formDesc.Update(msg)
			return m, cmd
		}
	case m.formFocus <= 1 && key == "down":
		if m.formFocus == 0 {
			m.formFocus = 1
			m.focusFormField()
		} else {
			var cmd tea.Cmd
			m.formDesc, cmd = m.formDesc.Update(msg)
			return m, cmd
		}
	case m.formFocus >= 2 && key == "r" && m.assigneeErr != nil:
		return m, m.assigneesCmd()
	case m.formFocus >= 2 && (matches(Keys.Up, key) || key == "k"):
		m.cycleFormSelector(-1)
	case m.formFocus >= 2 && (matches(Keys.Down, key) || key == "j"):
		m.cycleFormSelector(1)
	case m.formFocus == 0:
		var cmd tea.Cmd
		m.formTitle, cmd = m.formTitle.Update(msg)
		return m, cmd
	case m.formFocus == 1:
		var cmd tea.Cmd
		m.formDesc, cmd = m.formDesc.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) focusFormField() {
	m.formTitle.Blur()
	m.formDesc.Blur()
	if m.formFocus == 0 {
		m.formTitle.Focus()
	} else if m.formFocus == 1 {
		m.formDesc.Focus()
	}
}

func (m *Model) cycleFormSelector(delta int) {
	cycle := func(v, n int) int {
		v += delta
		if v < 0 {
			return n - 1
		}
		if v >= n {
			return 0
		}
		return v
	}
	switch m.formFocus {
	case 2:
		m.formStatus = cycle(m.formStatus, len(Statuses))
	case 3:
		m.formAssignee = cycle(m.formAssignee, len(m.assignees)+1)
	case 4:
		m.formPriority = cycle(m.formPriority, len(api.Priorities))
	}
}

func (m Model) createCmd() tea.Cmd {
	fn, req := m.createIssue, m.createRequest()
	return func() tea.Msg {
		if fn == nil {
			return issueCreatedMsg{err: errors.New("no create function")}
		}
		iss, err := fn(context.Background(), req)
		return issueCreatedMsg{issue: iss, err: err}
	}
}

func (m Model) createRequest() api.CreateIssueRequest {
	req := api.CreateIssueRequest{
		Title:    strings.TrimSpace(m.formTitle.Value()),
		Status:   Statuses[m.formStatus],
		Priority: api.Priorities[m.formPriority],
	}
	if strings.TrimSpace(m.formDesc.Value()) != "" {
		d := m.formDesc.Value()
		req.Description = &d
	}
	if m.formAssignee > 0 && m.formAssignee-1 < len(m.assignees) {
		a := m.assignees[m.formAssignee-1]
		id, typ := a.ID, a.Type
		req.AssigneeID, req.AssigneeType = &id, &typ
	}
	return req
}

func (m Model) applyIssueCreated(msg issueCreatedMsg) (Model, tea.Cmd) {
	m.formSubmitting = false
	if msg.err != nil {
		m.formErr = msg.err
		return m, nil
	}
	m.view = viewList
	m.notice = "Created " + displayIdent(msg.issue)
	m.selectCreatedID = msg.issue.ID
	return m, m.fetchCmd()
}

func (m Model) createFooter(width int) string {
	var line string
	switch {
	case m.formDiscard:
		line = "Discard draft? y/n"
	case m.formSubmitting:
		line = "Creating…"
	case width < 40:
		line = "Ctrl+S submit · Esc cancel"
	default:
		line = "Tab next field · ↑/↓ change · Ctrl+S submit · Esc cancel"
	}
	return m.st.footer.Render(truncateRunes(line, width))
}

func (m Model) createBodyLines(width, height int) []string {
	if m.formDiscard {
		return []string{"Discard draft? y/n"}
	}
	if m.formSubmitting {
		return []string{"Creating…"}
	}
	marker := func(focus int) string {
		if m.formFocus == focus {
			return "> "
		}
		return "  "
	}
	lines := []string{
		marker(0) + "Title: " + m.formTitle.View(),
		marker(1) + "Description:",
		m.formDesc.View(),
		marker(2) + "Status: [" + Statuses[m.formStatus] + "]",
		marker(3) + "Assignee: [" + m.assigneeLabel(m.formAssignee) + "]",
		marker(4) + "Priority: [" + api.Priorities[m.formPriority] + "]",
	}
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) assigneeLabel(idx int) string {
	if idx <= 0 || idx-1 >= len(m.assignees) {
		return "Unassigned"
	}
	a := m.assignees[idx-1]
	if a.Label != "" {
		return a.Label
	}
	return a.ID
}

// --- Detail edit bar ---

func (m Model) openEdit() (Model, tea.Cmd) {
	m.detailMode = detailEdit
	m.editErr, m.editSaving = nil, false
	m.editStatus = indexOf(Statuses, m.detailIssue.Status)
	if m.editStatus < 0 {
		m.editStatus = 0
	}
	m.editPriority = indexOf(api.Priorities, m.detailIssue.Priority)
	if m.editPriority < 0 {
		m.editPriority = 0
	}
	m.editAssignee = 0
	if m.detailIssue.AssigneeID != nil && *m.detailIssue.AssigneeID != "" {
		for i, a := range m.assignees {
			if a.ID == *m.detailIssue.AssigneeID {
				m.editAssignee = i + 1
				break
			}
		}
		// If not yet loaded, keep 0; applyAssigneesLoaded re-clamps only.
		// Preserve the raw id by prepending it when unknown.
		if m.editAssignee == 0 && len(m.assignees) > 0 {
			m.assignees = append([]api.Assignee{{ID: *m.detailIssue.AssigneeID, Type: m.detailIssue.AssigneeType, Label: *m.detailIssue.AssigneeID}}, m.assignees...)
			m.editAssignee = 1
		}
	}
	m.editFocus = 0
	return m, m.assigneesCmd()
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return -1
}

func (m Model) handleEditKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.editSaving {
		return m, nil
	}
	switch {
	case matches(Keys.Close, key):
		m.detailMode, m.editErr = detailBrowse, nil
	case matches(Keys.Send, key) || matches(Keys.Enter, key):
		m.editErr, m.editSaving = nil, true
		return m, m.updateCmd()
	case matches(Keys.FormNext, key):
		m.editFocus = (m.editFocus + 1) % 3
	case matches(Keys.FormPrev, key):
		m.editFocus = (m.editFocus + 2) % 3
	case matches(Keys.Up, key) || key == "k":
		m.cycleEditSelector(-1)
	case matches(Keys.Down, key) || key == "j":
		m.cycleEditSelector(1)
	}
	return m, nil
}

func (m *Model) cycleEditSelector(delta int) {
	cycle := func(v, n int) int {
		if n <= 0 {
			return 0
		}
		v += delta
		if v < 0 {
			return n - 1
		}
		if v >= n {
			return 0
		}
		return v
	}
	switch m.editFocus {
	case 0:
		m.editStatus = cycle(m.editStatus, len(Statuses))
	case 1:
		m.editPriority = cycle(m.editPriority, len(api.Priorities))
	case 2:
		m.editAssignee = cycle(m.editAssignee, len(m.assignees)+1)
	}
}

func (m Model) updateCmd() tea.Cmd {
	fn := m.updateIssue
	id := m.detailID
	status, priority := Statuses[m.editStatus], api.Priorities[m.editPriority]
	var aid *string
	typ := ""
	if m.editAssignee > 0 && m.editAssignee-1 < len(m.assignees) {
		a := m.assignees[m.editAssignee-1]
		id2 := a.ID
		aid, typ = &id2, a.Type
	}
	return func() tea.Msg {
		if fn == nil {
			return issueUpdatedMsg{err: errors.New("no update function")}
		}
		iss, err := fn(context.Background(), id, status, priority, aid, typ)
		return issueUpdatedMsg{issue: iss, err: err}
	}
}

func (m Model) applyIssueUpdated(msg issueUpdatedMsg) (Model, tea.Cmd) {
	m.editSaving = false
	if msg.err != nil {
		m.editErr = msg.err
		return m, nil
	}
	if msg.issue.ID != "" {
		m.detailIssue = msg.issue
		for i := range m.issues {
			if m.issues[i].ID == msg.issue.ID {
				m.issues[i] = msg.issue
			}
		}
	}
	m.detailMode = detailBrowse
	m.editErr = nil
	m.notice = fmt.Sprintf("Saved: status %s · priority %s", m.detailIssue.Status, m.detailIssue.Priority)
	return m, nil
}

func (m Model) editBarLines(width int) []string {
	if m.detailMode != detailEdit {
		return nil
	}
	marker := func(focus int) string {
		if m.editFocus == focus {
			return "> "
		}
		return "  "
	}
	return []string{
		"Edit issue",
		marker(0) + "Status: [" + Statuses[m.editStatus] + "]",
		marker(1) + "Priority: [" + api.Priorities[m.editPriority] + "]",
		marker(2) + "Assignee: [" + m.assigneeLabel(m.editAssignee) + "]",
	}
}

func displayIdent(iss api.Issue) string {
	if iss.Identifier != "" {
		return iss.Identifier
	}
	return iss.ID
}

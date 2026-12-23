package tui

import (
	"context"
	"errors"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

type assigneesLoadedMsg struct {
	assignees []api.Assignee
	err       error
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
	if m.detailMode == detailEdit && m.editAssignee > len(m.assignees) {
		m.editAssignee = len(m.assignees)
	}
	return m, nil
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

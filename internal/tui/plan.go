package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

// Plan-setup screen (PRIV-125/127, spec PRIV-126 §3-§6): "plan" is an
// issue via POST /api/issues. Five fields, focus order = Tab order.

var planPriorities = []string{"urgent", "high", "medium", "low", "none"}

type planField int

const (
	planTitle planField = iota
	planDesc
	planStatus
	planPriority
	planAssignee
)

type planMode int

const (
	planEditing planMode = iota
	planSubmitting
	planSuccess
	planDiscard
)

type planCreatedMsg struct {
	issue api.Issue
	err   error
}

type planState struct {
	parentID    string
	mode        planMode
	focus       planField
	title       string
	desc        *textarea.Model
	statusIdx   int // into Statuses, default todo
	prioIdx     int // into planPriorities, default none
	fieldErr    map[planField]string
	errMsg      string
	created     api.Issue
	assigneeIdx int // 0=Unassigned, 1..=m.assignees[i-1]
}

func newPlanState() planState {
	ta := textarea.New()
	ta.Placeholder = "Add details…"
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	return planState{
		desc:      &ta,
		statusIdx: indexOf(Statuses, "todo"),
		prioIdx:   indexOf(planPriorities, "none"),
		fieldErr:  map[planField]string{},
	}
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return 0
}

func (m Model) resetPlan() {
	m.plan = newPlanState()
	m.syncPlanSize()
}

func (m *Model) syncPlanSize() {
	if m.width > 0 {
		w := m.width - 4 // modal body inset (2 per side)
		if w < 1 {
			w = 1
		}
		m.plan.desc.SetWidth(w)
	}
	m.plan.desc.SetHeight(3)
}

func (p *planState) dirty() bool {
	return strings.TrimSpace(p.title) != "" || strings.TrimSpace(p.desc.Value()) != ""
}

// validateTitle records a title error (blur/submit); true when valid.
func (p *planState) validateTitle() bool {
	switch {
	case strings.TrimSpace(p.title) == "":
		p.fieldErr[planTitle] = "Title is required."
	case len([]rune(p.title)) > 120:
		p.fieldErr[planTitle] = "Title is too long (max 120)."
	default:
		delete(p.fieldErr, planTitle)
		return true
	}
	return false
}

func (m Model) openPlanForParent(parentID string) (Model, tea.Cmd) {
	if m.view == viewList {
		m.planReturn = m.currentScreen // only `n` sets the origin; Ctrl+arrows keep it
	}
	m.resetPlan()
	m.plan.parentID = parentID
	m.view, m.currentScreen = viewPlan, ScreenPlan
	m.overlay, m.notice = overlayNone, ""
	return m, nil
}

func (m Model) openPlan() (Model, tea.Cmd) {
	if m.view == viewList {
		m.planReturn = m.currentScreen // `n` sets the origin; Ctrl+arrows keep it
	}
	m.resetPlan()
	m.view, m.currentScreen = viewPlan, ScreenPlan
	m.overlay, m.notice = overlayNone, ""
	return m, m.assigneesCmd()
}

func (m Model) planBack() (Model, tea.Cmd) {
	if m.plan.parentID != "" {
		iss := m.issueByID(m.plan.parentID)
		if iss != nil {
			return m.openDetail(*iss)
		}
	}
	target := m.planReturn
	if target == "" || target == ScreenPlan {
		target = ScreenIssues
	}
	m.view, m.currentScreen = viewList, target
	m.restoreState()
	return m, nil
}

func (m Model) planCreateCmd() tea.Cmd {
	create, req := m.createIssue, m.plan.withAssignees(m.assignees)
	return func() tea.Msg {
		if create == nil {
			return planCreatedMsg{err: fmt.Errorf("no create function")}
		}
		iss, err := create(context.Background(), req)
		return planCreatedMsg{issue: iss, err: err}
	}
}

func (p planState) request() api.CreateIssueRequest {
	// Reuses M5's CreateIssueRequest/CreateIssue (PR #7); no duplicate API.
	desc := strings.TrimSpace(p.desc.Value())
	var descPtr *string
	if desc != "" {
		descPtr = &desc
	}
	req := api.CreateIssueRequest{
		Title:       strings.TrimSpace(p.title),
		Description: descPtr,
		Status:      Statuses[p.statusIdx],
		Priority:    planPriorities[p.prioIdx],
	}
	if p.parentID != "" {
		req.ParentIssueID = &p.parentID
	}
	// assigneeIdx is resolved against Model.assignees by openPlan's
	// assigneesCmd; request() has no Model, so callers set fields via
	// planRequestWithAssignees. Kept here for the no-assignee path.
	return req
}

// planRequestWithAssignees fills assignee from the loaded list.
func (p *planState) withAssignees(assignees []api.Assignee) api.CreateIssueRequest {
	req := p.request()
	if p.assigneeIdx > 0 && p.assigneeIdx-1 < len(assignees) {
		a := assignees[p.assigneeIdx-1]
		req.AssigneeID, req.AssigneeType = &a.ID, &a.Type
	}
	return req
}

func (m Model) applyPlanCreated(msg planCreatedMsg) (Model, tea.Cmd) {
	if m.view != viewPlan {
		return m, nil // left the screen while submitting
	}
	if msg.err != nil {
		m.plan.mode, m.plan.errMsg = planEditing, planErrorText(msg.err)
		m.plan.focus = planErrorField(msg.err, m.plan.focus)
		return m, nil
	}
	m.plan.mode, m.plan.created, m.plan.errMsg = planSuccess, msg.issue, ""
	return m, nil
}

func planErrorText(err error) string {
	switch {
	case api.IsUnauthorized(err):
		return "Cannot reach server (401). Check connection / token."
	case api.IsConflict(err):
		return "An issue with this title already exists."
	default:
		return err.Error()
	}
}

func planErrorField(err error, keep planField) planField {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "title"):
		return planTitle
	case strings.Contains(msg, "status"):
		return planStatus
	case strings.Contains(msg, "priority"):
		return planPriority
	}
	return keep
}

func (m Model) handlePlanKey(msg keyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	switch m.plan.mode {
	case planDiscard:
		if key == "y" {
			return m.planBack()
		}
		m.plan.mode = planEditing // n, Esc, Ctrl+C, Ctrl+S, anything else: keep editing
		m.plan.desc.Focus()
		return m, nil
	case planSubmitting:
		if key == "esc" {
			return m.planBack()
		}
		return m, nil
	case planSuccess:
		if matches(Keys.Enter, key) {
			return m.openDetail(m.plan.created)
		}
		m2, _ := m.planBack()
		return m2, m2.fetchCmd()
	}
	// Editing.
	switch {
	case key == "ctrl+right":
		return m.switchRelative(1)
	case key == "ctrl+left":
		return m.switchRelative(-1)
	case len(key) == 1 && ((key[0] >= '1' && key[0] <= '9') || key[0] == '0'):
		return m.switchByNumber(int(key[0] - '0'))
	case matches(Keys.PlanSubmit, key):
		if !m.plan.validateTitle() {
			m.plan.focus = planTitle
			return m, nil
		}
		m.plan.mode, m.plan.errMsg, m.plan.fieldErr = planSubmitting, "", map[planField]string{}
		return m, m.planCreateCmd()
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		if m.plan.dirty() {
			m.plan.mode = planDiscard
			return m, nil
		}
		return m.planBack()
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Next, key): // Tab
		m.planMoveFocus(1)
	case matches(Keys.Prev, key): // Shift+Tab
		m.planMoveFocus(-1)
	case m.plan.focus == planDesc:
		var cmd tea.Cmd
		u, c := m.plan.desc.Update(toTeaKey(msg))
		cmd = c
		m.plan.desc = &u
		return m, cmd
	case m.plan.focus == planTitle:
		return m.planTitleKey(msg), nil
	case m.plan.focus == planStatus || m.plan.focus == planPriority || m.plan.focus == planAssignee:
		return m.planPickerKey(key), nil
	}
	return m, nil
}

func (m *Model) planMoveFocus(delta int) {
	if m.plan.focus == planTitle {
		m.plan.validateTitle()
	}
	f := int(m.plan.focus) + delta
	if f < 0 {
		f = 4
	}
	if f > 4 {
		f = 0
	}
	m.plan.focus = planField(f)
	m.plan.desc.Blur()
	if m.plan.focus == planDesc {
		m.plan.desc.Focus()
	}
}

func (m Model) planTitleKey(msg keyMsg) Model {
	switch {
	case matches(Keys.Enter, msg.String()):
		m.planMoveFocus(1)
	case msg.String() == "backspace":
		if r := []rune(m.plan.title); len(r) > 0 {
			m.plan.title = string(r[:len(r)-1])
			delete(m.plan.fieldErr, planTitle)
		}
	case msg.text == " " || msg.s == " ":
		if len([]rune(m.plan.title)) < 120 {
			m.plan.title += " "
			delete(m.plan.fieldErr, planTitle)
		}
	case len(msg.text) > 0:
		// Bubbletea batches fast typing/paste into one KeyMsg; append all runes.
		for _, r := range []rune(msg.text) {
			if r >= ' ' && len([]rune(m.plan.title)) < 120 {
				m.plan.title += string(r)
			}
		}
		if len(msg.text) > 0 {
			delete(m.plan.fieldErr, planTitle)
		}
	}
	return m
}

// planAssigneeLabel is the selectable assignee (0=Unassigned).
func (m Model) planAssigneeLabel() string {
	if m.plan.assigneeIdx <= 0 || m.plan.assigneeIdx-1 >= len(m.assignees) {
		return "Unassigned"
	}
	return m.assignees[m.plan.assigneeIdx-1].Label
}

func (m Model) planPickerKey(key string) Model {
	if m.plan.focus == planAssignee {
		switch {
		case matches(Keys.Up, key):
			if m.plan.assigneeIdx > 0 {
				m.plan.assigneeIdx--
			}
		case matches(Keys.Down, key):
			if m.plan.assigneeIdx < len(m.assignees) {
				m.plan.assigneeIdx++
			}
		case matches(Keys.Enter, key):
			m.planMoveFocus(1)
		}
		return m
	}
	list := Statuses
	idx := &m.plan.statusIdx
	if m.plan.focus == planPriority {
		list, idx = planPriorities, &m.plan.prioIdx
	}
	switch {
	case matches(Keys.Up, key):
		if *idx > 0 {
			*idx--
		}
	case matches(Keys.Down, key):
		if *idx < len(list)-1 {
			*idx++
		}
	case matches(Keys.Enter, key):
		m.planMoveFocus(1)
	}
	return m
}

// planFooterText is generated from Keys (single source of truth).
func planFooterText(width int, m Model) string {
	if m.overlay == overlayHelp {
		return "Esc / ? / q close"
	}
	switch m.plan.mode {
	case planDiscard:
		return "Discard changes? y/n"
	case planSubmitting:
		if m.dumb {
			return "Creating…"
		}
		return m.spinner.View() + " Creating…"
	case planSuccess:
		return "Enter open detail · Esc back to list"
	}
	if width < 40 {
		return "Ctrl+S create · Ctrl+←/→ screens"
	}
	return "Tab next field · " + sendLabel() + " create · Ctrl+←/→ screens · " + Keys.Close[0] + " cancel · " + Keys.Help[0] + " help"
}

func (m Model) planBodyLines(width, height int) []string {
	lines, _, _ := m.planInnerLines(width, height)
	return lines
}

func (m Model) planCompactLine(f planField, inner int) string {
	prefix := "· "
	if m.plan.focus == f {
		prefix = "┃ "
	}
	switch f {
	case planTitle:
		v := m.plan.title
		if v == "" {
			v = truncateRunes("e.g. Fix login timeout…", inner-9)
		}
		if errMsg, ok := m.plan.fieldErr[f]; ok {
			return prefix + "Title: " + v + "  ! " + errMsg
		}
		return prefix + "Title: " + v
	case planDesc:
		v := strings.Split(m.plan.desc.Value(), "\n")[0]
		if strings.TrimSpace(v) == "" {
			v = "Add details…"
		}
		return prefix + "Description: " + truncateRunes(v, inner-14)
	case planStatus:
		return prefix + "Status: " + fieldIcon() + " " + Statuses[m.plan.statusIdx]
	}
	return prefix + "Priority: " + fieldIcon() + " " + planPriorities[m.plan.prioIdx]
}

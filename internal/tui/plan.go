package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/QBANIN/multicatui/internal/api"
)

// The plan screen (Designer spec, PRIV-125 stage 1): "plan" = issue,
// created with POST /api/issues. Fields in spec order: Title,
// Description, Status, Priority, Assignee (v1: only Unassigned).

var planPriorities = []string{"urgent", "high", "medium", "low", "none"}

type planField int

const (
	planFieldTitle planField = iota
	planFieldDescription
	planFieldStatus
	planFieldPriority
	planFieldAssignee
)

const planFieldCount = 5

type planMode int

const (
	planEditing planMode = iota
	planDiscard
	planSuccess
)

type planForm struct {
	title      textinput.Model
	desc       textarea.Model
	focus      planField
	statusIdx  int
	priorityIx int
	mode       planMode
	submitting bool
	titleErr   string
	apiErr     string
	created    api.Issue
}

type planCreatedMsg struct {
	issue api.Issue
	err   error
}

func newPlanForm() planForm {
	ti := textinput.New()
	ti.Placeholder = "e.g. Fix login timeout…"
	ti.CharLimit = 120
	ta := textarea.New()
	ta.Placeholder = "Describe the plan…"
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	return planForm{
		title:      ti,
		desc:       ta,
		focus:      planFieldTitle,
		statusIdx:  indexOf(Statuses, "todo"),
		priorityIx: indexOf(planPriorities, "none"),
	}
}

func indexOf(xs []string, v string) int {
	for i, x := range xs {
		if x == v {
			return i
		}
	}
	return 0
}

func (m Model) openPlan() Model {
	m.view = viewPlan
	m.currentScreen = ScreenPlan
	m.overlay = overlayNone
	m.notice = ""
	m.plan = newPlanForm()
	m.syncPlanSize()
	m.planSetFocus(planFieldTitle)
	return m
}

func (m *Model) syncPlanSize() {
	w := m.width
	if w <= 0 {
		w = 80
	}
	inner := planFrameWidth(w) - 4
	if inner < 10 {
		inner = 10
	}
	m.plan.title.Width = inner
	m.plan.desc.SetWidth(inner)
	m.plan.desc.SetHeight(3)
}

// planFrameWidth is the spec §3/§6 frame width: min(width-4, 76),
// width-2 on <40-col terminals.
func planFrameWidth(width int) int {
	if width < 40 {
		return width - 2
	}
	if width-4 > 76 {
		return 76
	}
	return width - 4
}

func (m Model) planCmd() tea.Cmd {
	create := m.createIssue
	req := api.CreateIssueRequest{
		Title:       strings.TrimSpace(m.plan.title.Value()),
		Description: m.plan.desc.Value(),
		Status:      Statuses[m.plan.statusIdx],
		Priority:    planPriorities[m.plan.priorityIx],
	}
	return func() tea.Msg {
		if create == nil {
			return planCreatedMsg{err: fmt.Errorf("no create function")}
		}
		iss, err := create(context.Background(), req)
		return planCreatedMsg{issue: iss, err: err}
	}
}

func (m Model) applyPlanCreated(msg planCreatedMsg) (Model, tea.Cmd) {
	if m.view != viewPlan || !m.plan.submitting {
		return m, nil
	}
	m.plan.submitting = false
	if msg.err != nil {
		m.plan.mode = planEditing
		m.plan.apiErr = msg.err.Error()
		m.planSetFocus(planErrorField(msg.err, m.plan.focus))
		return m, nil
	}
	m.plan.mode = planSuccess
	m.plan.created = msg.issue
	return m, nil
}

func planErrorField(err error, current planField) planField {
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "priority"):
		return planFieldPriority
	case strings.Contains(s, "status"):
		return planErrorStatus()
	case strings.Contains(s, "title"):
		return planFieldTitle
	default:
		return current
	}
}

func planErrorStatus() planField { return planFieldStatus }

func (m *Model) planSetFocus(f planField) {
	if m.plan.focus == planFieldTitle && f != planFieldTitle {
		m.plan.titleErr = validatePlanTitle(m.plan.title.Value())
	}
	m.plan.focus = f
	m.plan.title.Blur()
	m.plan.desc.Blur()
	switch f {
	case planFieldTitle:
		m.plan.title.Focus()
	case planFieldDescription:
		m.plan.desc.Focus()
	}
}

func (m *Model) planMoveFocus(delta int) {
	f := int(m.plan.focus) + delta
	for f < 0 {
		f += planFieldCount
	}
	f %= planFieldCount
	m.planSetFocus(planField(f))
}

func validatePlanTitle(s string) string {
	if strings.TrimSpace(s) == "" {
		return "Title is required."
	}
	if utf8.RuneCountInString(strings.TrimSpace(s)) > 120 {
		return "Title is too long (max 120)."
	}
	return ""
}

func (m Model) planDirty() bool {
	return strings.TrimSpace(m.plan.title.Value()) != "" || strings.TrimSpace(m.plan.desc.Value()) != ""
}

func (m Model) planCancel() (Model, tea.Cmd) {
	if m.planDirty() {
		m.plan.mode = planDiscard
		return m, nil
	}
	return m.planClose(false)
}

func (m Model) planClose(refresh bool) (Model, tea.Cmd) {
	m.view = viewList
	m.currentScreen = ScreenIssues
	m.plan.mode, m.plan.submitting = planEditing, false
	m.plan.title.Blur()
	m.plan.desc.Blur()
	m.overlay = overlayNone
	if refresh && m.fetch != nil {
		return m, m.fetchCmd()
	}
	return m, nil
}

func (m Model) planSubmit() (Model, tea.Cmd) {
	m.plan.titleErr = validatePlanTitle(m.plan.title.Value())
	if m.plan.titleErr != "" {
		m.planSetFocus(planFieldTitle)
		return m, nil
	}
	m.plan.apiErr, m.plan.submitting = "", true
	return m, m.planCmd()
}

func (m Model) handlePlanKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	switch m.plan.mode {
	case planSuccess:
		if matches(Keys.Enter, key) && m.plan.created.ID != "" && m.detailFetch != nil {
			m2, cmd := m.openDetail(m.plan.created)
			m2.backStack = append(m2.backStack, ScreenIssues)
			return m2, cmd
		}
		return m.planClose(true)
	case planDiscard:
		if key == "y" {
			return m.planClose(false)
		}
		m.plan.mode = planEditing
		m.planSetFocus(m.plan.focus)
		return m, nil
	}
	if m.plan.submitting {
		if matches(Keys.Close, key) || matches(Keys.Quit, key) {
			return m.planClose(false)
		}
		return m, nil
	}
	switch {
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		return m.planCancel()
	case matches(Keys.Send, key):
		return m.planSubmit()
	case matches(Keys.Next, key): // Tab
		m.planMoveFocus(1)
	case matches(Keys.Prev, key): // Shift+Tab
		m.planMoveFocus(-1)
	case matches(Keys.Enter, key):
		switch m.plan.focus {
		case planFieldTitle:
			m.planMoveFocus(1)
		case planFieldDescription:
			var cmd tea.Cmd
			m.plan.desc, cmd = m.plan.desc.Update(msg)
			return m, cmd
		default: // choice: confirm and move on
			m.planMoveFocus(1)
		}
	case matches(Keys.Up, key):
		m.planMoveChoice(-1)
	case matches(Keys.Down, key):
		m.planMoveChoice(1)
	default:
		switch m.plan.focus {
		case planFieldTitle:
			var cmd tea.Cmd
			m.plan.title, cmd = m.plan.title.Update(msg)
			return m, cmd
		case planFieldDescription:
			var cmd tea.Cmd
			m.plan.desc, cmd = m.plan.desc.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m *Model) planMoveChoice(delta int) {
	switch m.plan.focus {
	case planFieldStatus:
		m.plan.statusIdx = clampIdx(m.plan.statusIdx+delta, len(Statuses))
	case planFieldPriority:
		m.plan.priorityIx = clampIdx(m.plan.priorityIx+delta, len(planPriorities))
	}
}

func clampIdx(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

// planGlyph falls back to ASCII on TERM=dumb (spec §4).
func (m Model) planGlyph(uni, ascii string) string {
	if m.dumb {
		return ascii
	}
	return uni
}

func (m Model) planFooter(width int) string {
	var line string
	switch {
	case m.overlay == overlayHelp:
		line = "Esc / ? / q close"
	case m.plan.mode == planDiscard:
		line = "Discard changes? y/n"
	case m.plan.submitting:
		if m.dumb {
			line = "Creating…"
		} else {
			line = m.spinner.View() + " Creating…"
		}
	case m.plan.mode == planSuccess:
		line = "Enter open · Esc back to list"
	case m.plan.apiErr != "":
		line = m.planGlyph("✗ ", "x ") + m.plan.apiErr
	default:
		line = planFooterText(width)
	}
	return m.st.footer.Render(truncateRunes(line, width))
}

func (m Model) planBodyLines(width, height int) []string {
	if m.plan.mode == planDiscard {
		return []string{m.st.planWarn.Render("Discard changes? y/n")}
	}
	if m.plan.mode == planSuccess {
		iss := m.plan.created
		ident := iss.Identifier
		if ident == "" {
			ident = iss.ID
		}
		line := m.st.planSuccess.Render(m.planGlyph("✓ ", "OK "))
		line += fmt.Sprintf("Created %s — %s", ident, iss.Title)
		if iss.Status != "" {
			line += " " + m.st.chipStyle(statusColor(iss.Status)).Render("["+iss.Status+"]")
		}
		if iss.Priority != "" {
			line += " " + m.st.chipStyle(priorityColor(iss.Priority)).Render("["+iss.Priority+"]")
		}
		return []string{truncateRunes(line, width)}
	}
	var lines []string
	if m.plan.apiErr != "" {
		lines = append(lines, m.st.planError.Render(truncateRunes(m.planGlyph("✗ ", "x ")+m.plan.apiErr, width)))
	}
	frame := m.st.planFrame.Render(joinLines(m.planInnerLines(planFrameWidth(width))))
	if width > 0 {
		lines = append(lines, centerBlock(frame, width)...)
	} else {
		lines = append(lines, strings.Split(frame, "\n")...)
	}
	return lines
}

func centerBlock(s string, width int) []string {
	lines := strings.Split(s, "\n")
	pad := 0
	if w := lipgloss.Width(lines[0]); w < width {
		pad = (width - w) / 2
	}
	if pad <= 0 {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.Repeat(" ", pad) + l
	}
	return out
}

func (m Model) planInnerLines(frameW int) []string {
	narrow := m.width < 40 && m.width > 0
	inner := frameW - 4
	if inner < 4 {
		inner = 4
	}
	lines := []string{m.st.planAccent.Render(m.planGlyph("✦ ", "* ") + "New plan"), ""}
	// Title
	lines = append(lines, m.planTextFieldLines("Title", m.plan.title.View(), m.plan.focus == planFieldTitle, narrow, inner)...)
	if m.plan.titleErr != "" {
		lines = append(lines, m.st.planError.Render("  ! "+m.plan.titleErr))
	}
	lines = append(lines, "")
	// Description
	lines = append(lines, m.planLabelLine("Description", m.plan.focus == planFieldDescription, narrow, inner)...)
	for _, l := range strings.Split(m.plan.desc.View(), "\n") {
		lines = append(lines, truncateRunes(l, inner))
	}
	lines = append(lines, "")
	// Status / Priority choices
	lines = append(lines, m.planChoiceLines("Status", Statuses, m.plan.statusIdx, m.plan.focus == planFieldStatus, statusColor, narrow, inner)...)
	lines = append(lines, "")
	lines = append(lines, m.planChoiceLines("Priority", planPriorities, m.plan.priorityIx, m.plan.focus == planFieldPriority, priorityColor, narrow, inner)...)
	lines = append(lines, "")
	// Assignee: v1 only Unassigned (disabled, not clickable).
	lines = append(lines, m.planLabelLine("Assignee", false, narrow, inner)...)
	lines = append(lines, m.st.planMuted.Render("  — Unassigned"))
	if m.width >= 60 && m.height >= 15 && m.plan.mode == planEditing {
		lines = append(lines, "", m.st.planMuted.Render("Enter = new line in Description · Ctrl+S create"))
	}
	return lines
}

func (m Model) planLabelLine(label string, focused, narrow bool, inner int) []string {
	if narrow {
		return []string{label + ":"}
	}
	if focused {
		return []string{m.st.planTitle.Render(m.planGlyph("┃ ", "| ") + label)}
	}
	return []string{m.st.planLabel.Render("  " + label)}
}

func (m Model) planTextFieldLines(label, value string, focused, narrow bool, inner int) []string {
	if narrow {
		return []string{truncateRunes(label+": "+value, inner)}
	}
	lines := []string{m.st.planLabel.Render("  " + label)}
	if focused {
		lines[0] = m.st.planTitle.Render(m.planGlyph("┃ ", "| ") + label)
	}
	lines = append(lines, truncateRunes(value, inner))
	return lines
}

func (m Model) planChoiceLines(label string, options []string, idx int, focused bool, colorFn func(string) string, narrow bool, inner int) []string {
	if narrow {
		return []string{truncateRunes(fmt.Sprintf("%s: [%s]", label, options[idx]), inner)}
	}
	lines := m.planLabelLine(label, focused, false, inner)
	if !focused {
		lines = append(lines, "  "+m.st.chipStyle(colorFn(options[idx])).Render("["+options[idx]+"]"))
		return lines
	}
	// Focused: 3-option window around the selection.
	start := clampIdx(idx-1, len(options))
	if start+3 > len(options) {
		start = len(options) - 3
	}
	if start < 0 {
		start = 0
	}
	for i := start; i < len(options) && i < start+3; i++ {
		if i == idx {
			lines = append(lines, m.st.selectedStyle().Render(m.planGlyph("▶ ", "> ")+options[i]))
		} else {
			lines = append(lines, "  "+options[i])
		}
	}
	return lines
}

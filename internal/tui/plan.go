package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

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

// CreateIssueFunc creates an issue; injected like PostCommentFunc.
type CreateIssueFunc func(ctx context.Context, req api.CreateIssueRequest) (api.Issue, error)

type planState struct {
	mode      planMode
	focus     planField
	title     string
	desc      textarea.Model
	statusIdx int // into Statuses, default todo
	prioIdx   int // into planPriorities, default none
	fieldErr  map[planField]string
	errMsg    string
	created   api.Issue
}

func newPlanState() planState {
	ta := textarea.New()
	ta.Placeholder = "Add details…"
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	return planState{
		desc:      ta,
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
		w := m.planWidth(m.width) - 4
		if w < 10 {
			w = 10
		}
		m.plan.desc.SetWidth(w)
	}
	m.plan.desc.SetHeight(3)
}

func (m Model) planWidth(width int) int {
	if width < 40 {
		return width - 2
	}
	if w := width - 4; w < 76 {
		return w
	}
	return 76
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

func (m Model) openPlan() (Model, tea.Cmd) {
	m.resetPlan()
	m.view, m.currentScreen = viewPlan, ScreenPlan
	m.overlay, m.notice = overlayNone, ""
	return m, nil
}

func (m Model) planBack() (Model, tea.Cmd) {
	m.view, m.currentScreen = viewList, ScreenIssues
	m.restoreState()
	return m, nil
}

func (m Model) planCreateCmd() tea.Cmd {
	create, req := m.createIssue, m.plan.request()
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
	return api.CreateIssueRequest{
		Title:       strings.TrimSpace(p.title),
		Description: descPtr,
		Status:      Statuses[p.statusIdx],
		Priority:    planPriorities[p.prioIdx],
	}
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

func (m Model) handlePlanKey(msg tea.KeyMsg) (Model, tea.Cmd) {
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
	case matches(Keys.Send, key):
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
		m.plan.desc, cmd = m.plan.desc.Update(msg)
		return m, cmd
	case m.plan.focus == planTitle:
		return m.planTitleKey(msg), nil
	case m.plan.focus == planStatus || m.plan.focus == planPriority:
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
		f = 3 // wrap-around; Assignee is disabled (v1 Unassigned only), not a Tab stop
	}
	if f > 3 {
		f = 0
	}
	m.plan.focus = planField(f)
	m.plan.desc.Blur()
	if m.plan.focus == planDesc {
		m.plan.desc.Focus()
	}
}

func (m Model) planTitleKey(msg tea.KeyMsg) Model {
	switch {
	case matches(Keys.Enter, msg.String()):
		m.planMoveFocus(1)
	case msg.String() == "backspace":
		if r := []rune(m.plan.title); len(r) > 0 {
			m.plan.title = string(r[:len(r)-1])
			delete(m.plan.fieldErr, planTitle)
		}
	case msg.Type == tea.KeySpace:
		if len([]rune(m.plan.title)) < 120 {
			m.plan.title += " "
			delete(m.plan.fieldErr, planTitle)
		}
	case msg.Type == tea.KeyRunes:
		// Bubbletea batches fast typing/paste into one KeyMsg; append all runes.
		for _, r := range msg.Runes {
			if r >= ' ' && len([]rune(m.plan.title)) < 120 {
				m.plan.title += string(r)
			}
		}
		if len(msg.Runes) > 0 {
			delete(m.plan.fieldErr, planTitle)
		}
	}
	return m
}

func (m Model) planPickerKey(key string) Model {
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
			return "Creating" + planDots(m.dumb)
		}
		return m.spinner.View() + " Creating" + planDots(m.dumb)
	case planSuccess:
		return "Enter open detail · Esc back to list"
	}
	if width < 40 {
		return Keys.Send[0] + " create · " + Keys.Close[0] + " cancel"
	}
	return "Tab next field · " + Keys.Send[0] + " create · " + Keys.Close[0] + " cancel · " + Keys.Help[0] + " help"
}

func (m Model) planBodyLines(width, height int) []string {
	if m.plan.mode == planSuccess {
		iss := m.plan.created
		ident := iss.Identifier
		if ident == "" {
			ident = iss.ID
		}
		bar := m.st.ok.Render(planCheck(m.dumb) + " Created " + ident + " — " + iss.Title)
		chips := m.st.chip(m.st.chips, iss.Status) + " " + m.st.chip(m.st.chipPrio, iss.Priority)
		return []string{bar, "", chips, "", "Enter open detail · Esc back to list"}
	}
	var lines []string
	if m.plan.errMsg != "" {
		lines = append(lines, m.st.err.Render(planCross(m.dumb)+" "+m.plan.errMsg))
	}
	lines = append(lines, m.planFrame(width)...)
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

// planFrame renders the boxed form. Manual borders keep width exact
// (ANSI-stripped) and glyph fallback is one branch on m.dumb.
func (m Model) planFrame(width int) []string {
	return m.planFrameH(width, m.height-3)
}

func (m Model) planFrameH(width, bodyHeight int) []string {
	compact := bodyHeight < 20
	if compact {
		return m.planCompactFrame(width)
	}
	w := m.planWidth(width)
	if w < 12 {
		w = width
	}
	inner := w - 2 // border cells
	pad := 0
	if width >= 40 {
		pad = (width - w) / 2
	}
	hBorder, vBorder := "─", "│"
	if m.dumb {
		hBorder, vBorder = "-", "|"
	}
	place := func(s string) string {
		if pad > 0 {
			s = strings.Repeat(" ", pad) + s
		}
		return s
	}
	var body []string
	body = append(body, m.st.accent.Render(planStar(m.dumb)+" New plan"))
	body = append(body, "")
	for _, f := range []planField{planTitle, planDesc, planStatus, planPriority, planAssignee} {
		body = append(body, m.planFieldLines(f, inner)...)
		body = append(body, "")
	}
	if len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
	}
	out := []string{place(vBorder + strings.Repeat(hBorder, inner) + vBorder)}
	for _, l := range body {
		out = append(out, place(vBorder+m.padInner(l, inner)+vBorder))
	}
	return append(out, place(vBorder+strings.Repeat(hBorder, inner)+vBorder))
}

func (m Model) padInner(s string, inner int) string {
	r := []rune(stripANSI(s))
	if len(r) > inner {
		s = truncateRunes(stripANSI(s), inner) // placeholder/value only; fields wrap before this
		r = []rune(s)
	}
	if len(r) < inner {
		s += strings.Repeat(" ", inner-len(r))
	}
	return s
}

// stripANSI removes escape sequences for width math only.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			for i < len(s) && (s[i] < '@' || s[i] > '~') {
				i++
			}
			i++
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func (m Model) planFieldLines(f planField, inner int) []string {
	narrow := m.width < 40
	label, _ := m.planFieldLabelValue(f)
	disabled := f == planAssignee
	focused := m.plan.focus == f && m.plan.mode != planSubmitting
	prefix := "· "
	if focused {
		prefix = planBar(m.dumb) + " "
	}
	labelStyle := m.st.label
	if focused {
		labelStyle = m.st.accent
	}
	lab := labelStyle.Render(label)
	if disabled {
		lab = m.st.muted.Render(label)
	}
	if narrow {
		line := prefix + lab + ": " + m.planFieldValue(f, inner-len([]rune(prefix))-len([]rune(label))-2)
		return []string{m.finishField(f, line, focused)}
	}
	lines := []string{prefix + lab}
	lines = append(lines, m.planFieldBody(f, inner-len([]rune(prefix)))...)
	if errMsg, ok := m.plan.fieldErr[f]; ok {
		lines = append(lines, prefix+"! "+m.st.err.Render(errMsg))
	}
	return lines
}

func (m Model) finishField(f planField, line string, focused bool) string {
	if errMsg, ok := m.plan.fieldErr[f]; ok {
		return line + "  ! " + m.st.err.Render(errMsg)
	}
	return line
}

func (m Model) planFieldLabelValue(f planField) (string, string) {
	switch f {
	case planTitle:
		return "Title", m.plan.title
	case planDesc:
		return "Description", m.plan.desc.Value()
	case planStatus:
		return "Status", Statuses[m.plan.statusIdx]
	case planPriority:
		return "Priority", planPriorities[m.plan.prioIdx]
	}
	return "Assignee", "Unassigned"
}

func (m Model) planFieldValue(f planField, w int) string {
	if w < 4 {
		w = 4
	}
	switch f {
	case planTitle:
		if m.plan.title == "" {
			return m.st.muted.Render(truncateRunes("e.g. Fix login timeout…", w))
		}
		return truncateRunes(m.plan.title, w)
	case planDesc:
		if strings.TrimSpace(m.plan.desc.Value()) == "" {
			return m.st.muted.Render(truncateRunes("Add details…", w))
		}
		return truncateRunes(strings.Split(m.plan.desc.Value(), "\n")[0], w)
	case planStatus:
		return planMarker(m.dumb) + " " + Statuses[m.plan.statusIdx]
	case planPriority:
		return planMarker(m.dumb) + " " + planPriorities[m.plan.prioIdx]
	}
	return m.st.muted.Render("Unassigned —")
}

func (m Model) planFieldBody(f planField, w int) []string {
	if w < 4 {
		w = 4
	}
	switch f {
	case planTitle:
		if m.plan.title == "" {
			return []string{"  " + m.st.muted.Render(truncateRunes("e.g. Fix login timeout…", w-2))}
		}
		v := truncateRunes(m.plan.title, w-2)
		if m.plan.focus == planTitle {
			v = m.st.selected.Render(v)
		}
		return []string{"  " + v}
	case planDesc:
		if m.plan.focus == planDesc && m.plan.mode == planEditing {
			ta := m.plan.desc.View()
			ls := strings.Split(ta, "\n")
			if len(ls) > 3 {
				ls = ls[:3]
			}
			out := make([]string, len(ls))
			for i, l := range ls {
				out[i] = "  " + l
			}
			return out
		}
		if strings.TrimSpace(m.plan.desc.Value()) == "" {
			return []string{"  " + m.st.muted.Render(truncateRunes("Add details…", w-2))}
		}
		ls := wrapText(m.plan.desc.Value(), w-2)
		if len(ls) > 3 {
			ls = ls[:3]
		}
		for i := range ls {
			ls[i] = "  " + ls[i]
		}
		return ls
	case planStatus, planPriority:
		list := Statuses
		idx := m.plan.statusIdx
		if f == planPriority {
			list, idx = planPriorities, m.plan.prioIdx
		}
		if m.plan.focus != f || m.plan.mode != planEditing {
			return []string{"  " + planMarker(m.dumb) + " " + list[idx]}
		}
		// Focused picker: all options on one wrapped line, current marked + reversed.
		parts := make([]string, len(list))
		for i, v := range list {
			seg := v
			if i == idx {
				seg = planMarker(m.dumb) + " " + v
			}
			parts[i] = seg
		}
		var lines []string
		cur := ""
		for _, p := range parts {
			if cur == "" {
				cur = p
			} else if len([]rune(cur))+2+len([]rune(p)) <= w-2 {
				cur += " · " + p
			} else {
				lines = append(lines, "  "+cur)
				cur = p
			}
		}
		if cur != "" {
			lines = append(lines, "  "+cur)
		}
		// Reverse the current option only.
		for i, l := range lines {
			if strings.Contains(l, planMarker(m.dumb)+" "+list[idx]) {
				lines[i] = m.st.selected.Render(l)
			}
		}
		return lines
	}
	return []string{"  " + m.st.muted.Render("Unassigned —")}
}

// planCompactFrame: height <= 20 (spec §6) — one line per field, no blank
// separators, no hint line. All fields stay visible and Tab-reachable.
func (m Model) planCompactFrame(width int) []string {
	w := m.planWidth(width)
	inner := w - 2
	h, v := "─", "│"
	if m.dumb {
		h, v = "-", "|"
	}
	out := []string{v + strings.Repeat(h, inner) + v}
	for _, f := range []planField{planTitle, planDesc, planStatus, planPriority} {
		out = append(out, v+m.padInner(m.planCompactLine(f, inner), inner)+v)
	}
	out = append(out, v+m.padInner(m.st.muted.Render("Assignee: Unassigned —"), inner)+v)
	return append(out, v+strings.Repeat(h, inner)+v)
}

func (m Model) planCompactLine(f planField, inner int) string {
	prefix := "· "
	if m.plan.focus == f {
		prefix = planBar(m.dumb) + " "
	}
	switch f {
	case planTitle:
		v := m.plan.title
		if v == "" {
			v = m.st.muted.Render(truncateRunes("e.g. Fix login timeout…", inner-9))
		}
		return prefix + "Title: " + v
	case planDesc:
		v := strings.Split(m.plan.desc.Value(), "\n")[0]
		if strings.TrimSpace(v) == "" {
			v = m.st.muted.Render("Add details…")
		}
		return prefix + "Description: " + truncateRunes(v, inner-14)
	case planStatus:
		return prefix + "Status: " + planMarker(m.dumb) + " " + Statuses[m.plan.statusIdx]
	}
	return prefix + "Priority: " + planMarker(m.dumb) + " " + planPriorities[m.plan.prioIdx]
}

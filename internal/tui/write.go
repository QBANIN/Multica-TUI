package tui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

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

type issueExtrasMsg struct {
	err error
}

type editMetaLoadedMsg struct {
	labels  []api.Label
	current []api.Label
	props   []api.IssueProperty
	err     error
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

// editMetaCmd loads the label catalog + attached labels + property catalog
// for the edit bar. Nil funcs yield an empty (but valid) result.
func (m Model) editMetaCmd() tea.Cmd {
	lf, ilf, pf, id := m.labelsFn, m.issueLabelsFn, m.propsFn, m.detailID
	return func() tea.Msg {
		msg := editMetaLoadedMsg{labels: []api.Label{}, current: []api.Label{}, props: []api.IssueProperty{}}
		if lf != nil {
			if l, err := lf(context.Background()); err != nil {
				msg.err = err
			} else {
				msg.labels = l
			}
		}
		if ilf != nil {
			if l, err := ilf(context.Background(), id); err != nil && msg.err == nil {
				msg.err = err
			} else {
				msg.current = l
			}
		}
		if pf != nil {
			if p, err := pf(context.Background()); err != nil && msg.err == nil {
				msg.err = err
			} else {
				msg.props = p
			}
		}
		return msg
	}
}

func (m Model) applyEditMetaLoaded(msg editMetaLoadedMsg) (Model, tea.Cmd) {
	if m.detailMode != detailEdit {
		return m, nil
	}
	m.editLabels, m.editProps = msg.labels, msg.props
	if len(msg.current) > 0 || m.editCurrent == nil {
		m.editCurrent = msg.current
	}
	if !m.editLabelTouched {
		m.editLabelSel = map[string]bool{}
		for _, l := range msg.current {
			m.editLabelSel[l.ID] = true
		}
	}
	if m.editPropValues == nil {
		m.editPropValues = map[string]string{}
	}
	for _, p := range m.editProps {
		if _, ok := m.editPropValues[p.ID]; !ok {
			m.editPropValues[p.ID] = m.editPropOrig[p.ID]
		}
	}
	if m.editLabelCursor >= len(m.editLabels) {
		m.editLabelCursor = max(0, len(m.editLabels)-1)
	}
	if m.editPropIdx >= len(m.editProps) {
		m.editPropIdx = max(0, len(m.editProps)-1)
	}
	return m, nil
}

// --- Detail edit bar ---

// editFieldCount: 0 status, 1 priority, 2 assignee, 3 start date,
// 4 due date, 5 stage, 6 labels, 7 property.
const editFieldCount = 8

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
		if m.editAssignee == 0 && len(m.assignees) > 0 {
			m.assignees = append([]api.Assignee{{ID: *m.detailIssue.AssigneeID, Type: m.detailIssue.AssigneeType, Label: *m.detailIssue.AssigneeID}}, m.assignees...)
			m.editAssignee = 1
		}
	}
	m.editStart, m.editDue = dateOnly(m.detailIssue.StartDate), dateOnly(m.detailIssue.DueDate)
	m.editStage = 0
	if m.detailIssue.Stage != nil && *m.detailIssue.Stage > 0 {
		m.editStage = *m.detailIssue.Stage
		if m.editStage > 5 {
			m.editStage = 5
		}
	}
	m.editCurrent = append([]api.Label(nil), m.detailIssue.Labels...)
	m.editLabelSel = map[string]bool{}
	for _, l := range m.editCurrent {
		m.editLabelSel[l.ID] = true
	}
	m.editLabelCursor, m.editLabelTouched = 0, false
	m.editPropValues, m.editPropOrig = map[string]string{}, map[string]string{}
	for id, v := range m.detailIssue.Properties {
		m.editPropValues[id], m.editPropOrig[id] = fmtPropertyValue(v), fmtPropertyValue(v)
	}
	m.editPropIdx = 0
	m.editFocus = 0
	return m, tea.Batch(m.assigneesCmd(), m.editMetaCmd())
}

// dateOnly normalizes an upstream date (YYYY-MM-DD or RFC3339) to YYYY-MM-DD.
func dateOnly(p *string) string {
	if p == nil || *p == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, *p); err == nil {
		return t.Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", *p); err == nil {
		return *p
	}
	return ""
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// fmtPropertyValue renders a decoded property value for the edit bar.
func fmtPropertyValue(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case []any:
		parts := make([]string, 0, len(v))
		for _, e := range v {
			parts = append(parts, fmtPropertyValue(e))
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(v, ", ")
	default:
		return fmt.Sprint(v)
	}
}

func (m Model) handleEditKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.editSaving {
		return m, nil
	}
	// Text fields (dates, property value) capture printable input and
	// j/k/backspace; Tab/Enter/Esc still move/save/cancel.
	if m.editFocus == 3 || m.editFocus == 4 || m.editFocus == 7 {
		switch {
		case matches(Keys.Close, key):
			m.detailMode, m.editErr = detailBrowse, nil
			return m, nil
		case matches(Keys.Send, key) || matches(Keys.Enter, key):
			return m.saveEdit()
		case matches(Keys.FormNext, key):
			m.editFocus = (m.editFocus + 1) % editFieldCount
			return m, nil
		case matches(Keys.FormPrev, key):
			m.editFocus = (m.editFocus + editFieldCount - 1) % editFieldCount
			return m, nil
		case key == "backspace":
			m.editTextBackspace()
			return m, nil
		case key == "ctrl+u":
			m.editTextClear()
			return m, nil
		case len(msg.Runes) > 0 && key != "left" && key != "right" && key != "home" && key != "end":
			m.editTextInsert(string(msg.Runes))
			return m, nil
		}
		return m, nil
	}
	switch {
	case matches(Keys.Close, key):
		m.detailMode, m.editErr = detailBrowse, nil
	case matches(Keys.Send, key) || matches(Keys.Enter, key):
		return m.saveEdit()
	case matches(Keys.FormNext, key):
		m.editFocus = (m.editFocus + 1) % editFieldCount
	case matches(Keys.FormPrev, key):
		m.editFocus = (m.editFocus + editFieldCount - 1) % editFieldCount
	case matches(Keys.Up, key) || key == "k":
		m.cycleEditSelector(-1)
	case matches(Keys.Down, key) || key == "j":
		m.cycleEditSelector(1)
	case key == " " && m.editFocus == 6:
		if m.editLabelCursor >= 0 && m.editLabelCursor < len(m.editLabels) {
			id := m.editLabels[m.editLabelCursor].ID
			m.editLabelSel[id] = !m.editLabelSel[id]
			m.editLabelTouched = true
		}
	}
	return m, nil
}

func (m *Model) editTextInsert(s string) {
	switch m.editFocus {
	case 3:
		m.editStart += s
	case 4:
		m.editDue += s
	case 7:
		if len(m.editProps) > 0 && m.editPropIdx < len(m.editProps) {
			id := m.editProps[m.editPropIdx].ID
			m.editPropValues[id] += s
		}
	}
}

func (m *Model) editTextBackspace() {
	switch m.editFocus {
	case 3:
		m.editStart = trimLastRune(m.editStart)
	case 4:
		m.editDue = trimLastRune(m.editDue)
	case 7:
		if len(m.editProps) > 0 && m.editPropIdx < len(m.editProps) {
			id := m.editProps[m.editPropIdx].ID
			m.editPropValues[id] = trimLastRune(m.editPropValues[id])
		}
	}
}

func trimLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return string(r[:len(r)-1])
}

func (m *Model) editTextClear() {
	switch m.editFocus {
	case 3:
		m.editStart = ""
	case 4:
		m.editDue = ""
	case 7:
		if len(m.editProps) > 0 && m.editPropIdx < len(m.editProps) {
			m.editPropValues[m.editProps[m.editPropIdx].ID] = ""
		}
	}
}

func (m Model) saveEdit() (Model, tea.Cmd) {
	if m.editStart != "" && !validDate(m.editStart) {
		m.editErr = fmt.Errorf("start date must be YYYY-MM-DD, got %q", m.editStart)
		return m, nil
	}
	if m.editDue != "" && !validDate(m.editDue) {
		m.editErr = fmt.Errorf("due date must be YYYY-MM-DD, got %q", m.editDue)
		return m, nil
	}
	m.editErr, m.editSaving = nil, true
	return m, m.updateCmd()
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
	case 5:
		m.editStage = cycle(m.editStage, 6) // 0 none, 1..5
	case 6:
		if len(m.editLabels) > 0 {
			m.editLabelCursor = clamp(m.editLabelCursor+delta, 0, len(m.editLabels)-1)
		}
	case 7:
		if len(m.editProps) > 0 {
			m.editPropIdx = clamp(m.editPropIdx+delta, 0, len(m.editProps)-1)
		}
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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
	var start, due *string
	if m.editStart != "" {
		s := m.editStart
		start = &s
	}
	if m.editDue != "" {
		s := m.editDue
		due = &s
	}
	var stage *int
	if m.editStage > 0 {
		s := m.editStage
		stage = &s
	}
	return func() tea.Msg {
		if fn == nil {
			return issueUpdatedMsg{err: errors.New("no update function")}
		}
		iss, err := fn(context.Background(), id, status, priority, aid, typ, start, due, stage)
		return issueUpdatedMsg{issue: iss, err: err}
	}
}

// editExtrasDirty reports whether labels/properties differ from the
// issue's loaded values and need a second save pass.
func (m Model) editExtrasDirty() bool {
	if m.labelsDirty() {
		return true
	}
	for _, p := range m.editProps {
		if strings.TrimSpace(m.editPropValues[p.ID]) != strings.TrimSpace(m.editPropOrig[p.ID]) {
			return true
		}
	}
	return false
}

func (m Model) labelsDirty() bool {
	have := make(map[string]bool, len(m.editCurrent))
	for _, l := range m.editCurrent {
		have[l.ID] = true
	}
	for _, l := range m.editLabels {
		if m.editLabelSel[l.ID] != have[l.ID] {
			return true
		}
	}
	for id := range m.editLabelSel {
		if m.editLabelSel[id] && !have[id] {
			return true
		}
	}
	return false
}

func (m Model) selectedLabelIDs() []string {
	var ids []string
	for _, l := range m.editLabels {
		if m.editLabelSel[l.ID] {
			ids = append(ids, l.ID)
		}
	}
	// Labels selected but no longer in the catalog: keep them, sorted.
	var extra []string
	inCatalog := make(map[string]bool, len(m.editLabels))
	for _, l := range m.editLabels {
		inCatalog[l.ID] = true
	}
	for id, sel := range m.editLabelSel {
		if sel && !inCatalog[id] {
			extra = append(extra, id)
		}
	}
	sort.Strings(extra)
	return append(ids, extra...)
}

func (m Model) editExtrasCmd() tea.Cmd {
	id := m.detailID
	setL, setP, unsetP := m.setLabelsFn, m.setPropFn, m.unsetPropFn
	labelsDirty := m.labelsDirty()
	labelIDs := m.selectedLabelIDs()
	type propSet struct {
		id    string
		value any
	}
	var sets []propSet
	var unsets []string
	for _, p := range m.editProps {
		v := strings.TrimSpace(m.editPropValues[p.ID])
		if v == strings.TrimSpace(m.editPropOrig[p.ID]) {
			continue
		}
		if v == "" {
			unsets = append(unsets, p.ID)
		} else {
			sets = append(sets, propSet{p.ID, parsePropValue(p, v)})
		}
	}
	return func() tea.Msg {
		if labelsDirty {
			if setL == nil {
				return issueExtrasMsg{err: errors.New("no set-labels function")}
			}
			if _, err := setL(context.Background(), id, labelIDs); err != nil {
				return issueExtrasMsg{err: err}
			}
		}
		for _, s := range sets {
			if setP == nil {
				return issueExtrasMsg{err: errors.New("no set-property function")}
			}
			if _, err := setP(context.Background(), id, s.id, s.value); err != nil {
				return issueExtrasMsg{err: err}
			}
		}
		for _, uid := range unsets {
			if unsetP == nil {
				return issueExtrasMsg{err: errors.New("no unset-property function")}
			}
			if _, err := unsetP(context.Background(), id, uid); err != nil {
				return issueExtrasMsg{err: err}
			}
		}
		return issueExtrasMsg{}
	}
}

// parsePropValue converts edit-bar text to the JSON value the API expects:
// select/multi_select take option IDs, number takes a JSON number, else string.
func parsePropValue(p api.IssueProperty, v string) any {
	switch p.Type {
	case "number":
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
		return v
	case "boolean":
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
		return v
	case "select":
		if opt := matchPropertyOption(p, v); opt != "" {
			return opt
		}
		return v
	case "multi_select":
		var ids []string
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if opt := matchPropertyOption(p, part); opt != "" {
				ids = append(ids, opt)
			} else {
				ids = append(ids, part)
			}
		}
		return ids
	default:
		return v
	}
}

func matchPropertyOption(p api.IssueProperty, v string) string {
	for _, o := range p.Config.Options {
		if o.ID == v || o.Name == v {
			return o.ID
		}
	}
	return ""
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
	if m.editExtrasDirty() {
		m.editSaving = true
		return m, m.editExtrasCmd()
	}
	return m.finishEdit()
}

func (m Model) applyIssueExtras(msg issueExtrasMsg) (Model, tea.Cmd) {
	m.editSaving = false
	if msg.err != nil {
		m.editErr = msg.err
		return m, nil
	}
	return m.finishEdit()
}

func (m Model) finishEdit() (Model, tea.Cmd) {
	m.detailMode = detailBrowse
	m.editErr = nil
	notice := fmt.Sprintf("Saved: status %s · priority %s", m.detailIssue.Status, m.detailIssue.Priority)
	if m.editStart != "" || m.editDue != "" {
		notice += " · dates"
	}
	if m.editStage > 0 {
		notice += fmt.Sprintf(" · stage %d", m.editStage)
	}
	if m.labelsDirty() || len(m.editLabels) > 0 {
		notice += " · labels"
	}
	m.notice = notice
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
	date := func(v string) string {
		if v == "" {
			return "[-]"
		}
		return "[" + v + "]"
	}
	stage := "none"
	if m.editStage > 0 {
		stage = strconv.Itoa(m.editStage)
	}
	var labelNames []string
	for _, l := range m.editLabels {
		if m.editLabelSel[l.ID] {
			labelNames = append(labelNames, l.Name)
		}
	}
	labelsLine := marker(6) + "Labels: [" + strings.Join(labelNames, ", ") + "]"
	if m.editFocus == 6 && len(m.editLabels) > 0 && m.editLabelCursor < len(m.editLabels) {
		labelsLine += " · > " + m.editLabels[m.editLabelCursor].Name + " (Space toggle)"
	} else if m.editFocus == 6 && len(m.editLabels) == 0 {
		labelsLine += " · (no labels)"
	}
	propLine := marker(7) + "Property: (no properties)"
	if len(m.editProps) > 0 && m.editPropIdx < len(m.editProps) {
		p := m.editProps[m.editPropIdx]
		propLine = marker(7) + fmt.Sprintf("Property: %s: [%s]", p.Name, m.editPropValues[p.ID])
		if m.editFocus == 7 && len(m.editProps) > 1 {
			propLine += " · ↑/↓ property"
		}
	}
	return []string{
		"Edit issue",
		marker(0) + "Status: [" + Statuses[m.editStatus] + "]",
		marker(1) + "Priority: [" + api.Priorities[m.editPriority] + "]",
		marker(2) + "Assignee: [" + m.assigneeLabel(m.editAssignee) + "]",
		marker(3) + "Start date: " + date(m.editStart),
		marker(4) + "Due date: " + date(m.editDue),
		marker(5) + "Stage: [" + stage + "]",
		labelsLine,
		propLine,
	}
}

func displayIdent(iss api.Issue) string {
	if iss.Identifier != "" {
		return iss.Identifier
	}
	return iss.ID
}

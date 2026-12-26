package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Issue extras (PRIV-237, matrix rows 31-39, 42): read/unread,
// subscribe, reactions, deliverables, saved views, workflows/handoff,
// CSV export. Detail keys: m/u read, s/S subscribe/unsubscribe,
// y/Y reaction, D deliverables, V views, W workflows; list: x export.

// Func types (injected; nil-safe).
type MarkReadFunc func(ctx context.Context, id string) error
type MarkUnreadFunc func(ctx context.Context, id string) error
type SubscribeFunc func(ctx context.Context, id string) error
type UnsubscribeFunc func(ctx context.Context, id string) error
type AddIssueReactionFunc func(ctx context.Context, id, emoji string) (api.IssueReaction, error)
type RemoveIssueReactionFunc func(ctx context.Context, id, emoji string) error
type AddCommentReactionFunc func(ctx context.Context, commentID, emoji string) (api.Reaction, error)
type RemoveCommentReactionFunc func(ctx context.Context, commentID, emoji string) error
type ListIssueViewsFunc func(ctx context.Context, scopeType string) ([]api.IssueView, error)
type CreateIssueViewFunc func(ctx context.Context, req api.CreateIssueViewRequest) (api.IssueView, error)
type UpdateIssueViewFunc func(ctx context.Context, id string, req map[string]any) (api.IssueView, error)
type DeleteIssueViewFunc func(ctx context.Context, id string) error
type ListWorkflowsFunc func(ctx context.Context) ([]api.IssueWorkflow, error)
type CreateWorkflowFunc func(ctx context.Context, name, desc string, steps []api.WorkflowStep) (api.IssueWorkflow, error)
type DeleteWorkflowFunc func(ctx context.Context, id string) error
type SetHandoffFunc func(ctx context.Context, workflowID, statusKey string, h api.WorkflowHandler, instructions string) (api.IssueWorkflow, error)
type PreviewHandoffFunc func(ctx context.Context, issueID, status string) (map[string]any, error)

var reactionEmojis = []string{"👍", "❤️", "🎉", "👀", "🚀"}

const (
	exViews = iota
	exWorkflows
	exDeliverables
	exWorkflowDetail
)

type extrasLoadedMsg struct {
	kind      int
	views     []api.IssueView
	workflows []api.IssueWorkflow
	err       error
}
type extrasActionMsg struct {
	err     error
	notice  string
	refresh int // reload this kind, -1 none
}

func (m Model) WithExtras(markRead MarkReadFunc, markUnread MarkUnreadFunc, sub SubscribeFunc, unsub UnsubscribeFunc, addIR AddIssueReactionFunc, remIR RemoveIssueReactionFunc, addCR AddCommentReactionFunc, remCR RemoveCommentReactionFunc, listViews ListIssueViewsFunc, createView CreateIssueViewFunc, updateView UpdateIssueViewFunc, delView DeleteIssueViewFunc, listWF ListWorkflowsFunc, createWF CreateWorkflowFunc, delWF DeleteWorkflowFunc, setHandoff SetHandoffFunc, previewHandoff PreviewHandoffFunc) Model {
	m.exMarkRead, m.exMarkUnread, m.exSubscribe, m.exUnsubscribe = markRead, markUnread, sub, unsub
	m.exAddIssueReac, m.exRemoveIssueReac, m.exAddCommentReac, m.exRemoveCommentReac = addIR, remIR, addCR, remCR
	m.exListViews, m.exCreateView, m.exUpdateView, m.exDeleteView = listViews, createView, updateView, delView
	m.exListWorkflows, m.exCreateWorkflow, m.exDeleteWorkflow, m.exSetHandoff, m.exPreviewHandoff = listWF, createWF, delWF, setHandoff, previewHandoff
	return m
}

func (m Model) openExtras(kind int) (Model, tea.Cmd) {
	m.view, m.exKind, m.exCursor, m.exForm, m.exConfirm, m.exNotice, m.exErr = viewExtras, kind, 0, false, "", "", nil
	m.exFormTA = textarea.New()
	m.exFormTA.Placeholder = "Name…"
	m.exFormTA.SetHeight(1)
	if kind == exDeliverables {
		return m, nil
	}
	return m, m.extrasLoadCmd(kind)
}
func (m Model) extrasLoadCmd(kind int) tea.Cmd {
	switch kind {
	case exViews:
		f := m.exListViews
		return func() tea.Msg {
			if f == nil {
				return extrasLoadedMsg{kind: kind, err: fmt.Errorf("no views function")}
			}
			v, err := f(context.Background(), "all")
			return extrasLoadedMsg{kind: kind, views: v, err: err}
		}
	case exWorkflows, exWorkflowDetail:
		f := m.exListWorkflows
		return func() tea.Msg {
			if f == nil {
				return extrasLoadedMsg{kind: exWorkflows, err: fmt.Errorf("no workflows function")}
			}
			w, err := f(context.Background())
			return extrasLoadedMsg{kind: exWorkflows, workflows: w, err: err}
		}
	}
	return nil
}
func (m Model) applyExtrasLoaded(msg extrasLoadedMsg) (Model, tea.Cmd) {
	m.exErr = msg.err
	if msg.err != nil {
		return m, nil
	}
	if msg.kind == exViews {
		m.exViews = msg.views
		if m.exViews == nil {
			m.exViews = []api.IssueView{}
		}
	} else {
		m.exWorkflows = msg.workflows
		if m.exWorkflows == nil {
			m.exWorkflows = []api.IssueWorkflow{}
		}
		if m.exKind == exWorkflowDetail && m.exCursor >= 0 && m.exCursor < len(m.exWorkflows) {
			m.exWorkflow = m.exWorkflows[m.exCursor]
		}
	}
	if m.exCursor >= m.exCount() {
		m.exCursor = max(0, m.exCount()-1)
	}
	return m, nil
}
func (m Model) exCount() int {
	switch m.exKind {
	case exViews:
		return len(m.exViews)
	case exWorkflows, exWorkflowDetail:
		if m.exKind == exWorkflowDetail {
			return len(m.exWorkflow.Steps)
		}
		return len(m.exWorkflows)
	case exDeliverables:
		return len(m.deliverables())
	}
	return 0
}
func (m Model) applyExtrasAction(msg extrasActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.exErr, m.exNotice = msg.err, ""
		return m, nil
	}
	m.exErr, m.exNotice = nil, msg.notice
	if msg.refresh >= 0 {
		return m, m.extrasLoadCmd(msg.refresh)
	}
	return m, nil
}

// deliverables: comment attachments grouped by filename+type, newest first.
type deliverableFile struct {
	Name        string
	ContentType string
	Latest      api.Attachment
	Versions    int
}

func (m Model) deliverables() []deliverableFile {
	byKey := map[string]*deliverableFile{}
	for _, cm := range m.comments {
		for _, a := range cm.Attachments {
			if a.ID == "" {
				continue
			}
			key := strings.ToLower(a.ContentType) + "\x00" + a.Filename
			if d, ok := byKey[key]; ok {
				d.Versions++
				if a.CreatedAt >= d.Latest.CreatedAt {
					d.Latest = a
				}
			} else {
				byKey[key] = &deliverableFile{Name: a.Filename, ContentType: a.ContentType, Latest: a, Versions: 1}
			}
		}
	}
	out := make([]deliverableFile, 0, len(byKey))
	for _, d := range byKey {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Latest.CreatedAt > out[j].Latest.CreatedAt })
	return out
}

func (m Model) extrasBody(width, height int) string {
	var lines []string
	title := map[int]string{exViews: "Saved views", exWorkflows: "Issue workflows", exDeliverables: "Deliverables", exWorkflowDetail: "Workflow handoff"}[m.exKind]
	lines = append(lines, title+" (Esc back)")
	if m.exErr != nil {
		lines = append(lines, "Error: "+m.exErr.Error())
	}
	if m.exNotice != "" {
		lines = append(lines, m.exNotice)
	}
	switch m.exKind {
	case exDeliverables:
		ds := m.deliverables()
		if len(ds) == 0 {
			lines = append(lines, "No deliverables yet — files uploaded in comments appear here.")
		}
		for i, d := range ds {
			prefix := "  "
			if i == m.exCursor {
				prefix = "> "
			}
			lines = append(lines, fmt.Sprintf("%s%s (%s, %d version(s))", prefix, d.Name, d.ContentType, d.Versions))
		}
		lines = append(lines, "Enter preview · ↑/↓ move")
	case exViews:
		if len(m.exViews) == 0 {
			lines = append(lines, "No saved views yet. Press n to create one from current filters.")
		}
		for i, v := range m.exViews {
			prefix := "  "
			if i == m.exCursor {
				prefix = "> "
			}
			q := ""
			if s, ok := v.Query["status"].(string); ok && s != "" {
				q = " status=" + s
			}
			if p, ok := v.Query["priority"].(string); ok && p != "" {
				q += " priority=" + p
			}
			lines = append(lines, fmt.Sprintf("%s%s [%s]%s", prefix, v.Name, v.Visibility, q))
		}
		lines = append(lines, "Enter apply · n new · e rename · d delete · ↑/↓ move")
	case exWorkflows:
		if len(m.exWorkflows) == 0 {
			lines = append(lines, "No workflows yet. Press n to create one.")
		}
		for i, w := range m.exWorkflows {
			prefix := "  "
			if i == m.exCursor {
				prefix = "> "
			}
			def := ""
			if w.IsDefault {
				def = " (default)"
			}
			lines = append(lines, fmt.Sprintf("%s%s%s — %d step(s)", prefix, w.Name, def, len(w.Steps)))
		}
		lines = append(lines, "Enter handoffs · n new · d delete · ↑/↓ move")
	case exWorkflowDetail:
		w := m.exWorkflow
		lines = append(lines, fmt.Sprintf("%s — %d step(s)", w.Name, len(w.Steps)))
		for i, s := range w.Steps {
			prefix := "  "
			if i == m.exCursor {
				prefix = "> "
			}
			h := s.Handler.Type
			if s.Handler.ID != "" {
				h += " " + s.Handler.ID
			}
			lines = append(lines, fmt.Sprintf("%s%s → %s: %s", prefix, s.StatusKey, h, s.Instructions))
		}
		lines = append(lines, "h set handoff (handler cycles none/agent/member) · p preview handoff for current issue · Esc back")
	}
	if m.exForm {
		lines = append(lines, "— "+m.exFormPrompt+" —")
		lines = append(lines, m.exFormTA.View())
		lines = append(lines, "Ctrl+S save · Esc cancel")
	}
	if m.exConfirm != "" {
		lines = append(lines, m.exConfirm+"? y/n")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return joinLines(lines)
}

func (m Model) handleExtrasKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.exConfirm != "" {
		switch key {
		case "y":
			confirm := m.exConfirm
			m.exConfirm = ""
			if m.exKind == exViews && m.exCursor < len(m.exViews) && m.exDeleteView != nil {
				id := m.exViews[m.exCursor].ID
				return m, func() tea.Msg {
					return extrasActionMsg{err: m.exDeleteView(context.Background(), id), notice: "View deleted", refresh: exViews}
				}
			}
			if m.exKind == exWorkflows && m.exCursor < len(m.exWorkflows) && m.exDeleteWorkflow != nil {
				id := m.exWorkflows[m.exCursor].ID
				return m, func() tea.Msg {
					return extrasActionMsg{err: m.exDeleteWorkflow(context.Background(), id), notice: "Workflow deleted", refresh: exWorkflows}
				}
			}
			_ = confirm
		case "n", "esc":
			m.exConfirm = ""
		}
		return m, nil
	}
	if m.exForm {
		switch {
		case matches(Keys.Send, key):
			return m.saveExtrasForm()
		case key == "esc":
			m.exForm = false
			m.exFormTA.Blur()
		default:
			var cmd tea.Cmd
			m.exFormTA, cmd = m.exFormTA.Update(msg)
			return m, cmd
		}
		return m, nil
	}
	switch key {
	case "esc", "b":
		if m.exKind == exWorkflowDetail {
			m.exKind = exWorkflows
			return m, m.extrasLoadCmd(exWorkflows)
		}
		m.view, m.currentScreen = viewList, ScreenIssues
		return m, m.fetchCmd()
	case "up", "k":
		if m.exCursor > 0 {
			m.exCursor--
		}
	case "down", "j":
		if m.exCursor < m.exCount()-1 {
			m.exCursor++
		}
	case "g", "home":
		m.exCursor = 0
	case "G", "end":
		m.exCursor = max(0, m.exCount()-1)
	case "n":
		m.exForm, m.exFormPrompt = true, "Name"
		m.exFormTA.SetValue("")
		m.exFormTA.Focus()
	case "e":
		if m.exKind == exViews && m.exCursor < len(m.exViews) {
			m.exForm, m.exFormPrompt = true, "Rename view"
			m.exFormTA.SetValue(m.exViews[m.exCursor].Name)
			m.exFormTA.Focus()
		}
	case "d":
		if m.exKind == exViews && m.exCursor < len(m.exViews) {
			m.exConfirm = "Delete view " + m.exViews[m.exCursor].Name
		}
		if m.exKind == exWorkflows && m.exCursor < len(m.exWorkflows) {
			m.exConfirm = "Delete workflow " + m.exWorkflows[m.exCursor].Name
		}
	case "enter":
		switch m.exKind {
		case exDeliverables:
			if ds := m.deliverables(); m.exCursor < len(ds) {
				m.view = viewDetail
				m.currentScreen = ScreenIssueDetail
				m.detailMode = detailBrowse
				return m.openPreview([]api.Attachment{ds[m.exCursor].Latest}, 0)
			}
		case exViews:
			if m.exCursor < len(m.exViews) {
				v := m.exViews[m.exCursor]
				if s, ok := v.Query["status"].(string); ok && s != "" {
					m.filters.Status = map[string]bool{s: true}
				}
				if p, ok := v.Query["priority"].(string); ok && p != "" {
					m.filters.Priority = map[string]bool{p: true}
				}
				m.view, m.currentScreen, m.cursor, m.offset = viewList, ScreenIssues, 0, 0
				m.exNotice = "View applied: " + v.Name
				return m, m.fetchCmd()
			}
		case exWorkflows:
			if m.exCursor < len(m.exWorkflows) {
				m.exWorkflow = m.exWorkflows[m.exCursor]
				m.exKind, m.exCursor = exWorkflowDetail, 0
			}
		}
	case "h":
		if m.exKind == exWorkflowDetail && m.exCursor < len(m.exWorkflow.Steps) && m.exSetHandoff != nil {
			step := m.exWorkflow.Steps[m.exCursor]
			types := []string{"none", "agent", "member"}
			next := types[(exIndexOf(types, step.Handler.Type)+1)%len(types)]
			wfID, sk, h, instr := m.exWorkflow.ID, step.StatusKey, api.WorkflowHandler{Type: next}, step.Instructions
			return m, func() tea.Msg {
				w, err := m.exSetHandoff(context.Background(), wfID, sk, h, instr)
				if err == nil {
					return extrasLoadedMsg{kind: exWorkflows, workflows: []api.IssueWorkflow{w}}
				}
				return extrasLoadedMsg{kind: exWorkflows, err: err}
			}
		}
	case "p":
		if m.exKind == exWorkflowDetail && m.exPreviewHandoff != nil && m.detailID != "" && m.exCursor < len(m.exWorkflow.Steps) {
			id, status := m.detailID, m.exWorkflow.Steps[m.exCursor].StatusKey
			return m, func() tea.Msg {
				preview, err := m.exPreviewHandoff(context.Background(), id, status)
				if err != nil {
					return extrasActionMsg{err: err}
				}
				return extrasActionMsg{notice: fmt.Sprintf("handoff %v → %v (%v)", preview["from_status"], preview["to_status"], preview["handler_type"])}
			}
		}
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.overlay = overlayHelp
	}
	return m, nil
}

func exIndexOf(ss []string, v string) int {
	for i, s := range ss {
		if s == v {
			return i
		}
	}
	return 0
}

func (m Model) saveExtrasForm() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.exFormTA.Value())
	m.exForm = false
	m.exFormTA.Blur()
	if name == "" {
		m.exNotice = "Name required"
		return m, nil
	}
	switch m.exKind {
	case exViews:
		if m.exFormPrompt == "Rename view" && m.exCursor < len(m.exViews) && m.exUpdateView != nil {
			v := m.exViews[m.exCursor]
			id, rev := v.ID, v.Revision
			return m, func() tea.Msg {
				_, err := m.exUpdateView(context.Background(), id, map[string]any{"name": name, "expected_revision": rev})
				return extrasActionMsg{err: err, notice: "View renamed", refresh: exViews}
			}
		}
		if m.exCreateView != nil {
			req := api.CreateIssueViewRequest{Name: name, ScopeType: "workspace", Visibility: "private"}
			if len(m.filters.Status) > 0 {
				req.Query = map[string]any{"status": firstKey(m.filters.Status)}
			}
			if len(m.filters.Priority) > 0 {
				if req.Query == nil {
					req.Query = map[string]any{}
				}
				req.Query["priority"] = firstKey(m.filters.Priority)
			}
			return m, func() tea.Msg {
				_, err := m.exCreateView(context.Background(), req)
				return extrasActionMsg{err: err, notice: "View created", refresh: exViews}
			}
		}
	case exWorkflows:
		if m.exCreateWorkflow != nil {
			steps := []api.WorkflowStep{
				{StatusKey: "todo", Handler: api.WorkflowHandler{Type: "none"}},
				{StatusKey: "in_progress", Handler: api.WorkflowHandler{Type: "none"}},
				{StatusKey: "done", Handler: api.WorkflowHandler{Type: "none"}},
			}
			return m, func() tea.Msg {
				_, err := m.exCreateWorkflow(context.Background(), name, "", steps)
				return extrasActionMsg{err: err, notice: "Workflow created", refresh: exWorkflows}
			}
		}
	}
	return m, nil
}

// exportIssuesCSV writes the loaded issue page to issues.csv.
func (m Model) exportIssuesCSV() (Model, tea.Cmd) {
	path := filepath.Join(".", "issues.csv")
	if err := os.WriteFile(path, []byte(api.ExportIssuesCSV(m.issues)), 0o644); err != nil {
		m.notice = "Export failed: " + err.Error()
		return m, nil
	}
	m.notice = fmt.Sprintf("Exported %d issue(s) to %s", len(m.issues), path)
	return m, nil
}

// extrasDetailKey handles PRIV-237 detail keys (browse mode only).
func (m Model) extrasDetailKey(key string) (Model, tea.Cmd, bool) {
	id := m.detailID
	switch key {
	case "m":
		if m.exMarkRead == nil {
			return m, nil, true
		}
		return m, func() tea.Msg {
			return extrasActionMsg{err: m.exMarkRead(context.Background(), id), notice: "Marked read"}
		}, true
	case "u":
		if m.exMarkUnread == nil {
			return m, nil, true
		}
		return m, func() tea.Msg {
			return extrasActionMsg{err: m.exMarkUnread(context.Background(), id), notice: "Marked unread"}
		}, true
	case "s":
		if m.exSubscribe == nil {
			return m, nil, true
		}
		return m, func() tea.Msg {
			return extrasActionMsg{err: m.exSubscribe(context.Background(), id), notice: "Subscribed"}
		}, true
	case "S":
		if m.exUnsubscribe == nil {
			return m, nil, true
		}
		return m, func() tea.Msg {
			return extrasActionMsg{err: m.exUnsubscribe(context.Background(), id), notice: "Unsubscribed"}
		}, true
	case "y", "Y":
		emoji := reactionEmojis[m.exReacIdx%len(reactionEmojis)]
		m.exReacIdx++
		if item, ok := m.selectedFeedItem(); ok && item.kind == feedComment && m.exAddCommentReac != nil {
			cid := m.comments[item.comment].ID
			return m, func() tea.Msg {
				return extrasActionMsg{err: func() error { _, e := m.exAddCommentReac(context.Background(), cid, emoji); return e }(), notice: "Comment reaction " + emoji}
			}, true
		}
		if key == "Y" && m.exRemoveIssueReac != nil {
			return m, func() tea.Msg {
				return extrasActionMsg{err: m.exRemoveIssueReac(context.Background(), id, emoji), notice: "Removed issue reaction " + emoji}
			}, true
		}
		if m.exAddIssueReac != nil {
			return m, func() tea.Msg {
				return extrasActionMsg{err: func() error { _, e := m.exAddIssueReac(context.Background(), id, emoji); return e }(), notice: "Issue reaction " + emoji}
			}, true
		}
		return m, nil, true
	case "D":
		m2, _ := m.openExtras(exDeliverables)
		return m2, nil, true
	case "V":
		m2, cmd := m.openExtras(exViews)
		return m2, cmd, true
	case "W":
		m2, cmd := m.openExtras(exWorkflows)
		return m2, cmd, true
	}
	return m, nil, false
}

func firstKey(m map[string]bool) string {
	for k := range m {
		return k
	}
	return ""
}

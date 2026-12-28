package tui

// Issue-core (PRIV-212): server sort + pagination, move, batch delete,
// quick-create, My issues scopes, comment edit/delete. Keys are handled
// in handleIssueCoreKey / handleDetailCoreKey, wired from the list and
// detail key paths. All functions are injected; nil = key is a no-op.

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

type FetchQueryFunc func(ctx context.Context, q api.ListQuery) ([]api.Issue, error)
type MoveIssueFunc func(ctx context.Context, id string, before, after *string) (api.Issue, error)
type BatchDeleteFunc func(ctx context.Context, ids []string) (int, error)
type QuickCreateFunc func(ctx context.Context, req api.QuickCreateRequest) (string, error)
type UpdateCommentFunc func(ctx context.Context, id, content string) (api.Comment, error)
type DeleteCommentFunc func(ctx context.Context, id string) error
type MeFunc func(ctx context.Context) (api.User, error)

type batchDeletedMsg struct {
	ids []string
	err error
}
type movedMsg struct {
	iss api.Issue
	err error
}
type quickCreatedMsg struct {
	taskID string
	err    error
}
type meLoadedMsg struct {
	id  string
	err error
}
type commentEditedMsg struct {
	comment api.Comment
	err     error
}
type commentDeletedMsg struct {
	id  string
	err error
}

var sortCycle = []string{"", "updated_at", "priority", "title", "created_at"}

// sortLabel is the footer hint for the active server sort.
func (m Model) sortLabel() string {
	if m.listSort == "" {
		return ""
	}
	dir := m.listDir
	if dir == "" {
		dir = "desc"
	}
	return fmt.Sprintf("sort:%s:%s offset:%d", m.listSort, dir, m.listOffset)
}

// currentQuery builds the server query for the current screen.
func (m Model) currentQuery() api.ListQuery {
	q := api.ListQuery{Limit: api.DefaultIssueLimit, Offset: m.listOffset, Sort: m.listSort, Direction: m.listDir}
	if m.currentScreen == ScreenMyIssues && m.meID != "" {
		switch m.myScope {
		case "assigned":
			q.AssigneeID = m.meID
		case "created":
			q.CreatorID = m.meID
		case "agents":
			q.InvolvesUser = m.meID
		}
	}
	return q
}

func (m Model) fetchQueryCmd() tea.Cmd {
	if m.fetchQuery != nil {
		fn, q := m.fetchQuery, m.currentQuery()
		return func() tea.Msg {
			issues, err := fn(context.Background(), q)
			return issuesLoadedMsg{issues: issues, err: err}
		}
	}
	return m.fetchCmd()
}

func (m Model) cycleSort() (Model, tea.Cmd) {
	for i, s := range sortCycle {
		if s == m.listSort {
			m.listSort = sortCycle[(i+1)%len(sortCycle)]
			break
		}
	}
	m.listOffset, m.listDir, m.cursor, m.offset = 0, "", 0, 0
	m.refreshing = true
	return m, m.fetchQueryCmd()
}

func (m Model) toggleSortDir() (Model, tea.Cmd) {
	if m.listSort == "" {
		return m, nil
	}
	if m.listDir == "asc" {
		m.listDir = "desc"
	} else {
		m.listDir = "asc"
	}
	m.refreshing = true
	return m, m.fetchQueryCmd()
}

func (m Model) page(delta int) (Model, tea.Cmd) {
	next := m.listOffset + delta*api.DefaultIssueLimit
	if next < 0 {
		return m, nil
	}
	m.listOffset, m.cursor, m.offset = next, 0, 0
	m.refreshing = true
	return m, m.fetchQueryCmd()
}

func (m Model) moveSelected(delta int) (Model, tea.Cmd) {
	if m.moveIssue == nil || len(m.issues) == 0 {
		return m, nil
	}
	f := m.filtered()
	if len(f) == 0 || m.cursor >= len(f) {
		return m, nil
	}
	// Move within the unfiltered page: neighbours define before/after.
	idx := -1
	for i, iss := range m.issues {
		if iss.ID == f[m.cursor].ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return m, nil
	}
	var before, after *string
	switch {
	case delta < 0 && idx > 0: // place before previous, after the one before it
		before = &m.issues[idx-1].ID
		if idx > 1 {
			after = &m.issues[idx-2].ID
		}
	case delta > 0 && idx < len(m.issues)-1: // place after next, before the one after it
		after = &m.issues[idx+1].ID
		if idx+2 < len(m.issues) {
			before = &m.issues[idx+2].ID
		}
	default:
		return m, nil
	}
	id, fn := f[m.cursor].ID, m.moveIssue
	return m, func() tea.Msg { iss, err := fn(context.Background(), id, before, after); return movedMsg{iss, err} }
}

func (m Model) applyMoved(msg movedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Move failed: " + msg.err.Error()
		return m, nil
	}
	for i := range m.issues {
		if m.issues[i].ID == msg.iss.ID {
			m.issues[i] = msg.iss
		}
	}
	m.notice = "Moved " + msg.iss.Identifier
	return m, m.fetchQueryCmd()
}

func (m Model) applyBatchDeleted(msg batchDeletedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Batch delete failed: " + msg.err.Error()
		return m, nil
	}
	gone := map[string]bool{}
	for _, id := range msg.ids {
		gone[id] = true
		delete(m.selected, id)
	}
	kept := m.issues[:0]
	for _, iss := range m.issues {
		if !gone[iss.ID] {
			kept = append(kept, iss)
		}
	}
	m.issues, m.cursor, m.offset = kept, 0, 0
	m.notice = fmt.Sprintf("Deleted %d issue(s)", len(msg.ids))
	return m, nil
}

// handleIssueCoreKey handles PRIV-212 list keys; returns handled=true.
func (m Model) handleIssueCoreKey(key string) (Model, tea.Cmd, bool) {
	if m.currentScreen != ScreenIssues && m.currentScreen != ScreenMyIssues {
		return m, nil, false
	}
	switch key {
	case "s":
		m2, cmd := m.cycleSort()
		return m2, cmd, true
	case "S":
		m2, cmd := m.toggleSortDir()
		return m2, cmd, true
	case "]":
		m2, cmd := m.page(1)
		return m2, cmd, true
	case "[":
		m2, cmd := m.page(-1)
		return m2, cmd, true
	case " ":
		if f := m.filtered(); len(f) > 0 && m.cursor < len(f) {
			if m.selected == nil {
				m.selected = map[string]bool{}
			}
			id := f[m.cursor].ID
			if m.selected[id] {
				delete(m.selected, id)
			} else {
				m.selected[id] = true
			}
			m.notice = fmt.Sprintf("%d selected", len(m.selected))
		}
		return m, nil, true
	case "D":
		if len(m.selected) > 0 && m.batchDelete != nil {
			m.batchPending = true
			m.pushOverlay(overlayConfirm)
		}
		return m, nil, true
	case ",", ".":
		// Move only on a selected row, so "," keeps OpenConfig elsewhere.
		if m.moveIssue == nil || len(m.selected) == 0 {
			return m, nil, false
		}
		if f := m.filtered(); len(f) == 0 || m.cursor >= len(f) || !m.selected[f[m.cursor].ID] {
			return m, nil, false
		}
		if key == "," {
			m2, cmd := m.moveSelected(-1)
			return m2, cmd, true
		}
		m2, cmd := m.moveSelected(1)
		return m2, cmd, true
	case "Q":
		m.quickPrompt, m.quickMode = "", true
		m.pushOverlay(overlayQuick)
		return m, nil, true
	}
	if m.currentScreen == ScreenMyIssues {
		switch key {
		case "1", "2", "3", "4":
			scopes := []string{"assigned", "created", "agents", "all"}
			if m.meID == "" && m.meFn != nil {
				m.myScope = scopes[key[0]-'1']
				return m, m.meCmd(), true
			}
			m.myScope = scopes[key[0]-'1']
			m.listOffset, m.cursor, m.offset = 0, 0, 0
			m.refreshing = true
			return m, m.fetchQueryCmd(), true
		}
	}
	return m, nil, false
}

func (m Model) meCmd() tea.Cmd {
	fn := m.meFn
	return func() tea.Msg {
		u, err := fn(context.Background())
		return meLoadedMsg{id: u.ID, err: err}
	}
}

func (m Model) applyMeLoaded(msg meLoadedMsg) (Model, tea.Cmd) {
	if msg.err == nil && msg.id != "" {
		m.meID = msg.id
	}
	if m.currentScreen == ScreenMyIssues {
		m.refreshing = true
		return m, m.fetchQueryCmd()
	}
	return m, nil
}

// handleQuickKey edits the quick-create prompt overlay (overlayQuick).
func (m Model) handleQuickKey(key string) (Model, tea.Cmd) {
	switch {
	case matches(Keys.Close, key) || key == "ctrl+c":
		m.quickMode, m.quickPrompt = false, ""
		m.popOverlay()
	case matches(Keys.Enter, key):
		prompt := strings.TrimSpace(m.quickPrompt)
		m.quickMode, m.quickPrompt = false, ""
		m.popOverlay()
		if prompt == "" || m.quickCreate == nil {
			m.notice = "Quick-create: prompt required"
			return m, nil
		}
		fn := m.quickCreate
		return m, func() tea.Msg {
			id, err := fn(context.Background(), api.QuickCreateRequest{Prompt: prompt})
			return quickCreatedMsg{id, err}
		}
	case key == "ctrl+u":
		m.quickPrompt = ""
	case key == "backspace":
		if r := []rune(m.quickPrompt); len(r) > 0 {
			m.quickPrompt = string(r[:len(r)-1])
		}
	case len([]rune(key)) == 1 && []rune(key)[0] >= ' ':
		m.quickPrompt += key
	}
	return m, nil
}

func (m Model) applyQuickCreated(msg quickCreatedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Quick-create failed: " + msg.err.Error()
		return m, nil
	}
	m.notice = "Quick-create started: task " + msg.taskID
	return m, nil
}

// selectedComment returns the comment under the detail cursor, if any.
func (m Model) selectedComment() (api.Comment, bool) {
	item, ok := m.selectedFeedItem()
	if !ok || item.kind != feedComment {
		return api.Comment{}, false
	}
	return m.comments[item.comment], true
}

// handleDetailCoreKey: e edits (reuse edit bar focus? no — composer),
// x deletes the selected comment. Returns handled.
func (m Model) handleDetailCoreKey(key string) (Model, tea.Cmd, bool) {
	cm, ok := m.selectedComment()
	if !ok {
		return m, nil, false
	}
	switch key {
	case "u": // edit: load body into composer, Enter saves via updateComment
		m.composer.SetValue(cm.Body)
		m.composer.Focus()
		m.detailMode, m.editingComment = detailComposer, cm.ID
		return m, nil, true
	case "x":
		if m.deleteCommentFn == nil {
			return m, nil, true
		}
		fn, id := m.deleteCommentFn, cm.ID
		return m, func() tea.Msg { return commentDeletedMsg{id, fn(context.Background(), id)} }, true
	}
	return m, nil, false
}

func (m Model) applyCommentEdited(msg commentEditedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.posting = false
		m.notice = "Edit failed: " + msg.err.Error() // stay in composer, keep text
		return m, nil
	}
	for i := range m.comments {
		if m.comments[i].ID == msg.comment.ID {
			m.comments[i] = msg.comment
		}
	}
	m.detailMode, m.editingComment = detailBrowse, ""
	m.composer.Blur()
	m.notice = "Comment updated"
	return m, nil
}

func (m Model) applyCommentDeleted(msg commentDeletedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Delete failed: " + msg.err.Error()
		return m, nil
	}
	kept := m.comments[:0]
	for _, c := range m.comments {
		if c.ID != msg.id {
			kept = append(kept, c)
		}
	}
	m.comments = kept
	m.clampDetailCursor()
	m.notice = "Comment deleted"
	return m, nil
}

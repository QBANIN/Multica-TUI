package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

// Detail is one issue with its comments and activity, as loaded by
// DetailFetchFunc. ActivityErr marks a missing activity endpoint.
type Detail struct {
	PullRequests []api.PullRequest // PRIV-288
	PullErr      bool
	Issue        api.Issue
	Comments     []api.Comment
	Activity     []api.ActivityEntry
	ActivityErr  bool
}

type detailLoadedMsg struct {
	detail Detail
	err    error
}

type commentPostedMsg struct {
	comment api.Comment
	err     error
}

type commentActionMsg struct {
	index   int
	action  string
	comment api.Comment
	err     error
}

func (m Model) openDetail(iss api.Issue) (Model, tea.Cmd) {
	m.view = viewDetail
	m.currentScreen = ScreenIssueDetail
	m.detailID = iss.ID
	m.detailIssue = iss
	m.detailLoading = true
	m.detailRefreshing = false
	m.detailMode = detailBrowse
	m.editingComment = ""
	m.detailTab, m.detailCursor, m.detailOffset = 0, 0, 0
	m.posting, m.postErr = false, nil
	m.notice = ""
	m.children, m.dups, m.tasks, m.wakeups, m.sysWakeups = nil, api.Duplicates{}, nil, nil, nil
	m.pickKind, m.wakeForm, m.wakeEdit, m.relErr = "", false, false, nil
	m.attach.Reset()
	m.picker, m.uploading, m.chipFocus = false, false, false
	m.composer.Blur()
	return m, m.detailCmd()
}

func (m Model) detailCmd() tea.Cmd {
	fetch, id := m.detailFetch, m.detailID
	return func() tea.Msg {
		if fetch == nil {
			return detailLoadedMsg{detail: Detail{Issue: m.detailIssue}}
		}
		d, err := fetch(context.Background(), id)
		return detailLoadedMsg{detail: d, err: err}
	}
}

func (m Model) postCmd(body string, ids []string) tea.Cmd {
	post, id := m.postComment, m.detailID
	return func() tea.Msg {
		if post == nil {
			return commentPostedMsg{err: fmt.Errorf("no post function")}
		}
		c, err := post(context.Background(), id, body, ids)
		return commentPostedMsg{comment: c, err: err}
	}
}

func (m Model) commentActionCmd(index int, action string) tea.Cmd {
	fn, id := m.commentAction, m.comments[index].ID
	return func() tea.Msg {
		if fn == nil {
			return commentActionMsg{index: index, action: action, err: fmt.Errorf("no comment action function")}
		}
		c, err := fn(context.Background(), id, action)
		return commentActionMsg{index: index, action: action, comment: c, err: err}
	}
}

func (m Model) applyCommentAction(msg commentActionMsg) (Model, tea.Cmd) {
	m.commentBusy = false
	if msg.err != nil {
		m.notice = "Comment " + msg.action + " failed: " + msg.err.Error()
		return m, nil
	}
	ci := msg.index
	if msg.comment.ID != "" {
		for i := range m.comments {
			if m.comments[i].ID == msg.comment.ID {
				ci = i
				break
			}
		}
	}
	if ci >= 0 && ci < len(m.comments) {
		m.comments[ci] = msg.comment
	}
	m.notice = "Comment " + msg.action + "."
	// Follow the acted comment through pinned-first reordering.
	for fi, item := range m.feedItems() {
		if item.kind == feedComment && item.comment == ci {
			m.detailCursor = fi
			break
		}
	}
	m.clampDetailCursor()
	return m, nil
}

// commentActionFor returns the toggle action for the selected comment, or
// "" when the selection is not a comment.
func (m *Model) commentActionFor(key string) (int, string, bool) {
	item, ok := m.selectedFeedItem()
	if !ok || item.kind != feedComment {
		return 0, "", false
	}
	cm := m.comments[item.comment]
	switch {
	case matches(Keys.ResolveComment, key):
		if cm.Resolved() {
			return item.comment, "unresolve", true
		}
		return item.comment, "resolve", true
	case matches(Keys.PinComment, key):
		if cm.Pinned() {
			return item.comment, "unpin", true
		}
		return item.comment, "pin", true
	case matches(Keys.RestoreComment, key):
		if !cm.Resolved() && !cm.Pinned() {
			m.notice = "Comment is already open and unpinned."
			return 0, "", false
		}
		return item.comment, "restore", true
	}
	return 0, "", false
}

type attachmentUploadedMsg struct {
	index int
	att   api.Attachment
	err   error
}

func (m Model) uploadNextCmd() tea.Cmd {
	idx := m.attach.NextPending()
	if idx < 0 {
		return nil
	}
	up, path, id := m.upload, m.attach.Chips[idx].Path, m.detailID
	return func() tea.Msg {
		if up == nil {
			return attachmentUploadedMsg{index: idx, err: fmt.Errorf("no upload function")}
		}
		att, err := up(context.Background(), path, id)
		return attachmentUploadedMsg{index: idx, att: att, err: err}
	}
}

func (m Model) applyAttachmentUploaded(msg attachmentUploadedMsg) (Model, tea.Cmd) {
	if msg.index < 0 || msg.index >= len(m.attach.Chips) {
		return m, nil
	}
	if msg.err != nil {
		m.attach.Chips[msg.index].Status = chipFailed
		m.uploading = false
		m.notice = "Upload failed: " + msg.err.Error()
		return m, nil
	}
	m.attach.Chips[msg.index].Attachment = msg.att
	if msg.att.ContentType != "" {
		m.attach.Chips[msg.index].ContentType = msg.att.ContentType
	}
	if msg.att.SizeBytes > 0 {
		m.attach.Chips[msg.index].Size = msg.att.SizeBytes
	}
	m.attach.Chips[msg.index].Status = chipUploaded
	if strings.HasPrefix(filepath.Base(m.attach.Chips[msg.index].Path), "multicatui-clipboard-") {
		_ = os.Remove(m.attach.Chips[msg.index].Path)
	}
	if next := m.uploadNextCmd(); next != nil {
		return m, next
	}
	m.uploading = false
	m.posting, m.notice, m.postErr = true, "", nil
	return m, m.postCmd(m.composer.Value(), m.attach.AttachmentIDs())
}

// sendComposer blocks empty sends, uploads chips sequentially, then posts.
func (m Model) sendComposer() (Model, tea.Cmd) {
	if m.attach.Empty(m.composer.Value()) {
		m.notice = "Nothing to send: comment is empty and no attachments."
		return m, nil
	}
	if cmd := m.uploadNextCmd(); cmd != nil {
		m.uploading, m.notice, m.postErr = true, "", nil
		for i := range m.attach.Chips {
			if m.attach.Chips[i].Status == chipFailed {
				m.attach.Chips[i].Status = chipPending
			}
		}
		return m, cmd
	}
	if m.editingComment != "" {
		id, fn, body := m.editingComment, m.updateCommentFn, m.composer.Value()
		if fn == nil {
			m.notice = "No update-comment function"
			return m, nil
		}
		m.posting = true
		return m, func() tea.Msg { c, err := fn(context.Background(), id, body); return commentEditedMsg{c, err} }
	}
	m.posting, m.notice, m.postErr = true, "", nil
	return m, m.postCmd(m.composer.Value(), m.attach.AttachmentIDs())
}

// handlePaste inserts pasted text verbatim, or attaches a single-line
// existing file path instead of text.
func (m Model) handlePaste(s string) (Model, tea.Cmd) {
	if p, ok := SingleFilePath(s); ok {
		if err := m.attach.Add(p); err != nil {
			m.notice = err.Error()
		} else {
			m.notice = ""
		}
		return m, nil
	}
	m.composer.InsertString(s)
	return m, nil
}

func (m Model) addChip(path string) (Model, tea.Cmd) {
	if err := m.attach.Add(path); err != nil {
		m.notice = err.Error()
	} else {
		m.notice = ""
	}
	return m, nil
}

func (m Model) cancelComposer() (Model, tea.Cmd) {
	if m.attach.Empty(m.composer.Value()) {
		m.detailMode = detailBrowse
		m.editingComment = ""
		m.composer.Blur()
	} else {
		m.detailMode = detailDiscard
	}
	return m, nil
}

// discardComposer clears the draft and deletes any chips already
// uploaded, so a cancelled send does not orphan server attachments.
func (m Model) discardComposer() (Model, tea.Cmd) {
	var uploaded []string
	for _, ch := range m.attach.Chips {
		if ch.Status == chipUploaded && ch.Attachment.ID != "" {
			uploaded = append(uploaded, ch.Attachment.ID)
		}
	}
	m.attach.Reset()
	m.detailMode = detailBrowse
	m.composer.Blur()
	if m.deleteAttachment == nil || len(uploaded) == 0 {
		return m, nil
	}
	del := m.deleteAttachment
	return m, func() tea.Msg {
		for _, id := range uploaded {
			_ = del(context.Background(), id)
		}
		return nil
	}
}

func (m Model) openPicker() (Model, tea.Cmd) {
	dir := m.pickerDir
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	entries, err := ListPicker(dir)
	if err != nil {
		m.notice = "Picker: " + err.Error()
		return m, nil
	}
	m.picker, m.pickerDir, m.pickerEntries, m.pickerCursor = true, dir, entries, 0
	return m, nil
}

func (m Model) handlePickerKey(key string) (Model, tea.Cmd) {
	switch key {
	case "esc", "ctrl+c":
		m.picker = false
	case "up", "k":
		if m.pickerCursor > 0 {
			m.pickerCursor--
		}
	case "down", "j":
		if m.pickerCursor < len(m.pickerEntries)-1 {
			m.pickerCursor++
		}
	case "g", "home":
		m.pickerCursor = 0
	case "G", "end":
		m.pickerCursor = len(m.pickerEntries) - 1
	case "h", "backspace", "left":
		if parent := filepath.Dir(m.pickerDir); parent != m.pickerDir {
			return m.openPickerAt(parent)
		}
	case "l", "right":
		if m.pickerCursor >= 0 && m.pickerCursor < len(m.pickerEntries) && m.pickerEntries[m.pickerCursor].IsDir {
			return m.openPickerAt(m.pickerEntries[m.pickerCursor].Path)
		}
	case "enter":
		if m.pickerCursor < 0 || m.pickerCursor >= len(m.pickerEntries) {
			return m, nil
		}
		ent := m.pickerEntries[m.pickerCursor]
		if ent.IsDir {
			return m.openPickerAt(ent.Path)
		}
		m.picker = false
		return m.addChip(ent.Path)
	}
	return m, nil
}

func (m Model) openPickerAt(dir string) (Model, tea.Cmd) {
	entries, err := ListPicker(dir)
	if err != nil {
		m.notice = "Picker: " + err.Error()
		return m, nil
	}
	m.picker, m.pickerDir, m.pickerEntries, m.pickerCursor = true, dir, entries, 0
	return m, nil
}

func (m Model) applyDetailLoaded(msg detailLoadedMsg) (Model, tea.Cmd) {
	wasFetched := m.detailFetched
	m.detailLoading, m.detailRefreshing, m.detailFetched = false, false, true
	if msg.err != nil {
		if wasFetched {
			m.detailRefreshErr = msg.err
			m.notice = ""
		} else {
			m.detailErr = msg.err
		}
		return m, nil
	}
	if msg.detail.Issue.ID != "" {
		m.detailIssue = msg.detail.Issue
	}
	m.detailPulls, m.detailPullErr = msg.detail.PullRequests, msg.detail.PullErr
	m.comments, m.activity = msg.detail.Comments, msg.detail.Activity
	if m.comments == nil {
		m.comments = []api.Comment{}
	}
	if m.activity == nil {
		m.activity = []api.ActivityEntry{}
	}
	m.activityErr = msg.detail.ActivityErr
	m.detailErr, m.detailRefreshErr, m.notice = nil, nil, ""
	m.clampDetailCursor()
	return m, nil
}

func (m Model) applyCommentPosted(msg commentPostedMsg) (Model, tea.Cmd) {
	m.posting = false
	if msg.err != nil {
		m.postErr = msg.err
		return m, nil
	}
	m.comments = append(m.comments, msg.comment)
	m.detailTab = 0
	m.detailCursor = len(m.feedItems()) - 1
	m.detailMode = detailBrowse
	m.postErr, m.notice = nil, ""
	m.attach.Reset()
	m.composer.Blur()
	m.clampDetailCursor()
	return m, nil
}

func (m Model) handleDetailKey(msg keyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.wakeForm {
		return m.handleWakeFormKey(key)
	}
	if m.wakeEdit {
		return m.handleWakeEditKey(key)
	}
	if m.pickKind != "" {
		return m.handlePickKey(key)
	}
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	if m.detailMode == detailBrowse && (key == "tab" || key == "shift+tab") {
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		if m.winFocus == WinTabbar {
			m2, cmd := m.switchRelative(dir)
			m2.winFocus = WinFeed
			return m2, cmd
		}
		return m.cycleFocus(dir), nil
	}
	if m.detailMode == detailDiscard {
		switch key {
		case "y":
			m.composer.SetValue("")
			return m.discardComposer()
		case "n":
			m.detailMode = detailComposer
			m.composer.Focus()
		default:
			m.detailMode = detailComposer
			m.composer.Focus()
		}
		return m, nil
	}
	if m.detailMode == detailEdit {
		return m.handleEditKey(msg)
	}
	if m.posting || m.uploading {
		return m, nil // Ctrl+S / Esc / Ctrl+C ignored while posting/uploading
	}
	if m.detailMode == detailComposer {
		if m.picker {
			return m.handlePickerKey(key)
		}
		if m.chipFocus {
			switch key {
			case "esc":
				m.chipFocus = false
			case "up", "k":
				if m.attach.ChipCursor > 0 {
					m.attach.ChipCursor--
				}
			case "down", "j":
				if m.attach.ChipCursor < len(m.attach.Chips)-1 {
					m.attach.ChipCursor++
				}
			case "x", "delete":
				m.attach.Remove(m.attach.ChipCursor)
				m.notice = ""
			case "alt+left":
				m.attach.Move(m.attach.ChipCursor, -1)
			case "alt+right":
				m.attach.Move(m.attach.ChipCursor, 1)
			case "left", "h":
				m.attach.Move(m.attach.ChipCursor, -1)
			case "right", "l":
				m.attach.Move(m.attach.ChipCursor, 1)
			default:
				m.chipFocus = false
			}
			return m, nil
		}
		switch {
		case matches(Keys.Send, key) || key == "ctrl+enter":
			return m.sendComposer()
		case matches(Keys.Close, key) || key == "ctrl+c":
			return m.cancelComposer()
		case key == "ctrl+a":
			return m.openPicker()
		case key == "ctrl+i" || key == "ctrl+v" || key == "tab":
			if m.clipboard == nil {
				m.notice = "clipboard image unavailable — use `a` or paste a path"
				return m, nil
			}
			p, err := m.clipboard()
			if err != nil {
				m.notice = err.Error()
			} else {
				return m.addChip(p)
			}
			return m, nil
		case key == "up":
			// Up on a single-line draft moves focus to the chip row.
			if len(m.attach.Chips) > 0 && !strings.Contains(m.composer.Value(), "\n") {
				m.chipFocus = true
				return m, nil
			}
			var cmd tea.Cmd
			u, cmd := m.composer.Update(toTeaKey(msg))
			m.composer = &u
			return m, cmd
		default:
			var cmd tea.Cmd
			u, cmd := m.composer.Update(toTeaKey(msg))
			m.composer = &u
			return m, cmd
		}
	}
	// Browse mode. Attachment rows first: v/Enter preview, o open, d download.
	if m.detailTab == 0 {
		if idx, action, ok := m.commentActionFor(key); ok {
			if m.commentBusy {
				return m, nil
			}
			m.commentBusy, m.notice = true, ""
			return m, m.commentActionCmd(idx, action)
		}
	}
	if item, ok := m.selectedFeedItem(); ok && item.kind == feedAttachment {
		switch {
		case matches(Keys.Preview, key) || matches(Keys.Enter, key):
			return m.openPreview(item.atts, item.attIndex)
		case matches(Keys.Open, key):
			m.preview = previewState{open: true, transient: true, atts: item.atts, index: item.attIndex, zoom: 100, kittyID: 1}
			return m, m.openExternalCmd()
		case matches(Keys.Download, key):
			m.preview = previewState{open: true, transient: true, atts: item.atts, index: item.attIndex, zoom: 100, kittyID: 1}
			return m, m.downloadFileCmd()
		}
	}
	if m.wakeForm {
		return m.handleWakeFormKey(key)
	}
	if m.wakeEdit {
		return m.handleWakeEditKey(key)
	}
	if m.pickKind != "" {
		return m.handlePickKey(key)
	}
	if m.detailTab >= detailTabRelations {
		return m.handleRelTabKey(key)
	}
	if m2, cmd, ok := m.handleDetailCoreKey(key); ok {
		return m2, cmd
	}
	if m2, cmd, ok := m.extrasDetailKey(key); ok {
		return m2, cmd
	}
	switch {
	case key == "ctrl+right":
		return m.switchRelative(1)
	case key == "ctrl+left":
		return m.switchRelative(-1)
	case key == "m":
		return m.gotoScreen(ScreenMyIssues)
	case key == "u":
		return m.gotoScreen(ScreenRuntimes)
	case key == "p":
		return m.gotoScreen(ScreenAutopilots)
	case matches(Keys.OpenConfig, key):
		return m.openConfig()
	case matches(Keys.Forward, key):
		return m.goForward()
	case matches(Keys.Next, key):
		return m.switchRelative(1)
	case matches(Keys.Prev, key):
		return m.switchRelative(-1)
	case len(key) == 1 && ((key[0] >= '1' && key[0] <= '9') || key[0] == '0'):
		return m.switchByNumber(int(key[0] - '0'))
	case key == "m" || key == "u" || key == "p":
		if m2, cmd, ok := m.gotoByKey(key); ok {
			return m2, cmd
		}
	case matches(Keys.Quit, key):
		return m, tea.Quit
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Close, key) || matches(Keys.Back, key):
		m.forwardStack = append(m.forwardStack, ScreenIssueDetail)
		m.view = viewList
		m.currentScreen = ScreenIssues
		m.detailMode = detailBrowse
		m.composer.Blur()
	case matches(Keys.Comment, key):
		m.composer.SetValue("")
		m.attach.Reset()
		m.picker, m.chipFocus = false, false
		m.composer.Focus()
		m.detailMode = detailComposer
		m.postErr, m.notice = nil, ""
	case matches(Keys.EditIssue, key):
		return m.openEdit()
	case matches(Keys.ToggleFeed, key):
		return m.enterDetailTab((m.detailTab + 1) % 5)
	case matches(Keys.Left, key):
		return m.enterDetailTab((m.detailTab + 4) % 5)
	case matches(Keys.Right, key):
		return m.enterDetailTab((m.detailTab + 1) % 5)
	case matches(Keys.Refresh, key):
		if m.detailLoading || m.detailRefreshing {
			return m, nil
		}
		m.detailRefreshing, m.notice = true, ""
		return m, m.detailCmd()
	case matches(Keys.Up, key):
		m.moveDetail(-1)
	case matches(Keys.Down, key):
		m.moveDetail(1)
	case matches(Keys.Top, key):
		m.detailCursor, m.notice = 0, ""
		m.clampDetailCursor()
	case matches(Keys.Bottom, key):
		if n := m.feedCount(); n > 0 {
			m.detailCursor, m.notice = n-1, ""
			m.clampDetailCursor()
		}
	case matches(Keys.PageUp, key):
		m.moveDetail(-m.pageSize())
	case matches(Keys.PageDown, key):
		m.moveDetail(m.pageSize())
	}
	return m, nil
}

func (m *Model) moveDetail(delta int) {
	if m.detailTab >= detailTabRelations {
		m.moveDetailTab(delta)
		return
	}
	n := m.feedCount()
	if n == 0 {
		return
	}
	m.detailCursor += delta
	if m.detailCursor < 0 {
		m.detailCursor = 0
	}
	if m.detailCursor >= n {
		m.detailCursor = n - 1
	}
	m.notice = ""
	m.clampDetailCursor()
}

type feedKind int

const (
	feedComment feedKind = iota
	feedActivity
	feedAttachment
)

// feedItem is one selectable feed row: a comment, an activity entry,
// or one attachment (of the issue or of a comment).
type feedItem struct {
	kind     feedKind
	comment  int // comment index, feedComment/feedAttachment
	activity int // activity index, feedActivity
	atts     []api.Attachment
	attIndex int
}

func (m Model) feedItems() []feedItem {
	if m.detailTab == 1 {
		items := make([]feedItem, 0, len(m.activity))
		for i := range m.activity {
			items = append(items, feedItem{kind: feedActivity, activity: i})
		}
		return items
	}
	var items []feedItem
	for i := range m.detailIssue.Attachments {
		items = append(items, feedItem{kind: feedAttachment, atts: m.detailIssue.Attachments, attIndex: i})
	}
	// Pinned comments first (stable), as in the WebUI; attachments stay
	// grouped under their comment.
	order := make([]int, len(m.comments))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return m.comments[order[a]].Pinned() && !m.comments[order[b]].Pinned() })
	for _, ci := range order {
		cm := m.comments[ci]
		items = append(items, feedItem{kind: feedComment, comment: ci})
		for i := range cm.Attachments {
			items = append(items, feedItem{kind: feedAttachment, comment: ci, atts: cm.Attachments, attIndex: i})
		}
	}
	return items
}

func (m Model) selectedFeedItem() (feedItem, bool) {
	items := m.feedItems()
	if m.detailCursor < 0 || m.detailCursor >= len(items) {
		return feedItem{}, false
	}
	return items[m.detailCursor], true
}

func (m Model) feedCount() int { return len(m.feedItems()) }

func (m Model) handleDetailFeedClick(msg mouseMsg) (Model, tea.Cmd) {
	// Hit-test through the window registry (feed rows, headerLen from
	// layoutDetail) instead of manual bodyTop/header arithmetic.
	// Rail clicks are read-only: WinRail is outside WinFeed.
	effW := m.detailEffWidth(m.width)
	headerLen := len(m.detailHeaderLines(effW))
	blocks := m.feedBlocks(effW, false)
	for bi, b := range blocks {
		for li := range b.lines {
			flat := b.start + li
			hit := false
			if m.windows != nil {
				if rect, ok := m.windows.RowRectAt(m.detailOffset, flat, headerLen); ok && inRect(rect, msg.X, msg.Y) {
					hit = true
				}
			} else if y := msg.Y - m.bodyTop() - headerLen; y >= 0 && m.detailOffset+y == flat {
				hit = true
			}
			if hit {
				if bi != m.detailCursor {
					m.detailCursor = bi
					m.clampDetailCursor()
				}
				if item, ok := m.selectedFeedItem(); ok && item.kind == feedAttachment {
					double := m.lastClick.screen == ScreenIssueDetail && m.lastClick.row == 20000+bi &&
						m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
					m.lastClick = clickMark{screen: ScreenIssueDetail, row: 20000 + bi, at: m.now()}
					if double {
						return m.openPreview(item.atts, item.attIndex)
					}
					return m, nil // first click only selects; second opens
				}
				return m, nil
			}
		}
	}
	m.flushDetailLoomMouse(msg)
	return m, nil
}

func composerHeight() int { return 3 }

// composerBlock renders chip rows (one line, cursor marked) and the
// picker listing, above the textarea.
func (m Model) composerBlock(width int) string {
	var lines []string
	if len(m.attach.Chips) > 0 {
		parts := make([]string, len(m.attach.Chips))
		for i, ch := range m.attach.Chips {
			label := ch.Label()
			if m.chipFocus && i == m.attach.ChipCursor {
				label = "> " + label
			}
			parts[i] = label
		}
		lines = append(lines, truncateRunes(strings.Join(parts, "  "), width))
	}
	if m.picker {
		lines = append(lines, "Attach — "+m.pickerDir+" (Enter attach · h up · Esc cancel)")
		lo, hi := 0, len(m.pickerEntries)
		if hi > 10 {
			lo = max(0, min(m.pickerCursor-4, hi-10))
			hi = lo + 10
		}
		for i := lo; i < hi; i++ {
			e := m.pickerEntries[i]
			name := e.Name
			if e.IsDir {
				name += "/"
			}
			if i == m.pickerCursor {
				name = "> " + name
			}
			lines = append(lines, truncateRunes(name, width))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) syncComposerSize() {
	w := m.width - 2
	if w < 1 {
		w = 1
	}
	m.composer.SetWidth(w)
	m.composer.SetHeight(composerHeight())
}

func (m Model) detailFooter(width int) string {
	var line string
	switch {
	case m.overlay == overlayHelp:
		line = "Esc / ? / q close"
	case m.detailMode == detailDiscard:
		line = "Discard draft? y/n"
	case m.detailMode == detailEdit && m.editSaving:
		line = "Saving…"
	case m.detailMode == detailEdit && m.editErr != nil:
		line = "! " + m.editErr.Error()
	case m.detailMode == detailEdit:
		if width < 40 {
			line = "Enter save · Esc cancel"
		} else {
			line = "Tab next field · ↑/↓ change · type dates/properties · Space label · Enter/Ctrl+S save · Esc cancel"
		}
	case m.uploading:
		line = "Uploading…"
	case m.posting:
		line = "Posting…"
	case m.postErr != nil:
		line = "Error: " + m.postErr.Error()
	case m.detailRefreshing:
		line = "Refreshing… · " + detailFooterText()
	case m.notice != "":
		line = m.notice
	case m.detailMode == detailComposer:
		if width < 40 {
			line = "Ctrl+S send · Esc cancel"
		} else {
			line = composerFooterText()
		}
	case m.detailMode == detailBrowse && func() bool {
		if item, ok := m.selectedFeedItem(); ok {
			return item.kind == feedAttachment
		}
		return false
	}():
		if width < 40 {
			line = "o open · Esc back · ? help · q quit"
		} else {
			line = "v/Enter preview · o open · d download · Esc back · ? help · q quit"
		}
	case width < 40:
		line = "c comment · Esc back · ? help · q quit"
	default:
		line = detailFooterText()
	}
	if m.overlay == overlayNone && m.detailMode == detailBrowse && m.detailTab == 0 && len(m.comments) >= api.DefaultIssueLimit {
		line += fmt.Sprintf(" · Showing first %d comments", api.DefaultIssueLimit)
	}
	return m.st.footer.Render(truncateRunes(line, width))
}

func (m Model) detailBodyLines(width, height int) []string {
	if m.detailLoading && !m.detailFetched {
		if m.dumb {
			return []string{"Loading issue…"}
		}
		return []string{m.loadingText("Loading issue…")}
	}
	if m.detailErr != nil {
		if api.IsNotFound(m.detailErr) {
			return []string{"Issue unavailable — press r to retry.", "Press Esc to go back."}
		}
		return []string{"Issue unavailable — press r to retry."}
	}
	if height <= 0 {
		return nil
	}
	railW := 0
	if width >= 120 && m.detailFetched && m.detailMode != detailEdit {
		railW = min(24, width/5) // cap: rail must stay narrower than content
	}
	effW := width - railW
	if railW > 0 {
		effW-- // separator column
	}
	header := m.editBarLines(effW)
	if m.detailMode == detailEdit {
		header = append(header, m.detailHeaderLines(effW)...)
	} else {
		header = m.detailHeaderLines(effW)
	}
	if len(header) >= height {
		return header[:height]
	}
	if m.detailTab == 0 {
		if chip := m.prChipsLine(); chip != "" {
			header = append(header, chip)
		}
	}
	if m.detailTab >= detailTabRelations {
		lines := append([]string{}, header...)
		lines = append(lines, m.detailTabLines()...)
		if len(lines) > height {
			lines = lines[:height]
		}
		return lines
	}
	feedHeight := height - len(header)
	lines := append([]string{}, header...)
	if m.detailTab == 1 && m.activityErr {
		return append(lines, "Activity unavailable.")
	}
	blocks := m.feedBlocks(effW, false)
	if len(blocks) == 0 {
		if m.detailTab == 1 {
			lines = append(lines, "No activity yet.")
		} else {
			lines = append(lines, "No comments yet. Press c to write the first one.")
		}
		if railW == 0 {
			return lines
		}
	} else {
		// Flatten blocks and slice the visible window.
		var flat []string
		for _, b := range blocks {
			flat = append(flat, b.lines...)
		}
		if m.detailOffset < 0 {
			m.detailOffset = 0
		}
		if m.detailOffset > len(flat) {
			m.detailOffset = len(flat)
		}
		end := m.detailOffset + feedHeight
		if end > len(flat) {
			end = len(flat)
		}
		if m.detailOffset < end {
			lines = append(lines, flat[m.detailOffset:end]...)
		}
	}
	if railW == 0 {
		return lines
	}
	rail := m.detailRailLines(railW)
	if len(lines) > height {
		lines = lines[:height]
	}
	if len(rail) > height {
		rail = rail[:height]
	}
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines) || i < len(rail); i++ {
		l, r := "", ""
		if i < len(lines) {
			l = lines[i]
		}
		if i < len(rail) {
			r = rail[i]
		}
		out = append(out, truncateRunes(padRight(l, effW)+" "+r, width))
	}
	return out
}

// detailRailLines is the right rail at >=120: meta, attachments, activity.
func (m Model) detailRailLines(width int) []string {
	iss := m.detailIssue
	var lines []string
	add := func(s string) {
		if s != "" {
			lines = append(lines, truncateRunes(s, width))
		}
	}
	add("Status: " + iss.Status)
	add("Priority: " + iss.Priority)
	if iss.AssigneeID != nil && *iss.AssigneeID != "" {
		add("Assignee: " + *iss.AssigneeID)
	} else if iss.AssigneeType != "" {
		add("Assignee: " + iss.AssigneeType)
	}
	if iss.UpdatedAt != "" {
		add("Updated: " + formatUpdated(iss.UpdatedAt))
	}
	if iss.StartDate != nil && *iss.StartDate != "" {
		add("Start: " + dateOnly(iss.StartDate))
	}
	if iss.DueDate != nil && *iss.DueDate != "" {
		add("Due: " + dateOnly(iss.DueDate))
	}
	if iss.Stage != nil {
		add(fmt.Sprintf("Stage: %d", *iss.Stage))
	}
	if len(iss.Labels) > 0 {
		names := make([]string, 0, len(iss.Labels))
		for _, l := range iss.Labels {
			names = append(names, l.Name)
		}
		add("Labels: " + strings.Join(names, ", "))
	}
	for id, v := range iss.Properties {
		add(fmt.Sprintf("Property %s: %s", id, fmtPropertyValue(v)))
	}
	add(fmt.Sprintf("Attachments: %d", len(iss.Attachments)))
	add(fmt.Sprintf("Activity: %d", len(m.activity)))
	return lines
}

func padRight(s string, width int) string {
	if n := width - len([]rune(s)); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return truncateRunes(s, width)
}

func (m Model) detailHeaderLines(width int) []string {
	iss := m.detailIssue
	ident := iss.Identifier
	if ident == "" {
		ident = iss.ID
	}
	var lines []string
	switch {
	case width < 40:
		lines = append(lines, truncateRunes(ident+" "+iss.Title, width))
	case width < 80:
		lines = append(lines, truncateRunes(ident+" "+iss.Title, width))
		if seg := detailSecondaryLine(iss); seg != "" {
			lines = append(lines, truncateRunes(seg, width))
		}
	default:
		line := "[" + iss.Status + "] " + ident
		if iss.Title != "" {
			line += "  " + iss.Title
		}
		lines = append(lines, truncateRunes(line, width))
		// Meta kv in two columns above the feed (spec §2.1).
		segs := detailSecondarySegments(iss)
		if len(segs) > 0 {
			left := "[" + iss.Status + "]"
			if len(segs) > 0 {
				left += " · " + segs[0]
			}
			right := strings.Join(segs[1:], " · ")
			if right == "" {
				lines = append(lines, truncateRunes(left, width))
			} else {
				lines = append(lines, truncateRunes(padRight(left, width/2)+" "+right, width))
			}
		}
	}
	if iss.Description == "" {
		lines = append(lines, "No description.")
	} else {
		lines = append(lines, wrapText(iss.Description, width)...)
	}
	return lines
}

func detailSecondarySegments(iss api.Issue) []string {
	var segs []string
	if iss.Read {
		segs = append(segs, "read")
	} else {
		segs = append(segs, "unread")
	}
	if iss.Subscribed {
		segs = append(segs, "subscribed")
	}
	for _, r := range iss.Reactions {
		segs = append(segs, r.Emoji)
	}
	if iss.Priority != "" {
		segs = append(segs, iss.Priority)
	}
	if iss.AssigneeID != nil && *iss.AssigneeID != "" {
		segs = append(segs, *iss.AssigneeID)
	}
	if iss.StartDate != nil && *iss.StartDate != "" {
		segs = append(segs, "start "+dateOnly(iss.StartDate))
	}
	if iss.DueDate != nil && *iss.DueDate != "" {
		segs = append(segs, "due "+dateOnly(iss.DueDate))
	}
	if iss.Stage != nil {
		segs = append(segs, fmt.Sprintf("stage %d", *iss.Stage))
	}
	if len(iss.Labels) > 0 {
		names := make([]string, 0, len(iss.Labels))
		for _, l := range iss.Labels {
			names = append(names, l.Name)
		}
		segs = append(segs, strings.Join(names, ", "))
	}
	if iss.UpdatedAt != "" {
		segs = append(segs, formatUpdated(iss.UpdatedAt))
	}
	return segs
}

func detailSecondaryLine(iss api.Issue) string {
	parts := []string{"[" + iss.Status + "]"}
	parts = append(parts, detailSecondarySegments(iss)...)
	return strings.Join(parts, " · ")
}

type feedBlock struct {
	start int
	lines []string
}

func (m Model) feedBlocks(width int, loomPlain bool) []feedBlock {
	var blocks []feedBlock
	start := 0
	add := func(lines []string) {
		if len(lines) == 0 {
			return
		}
		blocks = append(blocks, feedBlock{start: start, lines: lines})
		start += len(lines)
	}
	for idx, item := range m.feedItems() {
		switch item.kind {
		case feedActivity:
			a := m.activity[item.activity]
			lines := []string{truncateRunes(activityHead(a), width)}
			if txt := a.Text(); txt != "" {
				lines = append(lines, wrapText(txt, width)...)
			}
			add(m.markSelectedPlain(lines, width, idx == m.detailCursor, loomPlain))
		case feedComment:
			cm := m.comments[item.comment]
			lines := []string{truncateRunes(commentHead(cm), width)}
			if cm.Body != "" {
				lines = append(lines, wrapText(cm.Body, width)...)
			}
			add(m.markSelectedPlain(lines, width, idx == m.detailCursor, loomPlain))
		case feedAttachment:
			att := item.atts[item.attIndex]
			plain := m.dumb || os.Getenv("NO_COLOR") != ""
			add(m.markSelectedPlain([]string{AttachmentRow(att, width, plain)}, width, idx == m.detailCursor, loomPlain))
		}
	}
	return blocks
}

func (m Model) markSelected(lines []string, width int, selected bool) []string {
	if !selected {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if i == 0 {
			l = "> " + l
		}
		out[i] = m.st.selected.Render(truncateRunes(l, width))
	}
	return out
}

// markSelectedPlain is markSelected for the loom detail body: no lipgloss
// (loom styles via role), "> " only on the first line, every line truncated.
func (m Model) markSelectedPlain(lines []string, width int, selected bool, loomPlain bool) []string {
	if !loomPlain {
		return m.markSelected(lines, width, selected)
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if i == 0 && selected {
			l = "> " + l
		}
		out[i] = truncateRunes(l, width)
	}
	return out
}
func commentHead(cm api.Comment) string {
	head := cm.AuthorDisplay()
	date := cm.UpdatedAt
	if date == "" {
		date = cm.CreatedAt
	}
	if date != "" {
		if head != "" {
			head += " · "
		}
		head += formatUpdated(date)
	}
	if cm.Pinned() {
		if head != "" {
			head += " · "
		}
		head += "[pinned]"
	}
	if cm.Resolved() {
		if head != "" {
			head += " · "
		}
		head += "[resolved]"
	}
	return head
}

func activityHead(a api.ActivityEntry) string {
	date := a.CreatedAt
	if date == "" {
		date = a.UpdatedAt
	}
	head := a.Type
	if a.ActorID != "" {
		if head != "" {
			head += " · "
		}
		head += a.ActorID
	}
	if date != "" {
		if head != "" {
			head += " · "
		}
		head += formatUpdated(date)
	}
	return head
}

func (m *Model) clampDetailCursor() {
	if m.detailTab >= detailTabRelations {
		if n := m.tabItemCount(); n == 0 || m.detailCursor < 0 {
			m.detailCursor, m.detailOffset = 0, 0
		} else if m.detailCursor >= n {
			m.detailCursor = n - 1
		}
		return
	}
	if n := m.feedCount(); n == 0 {
		m.detailCursor, m.detailOffset = 0, 0
		return
	}
	if m.detailCursor < 0 {
		m.detailCursor = 0
	}
	if m.detailCursor >= m.feedCount() {
		m.detailCursor = m.feedCount() - 1
	}
	if m.width <= 0 || m.height <= 2 {
		return
	}
	effW := m.detailEffWidth(m.width)
	blocks := m.feedBlocks(effW, false)
	if len(blocks) == 0 {
		m.detailOffset = 0
		return
	}
	if m.detailCursor >= len(blocks) {
		m.detailCursor = len(blocks) - 1
	}
	avail := m.height - 2 - len(m.detailHeaderLines(effW))
	if avail < 1 {
		avail = 1
	}
	start := blocks[m.detailCursor].start
	end := start + len(blocks[m.detailCursor].lines)
	if start < m.detailOffset {
		m.detailOffset = start
	}
	if end > m.detailOffset+avail {
		m.detailOffset = end - avail
	}
	if m.detailOffset < 0 {
		m.detailOffset = 0
	}
}

// wrapText word-wraps s to width cells (spec §0.2).
func wrapText(s string, width int) []string { return wrapCells(s, width) }

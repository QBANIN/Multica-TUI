package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Detail is one issue with its comments and activity, as loaded by
// DetailFetchFunc. ActivityErr marks a missing activity endpoint.
type Detail struct {
	Issue       api.Issue
	Comments    []api.Comment
	Activity    []api.ActivityEntry
	ActivityErr bool
}

type detailLoadedMsg struct {
	detail Detail
	err    error
}

type commentPostedMsg struct {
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
	m.detailTab, m.detailCursor, m.detailOffset = 0, 0, 0
	m.posting, m.postErr = false, nil
	m.notice = ""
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

func (m Model) postCmd(body string) tea.Cmd {
	post, id := m.postComment, m.detailID
	return func() tea.Msg {
		if post == nil {
			return commentPostedMsg{err: fmt.Errorf("no post function")}
		}
		c, err := post(context.Background(), id, body)
		return commentPostedMsg{comment: c, err: err}
	}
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
	m.detailCursor = len(m.comments) - 1
	m.detailMode = detailBrowse
	m.postErr, m.notice = nil, ""
	m.composer.Blur()
	m.clampDetailCursor()
	return m, nil
}

func (m Model) handleDetailKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	if m.detailMode == detailDiscard {
		switch key {
		case "y":
			m.composer.SetValue("")
			m.detailMode = detailBrowse
			m.composer.Blur()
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
	if m.posting {
		return m, nil // Ctrl+S / Esc / Ctrl+C ignored while posting
	}
	if m.detailMode == detailComposer {
		switch {
		case matches(Keys.Send, key):
			if strings.TrimSpace(m.composer.Value()) == "" {
				m.notice = "Comment is empty."
				return m, nil
			}
			m.posting, m.notice, m.postErr = true, "", nil
			return m, m.postCmd(m.composer.Value())
		case matches(Keys.Close, key) || key == "ctrl+c":
			if strings.TrimSpace(m.composer.Value()) == "" {
				m.detailMode = detailBrowse
				m.composer.Blur()
			} else {
				m.detailMode = detailDiscard
			}
			return m, nil
		default:
			var cmd tea.Cmd
			m.composer, cmd = m.composer.Update(msg)
			return m, cmd
		}
	}
	// Browse mode. Shell navigation first; b/Esc return to the list.
	switch {
	case matches(Keys.Forward, key):
		return m.goForward()
	case matches(Keys.Next, key):
		return m.switchRelative(1)
	case matches(Keys.Prev, key):
		return m.switchRelative(-1)
	case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
		return m.switchByNumber(int(key[0] - '0'))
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
		m.composer.Focus()
		m.detailMode = detailComposer
		m.postErr, m.notice = nil, ""
	case matches(Keys.EditIssue, key):
		return m.openEdit()
	case matches(Keys.ToggleFeed, key):
		m.detailTab = 1 - m.detailTab
		m.detailCursor, m.detailOffset = 0, 0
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

func (m Model) feedCount() int {
	if m.detailTab == 1 {
		return len(m.activity)
	}
	return len(m.comments)
}

func composerHeight() int { return 3 }

func (m *Model) syncComposerSize() {
	w := m.width - 2
	if w < 10 {
		w = 10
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
			line = "Tab next field · ↑/↓ change · Enter/Ctrl+S save · Esc cancel"
		}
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
		return []string{m.spinner.View() + " Loading issue…"}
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
	header := m.editBarLines(width)
	if m.detailMode == detailEdit {
		header = append(header, m.detailHeaderLines(width)...)
	} else {
		header = m.detailHeaderLines(width)
	}
	if len(header) >= height {
		return header[:height]
	}
	feedHeight := height - len(header)
	lines := append([]string{}, header...)
	if m.detailTab == 1 && m.activityErr {
		return append(lines, "Activity unavailable.")
	}
	blocks := m.feedBlocks(width)
	if len(blocks) == 0 {
		if m.detailTab == 1 {
			return append(lines, "No activity yet.")
		}
		return append(lines, "No comments yet. Press c to write the first one.")
	}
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
	return lines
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
			lines = append(lines, seg)
		}
	default:
		line := "[" + iss.Status + "] " + ident
		if iss.Title != "" {
			line += "  " + iss.Title
		}
		for _, seg := range detailSecondarySegments(iss) {
			line += " · " + seg
		}
		lines = append(lines, truncateRunes(line, width))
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
	if iss.Priority != "" {
		segs = append(segs, iss.Priority)
	}
	if iss.AssigneeID != nil && *iss.AssigneeID != "" {
		segs = append(segs, *iss.AssigneeID)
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

func (m Model) feedBlocks(width int) []feedBlock {
	var blocks []feedBlock
	start := 0
	add := func(lines []string) {
		if len(lines) == 0 {
			return
		}
		blocks = append(blocks, feedBlock{start: start, lines: lines})
		start += len(lines)
	}
	if m.detailTab == 1 {
		for i, a := range m.activity {
			lines := []string{activityHead(a)}
			if txt := a.Text(); txt != "" {
				lines = append(lines, wrapText(txt, width)...)
			}
			add(m.markSelected(lines, width, i == m.detailCursor))
		}
		return blocks
	}
	for i, cm := range m.comments {
		lines := []string{commentHead(cm)}
		if cm.Body != "" {
			lines = append(lines, wrapText(cm.Body, width)...)
		}
		add(m.markSelected(lines, width, i == m.detailCursor))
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

func commentHead(cm api.Comment) string {
	date := cm.UpdatedAt
	if date == "" {
		date = cm.CreatedAt
	}
	head := cm.AuthorDisplay()
	if date != "" {
		if head != "" {
			head += " · "
		}
		head += formatUpdated(date)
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
	blocks := m.feedBlocks(m.width)
	if m.detailCursor >= len(blocks) {
		return
	}
	avail := m.height - 2 - len(m.detailHeaderLines(m.width))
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

// wrapText word-wraps s to width runes, preserving newlines and breaking
// words longer than width.
func wrapText(s string, width int) []string {
	if width <= 0 {
		width = 80
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			for len([]rune(word)) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				r := []rune(word)
				out = append(out, string(r[:width]))
				word = string(r[width:])
			}
			if line == "" {
				line = word
			} else if len([]rune(line))+1+len([]rune(word)) <= width {
				line += " " + word
			} else {
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

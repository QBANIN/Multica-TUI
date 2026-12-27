package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Inbox screen (PRIV-279): active notifications via GET /api/inbox,
// with read/unread toggle, archive and snooze (+1h) writes. Own state,
// separate from the workspace screens, so no wsMode switch grows.

type InboxListFunc func(ctx context.Context) ([]api.InboxItem, error)
type InboxReadFunc func(ctx context.Context, id string) error
type InboxUnreadFunc func(ctx context.Context, id string) error
type InboxArchiveFunc func(ctx context.Context, id string) error
type InboxSnoozeFunc func(ctx context.Context, id string, until time.Time) error
type InboxMarkAllFunc func(ctx context.Context) error

type inboxLoadedMsg struct {
	items []api.InboxItem
	err   error
}

type inboxActionMsg struct{ err error }

// WithInbox injects the inbox fetch/write funcs (run.go wires the API).
func (m Model) WithInbox(list InboxListFunc, read, unread, archive InboxReadFunc,
	snooze InboxSnoozeFunc, markAll InboxMarkAllFunc) Model {
	m.inboxListFn, m.inboxReadFn, m.inboxUnreadFn, m.inboxArchiveFn = list, read, unread, archive
	m.inboxSnoozeFn, m.inboxMarkAllFn = snooze, markAll
	return m
}

func (m Model) inboxListCmd() tea.Cmd {
	fn := m.inboxListFn
	return func() tea.Msg {
		if fn == nil {
			return inboxLoadedMsg{err: fmt.Errorf("no inbox function")}
		}
		items, err := fn(context.Background())
		return inboxLoadedMsg{items: items, err: err}
	}
}

func (m Model) inboxEnter() (Model, tea.Cmd) {
	m.currentScreen, m.view = ScreenInbox, viewList
	if m.inboxFetched {
		return m, nil
	}
	m.inboxLoading = true
	return m, m.inboxListCmd()
}

func (m Model) applyInboxLoaded(msg inboxLoadedMsg) (Model, tea.Cmd) {
	m.inboxLoading, m.inboxFetched = false, true
	if msg.err != nil {
		m.inboxErr = msg.err
		return m, m.apiErrorCmd("inbox", msg.err)
	}
	m.inboxItems = msg.items
	if m.inboxItems == nil {
		m.inboxItems = []api.InboxItem{}
	}
	m.inboxErr, m.notice = nil, ""
	m.inboxClamp()
	return m, nil
}

func (m Model) applyInboxAction(msg inboxActionMsg) (Model, tea.Cmd) {
	m.inboxBusy = false
	if msg.err != nil {
		m.notice = "Inbox: " + msg.err.Error()
		return m, nil
	}
	m.notice = ""
	m.inboxLoading = true
	return m, m.inboxListCmd() // re-fetch: server owns read/archived state
}

func (m Model) inboxAction(fn func() error) (Model, tea.Cmd) {
	if m.inboxBusy || m.inboxLoading {
		return m, nil
	}
	m.inboxBusy = true
	return m, func() tea.Msg { return inboxActionMsg{err: fn()} }
}

func (m Model) inboxCurrent() (api.InboxItem, bool) {
	if m.inboxCursor < 0 || m.inboxCursor >= len(m.inboxItems) {
		return api.InboxItem{}, false
	}
	return m.inboxItems[m.inboxCursor], true
}

func (m *Model) inboxMove(delta int) {
	if len(m.inboxItems) == 0 {
		return
	}
	m.inboxCursor += delta
	if m.inboxCursor < 0 {
		m.inboxCursor = 0
	}
	if m.inboxCursor >= len(m.inboxItems) {
		m.inboxCursor = len(m.inboxItems) - 1
	}
	m.notice = ""
	m.inboxEnsureVisible()
}

func (m *Model) inboxEnsureVisible() {
	page := m.inboxRowCapacity()
	if page <= 0 {
		return
	}
	if m.inboxCursor < m.inboxOffset {
		m.inboxOffset = m.inboxCursor
	}
	if m.inboxCursor >= m.inboxOffset+page {
		m.inboxOffset = m.inboxCursor - page + 1
	}
	if m.inboxOffset < 0 {
		m.inboxOffset = 0
	}
}

func (m Model) inboxRowCapacity() int {
	// Framed loom list: frame (2) + header (1) shrink the row window.
	cap := m.pageSize() - 3
	if m.bannerLine(m.width) != "" {
		cap--
	}
	if cap < 1 {
		return 1
	}
	return cap
}

func (m *Model) inboxClamp() {
	n := len(m.inboxItems)
	if n == 0 {
		m.inboxCursor, m.inboxOffset = 0, 0
		return
	}
	if m.inboxCursor >= n {
		m.inboxCursor = n - 1
	}
	if m.inboxCursor < 0 {
		m.inboxCursor = 0
	}
	m.inboxEnsureVisible()
}

func (m Model) handleInboxKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch {
	case matches(Keys.Quit, key), key == "ctrl+c":
		return m, tea.Quit
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
		return m, nil
	case matches(Keys.Close, key), matches(Keys.Back, key):
		return m.goBack()
	case matches(Keys.OpenConfig, key):
		return m.openConfig()
	case key == "ctrl+w":
		m.wsCursor2 = 0
		m.pushOverlay(overlayWorkspace)
		return m, nil
	case key == "ctrl+right" || key == "ctrl+left":
		return m.handleKey(msg)
	case m.railVisible() && matches(Keys.Up, key):
		return m.switchRail(-1)
	case m.railVisible() && matches(Keys.Down, key):
		return m.switchRail(1)
	case key == "ctrl+right" || key == "ctrl+left":
		return m.handleKey(msg)
	case m.railVisible() && matches(Keys.Up, key):
		return m.switchRail(-1)
	case m.railVisible() && matches(Keys.Down, key):
		return m.switchRail(1)
	case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
		return m.switchByNumber(int(key[0] - '0'))
	case key == "tab" || key == "shift+tab":
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		return m.switchRelative(dir)
	case matches(Keys.Next, key):
		return m.switchRelative(1)
	case matches(Keys.Prev, key):
		return m.switchRelative(-1)
	case matches(Keys.Up, key):
		m.inboxMove(-1)
	case matches(Keys.Down, key):
		m.inboxMove(1)
	case matches(Keys.PageUp, key):
		m.inboxMove(-m.pageSize())
	case matches(Keys.PageDown, key):
		m.inboxMove(m.pageSize())
	case matches(Keys.Top, key):
		m.inboxCursor, m.notice = 0, ""
		m.inboxEnsureVisible()
	case matches(Keys.Bottom, key):
		if len(m.inboxItems) > 0 {
			m.inboxCursor, m.notice = len(m.inboxItems)-1, ""
			m.inboxEnsureVisible()
		}
	case matches(Keys.Refresh, key):
		if m.inboxLoading || m.inboxBusy {
			return m, nil
		}
		m.inboxLoading, m.notice = true, ""
		return m, m.inboxListCmd()
	case key == "x" || key == "enter" || key == " ":
		// Toggle read/unread on the selected item.
		it, ok := m.inboxCurrent()
		if !ok {
			return m, nil
		}
		if it.Read {
			fn := m.inboxUnreadFn
			if fn == nil {
				m.notice = "No inbox unread function"
				return m, nil
			}
			return m.inboxAction(func() error { return fn(context.Background(), it.ID) })
		}
		fn := m.inboxReadFn
		if fn == nil {
			m.notice = "No inbox read function"
			return m, nil
		}
		return m.inboxAction(func() error { return fn(context.Background(), it.ID) })
	case key == "a":
		it, ok := m.inboxCurrent()
		if !ok {
			return m, nil
		}
		if m.inboxArchiveFn == nil {
			m.notice = "No inbox archive function"
			return m, nil
		}
		fn := m.inboxArchiveFn
		return m.inboxAction(func() error { return fn(context.Background(), it.ID) })
	case key == "s":
		it, ok := m.inboxCurrent()
		if !ok {
			return m, nil
		}
		if m.inboxSnoozeFn == nil {
			m.notice = "No inbox snooze function"
			return m, nil
		}
		fn := m.inboxSnoozeFn
		until := m.now().Add(time.Hour)
		return m.inboxAction(func() error { return fn(context.Background(), it.ID, until) })
	case key == "M":
		if m.inboxMarkAllFn == nil {
			m.notice = "No inbox mark-all function"
			return m, nil
		}
		fn := m.inboxMarkAllFn
		return m.inboxAction(func() error { return fn(context.Background()) })
	}
	return m, nil
}

func inboxUnreadCount(items []api.InboxItem) int {
	n := 0
	for _, it := range items {
		if it.Unread() {
			n++
		}
	}
	return n
}

func (m Model) inboxRows(width int) []loomRow {
	var rows []loomRow
	for _, it := range m.inboxItems {
		glyph := "○"
		if it.Unread() {
			glyph = "●"
		}
		cells := []loomCell{
			{text: glyph, role: "info"},
			{text: inboxTypeLabel(it.Type), role: "dim", badge: true},
			{text: it.DisplayTitle(), role: "fg", fill: true},
		}
		if width >= 68 {
			if ref := it.IssueRef(); ref != "" {
				cells = append(cells, loomCell{text: ref, role: "dim"})
			}
			if it.IssueStatus != nil && *it.IssueStatus != "" {
				cells = append(cells, loomCell{text: *it.IssueStatus, role: "dim", badge: true})
			}
		}
		if width >= 116 && it.CreatedAt != "" {
			cells = append(cells, loomCell{text: formatUpdated(it.CreatedAt), role: "mute"})
		}
		rows = append(rows, loomRow{cells: cells})
	}
	return rows
}

func inboxTypeLabel(t string) string {
	if t == "" {
		return "inbox"
	}
	return strings.ReplaceAll(t, "_", " ")
}

func (m Model) inboxBodyLines(width, height int) string {
	switch {
	case m.inboxLoading && !m.inboxFetched:
		if m.dumb {
			return "Loading…"
		}
		return m.loadingText("Loading inbox…")
	case m.inboxErr != nil && len(m.inboxItems) == 0:
		return "No inbox items — press r to retry."
	case len(m.inboxItems) == 0:
		return "Inbox is empty."
	}
	header := fmt.Sprintf("INBOX · %d", len(m.inboxItems))
	if n := inboxUnreadCount(m.inboxItems); n > 0 {
		header += fmt.Sprintf(" · %d unread", n)
	}
	rows := m.inboxRows(width)
	if height <= 1 {
		return header
	}
	return header + "\n" + loomRowsBody(rows, m.inboxCursor, m.inboxOffset, width, height-1, func() string {
		return joinLines(m.inboxPlainLines(width, height-1))
	})
}

func (m Model) inboxPlainLines(width, height int) []string {
	end := min(m.inboxOffset+height, len(m.inboxItems))
	if m.inboxOffset < 0 || m.inboxOffset >= len(m.inboxItems) {
		m.inboxOffset, end = 0, min(height, len(m.inboxItems))
	}
	var lines []string
	for i := m.inboxOffset; i < end; i++ {
		it := m.inboxItems[i]
		glyph := "○"
		if it.Unread() {
			glyph = "●"
		}
		prefix := "  "
		if i == m.inboxCursor {
			prefix = "> "
		}
		line := prefix + glyph + " " + inboxTypeLabel(it.Type) + " " + it.DisplayTitle()
		if width >= 68 {
			if ref := it.IssueRef(); ref != "" {
				line += " · " + ref
			}
		}
		lines = append(lines, truncateRunes(line, width))
	}
	return lines
}

func inboxFooter(width int) string {
	if width < 40 {
		return "? help · q quit"
	}
	return "↑/↓ j/k move · x read/unread · a archive · s snooze 1h · M mark all read · r refresh · ? help · q quit"
}

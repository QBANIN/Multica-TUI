package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Global actions + search (PRIV-223, matrix rows 21–22): upstream
// global-actions.tsx (New issue / Search from every screen) and
// packages/views/search (issues/projects/docs via searchIssues /
// searchProjects / searchDocs). One Ctrl+N menu, one Ctrl+K search
// overlay; both work from any list screen.

type SearchFunc func(ctx context.Context, q string) ([]api.SearchIssueResult, []api.SearchProjectResult, []api.SearchDocResult, error)

type globalSearchMsg struct {
	seq      int
	issues   []api.SearchIssueResult
	projects []api.SearchProjectResult
	docs     []api.SearchDocResult
	err      error
}

var globalActions = []string{"New issue", "New project", "Search… (Ctrl+K)"}

func (m Model) WithGlobalSearch(f SearchFunc) Model { m.globalSearchFn = f; return m }

// Global keys (Ctrl+K/Ctrl+N) trigger from any view: the Update
// intercept runs before every view-specific handler, and Ctrl+K/Ctrl+N
// are free in every form/composer.

func (m Model) openGlobalSearch() (Model, tea.Cmd) {
	m.gsQuery, m.gsCursor, m.gsErr, m.gsLoading = "", 0, nil, false
	m.gsSeq++ // invalidate any in-flight search
	m.gsIssues, m.gsProjects, m.gsDocs = nil, nil, nil
	m.pushOverlay(overlayGlobalSearch)
	return m, nil
}

func (m Model) globalSearchCmd() tea.Cmd {
	seq, q, fn := m.gsSeq, strings.TrimSpace(m.gsQuery), m.globalSearchFn
	if q == "" || fn == nil {
		return nil
	}
	return func() tea.Msg {
		i, p, d, err := fn(context.Background(), q)
		return globalSearchMsg{seq: seq, issues: i, projects: p, docs: d, err: err}
	}
}

func (m Model) applyGlobalSearch(msg globalSearchMsg) (Model, tea.Cmd) {
	if msg.seq != m.gsSeq || m.overlay != overlayGlobalSearch {
		return m, nil // stale or closed
	}
	m.gsLoading, m.gsErr = false, msg.err
	m.gsIssues, m.gsProjects, m.gsDocs = msg.issues, msg.projects, msg.docs
	m.gsCursor = 0
	return m, nil
}

func (m Model) globalRows() []string {
	var rows []string
	for _, r := range m.gsIssues {
		rows = append(rows, fmt.Sprintf("issue  %s %s", displayIdent(r.Issue), r.Title))
	}
	for _, r := range m.gsProjects {
		rows = append(rows, fmt.Sprintf("project  %s", r.Title))
	}
	for _, r := range m.gsDocs {
		rows = append(rows, fmt.Sprintf("doc  %s", r.Title))
	}
	return rows
}

func (m Model) globalKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch m.overlay {
	case overlayGlobalActions:
		switch {
		case matches(Keys.Close, key), key == "ctrl+c", key == "q":
			m.popOverlay()
		case matches(Keys.Up, key):
			if m.gaCursor > 0 {
				m.gaCursor--
			}
		case matches(Keys.Down, key):
			if m.gaCursor < len(globalActions)-1 {
				m.gaCursor++
			}
		case matches(Keys.Enter, key):
			m.popOverlay()
			switch m.gaCursor {
			case 0:
				return m.openPlan()
			case 1:
				m2, cmd := m.gotoScreen(ScreenProjects)
				return m2.projFormCmd(false, api.Project{}), cmd
			default:
				return m.openGlobalSearch()
			}
		}
		return m, nil
	case overlayGlobalSearch:
		switch {
		case matches(Keys.Close, key), key == "ctrl+c":
			m.popOverlay()
		case matches(Keys.Enter, key):
			return m.globalSearchEnter()
		case key == "up": // arrows only: j/k are typed into the query
			if m.gsCursor > 0 {
				m.gsCursor--
			}
		case key == "down":
			if m.gsCursor < len(m.globalRows())-1 {
				m.gsCursor++
			}
		case key == "ctrl+u":
			if m.gsQuery != "" {
				m.gsQuery, m.gsCursor, m.gsSeq, m.gsLoading = "", 0, m.gsSeq+1, false
				m.gsIssues, m.gsProjects, m.gsDocs = nil, nil, nil
			}
		case key == "backspace":
			if r := []rune(m.gsQuery); len(r) > 0 {
				m.gsQuery, m.gsCursor, m.gsSeq = string(r[:len(r)-1]), 0, m.gsSeq+1
				m.gsLoading = m.gsQuery != ""
				return m, m.globalSearchCmd()
			}
		case msg.Paste || len(msg.Runes) > 0 && []rune(key)[0] >= ' ':
			m.gsQuery, m.gsCursor, m.gsSeq = m.gsQuery+string(msg.Runes), 0, m.gsSeq+1
			m.gsLoading = m.gsQuery != ""
			return m, m.globalSearchCmd()
		}
		return m, nil
	}
	return m, nil
}

func (m Model) globalSearchEnter() (Model, tea.Cmd) {
	rows := m.globalRows()
	if m.gsCursor >= len(rows) {
		return m, nil
	}
	if m.gsCursor < len(m.gsIssues) {
		m.popOverlay()
		return m.openDetail(m.gsIssues[m.gsCursor].Issue)
	}
	if m.gsCursor < len(m.gsIssues)+len(m.gsProjects) {
		p := m.gsProjects[m.gsCursor-len(m.gsIssues)]
		m.popOverlay()
		m2, _ := m.gotoScreen(ScreenProjects)
		return m2.projOpen(p.ID)
	}
	// Docs have no screen yet (PRIV-229): keep the hit visible as a notice.
	d := m.gsDocs[m.gsCursor-len(m.gsIssues)-len(m.gsProjects)]
	m.popOverlay()
	m.notice = fmt.Sprintf("Doc %q (%s) — docs screen in PRIV-229", d.Title, d.ID)
	return m, nil
}

func (m Model) globalActionsLines() []string {
	lines := []string{"Global actions", ""}
	for i, a := range globalActions {
		mark := "  "
		if i == m.gaCursor {
			mark = "> "
		}
		lines = append(lines, mark+a)
	}
	lines = append(lines, "", "↑/↓ move · Enter select · Esc close")
	return lines
}

func (m Model) globalSearchLines(width int) []string {
	lines := []string{truncateRunes("/ "+m.gsQuery+cursorIcon(), width)}
	if strings.TrimSpace(m.gsQuery) == "" {
		return append(lines, "Type to search issues, projects and docs (Enter opens, Esc closes).")
	}
	if m.gsLoading {
		lines = append(lines, "Searching…")
	}
	if m.gsErr != nil {
		lines = append(lines, "Search error: "+m.gsErr.Error())
	}
	rows := m.globalRows()
	if len(rows) == 0 && !m.gsLoading && m.gsErr == nil {
		lines = append(lines, fmt.Sprintf("No results for %q.", m.gsQuery))
		return lines
	}
	for i, r := range rows {
		mark := "  "
		if i == m.gsCursor {
			mark = "> "
		}
		lines = append(lines, mark+truncateRunes(r, width))
	}
	return lines
}

// Package tui is the Bubble Tea shell for multicatui: header, footer,
// screens registry, and the M3 issue list screen. All data comes from the
// API through an injected fetch function; no server logic lives here.
package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Statuses are the canonical API status values, in filter order.
var Statuses = []string{
	"todo", "in_progress", "in_review", "done", "blocked", "backlog", "cancelled",
}

// FetchFunc loads one page of issues. Injected so tests use a fake API.
type FetchFunc func(ctx context.Context) ([]api.Issue, error)

// DetailFetchFunc loads one issue with its comments and activity.
// ActivityErr is non-fatal: a missing activity endpoint renders as
// "Activity unavailable." while comments keep working.
type DetailFetchFunc func(ctx context.Context, issueID string) (Detail, error)

// PostCommentFunc posts a comment and returns the created one.
// PostCommentFunc posts a comment and returns the created one.
type PostCommentFunc func(ctx context.Context, issueID, body string) (api.Comment, error)

// CreateIssueFunc creates an issue (M5 write path).
type CreateIssueFunc func(ctx context.Context, req api.CreateIssueRequest) (api.Issue, error)

// UpdateIssueFunc updates status/priority/assignee (M5 write path).
type UpdateIssueFunc func(ctx context.Context, id, status, priority string, assigneeID *string, assigneeType string) (api.Issue, error)

// AssigneesFunc loads selectable assignees (members + agents).
type AssigneesFunc func(ctx context.Context) ([]api.Assignee, error)

type viewKind int

const (
	viewList viewKind = iota
	viewDetail
	viewCreate
)

type detailMode int

const (
	detailBrowse detailMode = iota
	detailComposer
	detailDiscard
	detailEdit
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayHelp
	overlayFilter
)

type issuesLoadedMsg struct {
	issues []api.Issue
	err    error
}

// Model is the Bubble Tea app shell. The current screen is always the
// issue list in M3; later milestones register more screens.
type Model struct {
	fetch FetchFunc
	host  string
	st    styles
	dumb  bool

	width  int
	height int

	spinner spinner.Model

	loading    bool // first fetch only
	refreshing bool
	fetched    bool
	issues     []api.Issue
	err        error

	filter        string // "" means All
	cursor        int
	offset        int // first rendered row (viewport)
	filterCursor  int
	overlay       overlayKind
	notice        string
	currentScreen ScreenID

	detailFetch DetailFetchFunc
	postComment PostCommentFunc
	view        viewKind

	detailID         string
	detailIssue      api.Issue
	comments         []api.Comment
	activity         []api.ActivityEntry
	activityErr      bool
	detailErr        error
	detailLoading    bool
	detailRefreshing bool
	detailFetched    bool
	detailTab        int // 0 comments, 1 activity
	detailCursor     int
	detailOffset     int // first rendered feed line (viewport)
	detailMode       detailMode
	composer         textarea.Model
	posting          bool
	postErr          error
	detailRefreshErr error

	createIssue     CreateIssueFunc
	updateIssue     UpdateIssueFunc
	assigneesFn     AssigneesFunc
	assignees       []api.Assignee
	assigneeErr     error
	selectCreatedID string

	// Create form (write.go).
	formTitle      textinput.Model
	formDesc       textarea.Model
	formFocus      int // 0 title, 1 desc, 2 status, 3 assignee, 4 priority
	formStatus     int
	formAssignee   int
	formPriority   int
	formSubmitting bool
	formErr        error
	formDiscard    bool
	// Detail edit bar (write.go): 0 status, 1 priority, 2 assignee.
	editFocus    int
	editStatus   int
	editPriority int
	editAssignee int
	editSaving   bool
	editErr      error
}

// NewModel builds a model using the process environment for color/TERM.
func NewModel(fetch FetchFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModel(fetch, host, st, dumb)
}

// NewModelWithDetail is NewModel plus injected detail/post functions.
func NewModelWithDetail(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModelWithDetail(fetch, detail, post, host, st, dumb)
}

func newModel(fetch FetchFunc, host string, st styles, dumb bool) Model {
	return newModelWithDetail(fetch, nil, nil, host, st, dumb)
}

func newModelWithDetail(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, host string, st styles, dumb bool) Model {
	return newModelWithWrite(fetch, detail, post, nil, nil, nil, host, st, dumb)
}

func newModelWithWrite(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, update UpdateIssueFunc, assignees AssigneesFunc, host string, st styles, dumb bool) Model {
	ta := textarea.New()
	ta.Placeholder = "Write a comment…"
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	ti := textinput.New()
	ti.Placeholder = "Title"
	ti.Prompt = "" // label is rendered by createBodyLines
	ti.CharLimit = 0
	fd := textarea.New()
	fd.Placeholder = "Description (optional)"
	fd.SetHeight(3)
	fd.ShowLineNumbers = false
	return Model{
		fetch:         fetch,
		detailFetch:   detail,
		postComment:   post,
		createIssue:   create,
		updateIssue:   update,
		assigneesFn:   assignees,
		host:          host,
		st:            st,
		dumb:          dumb,
		spinner:       spinner.New(),
		loading:       true,
		currentScreen: ScreenIssues,
		composer:      ta,
		formTitle:     ti,
		formDesc:      fd,
	}
}

// NewModelWithWrite is NewModelWithDetail plus the M5 write functions.
func NewModelWithWrite(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, update UpdateIssueFunc, assignees AssigneesFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModelWithWrite(fetch, detail, post, create, update, assignees, host, st, dumb)
}

func (m Model) Init() tea.Cmd {
	if m.dumb {
		return m.fetchCmd()
	}
	return tea.Batch(m.fetchCmd(), spinner.Tick)
}

func (m Model) fetchCmd() tea.Cmd {
	if m.fetch == nil {
		return nil
	}
	fetch := m.fetch
	return func() tea.Msg {
		issues, err := fetch(context.Background())
		return issuesLoadedMsg{issues: issues, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.syncComposerSize()
		m.syncFormSize()
		if m.view == viewDetail {
			m.clampDetailCursor()
		} else if m.view == viewList {
			m.clampCursor()
		}
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case issuesLoadedMsg:
		m.loading, m.refreshing, m.fetched = false, false, true
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.issues = msg.issues
		if m.issues == nil {
			m.issues = []api.Issue{}
		}
		m.err = nil
		m.cursor, m.offset = 0, 0
		if m.selectCreatedID != "" {
			m.filter = "" // cursor is an index into the unfiltered list
			for i, iss := range m.issues {
				if iss.ID == m.selectCreatedID {
					m.cursor = i
					m.ensureVisible()
					break
				}
			}
			m.selectCreatedID = ""
		}
		return m, nil
	case detailLoadedMsg:
		return m.applyDetailLoaded(msg)
	case commentPostedMsg:
		return m.applyCommentPosted(msg)
	case assigneesLoadedMsg:
		return m.applyAssigneesLoaded(msg)
	case issueCreatedMsg:
		return m.applyIssueCreated(msg)
	case issueUpdatedMsg:
		return m.applyIssueUpdated(msg)
	case tea.KeyMsg:
		if m.view == viewCreate {
			return m.handleCreateKey(msg)
		}
		if m.view == viewDetail {
			return m.handleDetailKey(msg)
		}
		return m.handleKey(msg)
	case tea.MouseMsg:
		m.handleMouse(msg)
		return m, nil
	default:
		return m, nil
	}
}

func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if matches(Keys.Quit, key) && key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	switch {
	case matches(Keys.Quit, key):
		return m, tea.Quit
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Filter, key):
		m.overlay = overlayFilter
		m.filterCursor = filterOptionIndex(m.filter)
	case matches(Keys.NewIssue, key):
		return m.openCreate()
	case matches(Keys.Refresh, key):
		if m.loading || m.refreshing {
			return m, nil
		}
		m.refreshing, m.notice = true, ""
		return m, m.fetchCmd()
	case matches(Keys.Enter, key):
		if filtered := m.filtered(); len(filtered) > 0 {
			return m.openDetail(filtered[m.cursor])
		}
	case matches(Keys.Up, key):
		m.move(-1)
	case matches(Keys.Down, key):
		m.move(1)
	case matches(Keys.Top, key):
		m.cursor, m.notice = 0, ""
		m.ensureVisible()
	case matches(Keys.Bottom, key):
		if filtered := m.filtered(); len(filtered) > 0 {
			m.cursor, m.notice = len(filtered)-1, ""
			m.ensureVisible()
		}
	case matches(Keys.PageUp, key):
		m.move(-m.pageSize())
	case matches(Keys.PageDown, key):
		m.move(m.pageSize())
	default:
		return m, nil
	}
	return m, nil
}

func (m *Model) move(delta int) {
	filtered := m.filtered()
	if len(filtered) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(filtered) {
		m.cursor = len(filtered) - 1
	}
	m.notice = ""
	m.ensureVisible()
}

func (m Model) handleOverlayKey(key string) (Model, tea.Cmd) {
	switch m.overlay {
	case overlayHelp:
		if matches(Keys.Close, key) || matches(Keys.Help, key) || key == "q" {
			m.overlay = overlayNone
		}
	case overlayFilter:
		switch {
		case matches(Keys.Close, key):
			m.overlay = overlayNone
		case matches(Keys.Enter, key):
			opts := filterOptions()
			if m.filterCursor >= 0 && m.filterCursor < len(opts) {
				m.filter = opts[m.filterCursor].value
			}
			m.overlay, m.cursor, m.offset = overlayNone, 0, 0
		case matches(Keys.Up, key):
			if m.filterCursor > 0 {
				m.filterCursor--
			}
		case matches(Keys.Down, key):
			if m.filterCursor < len(filterOptions())-1 {
				m.filterCursor++
			}
		case matches(Keys.Top, key):
			m.filterCursor = 0
		case matches(Keys.Bottom, key):
			m.filterCursor = len(filterOptions()) - 1
		case matches(Keys.PageUp, key):
			m.filterCursor -= m.pageSize()
			if m.filterCursor < 0 {
				m.filterCursor = 0
			}
		case matches(Keys.PageDown, key):
			m.filterCursor += m.pageSize()
			if max := len(filterOptions()) - 1; m.filterCursor > max {
				m.filterCursor = max
			}
		}
	}
	return m, nil
}

func (m *Model) handleMouse(msg tea.MouseMsg) {
	if m.overlay != overlayNone {
		return
	}
	switch {
	case msg.Button == tea.MouseButtonWheelUp:
		m.move(-1)
	case msg.Button == tea.MouseButtonWheelDown:
		m.move(1)
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
		if idx := m.offset + msg.Y - 1; idx >= 0 && idx < len(m.filtered()) {
			m.cursor, m.notice = idx, ""
			m.ensureVisible()
		}
	}
}

// filtered returns issues matching the current status filter.
func (m Model) filtered() []api.Issue {
	if m.filter == "" {
		return m.issues
	}
	out := make([]api.Issue, 0, len(m.issues))
	for _, iss := range m.issues {
		if iss.Status == m.filter {
			out = append(out, iss)
		}
	}
	return out
}

func (m *Model) clampCursor() {
	if max := len(m.filtered()) - 1; max < 0 {
		m.cursor, m.offset = 0, 0
		return
	} else if m.cursor > max {
		m.cursor = max
	}
	m.ensureVisible()
}

// pageSize is the viewport height used for PgUp/PgDn.
func (m Model) pageSize() int {
	if m.height > 2 {
		return m.height - 2
	}
	return 1
}

func (m *Model) ensureVisible() {
	page := m.pageSize()
	if page <= 0 {
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// filterOption is one entry in the filter overlay.
type filterOption struct {
	label string
	value string // "" means All
}

func filterOptions() []filterOption {
	opts := []filterOption{{label: "All", value: ""}}
	for _, s := range Statuses {
		opts = append(opts, filterOption{label: s, value: s})
	}
	return opts
}

func filterOptionIndex(filter string) int {
	for i, opt := range filterOptions() {
		if opt.value == filter {
			return i
		}
	}
	return 0
}

func (m Model) statusText() string {
	switch {
	case m.loading && !m.fetched:
		return "loading"
	case m.fetched && m.err == nil:
		return "online"
	default:
		return "offline"
	}
}

func (m Model) View() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	header := m.renderHeader(width)
	footer := m.renderFooter(width)
	if height <= 2 {
		return header + "\n" + footer
	}
	bodyHeight := height - 2
	banner := m.bannerLine(width)
	if banner != "" {
		bodyHeight--
	}
	body := m.renderBody(width, bodyHeight)
	if m.view == viewDetail && (m.detailMode == detailComposer || m.detailMode == detailDiscard) && height > 5 {
		composer := m.composer.View()
		if body != "" {
			body = joinLines(m.detailBodyLines(width, bodyHeight-composerHeight()))
		}
		if banner != "" {
			return header + "\n" + banner + "\n" + body + "\n" + composer + "\n" + footer
		}
		return header + "\n" + body + "\n" + composer + "\n" + footer
	}
	if body == "" && banner == "" {
		return header + "\n" + footer
	}
	parts := []string{header}
	if banner != "" {
		parts = append(parts, banner)
	}
	if body != "" {
		parts = append(parts, body)
	}
	if m.view == viewCreate && m.formErr != nil {
		parts = append(parts, "! "+m.formErr.Error())
	}
	parts = append(parts, footer)
	return joinLines(parts)
}

func (m Model) bannerLine(width int) string {
	var err error
	hasData, updated := false, ""
	switch m.view {
	case viewDetail:
		if m.detailErr != nil {
			err = m.detailErr
		} else if m.detailFetched {
			err, hasData = m.detailRefreshErr, true
			if m.detailIssue.UpdatedAt != "" {
				updated = formatUpdated(m.detailIssue.UpdatedAt)
			}
		}
	case viewCreate:
		err, hasData = m.assigneeErr, len(m.assignees) > 0
	default:
		if m.fetched && len(m.issues) > 0 {
			err, hasData = m.err, true
			if m.issues[0].UpdatedAt != "" {
				updated = formatUpdated(m.issues[0].UpdatedAt)
			}
		} else {
			err = m.err
		}
	}
	if s := bannerText(err, hasData, updated); s != "" {
		return truncateRunes(s, width)
	}
	return ""
}

func (m Model) renderHeader(width int) string {
	if m.view == viewCreate {
		return m.st.header.Render(truncateRunes("multicatui — New issue", width))
	}
	if m.view == viewDetail {
		ident := m.detailIssue.Identifier
		if ident == "" {
			ident = m.detailIssue.ID
		}
		if width < 40 {
			return m.st.header.Render(truncateRunes("multicatui — Issue "+ident, width))
		}
		if m.host != "" {
			return m.st.header.Render(truncateRunes(fmt.Sprintf("multicatui — Issue %s · host: %s · status: %s", ident, m.host, m.statusText()), width))
		}
		return m.st.header.Render(truncateRunes(fmt.Sprintf("multicatui — Issue %s · status: %s", ident, m.statusText()), width))
	}
	var line string
	if width < 40 {
		line = "multicatui — Issues"
	} else if m.host != "" {
		line = fmt.Sprintf("multicatui — Issues · host: %s · status: %s", m.host, m.statusText())
	} else {
		line = fmt.Sprintf("multicatui — Issues · status: %s", m.statusText())
	}
	return m.st.header.Render(truncateRunes(line, width))
}

func (m Model) renderFooter(width int) string {
	var line string
	if m.view == viewCreate {
		line = m.createFooter(width)
	} else if m.view == viewDetail {
		line = m.detailFooter(width)
	} else {
		switch {
		case width < 40 && m.overlay == overlayNone:
			line = "? help · q quit"
		case m.overlay == overlayHelp:
			line = "Esc / ? / q close"
		case m.overlay == overlayFilter:
			line = "↑/↓ move · Enter apply · Esc cancel"
		case m.refreshing:
			line = "Refreshing… · " + footerText()
		case m.notice != "":
			line = m.notice
		default:
			line = footerText()
		}
	}
	if m.view == viewList && m.overlay == overlayNone && m.filter != "" {
		line += fmt.Sprintf(" · Filter: %s · %d issues", m.filter, len(m.filtered()))
	}
	if m.view == viewList && m.overlay == overlayNone && len(m.issues) >= api.DefaultIssueLimit {
		line += fmt.Sprintf(" · Showing first %d issues", api.DefaultIssueLimit)
	}
	return m.st.footer.Render(truncateRunes(line, width))
}

func (m Model) renderBody(width, height int) string {
	var lines []string
	switch {
	case m.view == viewCreate:
		lines = m.createBodyLines(width, height)
	case m.view == viewDetail && m.overlay == overlayHelp:
		lines = m.helpLines()
	case m.view == viewDetail:
		lines = m.detailBodyLines(width, height)
	case m.overlay == overlayHelp:
		lines = m.helpLines()
	case m.overlay == overlayFilter:
		lines = m.filterOverlayLines()
	default:
		lines = m.listBodyLines(width, height)
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return joinLines(lines)
}

func (m Model) filterOverlayLines() []string {
	lines := []string{"Filter by status", ""}
	for i, opt := range filterOptions() {
		line := "  " + opt.label
		if opt.value == m.filter {
			line += " (current)"
		}
		if i == m.filterCursor {
			line = "> " + opt.label
			if opt.value == m.filter {
				line += " (current)"
			}
			lines = append(lines, m.st.selected.Render(line))
		} else {
			lines = append(lines, line)
		}
	}
	return lines
}

func (m Model) listBodyLines(width, height int) []string {
	if m.loading && !m.fetched {
		if m.dumb {
			return []string{"Loading…"}
		}
		return []string{m.spinner.View() + " Loading issues…"}
	}
	if m.err != nil && len(m.issues) == 0 {
		return []string{"No issues yet — press r to retry."}
	}
	if len(m.issues) == 0 {
		return []string{
			"No issues yet. Press n to create one.",
		}
	}
	filtered := m.filtered()
	if len(filtered) == 0 {
		return []string{
			fmt.Sprintf("No issues match filter: %s.", m.filter),
			"Press f to change filter.",
		}
	}
	offset := m.offset
	if offset < 0 || offset > len(filtered) {
		offset = 0
	}
	end := offset + height
	if end > len(filtered) {
		end = len(filtered)
	}
	lines := make([]string, 0, end-offset)
	for i := offset; i < end; i++ {
		lines = append(lines, m.renderRow(filtered[i], i == m.cursor, width))
	}
	return lines
}

func (m Model) renderRow(iss api.Issue, selected bool, width int) string {
	ident := iss.Identifier
	if ident == "" {
		ident = iss.ID
	}
	var line string
	switch {
	case width < 40:
		line = ident
		if iss.Title != "" {
			line += " " + iss.Title
		}
	case width < 80:
		line = "[" + iss.Status + "] " + ident
		if iss.Title != "" {
			line += " " + iss.Title
		}
	default:
		line = "[" + iss.Status + "] " + ident
		if iss.Title != "" {
			line += "  " + iss.Title
		}
		for _, seg := range secondarySegments(iss) {
			line += " · " + seg
		}
	}
	prefix := "  "
	if selected {
		prefix = "> "
	}
	line = truncateRunes(prefix+line, width)
	if selected {
		return m.st.selected.Render(line)
	}
	return line
}

func secondarySegments(iss api.Issue) []string {
	var segs []string
	if iss.AssigneeID != nil && *iss.AssigneeID != "" {
		segs = append(segs, *iss.AssigneeID)
	}
	if iss.Priority != "" {
		segs = append(segs, iss.Priority)
	}
	if iss.UpdatedAt != "" {
		segs = append(segs, formatUpdated(iss.UpdatedAt))
	}
	return segs
}

func formatUpdated(raw string) string {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Format("2006-01-02")
	}
	return raw
}

// truncateRunes cuts s to at most width runes, adding … when cut.
func truncateRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return string(r[:width-1]) + "…"
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}

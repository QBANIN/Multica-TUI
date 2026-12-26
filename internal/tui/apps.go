package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Apps screen (PRIV-231, matrix row #82): Composio integrations —
// catalog list with connection state, details, connect (team/personal
// via the hosted Connect Link), disconnect (team, admin), team request
// and withdraw/decline. Reuses the workspace list machinery.

type AppsOverviewFunc func(ctx context.Context) (api.AppsOverview, error)
type AppCatalogFunc func(ctx context.Context, viewAll bool) ([]api.AppCatalogEntry, error)
type ConnectAppFunc func(ctx context.Context, slug string) (string, error)
type DisconnectAppFunc func(ctx context.Context, id string) error
type RequestTeamAppFunc func(ctx context.Context, slug, agentID string) error
type DismissTeamAppFunc func(ctx context.Context, slug string) error

func (m Model) WithApps(overview AppsOverviewFunc, catalog AppCatalogFunc, connectTeam, connectPersonal ConnectAppFunc, disconnect DisconnectAppFunc, request RequestTeamAppFunc, dismiss DismissTeamAppFunc) Model {
	m.appOverviewFn, m.appCatalogFn = overview, catalog
	m.appConnectTeamFn, m.appConnectPersonalFn = connectTeam, connectPersonal
	m.appDisconnectFn, m.appRequestFn, m.appDismissFn = disconnect, request, dismiss
	return m
}

const (
	wsAppDetail wsMode = 104 + iota
	wsAppConfirm
)

type appActionMsg struct {
	err     error
	notice  string
	openURL string // hosted Connect Link to open in the browser
}

func (m Model) appListCmd() tea.Cmd {
	overview, catalog := m.appOverviewFn, m.appCatalogFn
	return func() tea.Msg {
		msg := wsLoadedMsg{screen: ScreenApps}
		if overview == nil {
			msg.err = fmt.Errorf("no apps function")
			return msg
		}
		msg.apps, msg.err = overview(context.Background())
		if msg.err != nil {
			return msg
		}
		if catalog != nil {
			msg.catalog, msg.err = catalog(context.Background(), msg.apps.CanManage)
		}
		return msg
	}
}

func (m Model) appRows() []api.AppCatalogEntry {
	seen := map[string]bool{}
	var rows []api.AppCatalogEntry
	for _, e := range m.wsAppCatalog {
		seen[e.Slug] = true
		rows = append(rows, e)
	}
	// Connections for apps the catalog no longer lists still get a row.
	for _, slug := range m.wsApps.ConnectionSlugs() {
		if !seen[slug] {
			rows = append(rows, api.AppCatalogEntry{Slug: slug, Name: slug, Allowed: true})
		}
	}
	return rows
}

func (m Model) wsFilteredApps() []api.AppCatalogEntry {
	var out []api.AppCatalogEntry
	for _, e := range m.appRows() {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(e.Name+" "+e.Slug), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (m Model) appState(slug string) string {
	var states []string
	for _, c := range m.wsApps.Team {
		if c.ToolkitSlug == slug && c.Status == "active" {
			states = append(states, "team connected")
		}
	}
	for _, c := range m.wsApps.Personal {
		if c.ToolkitSlug == slug && c.Status == "active" {
			states = append(states, "personal connected")
		}
	}
	for _, r := range m.wsApps.TeamRequests {
		if r.ToolkitSlug == slug {
			states = append(states, "team requested")
		}
	}
	if len(states) == 0 {
		return "not connected"
	}
	return strings.Join(states, " · ")
}

func (m Model) appRow(e api.AppCatalogEntry, width int) string {
	name := e.Name
	if name == "" {
		name = e.Slug
	}
	line := name + " · [" + m.appState(e.Slug) + "]"
	if e.Category != "" {
		line += " · " + e.Category
	}
	if !e.Allowed {
		line += " · not in catalog"
	}
	return truncateRunes(line, width-2)
}

func (m Model) appSlug() string {
	if m.wsMode == wsAppDetail || m.wsMode == wsAppConfirm {
		return m.wsAppSlug
	}
	if f := m.wsFilteredApps(); m.wsCursor < len(f) {
		return f[m.wsCursor].Slug
	}
	return ""
}

func (m Model) appOpen(slug string) Model {
	m.wsMode, m.wsAppSlug, m.wsCursor, m.wsScroll = wsAppDetail, slug, 0, 0
	return m
}

func (m Model) appConnectCmd(slug string, team bool) tea.Cmd {
	f := m.appConnectPersonalFn
	if team {
		f = m.appConnectTeamFn
	}
	return func() tea.Msg {
		if f == nil {
			return appActionMsg{err: fmt.Errorf("no connect function")}
		}
		url, err := f(context.Background(), slug)
		if err != nil {
			return appActionMsg{err: err}
		}
		return appActionMsg{notice: "Opened connect link for " + slug, openURL: url}
	}
}

func (m Model) appDoAction(action string) tea.Cmd {
	slug := m.appSlug()
	switch action {
	case "connect-personal":
		return m.appConnectCmd(slug, false)
	case "connect-team":
		return m.appConnectCmd(slug, true)
	case "request":
		f := m.appRequestFn
		return func() tea.Msg {
			if f == nil {
				return appActionMsg{err: fmt.Errorf("no request function")}
			}
			if err := f(context.Background(), slug, ""); err != nil {
				return appActionMsg{err: err}
			}
			return appActionMsg{notice: "Team request sent for " + slug}
		}
	case "dismiss":
		f := m.appDismissFn
		return func() tea.Msg {
			if f == nil {
				return appActionMsg{err: fmt.Errorf("no dismiss function")}
			}
			if err := f(context.Background(), slug); err != nil {
				return appActionMsg{err: err}
			}
			return appActionMsg{notice: "Team request withdrawn for " + slug}
		}
	case "disconnect":
		var id string
		for _, c := range m.wsApps.Team {
			if c.ToolkitSlug == slug && c.Status == "active" {
				id = c.ID
				break
			}
		}
		if id == "" {
			return func() tea.Msg { return appActionMsg{err: fmt.Errorf("no team connection for %s", slug)} }
		}
		f := m.appDisconnectFn
		return func() tea.Msg {
			if f == nil {
				return appActionMsg{err: fmt.Errorf("no disconnect function")}
			}
			if err := f(context.Background(), id); err != nil {
				return appActionMsg{err: err}
			}
			return appActionMsg{notice: "Disconnected team account for " + slug}
		}
	}
	return nil
}

func (m Model) applyAppAction(msg appActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.appErr, m.wsNotice = msg.err, ""
		return m, nil
	}
	m.appErr, m.wsNotice = nil, msg.notice
	if m.wsMode == wsAppConfirm {
		m.wsMode = wsList
	}
	if msg.openURL != "" {
		return m, tea.Batch(m.appListCmd(), openURLCmd(msg.openURL))
	}
	return m, m.appListCmd()
}

func openURLCmd(url string) tea.Cmd {
	return func() tea.Msg {
		if err := OpenExternal(url, api.Attachment{}); err != nil {
			return appActionMsg{err: err}
		}
		return nil
	}
}

func (m Model) handleAppKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsAppConfirm:
		switch key {
		case "y":
			return m, m.appDoAction("disconnect"), true
		case "n", "esc":
			m.wsMode = wsAppDetail
		}
		return m, nil, true
	case wsAppDetail:
		slug := m.wsAppSlug
		switch key {
		case "c":
			return m, m.appConnectCmd(slug, false), true
		case "C":
			if m.wsApps.CanManage {
				return m, m.appConnectCmd(slug, true), true
			}
		case "d":
			if m.wsApps.CanManage && m.appTeamConn(slug) != "" {
				m.wsMode = wsAppConfirm
				return m, nil, true
			}
		case "r":
			return m, m.appDoAction("request"), true
		case "x":
			return m, m.appDoAction("dismiss"), true
		case "esc":
			m.wsMode = wsList
		}
		return m, nil, true
	}
	// List actions.
	slug := m.appSlug()
	switch key {
	case "enter":
		if slug != "" {
			return m.appOpen(slug), nil, true
		}
	case "c":
		if slug != "" {
			return m, m.appConnectCmd(slug, false), true
		}
	case "C":
		if slug != "" && m.wsApps.CanManage {
			return m, m.appConnectCmd(slug, true), true
		}
	case "d":
		if slug != "" && m.wsApps.CanManage && m.appTeamConn(slug) != "" {
			m.wsAppSlug, m.wsMode = slug, wsAppConfirm
			return m, nil, true
		}
	case "r":
		if slug != "" {
			return m, m.appDoAction("request"), true
		}
	case "x":
		if slug != "" {
			return m, m.appDoAction("dismiss"), true
		}
	}
	return m, nil, false
}

func (m Model) appTeamConn(slug string) string {
	for _, c := range m.wsApps.Team {
		if c.ToolkitSlug == slug && c.Status == "active" {
			return c.ID
		}
	}
	return ""
}

func (m Model) wsAppDetailLines(width, height int) []string {
	slug := m.wsAppSlug
	rows := m.appRows()
	var entry *api.AppCatalogEntry
	for i := range rows {
		if rows[i].Slug == slug {
			entry = &rows[i]
			break
		}
	}
	name := slug
	if entry != nil && entry.Name != "" {
		name = entry.Name
	}
	lines := []string{name + " · [" + m.appState(slug) + "]"}
	if entry != nil {
		var meta []string
		if entry.Category != "" {
			meta = append(meta, "category: "+entry.Category)
		}
		if entry.ConnectMethod != "" {
			meta = append(meta, "connect: "+entry.ConnectMethod)
		}
		if entry.Provider != "" {
			meta = append(meta, "provider: "+entry.Provider)
		}
		if entry.RecommendedScope != "" {
			meta = append(meta, "recommended: "+entry.RecommendedScope)
		}
		if entry.Curated {
			meta = append(meta, "curated")
		}
		if len(meta) > 0 {
			lines = append(lines, strings.Join(meta, " · "))
		}
	}
	lines = append(lines, "", "Team accounts:")
	n := 0
	for _, c := range m.wsApps.Team {
		if c.ToolkitSlug == slug {
			n++
			lines = append(lines, fmt.Sprintf("  %s (%s, connected %s)", c.ID, c.Status, c.ConnectedAt))
		}
	}
	if n == 0 {
		lines = append(lines, "  none")
	}
	lines = append(lines, "Personal accounts:")
	n = 0
	for _, c := range m.wsApps.Personal {
		if c.ToolkitSlug == slug {
			n++
			lines = append(lines, fmt.Sprintf("  %s (%s, connected %s)", c.ID, c.Status, c.ConnectedAt))
		}
	}
	if n == 0 {
		lines = append(lines, "  none")
	}
	lines = append(lines, "Agents using this app:")
	n = 0
	for _, a := range m.wsApps.AgentApps {
		if a.ToolkitSlug == slug {
			n++
			lines = append(lines, fmt.Sprintf("  agent %s · %s · %s", a.AgentID, a.AccountScope, a.Level))
		}
	}
	if n == 0 {
		lines = append(lines, "  none")
	}
	if m.appErr != nil {
		lines = append(lines, "", "Error: "+m.appErr.Error())
	}
	hints := "c connect personal · r request team · x withdraw request · esc back"
	if m.wsApps.CanManage {
		hints = "c connect personal · C connect team · d disconnect team · r request team · x dismiss request · esc back"
	}
	lines = append(lines, "", hints)
	return lines
}

func (m Model) wsAppConfirmLines() []string {
	return []string{
		fmt.Sprintf("Disconnect the team account for %q? (y/n)", m.wsAppSlug),
		"y: yes · n/esc: cancel",
	}
}

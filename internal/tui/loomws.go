package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"tuios.dev/loom"

	"github.com/QBANIN/multicatui/internal/api"
)

// loomWSBody renders workspace list screens (Agents/Squads/Runs/Chat
// sessions) through loom/tml, same breakpoint drop rules as Issues
// (spec §2.1). Detail/chat modes keep their plain rendering. Falls back
// to workspaceBodyLines on loading/error/empty or any loom error.
func (m Model) loomWSBody(width, height int) string {
	m.ensureRunAggregates() // once per render, not per row copy (PRIV-306)
	if m.wsMode != wsList || m.wsLoading && !m.wsFetched || m.wsErr != nil && !m.wsFetched || m.wsListCount() == 0 {
		return joinLines(m.workspaceBodyLines(width, height))
	}
	var rows []loomRow
	switch m.currentScreen {
	case ScreenAgents:
		for _, a := range m.wsFilteredAgents() {
			rows = append(rows, agentLoomRow(m, a, width))
		}
	case ScreenSquads:
		for _, s := range m.wsFilteredSquads() {
			rows = append(rows, squadLoomRow(m, s, width))
		}
	case ScreenRuns:
		for _, r := range m.wsFilteredRuns() {
			rows = append(rows, runLoomRow(r, width))
		}
	case ScreenAutopilots:
		for _, a := range m.wsFilteredAutopilots() {
			rows = append(rows, autopilotLoomRow(a, width))
		}
	case ScreenDocs:
		for _, r := range m.docRows() {
			rows = append(rows, m.docLoomRow(r, width))
		}
	case ScreenPins:
		for _, pn := range m.pinsFiltered() {
			rows = append(rows, loomRow{cells: []loomCell{{text: m.pinRow(pn, width)}}})
		}
	case ScreenProjects:
		for _, p := range m.wsFilteredProjects() {
			rows = append(rows, projectLoomRow(p, width))
		}
	case ScreenWorkspaces:
		for _, w := range m.wsFilteredWorkspaces() {
			rows = append(rows, workspaceLoomRow(m, w, width))
		}
	case ScreenApps:
		for _, e := range m.wsFilteredApps() {
			rows = append(rows, appLoomRow(m, e, width))
		}
	case ScreenRuntimes:
		for _, r := range m.wsFilteredRuntimes() {
			rows = append(rows, loomRow{cells: []loomCell{{text: m.wsRuntimeRow(r, width)}}})
		}
	case ScreenMyIssues:
		for _, iss := range m.wsFilteredMyIssues() {
			rows = append(rows, issueLoomRow(iss, width))
		}
	case ScreenInbox:
		for _, it := range m.wsFilteredInbox() {
			rows = append(rows, inboxLoomRow(it, width))
		}
	case ScreenChat:
		for _, s := range m.wsFilteredSessions() {
			rows = append(rows, sessionLoomRow(s, width))
		}
	case ScreenSkills:
		for _, s := range m.wsFilteredSkills() {
			rows = append(rows, skillLoomRow(s, width))
		}
	case ScreenMembers:
		switch m.wsTab {
		case 1:
			for _, inv := range m.wsFilteredInvitations() {
				rows = append(rows, loomRow{cells: []loomCell{{text: wsInvitationRow(inv, width), role: "fg"}}})
			}
		case 2:
			for _, inv := range m.wsFilteredMyInvitations() {
				rows = append(rows, loomRow{cells: []loomCell{{text: wsInvitationRow(inv, width), role: "fg"}}})
			}
		case 3:
			for _, l := range m.wsFilteredShareLinks() {
				rows = append(rows, loomRow{cells: []loomCell{{text: wsShareLinkRow(l, width), role: "fg"}}})
			}
		default:
			for _, mb := range m.wsFilteredMembers() {
				rows = append(rows, loomRow{cells: []loomCell{{text: m.wsMemberRow(mb, width), role: "fg"}}})
			}
		}
	default:
		return joinLines(m.workspaceBodyLines(width, height))
	}
	if len(rows) == 0 {
		return joinLines(m.workspaceBodyLines(width, height))
	}
	fallback := func() string { return joinLines(m.workspaceBodyLines(width, height)) }
	if ls := m.wsLoomSurface(); ls != nil {
		if v, ok := ls.sync(rows, m.wsCursor, m.wsOffset, width, height, m.wsLoomHeader(len(rows))); ok {
			return v
		}
	}
	return fallback()
}

// wsLoomHeader mirrors the Issues header: focus marker (distinct from
// the row ">" selection) + upper-case screen name + count, "filtered"
// when a search or status filter is active.
func (m Model) wsLoomHeader(n int) string {
	kind := ""
	switch m.currentScreen {
	case ScreenProjects:
		kind = "project"
	case ScreenDocs:
		kind = "doc"
	case ScreenRuntimes:
		kind = "runtime"
	case ScreenAutopilots:
		kind = "autopilot"
	case ScreenSkills:
		kind = "skill"
	case ScreenApps:
		kind = "app"
	}
	header := strings.ToUpper(wsScreenName(m.currentScreen)) + " · " + fmt.Sprint(n)
	if kind != "" {
		header = typeIcon(kind) + " " + header
	}
	if m.winFocus == WinBody {
		header = cursorIcon() + " " + header
	}
	if m.wsSearch != "" || m.wsStatusFilter != "" {
		header += " · filtered"
	}
	return header
}

func agentLoomRow(m Model, a api.Agent, width int) loomRow {
	name := a.Name
	if name == "" {
		name = a.ID
	}
	cells := []loomCell{{text: typeIcon("agent") + " " + name, role: typeRole("agent")}}
	if width < 68 { // narrow: name + status glyph only
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(a.StatusText()), role: wsStatusRole(a.StatusText()), badge: true})}
	}
	if a.Description != "" {
		cells = append(cells, loomCell{text: a.Description, role: "dim"})
	}
	st := a.StatusText()
	glyph := "○"
	if st == "online" {
		glyph = "●"
	}
	cells = append(cells, loomCell{text: glyph + " [" + st + "]", role: wsStatusRole(st), badge: true})
	if n := m.wsActiveRunsForAgent(a.ID); n > 0 {
		cells = append(cells, loomCell{text: fmt.Sprintf("%d active runs", n), role: "dim"})
	}
	if width >= 116 { // wide: + last activity
		if act := m.wsLastActivity(a.ID); act != "" {
			cells = append(cells, loomCell{text: act, role: "mute"})
		}
	}
	return loomRow{cells: cells}
}

func squadLoomRow(m Model, s api.Squad, width int) loomRow {
	name := s.Name
	if name == "" {
		name = s.ID
	}
	cells := []loomCell{{text: typeIcon("squad") + " " + name, role: typeRole("squad")}}
	if width < 68 { // narrow: name + active-run glyph only
		glyph, role := dotIcon(false), "mute"
		if m.wsActiveRunsForSquad(s.ID) > 0 {
			glyph, role = dotIcon(true), "success"
		}
		return loomRow{cells: append(cells, loomCell{text: glyph, role: role})}
	}
	if s.Description != "" {
		cells = append(cells, loomCell{text: s.Description, role: "dim"})
	}
	cells = append(cells, loomCell{text: fmt.Sprintf("%d members", s.MemberCount), role: "info"})
	if width >= 120 && s.UpdatedAt != "" { // wide: + updated
		cells = append(cells, loomCell{text: formatUpdated(s.UpdatedAt), role: "mute"})
	}
	return loomRow{cells: cells}
}

func runLoomRow(r api.Run, width int) loomRow {
	cells := []loomCell{{text: typeIcon("run") + " " + r.ID, role: typeRole("run")}}
	if width < 68 { // narrow: id + status only
		return loomRow{cells: append(cells, loomCell{text: statusLabel(r.Status, width), role: wsStatusRole(r.Status), badge: true})}
	}
	if r.AgentID != "" {
		cells = append(cells, loomCell{text: r.AgentID, role: "fg", fill: true})
	} else {
		cells = append(cells, loomCell{fill: true})
	}
	cells = append(cells, loomCell{text: statusLabel(r.Status, width), role: wsStatusRole(r.Status), badge: true})
	if d := runDuration(r); d != "" {
		cells = append(cells, loomCell{text: d, role: "mute"})
	}
	if width < 116 {
		return loomRow{cells: cells}
	}
	issue := r.IssueIdentifier
	if issue == "" {
		issue = r.IssueID
	}
	if issue != "" {
		cells = append(cells, loomCell{text: issue, role: "dim"})
	}
	if s := runStart(r); s != "" {
		cells = append(cells, loomCell{text: formatUpdated(s), role: "dim"})
	}
	return loomRow{cells: cells}
}

func sessionLoomRow(s api.ChatSession, width int) loomRow {
	title := s.Title
	if title == "" {
		title = s.ID
	}
	if s.Pinned {
		title = "★ " + title
	}
	if s.Status == "archived" {
		title += " (archived)"
	}
	cells := []loomCell{{text: title, role: "fg", fill: true}}
	if width < 68 { // narrow: title only
		return loomRow{cells: cells}
	}
	if s.Status != "" {
		cells = append(cells, loomCell{text: s.Status, role: wsStatusRole(s.Status)})
	}
	if width >= 116 { // wide: + unread / updated
		if s.HasUnread {
			cells = append(cells, loomCell{text: fmt.Sprintf("%d unread", s.UnreadCount), role: "warning"})
		}
		if s.UpdatedAt != "" {
			cells = append(cells, loomCell{text: formatUpdated(s.UpdatedAt), role: "mute"})
		}
	}
	return loomRow{cells: cells}
}

func autopilotLoomRow(a api.Autopilot, width int) loomRow {
	name := a.Title
	if name == "" {
		name = a.ID
	}
	cells := []loomCell{{text: typeIcon("autopilot") + " " + name, role: typeRole("autopilot")}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: "[" + a.Status + "]", role: wsStatusRole(a.Status), badge: true})}
	}
	if a.ExecutionMode != "" {
		cells = append(cells, loomCell{text: a.ExecutionMode, role: "dim"})
	}
	if len(a.TriggerKinds) > 0 {
		cells = append(cells, loomCell{text: strings.Join(a.TriggerKinds, ","), role: "info"})
	}
	cells = append(cells, loomCell{text: "[" + a.Status + "]", role: wsStatusRole(a.Status), badge: true})
	if a.NextRunAt != nil && *a.NextRunAt != "" {
		cells = append(cells, loomCell{text: "next " + formatUpdated(*a.NextRunAt), role: "mute"})
	}
	return loomRow{cells: cells}
}

// wsLoomSurface returns the persistent surface for the current workspace
// list, creating it on first use. A nil map (Model literal) yields an
// ephemeral surface, still correct.
func (m Model) wsLoomSurface() *loomSurface {
	if m.loomWS == nil {
		return newLoomIssuesSurface() // framed like Issues: modal + header
	}
	if ls := m.loomWS[m.currentScreen]; ls != nil {
		return ls
	}
	ls := newLoomIssuesSurface()
	if ls != nil {
		m.loomWS[m.currentScreen] = ls
	}
	return ls
}

// wsLoomSurf is wsLoomSurface without creating: for mouse flush only.
func (m Model) wsLoomSurf() *loomSurface {
	if m.loomWS == nil {
		return nil
	}
	return m.loomWS[m.currentScreen]
}

// loomWSHandleMouse: left press selects a workspace list row; double
// click (<=500ms) opens it via wsEnter (spec §4 parity with Enter).
func (m Model) loomWSHandleMouse(msg mouseMsg) (Model, tea.Cmd, bool) {
	lm := convertMouse(msg)
	if lm.Button != loom.MouseLeft || lm.Action != loom.Press {
		return m, nil, false
	}
	// Row hit-test via the window registry (Rect(id) equivalent):
	// RowRect(idx) for every row; loomRowAt stays the fallback when
	// View has not laid out yet. Flush surf.Mouse only after the hit.
	idx, ok := 0, false
	if m.windows != nil {
		for i := 0; i < m.wsListCount(); i++ {
			if rect, hit := m.windows.RowRectAt(m.wsOffset, i, 1); hit && inRect(rect, msg.X, msg.Y) {
				idx, ok = i, true
				break
			}
		}
	}
	if !ok {
		idx, ok = loomRowAt(m.wsOffset, msg.Y-m.bodyTop(), m.wsListCount())
	}
	if ls := m.wsLoomSurf(); ls != nil && ls.surf != nil {
		_, _ = ls.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - m.bodyTop(), Button: lm.Button, Action: lm.Action})
	}
	if !ok {
		return m, nil, false
	}
	double := m.lastClick.screen == m.currentScreen && m.lastClick.row == idx &&
		m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
	m.winFocus = WinBody
	m.lastClick = clickMark{screen: m.currentScreen, row: idx, at: m.now()}
	if m.wsCursor != idx {
		m.wsCursor = idx
		m.wsEnsureVisible()
	}
	if double {
		m2, cmd := m.wsEnter()
		return m2, cmd, true
	}
	return m, nil, true
}

func skillLoomRow(s api.SkillSummary, width int) loomRow {
	name := s.Name
	if name == "" {
		name = s.ID
	}
	cells := []loomCell{{text: typeIcon("skill") + " " + name, role: typeRole("skill")}}
	if width < 68 {
		return loomRow{cells: cells}
	}
	if s.Description != "" {
		cells = append(cells, loomCell{text: s.Description, role: "dim"})
	}
	if width >= 116 && s.UpdatedAt != "" {
		cells = append(cells, loomCell{text: formatUpdated(s.UpdatedAt), role: "mute"})
	}
	return loomRow{cells: cells}
}

func projectLoomRow(p api.Project, width int) loomRow {
	name := p.Title
	if name == "" {
		name = p.ID
	}
	cells := []loomCell{{text: typeIcon("project") + " " + name, role: typeRole("project")}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: statusLabel(p.Status, width), role: wsStatusRole(p.Status), badge: true})}
	}
	if p.Description != nil && *p.Description != "" {
		cells = append(cells, loomCell{text: *p.Description, role: "dim"})
	}
	cells = append(cells, loomCell{text: fmt.Sprintf("%d issues", p.IssueCount), role: "info"})
	if p.Archived() {
		cells = append(cells, loomCell{text: "ARCHIVED", role: "warning", badge: true})
	}
	if width >= 116 && p.UpdatedAt != "" {
		cells = append(cells, loomCell{text: formatUpdated(p.UpdatedAt), role: "mute"})
	}
	return loomRow{cells: cells}
}

func workspaceLoomRow(m Model, w api.Workspace, width int) loomRow {
	name := w.Name
	if name == "" {
		name = w.ID
	}
	cells := []loomCell{{text: typeIcon("workspace") + " " + name, role: typeRole("workspace")}}
	if width < 68 {
		if w.ID == m.currentWorkspaceID {
			return loomRow{cells: append(cells, loomCell{text: "● current", role: "accent", badge: true})}
		}
		return loomRow{cells: cells}
	}
	if w.Slug != "" {
		cells = append(cells, loomCell{text: w.Slug, role: "dim"})
	}
	if w.IssuePrefix != "" {
		cells = append(cells, loomCell{text: "[" + w.IssuePrefix + "]", role: "dim", badge: true})
	}
	if w.ID == m.currentWorkspaceID {
		cells = append(cells, loomCell{text: "● current", role: "accent", badge: true})
	}
	return loomRow{cells: cells}
}
func appLoomRow(m Model, e api.AppCatalogEntry, width int) loomRow {
	name := e.Name
	if name == "" {
		name = e.Slug
	}
	cells := []loomCell{{text: typeIcon("app") + " " + name, role: typeRole("app")}}
	if width >= 68 {
		if e.Category != "" {
			cells = append(cells, loomCell{text: e.Category, role: "dim"})
		}
	}
	cells = append(cells, loomCell{text: m.appState(e.Slug), role: "dim", badge: true})
	return loomRow{cells: cells}
}

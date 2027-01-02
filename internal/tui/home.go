package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// PRIV-200 §5.1/§5.9/§5.10: Home cards, Ctrl+W switcher, y/n delete,
// simple Projects/Runtimes/Autopilots lists (no server API changes).

type DeleteIssueFunc func(ctx context.Context, id string) error

type deletedMsg struct {
	id  string
	err error
}

type runsTickMsg struct{}

func (m Model) WithDeleteIssue(d DeleteIssueFunc) Model { m.deleteIssue = d; return m }

func (m Model) homeEnter() (Model, tea.Cmd) {
	if m.wsLoading {
		return m, nil // a Home fetch is already in flight; don't double it
	}
	// Home is a distinct aggregate entry point: clear per-screen
	// dedup so a failed Agents fetch can refetch after Home (PRIV-304).
	delete(m.wsAttempted, ScreenAgents)
	delete(m.wsAttempted, ScreenRuns)
	m2, cmd1 := m.wsListOnce(ScreenAgents)
	m3, cmd2 := m2.wsListOnce(ScreenRuns)
	if !m3.homeWelcomed {
		m3.homeWelcomed = true
		m3, ac := m3.startAnim(animWelcome, "")
		return m3, tea.Batch(cmd1, cmd2, ac)
	}
	if cmd1 == nil && cmd2 == nil {
		return m3, nil
	}
	return m3, tea.Batch(cmd1, cmd2)
}

// homeBodyLines renders aggregate cards from already-fetched data.
// homeBodyLines renders aggregate cards from already-fetched data.
// No panel is padded to the bottom: height is content height.
// Layout per the PRIV-249 stage 1 spec: header, stats (3 blocks in a
// row at >=60 body cols, stacked below), then separated sections
// with distinct empty/loading/error states per section.
func (m Model) homeBodyLines(width, height int) []string {
	online, total := 0, len(m.wsAgents)
	for _, a := range m.wsAgents {
		if a.RuntimeAvailability == "online" {
			online++
		}
	}
	active := 0
	for _, r := range m.wsRuns {
		if r.Status == "running" || r.Status == "queued" {
			active++
		}
	}
	head := "> Home"
	if m.host != "" {
		head += " · " + m.host
	}
	lines := []string{revealRunes(head, animFrameOr(m.anim, animWelcome, animFrames(animWelcome)), animFrames(animWelcome)), "Start workspace'u"}
	labels := []string{"My issues", "Agents online", "Active runs"}
	values := []string{fmt.Sprintf("%d", len(m.issues)), fmt.Sprintf("%d/%d", online, total), fmt.Sprintf("%d", active)}
	if width >= 75 {
		colW := max(10, (width-8)/3)
		var lab, val strings.Builder
		for i := range labels {
			if i > 0 {
				lab.WriteString(" │ ")
				val.WriteString(" │ ")
			}
			lab.WriteString(truncateRunes(labels[i], colW))
			lab.WriteString(strings.Repeat(" ", max(0, colW-cellWidth(labels[i]))))
			val.WriteString(values[i])
			val.WriteString(strings.Repeat(" ", max(0, colW-cellWidth(values[i]))))
		}
		lines = append(lines, lab.String(), val.String())
	} else {
		for i := range labels {
			lines = append(lines, labels[i]+": "+values[i])
		}
	}
	lines = append(lines, "", sectionHeader("My issues", width), truncateRunes("[n] New issue · Enter otwiera zaznaczony", width))
	switch {
	case m.loading && !m.fetched:
		lines = append(lines, "My issues: ładowanie…")
	case m.err != nil && len(m.issues) == 0:
		lines = append(lines, "! Błąd wczytywania issue · r retry")
	case len(m.issues) == 0:
		lines = append(lines, "No issues yet. [n] New issue · Enter opens Issues")
	default:
		for i, iss := range m.issues {
			if i >= 3 {
				break
			}
			mark := "  "
			if i == m.homeCursor {
				mark = "▌ "
			}
			if width < 75 {
				lines = append(lines, mark+iss.Identifier)
				lines = append(lines, "  "+truncateRunes(iss.Title+" ["+iss.Status+"]", width-2))
				continue
			}
			lines = append(lines, fmt.Sprintf("%s%s %s [%s]", mark, iss.Identifier, truncateRunes(iss.Title, max(10, width-30)), iss.Status))
		}
	}
	if m.err != nil && len(m.issues) > 0 {
		stale := "· stare dane"
		if m.issues[0].UpdatedAt != "" {
			stale += " z " + formatUpdated(m.issues[0].UpdatedAt)
		}
		lines = append(lines, truncateRunes(stale, width))
	}
	if len(m.issues) > 3 {
		lines = append(lines, fmt.Sprintf("  … and %d more — Enter opens the selected issue", len(m.issues)-3))
	}
	lines = append(lines, "", sectionHeader("Agents", width))
	switch {
	case m.wsAgentsErr && total == 0:
		lines = append(lines, "! Błąd wczytywania agentów · r retry")
	case total == 0 && m.wsFetched:
		lines = append(lines, "No agents yet. [r] retry")
	case total == 0:
		lines = append(lines, "Agents: loading…")
	default:
		for _, a := range m.wsAgents {
			if len(lines) > 12 {
				break
			}
			g := "○"
			if a.RuntimeAvailability == "online" {
				g = "●"
			}
			lines = append(lines, fmt.Sprintf(" %s %s [%s] · %d active runs", g, a.Name, a.StatusText(), m.wsActiveRunsForAgent(a.ID)))
		}
	}
	if m.wsAgentsErr && total > 0 {
		lines = append(lines, truncateRunes("· stale", width))
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

// sectionHeader renders a separated "── Name ───…" header line.
func sectionHeader(name string, width int) string {
	prefix := "── " + name + " "
	if width < cellWidth(prefix)+1 {
		return truncateRunes(prefix, width)
	}
	return prefix + strings.Repeat("─", width-cellWidth(prefix))
}

// rebuildRunAggregates rebuilds the per-agent/per-squad run aggregates
// from m.wsRuns in one pass (PRIV-306). Callers that set m.wsRuns
// directly (tests) get a lazy rebuild via the accessors below.
func (m *Model) rebuildRunAggregates() {
	m.wsActiveByAgent = map[string]int{}
	m.wsLastByAgent = map[string]string{}
	m.wsActiveBySquad = map[string]int{}
	m.wsAggRuns = m.wsRuns
	for _, r := range m.wsRuns {
		if r.Status == "running" || r.Status == "queued" {
			m.wsActiveByAgent[r.AgentID]++
		}
		if r.Status == "running" || r.Status == "queued" || r.Status == "dispatched" || r.Status == "waiting_local_directory" {
			m.wsActiveBySquad[r.SquadID]++
		}
		cand := r.CreatedAt
		if r.StartedAt != nil && *r.StartedAt > cand {
			cand = *r.StartedAt
		}
		if cand > m.wsLastByAgent[r.AgentID] {
			m.wsLastByAgent[r.AgentID] = cand
		}
	}
}

func (m *Model) ensureRunAggregates() {
	// Model is copied by value through View/render paths: the aggregates
	// stay valid on every copy while wsRuns still aliases the same
	// backing array they were built from.
	if m.wsActiveByAgent != nil && len(m.wsAggRuns) == len(m.wsRuns) &&
		(len(m.wsRuns) == 0 || &m.wsAggRuns[0] == &m.wsRuns[0]) {
		return
	}
	m.rebuildRunAggregates()
}

func (m *Model) wsActiveRunsForAgent(id string) int {
	m.ensureRunAggregates()
	return m.wsActiveByAgent[id]
}

func isSimpleScreen(id ScreenID) bool {
	switch id {
	case ScreenProjects, ScreenRuntimes, ScreenAutopilots:
		return true
	}
	return false
}

// simpleBodyLines: Projects groups issues by priority (no project API),
// Runtimes lists distinct runtime IDs from agents, Autopilots is an
// honest empty state (no autopilot endpoint upstream).
func (m Model) simpleBodyLines(width, height int) []string {
	var lines []string
	switch m.currentScreen {
	case ScreenRuntimes:
		seen := map[string]int{}
		for _, a := range m.wsAgents {
			if a.RuntimeID != "" {
				seen[a.RuntimeID]++
			}
		}
		if len(seen) == 0 {
			lines = []string{"No runtimes yet — visit Agents first, then r to retry."}
		} else {
			lines = []string{"> RUNTIMES · " + fmt.Sprint(len(seen))}
			for id, n := range seen {
				lines = append(lines, fmt.Sprintf(" %s · %d agents", id, n))
			}
		}
	case ScreenAutopilots:
		lines = []string{"No autopilots — upstream has no autopilot endpoint yet.", "Press r to retry."}
	default: // Projects
		counts := map[string]int{}
		for _, iss := range m.issues {
			p := iss.Priority
			if p == "" {
				p = "unprioritised"
			}
			counts[p]++
		}
		lines = []string{"> PROJECTS · grouped by priority (no project API)", fmt.Sprintf(" %d issues total", len(m.issues))}
		for _, p := range []string{"urgent", "high", "medium", "low", "unprioritised"} {
			if counts[p] > 0 {
				lines = append(lines, fmt.Sprintf(" [%s] %d issues", p, counts[p]))
			}
		}
		if len(m.issues) == 0 {
			lines = append(lines, "No issues yet.")
		}
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) confirmLines(width int) []string {
	ident := ""
	if f := m.filtered(); len(f) > 0 && m.cursor < len(f) {
		ident = f[m.cursor].Identifier
	}
	return []string{
		"> Delete issue?",
		fmt.Sprintf("Usunąć %s? [y] tak [n] nie", ident),
		"Enter does not confirm. Deletion needs y.",
	}
}

func (m Model) workspaceLines(width int) []string {
	// Only one workspace is configured (host + token); switching is a
	// selection of the current workspace until a list endpoint exists.
	name := m.host
	if name == "" {
		name = "current workspace"
	}
	mark := "  "
	if m.wsCursor2 == 0 {
		mark = "▌ "
	}
	return []string{"> Workspaces", mark + name + " (current)"}
}

func (m Model) applyDeleted(msg deletedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Delete failed: " + msg.err.Error()
		return m, nil
	}
	m.notice = "Deleted " + msg.id
	m.cursor, m.offset = 0, 0
	return m, m.fetchCmd()
}

// railWidth: >=120 grouped rail with full descriptions, 80-119
// grouped rail with short descriptions, <80 no rail (PRIV-249 spec).
func railWidth(width int) int {
	switch {
	case width >= 120:
		return 36
	case width >= 80:
		return 28
	default:
		return 0
	}
}

// railCell pads/truncates content to w-1 cells and appends the │
// separator, so every rail row is exactly w cells wide.
func railCell(content string, w int) string {
	if cellWidth(content) > w-1 {
		content = truncateRunes(content, w-1)
	}
	return content + strings.Repeat(" ", w-1-cellWidth(content)) + "│"
}
func railLines(m Model, width, bodyH int) []string {
	w := railWidth(width)
	if w == 0 {
		return nil
	}
	build := func(sep, multiLine bool) []string {
		var lines []string
		n := 0
		for gi, g := range railGroups {
			if sep && gi > 0 {
				lines = append(lines, railCell("", w))
			}
			lines = append(lines, railCell(" "+g.title, w))
			for _, e := range g.entries {
				n++
				s, _ := screenByID(e.id)
				prefix := "  "
				if m.currentScreen == e.id {
					prefix = "▸ "
				}
				if !multiLine {
					desc := e.short
					if w >= 36 {
						desc = e.desc
					}
					lines = append(lines, railCell(fmt.Sprintf("%s%d  %s · %s", prefix, n, s.Title, desc), w))
					continue
				}
				lines = append(lines, railCell(fmt.Sprintf("%s%d  %s", prefix, n, s.Title), w))
				desc := e.desc
				if w < 36 {
					desc = e.short
				}
				for _, dl := range wrapCells(desc, w-6) {
					lines = append(lines, railCell("     "+dl, w))
				}
			}
		}
		return lines
	}
	lines := build(true, true)
	if bodyH > 0 && len(lines) > bodyH {
		lines = build(false, true)
	}
	if bodyH > 0 && len(lines) > bodyH {
		// Single-line items (title · description, truncated) rather
		// than cutting a wrapped description mid-way (PRIV-249 spec).
		lines = build(false, false)
	}
	return lines
}

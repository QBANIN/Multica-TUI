package tui

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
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
	// Deduped per screen: re-entering Home must not refetch agents
	// (and re-notify on a failing fetch) every time.
	m2, cmd1 := m.wsListOnce(ScreenAgents)
	m3, cmd2 := m2.wsListOnce(ScreenRuns)
	if cmd1 == nil && cmd2 == nil {
		return m3, nil
	}
	return m3, tea.Batch(cmd1, cmd2)
}

// homeBodyLines renders aggregate cards from already-fetched data.
// No panel is padded to the bottom: height is content height.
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
	lines := []string{
		"> Home · " + m.host,
		fmt.Sprintf("My issues: %d · Agents online: %d/%d · Active runs: %d", len(m.issues), online, total, active),
		"",
		"> My issues",
	}
	if len(m.issues) == 0 {
		lines = append(lines, "No issues yet. [n] New issue · Enter opens Issues")
	} else {
		for i, iss := range m.issues {
			if i >= 3 {
				break
			}
			mark := "  "
			if i == m.homeCursor {
				mark = "▌ "
			}
			lines = append(lines, fmt.Sprintf("%s%s %s [%s]", mark, iss.Identifier, truncateRunes(iss.Title, max(10, width-30)), iss.Status))
		}
	}
	lines = append(lines, "", "> Agents", "")
	if total == 0 && m.wsFetched {
		lines = append(lines, "No agents yet. [r] retry")
	} else if total == 0 {
		lines = append(lines, "Agents: loading…")
	} else {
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
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) wsActiveRunsForAgent(id string) int {
	n := 0
	for _, r := range m.wsRuns {
		if r.AgentID == id && (r.Status == "running" || r.Status == "queued") {
			n++
		}
	}
	return n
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

// railWidth: >=120 labels, 80-119 icons, <80 no rail (spec §3/§4).
func railWidth(width int) int {
	switch {
	case width >= 120:
		return 14
	case width >= 80:
		return 4
	default:
		return 0
	}
}

func railLines(m Model, width int) []string {
	w := railWidth(width)
	if w == 0 {
		return nil
	}
	var lines []string
	for _, id := range railScreens {
		s, _ := screenByID(id)
		sel := m.currentScreen == id
		if w >= 14 {
			label := s.Title
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			lines = append(lines, prefix+truncateRunes(label, w-3)+"│")
		} else {
			ch := " "
			if sel {
				ch = "▸"
			}
			lines = append(lines, fmt.Sprintf("%s%s│", ch, railCode(id)))
		}
	}
	return lines
}

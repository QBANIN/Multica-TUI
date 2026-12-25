package tui

import (
	"context"
	"fmt"
	"strings"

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
	m.wsLoading = true
	return m, tea.Batch(m.wsListCmd(ScreenAgents), m.wsListCmd(ScreenRuns))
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
	// Stats: "—" until the matching fetch lands; stale data marked on error.
	issuesVal, agentsVal, runsVal := "—", "—", "—"
	if m.fetched {
		issuesVal = fmt.Sprintf("%d", len(m.issues))
	}
	if m.wsFetched {
		agentsVal = fmt.Sprintf("%d/%d", online, total)
		runsVal = fmt.Sprintf("%d", active)
	}
	var errLine string
	if m.wsErr != nil {
		errLine = "Błąd: " + m.wsErr.Error() + " · r spróbuj ponownie"
		if m.wsFetched {
			errLine += " · stare dane"
		}
	}
	lines := m.statsCard(width, []struct{ label, value string }{
		{"Moje issue", issuesVal}, {"Agenci online", agentsVal}, {"Aktywne runy", runsVal},
	}, errLine)
	lines = append(lines, "")
	lines = append(lines, m.homeIssuesCard(width)...)
	lines = append(lines, "")
	lines = append(lines, m.homeAgentsCard(width, total)...)
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

// cardFrame draws a Unicode box of width w; rows are padded inside.
func cardFrame(w int, title string, rows []string) []string {
	if w < 8 {
		w = 8
	}
	inner := w - 2
	var top string
	if title != "" {
		head := "┌─ " + truncateRunes(title, max(1, inner-4)) + " "
		top = head + strings.Repeat("─", max(0, inner+1-len([]rune(head)))) + "┐"
	} else {
	}
	out := []string{top}
	for _, r := range rows {
		r = truncateRunes(r, inner-2)
		out = append(out, "│ "+padRight(r, inner-2)+" │")
	}
	out = append(out, "└"+strings.Repeat("─", inner)+"┘")
	return out
}

func (m Model) statsCard(width int, fields []struct{ label, value string }, errLine string) []string {
	cols := 3
	if width < 75 {
		cols = 2
	}
	if width < 50 {
		cols = 1
	}
	colW := max(8, (width-2)/cols)
	var rows []string
	for i := 0; i < len(fields); i += cols {
		var lab, val strings.Builder
		for _, j := range rangeSlice(i, min(len(fields), i+cols)) {
			lab.WriteString(padRight(fields[j].label, colW))
			val.WriteString(padRight(fields[j].value, colW))
		}
		rows = append(rows, strings.TrimRight(lab.String(), " "), strings.TrimRight(val.String(), " "))
	}
	if errLine != "" {
		rows = append(rows, errLine)
	}
	return cardFrame(width, "Statystyki", rows)
}

func rangeSlice(a, b int) []int {
	out := make([]int, 0, b-a)
	for i := a; i < b; i++ {
		out = append(out, i)
	}
	return out
}

func (m Model) homeIssuesCard(width int) []string {
	var rows []string
	switch {
	case m.loading && !m.fetched:
		rows = []string{"Ładowanie…"}
	case len(m.issues) == 0:
		if m.err != nil {
			rows = []string{"Błąd: " + m.err.Error() + " · r spróbuj ponownie"}
		} else {
			rows = []string{"Brak issue — n utworzy nowe."}
		}
	default:
		for i, iss := range m.issues {
			if i >= 3 {
				break
			}
			mark := "  "
			if !m.homeRail && i == m.homeCursor {
				mark = "▌ "
			}
			rows = append(rows, fmt.Sprintf("%s%s %s [%s]", mark, iss.Identifier, truncateRunes(iss.Title, max(8, width-34)), iss.Status))
		}
		if m.err != nil {
			rows = append(rows, "Błąd: "+m.err.Error()+" · r spróbuj ponownie · stare dane")
		}
	}
	rows = append(rows, "Enter: otwórz · n: nowe")
	return cardFrame(width, fmt.Sprintf("Moje issue (%d)", len(m.issues)), rows)
}

func (m Model) homeAgentsCard(width int, total int) []string {
	var rows []string
	switch {
	case total == 0 && !m.wsFetched:
		rows = []string{"Ładowanie…"}
	case total == 0:
		rows = []string{"Brak agentów."}
	default:
		for _, a := range m.wsAgents {
			g := "○"
			if a.RuntimeAvailability == "online" {
				g = "●"
			}
			rows = append(rows, fmt.Sprintf("%s %s [%s] · %d aktywnych runów", g, a.Name, a.StatusText(), m.wsActiveRunsForAgent(a.ID)))
		}
	}
	if m.wsErr != nil {
		row := "Błąd: " + m.wsErr.Error() + " · r spróbuj ponownie"
		if m.wsFetched {
			row += " · stare dane"
		}
		rows = append(rows, row)
	}
	rows = append(rows, "r: odśwież")
	return cardFrame(width, "Agenci", rows)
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

// PRIV-207: Home rail is wider and numbered; other screens keep railWidth.
func homeRailWidth(width int) int {
	switch {
	case width >= 120:
		return 28
	case width >= 80:
		return 8
	default:
		return 0
	}
}

func (m Model) railWidthFor(width int) int {
	if m.view == viewList && m.currentScreen == ScreenHome {
		return homeRailWidth(width)
	}
	return railWidth(width)
}

func (m Model) railLinesFor(width int) []string {
	if m.view == viewList && m.currentScreen == ScreenHome {
		return m.homeRailLines(width)
	}
	return railLines(m, width)
}

var homeRailDesc = map[ScreenID]string{
	ScreenHome: "start", ScreenIssues: "wszystkie", ScreenInbox: "powiadomienia",
	ScreenChat: "czat", ScreenAgents: "agenci", ScreenSquads: "squady",
	ScreenRuns: "przebiegi", ScreenProjects: "projekty", ScreenConfig: "ustawienia",
}

func (m Model) homeRailLines(width int) []string {
	w := homeRailWidth(width)
	if w == 0 {
		return nil
	}
	sel := m.homeRailCursor
	if !m.homeRail {
		sel = 0
		for i, id := range railScreens {
			if id == m.currentScreen {
				sel = i
			}
		}
	}
	head := "WIDOKI"
	if m.homeRail {
		head = "▸WIDOKI"
	}
	lines := []string{padRight(head, w-1) + "│"}
	for i, id := range railScreens {
		s, _ := screenByID(id)
		mark := " "
		if i == sel {
			mark = "▸"
		}
		var line string
		if w >= 14 {
			line = fmt.Sprintf("%d %s %s — %s", i+1, mark, s.Title, homeRailDesc[id])
			line = padRight(truncateRunes(line, w-1), w-1)
		} else {
			line = padRight(fmt.Sprintf("%d %s%s", i+1, mark, railCode(id)), w-1)
		}
		lines = append(lines, line+"│")
	}
	return lines
}

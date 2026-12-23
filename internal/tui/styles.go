package tui

import (
	"os"

	"github.com/charmbracelet/lipgloss"
)

// colorEnabled reports whether colored output is available. NO_COLOR
// (any value, per the NO_COLOR convention) or TERM=dumb disables it;
// selection still uses reverse video in that case.
func colorEnabled(getenv func(string) string) bool {
	if getenv("NO_COLOR") != "" {
		return false
	}
	return getenv("TERM") != "dumb"
}

// dumbTerm reports TERM=dumb, which also drops the spinner for plain text.
func dumbTerm(getenv func(string) string) bool {
	return getenv("TERM") == "dumb"
}

// ANSI-256 palette for the plan screen (Designer spec §4). Codes are
// numeric so lipgloss can degrade 256→16 on a weak TERM; no truecolor.
const (
	colAccent  = "75" // header, focus frame, selected option, todo/medium
	colTitle   = "255"
	colLabel   = "250"
	colMuted   = "244"
	colError   = "203"
	colSuccess = "42"
	colWarn    = "214"
	colFaint   = "240"
	colReview  = "141"
)

// statusColor / priorityColor map a raw API value to its palette code.
// Unknown values fall back to muted; the text chip always accompanies it.
func statusColor(status string) string {
	switch status {
	case "todo":
		return colAccent
	case "in_progress":
		return colWarn
	case "in_review":
		return colReview
	case "blocked":
		return colError
	case "done":
		return colSuccess
	case "backlog":
		return colMuted
	default: // cancelled and unknown
		return colFaint
	}
}

func priorityColor(priority string) string {
	switch priority {
	case "urgent":
		return colError
	case "high":
		return colWarn
	case "medium":
		return colAccent
	case "low":
		return colMuted
	default: // none and unknown
		return colFaint
	}
}

// styles holds the lipgloss styles for the shell. With color disabled the
// header/footer are plain text; the selected row always uses reverse
// video (plus bold when color is available), never color alone.
type styles struct {
	color    bool
	header   lipgloss.Style
	footer   lipgloss.Style
	selected lipgloss.Style

	// Plan screen (spec §4).
	planTitle   lipgloss.Style // 255 + bold: header and focused label
	planAccent  lipgloss.Style // 75: screen header, focus frame
	planLabel   lipgloss.Style // 250
	planMuted   lipgloss.Style // 244 + faint: hints, disabled
	planError   lipgloss.Style // 203 + ✗/!
	planSuccess lipgloss.Style // 42 + ✓
	planWarn    lipgloss.Style // 214
	planFrame   lipgloss.Style // rounded border, accent when color
	planField   lipgloss.Style // rounded border for focused field
	planOption  lipgloss.Style // normal border for choice options
}

func newStyles(color bool) styles {
	s := styles{color: color, selected: lipgloss.NewStyle().Reverse(true)}
	if color {
		s.header = lipgloss.NewStyle().Bold(true)
		s.footer = lipgloss.NewStyle().Faint(true)
		s.selected = s.selected.Bold(true)
		s.planTitle = lipgloss.NewStyle().Foreground(lipgloss.Color(colTitle)).Bold(true)
		s.planAccent = lipgloss.NewStyle().Foreground(lipgloss.Color(colAccent)).Bold(true)
		s.planLabel = lipgloss.NewStyle().Foreground(lipgloss.Color(colLabel))
		s.planMuted = lipgloss.NewStyle().Foreground(lipgloss.Color(colMuted)).Faint(true)
		s.planError = lipgloss.NewStyle().Foreground(lipgloss.Color(colError))
		s.planSuccess = lipgloss.NewStyle().Foreground(lipgloss.Color(colSuccess))
		s.planWarn = lipgloss.NewStyle().Foreground(lipgloss.Color(colWarn))
		s.planFrame = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(colAccent)).Padding(0, 1)
		s.planField = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(colAccent)).Padding(0, 1)
		s.planOption = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)
	} else {
		s.planFrame = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
		s.planField = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
		s.planOption = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)
	}
	return s
}

// chipStyle renders a [status]/[priority] chip in its palette color,
// always with the text value. Plain when color is disabled.
func (s styles) chipStyle(code string) lipgloss.Style {
	if !s.color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(code))
}

// selectedStyle is reverse video (plus accent when color) — never color alone.
func (s styles) selectedStyle() lipgloss.Style {
	st := lipgloss.NewStyle().Reverse(true)
	if s.color {
		st = st.Foreground(lipgloss.Color(colAccent)).Bold(true)
	}
	return st
}

// defaultStyles builds styles from the process environment.
func defaultStyles() (styles, bool) {
	color := colorEnabled(os.Getenv)
	return newStyles(color), dumbTerm(os.Getenv)
}

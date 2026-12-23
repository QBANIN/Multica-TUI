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

// styles holds the lipgloss styles for the shell. With color disabled the
// header/footer are plain text; the selected row always uses reverse
// video (plus bold when color is available), never color alone.
type styles struct {
	header   lipgloss.Style
	footer   lipgloss.Style
	selected lipgloss.Style
}

func newStyles(color bool) styles {
	s := styles{selected: lipgloss.NewStyle().Reverse(true)}
	if color {
		s.header = lipgloss.NewStyle().Bold(true)
		s.footer = lipgloss.NewStyle().Faint(true)
		s.selected = s.selected.Bold(true)
	}
	return s
}

// defaultStyles builds styles from the process environment.
func defaultStyles() (styles, bool) {
	color := colorEnabled(os.Getenv)
	return newStyles(color), dumbTerm(os.Getenv)
}

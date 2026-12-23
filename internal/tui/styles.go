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
	// Plan-setup palette (ANSI 256, spec PRIV-126 §4). Plain when color
	// is disabled; meaning never rides on color alone.
	accent   lipgloss.Style // 75 header / focus frame / focus label
	title    lipgloss.Style // 255 + bold
	label    lipgloss.Style // 250
	muted    lipgloss.Style // 244 + faint
	err      lipgloss.Style // 203 + ✗
	ok       lipgloss.Style // 42 + ✓
	warn     lipgloss.Style // 214
	chips    map[string]lipgloss.Style
	chipPrio map[string]lipgloss.Style
}

func newStyles(color bool) styles {
	s := styles{selected: lipgloss.NewStyle().Reverse(true), chips: map[string]lipgloss.Style{}, chipPrio: map[string]lipgloss.Style{}}
	if !color {
		return s
	}
	s.header = lipgloss.NewStyle().Bold(true)
	s.footer = lipgloss.NewStyle().Faint(true)
	s.selected = s.selected.Bold(true)
	s.accent = lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Bold(true)
	s.title = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)
	s.label = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	s.muted = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Faint(true)
	s.err = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	s.ok = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	s.warn = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	for k, c := range map[string]string{"backlog": "244", "todo": "75", "in_progress": "214", "in_review": "141", "blocked": "203", "done": "42", "cancelled": "240"} {
		s.chips[k] = lipgloss.NewStyle().Foreground(lipgloss.Color(c))
	}
	for k, c := range map[string]string{"urgent": "203", "high": "214", "medium": "75", "low": "244", "none": "240"} {
		s.chipPrio[k] = lipgloss.NewStyle().Foreground(lipgloss.Color(c))
	}
	return s
}

// chip renders a [value] chip in its palette color, always with text.
func (s styles) chip(m map[string]lipgloss.Style, v string) string {
	if st, ok := m[v]; ok {
		return st.Render("[" + v + "]")
	}
	return "[" + v + "]"
}

// glyph returns a plan glyph, ASCII when dumb (spec §4 fallback).
func glyph(dumb bool, uni, ascii string) string {
	if dumb {
		return ascii
	}
	return uni
}
func planStar(dumb bool) string   { return glyph(dumb, "✦", "*") }
func planMarker(dumb bool) string { return glyph(dumb, "▶", ">") }
func planBar(dumb bool) string    { return glyph(dumb, "┃", "|") }
func planCross(dumb bool) string  { return glyph(dumb, "✗", "x") }
func planCheck(dumb bool) string  { return glyph(dumb, "✓", "OK") }
func planDots(dumb bool) string   { return glyph(dumb, "…", "...") }

// defaultStyles builds styles from the process environment.
func defaultStyles() (styles, bool) {
	color := colorEnabled(os.Getenv)
	return newStyles(color), dumbTerm(os.Getenv)
}

package tui

import "os"

// colorOverride, when non-nil, forces colour (true) or mono (false)
// regardless of NO_COLOR/TERM. Set once by Run before the program starts
// (the TUI renders on one goroutine); nil means follow the environment.
var colorOverride *bool

func setColorOverride(force bool) { colorOverride = &force }

// colorEnabled reports whether colored output is available. NO_COLOR
// (any value, per the NO_COLOR convention) or TERM=dumb disables it;
// a --color/--no-color override wins over both.
func colorEnabled(getenv func(string) string) bool {
	if colorOverride != nil {
		return *colorOverride
	}
	if getenv("NO_COLOR") != "" {
		return false
	}
	return getenv("TERM") != "dumb"
}

// dumbTerm reports TERM=dumb, which also drops the spinner for plain text.
func dumbTerm(getenv func(string) string) bool {
	return getenv("TERM") == "dumb"
}

// plainStyle is the post-lipgloss shell style: colour now comes only
// from loom palette roles in root.go; Render is identity.
type plainStyle struct{}

func (plainStyle) Render(s string) string { return s }

// styles holds the shell style slots. Kept as a struct so call sites
// stay readable; every field is identity (loom owns colour).
type styles struct {
	header   plainStyle
	footer   plainStyle
	selected plainStyle
	accent   plainStyle
	title    plainStyle
	label    plainStyle
	muted    plainStyle
	err      plainStyle
	ok       plainStyle
	warn     plainStyle
	chips    map[string]plainStyle
	chipPrio map[string]plainStyle
}

func newStyles(_ bool) styles {
	s := styles{chips: map[string]plainStyle{}, chipPrio: map[string]plainStyle{}}
	for _, k := range []string{"backlog", "todo", "in_progress", "in_review", "blocked", "done", "cancelled"} {
		s.chips[k] = plainStyle{}
	}
	for _, k := range []string{"urgent", "high", "medium", "low", "none"} {
		s.chipPrio[k] = plainStyle{}
	}
	return s
}

// chip renders a [value] chip; colour is the caller's loom role, text
// alone carries meaning.
func (s styles) chip(m map[string]plainStyle, v string) string {
	if st, ok := m[v]; ok {
		return st.Render("[" + v + "]")
	}
	return "[" + v + "]"
}

func defaultStyles() (styles, bool) {
	color := colorEnabled(os.Getenv)
	return newStyles(color), !color
}

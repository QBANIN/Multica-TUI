package tui

import (
	"fmt"
	"strings"
)

// KeyMap is the single source of truth for keybindings. The footer and the
// help overlay are generated from it, so they cannot drift from Update.
type KeyMap struct {
	Up             []string
	Down           []string
	Left           []string
	Right          []string
	Top            []string
	Bottom         []string
	PageUp         []string
	PageDown       []string
	Enter          []string
	Filter         []string
	Search         []string
	Refresh        []string
	Help           []string
	Quit           []string
	Close          []string // overlay close (Esc); help/filter add their own keys
	Back           []string // history back (b; Esc also; detail: return to list)
	Forward        []string // history forward
	Next           []string // next registered screen
	ScreenNext     []string // Ctrl+Right: next screen from any view
	ScreenPrev     []string // Ctrl+Left: previous screen from any view
	Prev           []string // previous registered screen
	Comment        []string // detail: open composer (c)
	ResolveComment []string // detail: resolve/unresolve selected comment (R)
	PinComment     []string // detail: pin/unpin selected comment (P)
	RestoreComment []string // detail: unresolve+unpin selected comment (U)
	ToggleFeed     []string // detail: comments <-> activity (a)
	Send           []string // composer/form: send (Ctrl+S)
	EditIssue      []string // detail: open edit bar (e)
	FormNext       []string // form/edit: next field (Tab)
	FormPrev       []string // form/edit: previous field (Shift+Tab)
	NewPlan        []string // list: open plan-setup screen (n)
	PlanSubmit     []string // plan: submit (reuse Send)
	PlanCancel     []string // plan: cancel (reuse Close)
	Preview        []string // detail: preview selected attachment (v; Enter too)
	Open           []string // detail/preview: open attachment externally (o)
	Download       []string // detail/preview: download attachment (d)
	OpenConfig     []string // any screen: open config editor (,)
	GlobalSearch   []string // any screen: global search (Ctrl+K)
	GlobalActions  []string // any screen: global actions menu (Ctrl+N)
}

var Keys = KeyMap{
	Up:             []string{"up", "k"},
	Down:           []string{"down", "j"},
	Left:           []string{"left", "h"},
	Right:          []string{"right", "l"},
	Top:            []string{"g", "home"},
	Bottom:         []string{"G", "end"},
	PageUp:         []string{"pgup", "ctrl+u"},
	PageDown:       []string{"pgdn", "pgdown", "ctrl+d"},
	Enter:          []string{"enter"},
	Filter:         []string{"f"},
	Search:         []string{"/"},
	Refresh:        []string{"r"},
	Help:           []string{"?"},
	Quit:           []string{"q", "ctrl+c"},
	Close:          []string{"esc"},
	Back:           []string{"b"},
	Forward:        []string{"B"},
	Next:           []string{"tab"},
	ScreenNext:     []string{"ctrl+right"},
	ScreenPrev:     []string{"ctrl+left"},
	Prev:           []string{"shift+tab"},
	Comment:        []string{"c"},
	ResolveComment: []string{"R"},
	PinComment:     []string{"P"},
	RestoreComment: []string{"U"},
	ToggleFeed:     []string{"a"},
	Send:           []string{"ctrl+s", "ctrl+enter", "ctrl+j"}, // ctrl+j = LF, what real terminals send for Ctrl+Enter
	EditIssue:      []string{"e"},
	FormNext:       []string{"tab"},
	FormPrev:       []string{"shift+tab"},
	NewPlan:        []string{"n"},
	PlanSubmit:     []string{"ctrl+s", "ctrl+enter", "ctrl+j"},
	PlanCancel:     []string{"esc"},
	Preview:        []string{"v"},
	Open:           []string{"o"},
	Download:       []string{"d"},
	OpenConfig:     []string{","},
	GlobalSearch:   []string{"ctrl+k"},
	GlobalActions:  []string{"ctrl+n"},
}

func matches(keys []string, s string) bool {
	for _, k := range keys {
		if k == s {
			return true
		}
	}
	return false
}

// keyLabel renders a binding list as help text, e.g. "↑/↓ j/k".
func keyLabel(primary string, keys []string) string {
	rest := make([]string, 0, len(keys))
	for _, k := range keys {
		if k != primary {
			rest = append(rest, k)
		}
	}
	label := primary
	if len(rest) > 0 {
		label += " / " + joinStrings(rest, " ")
	}
	return label
}

func joinStrings(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}

// sendLabel renders Keys.Send for footers/help, e.g. "Ctrl+S / Ctrl+Enter / Ctrl+J".
func sendLabel() string {
	names := make([]string, 0, len(Keys.Send))
	for _, k := range Keys.Send {
		k2 := k[len("ctrl+"):]
		if k2 != "" {
			k2 = strings.ToUpper(k2[:1]) + k2[1:]
		}
		names = append(names, "Ctrl+"+k2)
	}
	return joinStrings(names, "/")
}

// footerText is the normal-mode footer. The key names mirror Keys above;
// footer and help both live in keys.go as the single keybinding source.
func footerText() string {
	return "↑/↓ move · f filter · s sort · ]/[ page · Space sel · D batch · ? help · q"
}

// placeholderFooterText is the footer for not-yet-available screens.
func placeholderFooterText() string {
	return "1-9 rail · Ctrl+←/→ all screens · m/u/p · b/B back/fwd · ? help · q quit"
}

func detailFooterText() string {
	return "↑/↓ j/k move · c comment · R resolve · P pin · U restore · u edit · x del · e edit · a tabs · r refresh · Esc/b back · ? help · q quit"
}

func configFooterText(width int, m Model) string {
	if m.overlay == overlayHelp {
		return "Esc / ? / q close"
	}
	if m.config.loginPhase != loginIdle {
		if m.config.loginPhase == loginCode {
			return "Ctrl+S verify code · Esc back to email · ? help"
		}
		return "Ctrl+S send code · Esc back · ? help"
	}
	switch m.config.mode {
	case configDiscard:
		return "Discard changes? y/n"
	case configSaved:
		return "Enter open main screen · Esc edit · q quit"
	}
	if m.config.focus >= configNotifMaster && m.config.focus <= configNotifTest {
		if width < 40 {
			return "Space toggle · Tab next · Ctrl+S save · Ctrl+←/→ screens · Esc · ? help · q quit"
		}
		return "Space / Enter toggle · ←/→ priority · Tab next · Ctrl+S save · Ctrl+←/→ screens · Esc back · ? help · q quit"
	}
	if width < 40 {
		return "Tab next · Ctrl+S save · Ctrl+←/→ screens · Esc back · ? help · q quit"
	}
	return "Tab / Shift+Tab field · Enter next · Ctrl+S save · Ctrl+←/→ screens · Esc back · ? help · q quit"
}

func composerFooterText() string {
	return "Ctrl+S/Ctrl+Enter send · Esc cancel · Enter newline · Ctrl+A attach · Ctrl+I/V clipboard img · Up to chips, then x/Del"
}

// helpLines returns the full help overlay body: every keybinding plus the
// status legend. Generated from Keys so it stays in sync with Update.
func (m Model) helpLines() []string {
	lines := []string{
		"Help",
		"",
		"Keys:",
		"  " + keyLabel("↑/↓", Keys.Up) + "              move one row",
		"  " + keyLabel("g", Keys.Top) + " / G / End      first / last row",
		"  " + keyLabel("PgUp", Keys.PageUp) + " / PgDn     page by viewport",
		"  Enter                          open issue detail",
		"  f                              filter by status/assignee/priority",
		"  n                              create new plan (issue)",
		"  r                              refresh issue list",
		"  1-9                            jump to numbered rail screen below",
		"  Ctrl+← / Ctrl+→                next / previous screen (all 14, any view)",
		"  Tab / Shift+Tab                cycle window focus, then screens at tabbar",
		"  m / u / p                      My issues / Runtimes / Autopilots",
		"  n                              create new plan (any list)",
		"  c                              clear filters and search (Issues list)",
		"  " + keyLabel("b", Keys.Back) + " / B                          back / forward in history",
		"  " + keyLabel("?", Keys.Help) + "                              toggle this help",
		"  " + keyLabel("q", Keys.Quit) + "                     quit",
		"  Esc                            back (or close overlay)",
		"  " + keyLabel(",", Keys.OpenConfig) + "                            open config (save writes the config file only; flags/env still win)",
		"  Ctrl+K                          global search (issues / projects / docs)",
		"  Ctrl+N                          global actions: new issue / new project / search",
	}
	if m.view == viewPlan {
		lines = append(lines,
			"New plan:",
			"  Tab / Shift+Tab           next / previous field",
			"  "+sendLabel()+"         create plan",
			"  Esc                        cancel (asks if dirty)",
			"  ↑/↓ j/k                   choose status / priority",
			"",
		)
	}
	if isWorkspaceScreen(m.currentScreen) {
		lines = append(lines,
			"Workspace:",
			"  ↑/↓ j/k                   move / scroll",
			"  g / G                     first / last",
			"  PgUp / PgDn               page",
			"  Enter                     open",
			"  a                         switch Runs/Activity or Members/Runs",
			"  f                         filter by status (agents, runs)",
			"  /                         search",
			"  r                         refresh",
			"  Esc / b                    back",
			"",
		)
		switch m.currentScreen {
		case ScreenAgents:
			lines = append(lines, "Agents:", "  f filter by status · / search by name")
		case ScreenSquads:
			lines = append(lines, "Squads:", "  / search by name · Enter member -> agent")
		case ScreenRuns:
			lines = append(lines, "Runs:", "  f filter by status · / search by id, issue or agent")
		case ScreenChat:
			lines = append(lines, "Chat:", "  c write · "+sendLabel()+" send · Esc cancel", "  "+sendLabel()+" asks \"Send and start a run?\" y/n — every send enqueues a run", "  1-9 quick action · g refresh quick actions · v voice (MULTICATUI_VOICE_CMD) · n restart session")
		case ScreenWorkspaces:
			lines = append(lines, "Workspaces:", "  Enter/s switch · e edit · d delete · l leave (y/n confirm) · form: Tab fields · Ctrl+S save")
		}
	}
	if m.view == viewDetail {
		lines = append(lines,
			"Issue detail:",
			"  ←/→ h/l                   previous / next tab (lists: previous / next screen; filter: dimension; picker: enter dir; preview: attachment)",
			"  c                              write a comment",
			"  a                              toggle comments / activity",
			"  Ctrl+S / Ctrl+Enter            send comment",
			"  e                              edit status / priority / assignee",
			"  R                              resolve / unresolve selected comment",
			"  P                              pin / unpin selected comment (pinned first)",
			"  U                              restore selected comment (unresolve + unpin)",
			"  Ctrl+A / Ctrl+I/V             attach file / clipboard image; Up = chip row (x/Del)",
			"  v / Enter (attachment row)     preview attachment",
			"  o                              open attachment externally",
			"  d                              download attachment",
			"  Esc / b                        back to list",
		)
	}
	if m.view == viewConfig {
		lines = append(lines,
			"Config:",
			"  Tab / Shift+Tab           next / previous field (Server URL, Token, Workspace ID)",
			"  Enter                     next field",
			"  Ctrl+S                     save to the config file (flags/env still win)",
			"  Esc / q                    back (asks if dirty)",
			"  Ctrl+U                     clear field · ←/→ Home/End move cursor",
			"  Token is shown only while its field is focused; saved values are masked.",
			"  Sign in by email: Tab to it, Enter, then Ctrl+S to send the code and verify it.",
			"",
		)
	}
	lines = append(lines,
		"Windows / split:",
		"  Enter (list)               open detail as floating window",
		"  \\                          toggle split (≥80 columns)",
		"  w / Shift+W                next / previous window",
		"  Alt+1..9                   jump to visible window",
		"  x                          close focused window/pane",
		"  z                          maximize/restore or collapse split",
		"  m / Shift+M                minimize / restore floating window",
		"  Ctrl+←/→                   resize split by 2 columns",
		"  Alt+←/→/↑/↓                move floating window by 2",
		"  q                          close topmost window, then quit",
		"",
	)
	lines = append(lines,
		"CLI commands (outside the TUI):",
		"  multicatui [flags]             open the TUI (needs a TTY)",
		"  multicatui --help              list subcommands and flags",
		"  multicatui version             print version information",
		"  multicatui help [command]      help for a subcommand",
		"  multicatui completion <shell>  generate shell completion",
		"  --server-url / --token / --workspace  override config (env: MULTICA_*)",
		"",
		"Screens (Ctrl+←/→ cycles all 14 from any view; digits jump to rail screens):",
	)
	n := 0
	for _, g := range railGroups {
		lines = append(lines, "  "+g.title+":")
		for _, e := range g.entries {
			n++
			s, _ := screenByID(e.id)
			lines = append(lines, fmt.Sprintf("    %d %s — %s", n, s.Title, e.desc))
		}
	}
	jump := map[ScreenID]string{ScreenMyIssues: "m", ScreenRuntimes: "u", ScreenAutopilots: "p", ScreenPlan: "n"}
	for _, s := range RegisteredScreens() {
		if k, ok := jump[s.ID]; ok {
			lines = append(lines, "  "+keyLabel(k, nil)+" "+s.Title)
		} else if s.ID == ScreenIssueDetail {
			lines = append(lines, "  Enter  "+s.Title+" (from Issues list)")
		}
	}
	lines = append(lines, "")
	lines = append(lines, "Status values (exactly as returned by the API):")
	for _, s := range Statuses {
		lines = append(lines, "  ["+s+"]")
	}
	return lines
}

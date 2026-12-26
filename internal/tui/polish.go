package tui

import (
	"os"
	"strings"

	"tuios.dev/loom"
)

// Visual polish (PRIV-176, spec PRIV-175). loom v0.2.2 only stores
// tml.Roles() + its own track/cursor/pill/heat roles, so spec's
// logical names map onto real loom roles here; every new colour is
// a spec value on one of those roles (see defaultPalette).

// polishRole maps a spec logical role to a loom role.
func polishRole(name string) string {
	switch name {
	case "win-title-active", "accent-bright":
		return "accent-bright"
	case "win-title-inactive":
		return "dim"
	case "win-edge-active":
		return "accent"
	case "win-edge-inactive":
		return "edge"
	case "win-body-active":
		return "fg"
	case "win-body-inactive":
		return "mute"
	case "scroll-thumb":
		return "dim" // spec §3: grey + weight, never purple
	case "scroll-track", "track":
		return loom.RoleTrack
	case "composer":
		return "info"
	case "shadow":
		return "heat1"
	case "warning-tint", "error-tint", "accent-tint", "success-tint",
		"series1", "series2", "series3", "series4", "series5", "series6",
		"fg", "dim", "mute", "edge", "accent", "success", "warning",
		"error", "info", "attention", "busy", "panel", "surface", "card", "canvas":
		return name
	}
	return name
}

func polishColor(p *loom.Palette, name string) interface {
	RGBA() (uint32, uint32, uint32, uint32)
} {
	if p == nil {
		return nil
	}
	c := p.Color(polishRole(name))
	if c == nil {
		return nil
	}
	return c
}

// iconMode: MULTICATUI_ICONS=unicode|ascii|text wins; NO_COLOR /
// TERM=dumb force ascii; default unicode.
func iconMode() string {
	if v := os.Getenv("MULTICATUI_ICONS"); v == "unicode" || v == "ascii" || v == "text" {
		return v
	}
	if monoFor(os.LookupEnv) {
		return "ascii"
	}
	return "unicode"
}

func statusIcon(status string) string {
	if iconMode() != "unicode" {
		switch strings.ToLower(status) {
		case "done", "completed":
			return "[done]"
		case "in_progress", "running":
			return "[ip]"
		case "in_review":
			return "[rev]"
		case "todo", "queued":
			return "[todo]"
		case "backlog":
			return "[bl]"
		case "blocked":
			return "[blck]"
		case "cancelled":
			return "[x]"
		default:
			return "[" + strings.ToLower(status) + "]"
		}
	}
	switch strings.ToLower(status) {
	case "done", "completed":
		return "✓"
	case "in_progress", "running":
		return "◐"
	case "in_review":
		return "◑"
	case "todo", "queued":
		return "○"
	case "backlog":
		return "◌"
	case "blocked":
		return "✕"
	case "cancelled":
		return "⊘"
	default:
		return "○"
	}
}

// statusLabel is icon + word, never icon alone (spec §2).
func statusLabel(status string, width int) string {
	if width < 44 {
		return statusIcon(status)
	}
	if status == "" {
		return ""
	}
	if strings.ToLower(status) == "cancelled" { // strikethrough, not colour alone (spec §2)
		word := ""
		for _, r := range status {
			word += string(r) + "̶"
		}
		return statusIcon(status) + " " + word
	}
	return statusIcon(status) + " " + status
}

func priorityIcon(priority string) string {
	if iconMode() != "unicode" {
		switch strings.ToLower(priority) {
		case "urgent":
			return "!"
		case "high":
			return "^"
		case "medium":
			return "v"
		case "low":
			return "-"
		default:
			return ""
		}
	}
	switch strings.ToLower(priority) {
	case "urgent":
		return "▲▲"
	case "high":
		return "▲"
	case "medium":
		return "▽"
	case "low":
		return "·"
	default:
		return ""
	}
}

func priorityLabel(priority string, width int) string {
	if priority == "" || priorityIcon(priority) == "" {
		return ""
	}
	if width < 44 {
		return priorityIcon(priority)
	}
	return priorityIcon(priority) + " " + priority
}

func typeIcon(kind string) string {
	if iconMode() != "unicode" {
		switch kind {
		case "agent":
			return "A"
		case "squad":
			return "S"
		case "run":
			return ">"
		case "project":
			return "#"
		case "skill":
			return "✦"
		case "runtime":
			return "@"
		case "autopilot":
			return "~"
		case "workspace":
			return "W"
		}
		return ""
	}
	switch kind {
	case "agent":
		return "◆"
	case "squad":
		return "◇"
	case "run":
		return "▶"
	case "project":
		return "■"
	case "skill":
		return "✦"
	case "runtime":
		return "◎"
	case "autopilot":
		return "↻"
	case "workspace":
		return "▣"
	}
	return ""
}

// winButtonIcon for min/max/restore/close title-bar buttons.
func winButtonIcon(action string) string {
	if iconMode() != "unicode" {
		switch action {
		case "min":
			return "-"
		case "max":
			return "+"
		case "restore":
			return "o"
		case "close":
			return "x"
		}
		return ""
	}
	switch action {
	case "min":
		return "▁" // low line: shrink to taskbar
	case "max":
		return "□" // square: fill the screen
	case "restore":
		return "◻" // square in square: back to previous size
	case "close":
		return "✕"
	}
	return ""
}

// Glyph helpers for sites that used to hard-code a unicode pictogram
// (and so rendered tofu in a mono font without it, or in NO_COLOR /
// TERM=dumb). Only glyphs present in DejaVu Sans Mono and Liberation
// Mono are used in unicode mode; ascii/text modes get plain ASCII.
// No emoji, chess, gear, dingbat or private-use glyphs.
func headingIcon() string { // screen heading marker
	if iconMode() == "unicode" {
		return "★"
	}
	return "*"
}

func cursorIcon() string { // focus / search caret
	if iconMode() == "unicode" {
		return "▸"
	}
	return ">"
}

func fieldIcon() string { // plan field value marker
	if iconMode() == "unicode" {
		return "▶"
	}
	return ">"
}

func errIcon() string {
	if iconMode() == "unicode" {
		return "✗"
	}
	return "x"
}

func attachIcon() string { // attachment row (was U+1F4CE, width 2, emoji font only)
	if iconMode() == "unicode" {
		return "▸"
	}
	return ">"
}

func dotIcon(on bool) string { // squad active-run dot
	if iconMode() != "unicode" {
		if on {
			return "*"
		}
		return "o"
	}
	if on {
		return "●"
	}
	return "○"
}

func shadowAllowed(width int) bool {
	return width >= 80 && depthFor(os.LookupEnv) != loom.Color16
}

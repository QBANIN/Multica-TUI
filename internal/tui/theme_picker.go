package tui

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/config"
)

const overlayTheme overlayKind = overlayHelp + 100

type themePickerState struct {
	items  []themeItem
	cursor int
	prev   string
}

func (m *Model) openThemePicker() {
	home, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()
	items := themeItems(themeLookupFn, home, cwd)
	cur, _ := themeValue(themeLookupFn, themeFlag, themeFileCfg)
	if cur == "" {
		cur = "dark"
	}
	idx := 0
	for i, it := range items {
		if it.name == cur {
			idx = i
		}
	}
	m.themePicker = themePickerState{items: items, cursor: idx, prev: cur}
	m.overlay = overlayTheme
	setThemePreview(items[idx].name)
}

func (m Model) handleThemeKey(key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.themePicker.cursor > 0 {
			m.themePicker.cursor--
		}
	case "down", "j":
		if m.themePicker.cursor < len(m.themePicker.items)-1 {
			m.themePicker.cursor++
		}
	case "g":
		m.themePicker.cursor = 0
	case "G":
		m.themePicker.cursor = len(m.themePicker.items) - 1
	case "enter":
		name := m.themePicker.items[m.themePicker.cursor].name
		m.overlay = overlayNone
		themePreview = ""
		if m.themeSave != nil {
			cfg := m.themeCfg
			if m.config.reload != nil {
				if fresh, _, err := m.config.reload(); err == nil {
					cfg = fresh // don't clobber fields edited in config screen since WithTheme
				}
			}
			cfg.Theme = name
			if err := m.themeSave(cfg); err != nil {
				m.notice = "theme save failed: " + err.Error()
				setThemeSources(themeFlag, m.themeCfg.Theme)
				return m, nil
			}
		}
		setThemeSources(themeFlag, name)
		m.themeCfg.Theme = name
		m.config.effective.Theme = name // configSave() reads effective.Theme
		m.notice = "theme: " + name
		return m, nil
	case "esc", "t", "q":
		m.overlay = overlayNone
		setThemeSources(themeFlag, themeFileCfg)
		return m, nil
	}
	if m.themePicker.cursor < len(m.themePicker.items) {
		setThemePreview(m.themePicker.items[m.themePicker.cursor].name)
	}
	return m, nil
}

func (m Model) themePickerLines() []rootLine {
	lines := []rootLine{singleLine("Motywy (podgląd na żywo)", "accent")}
	eff, origin := themeValue(themeLookupFn, themeFlag, themeFileCfg)
	if eff == "" {
		eff = "dark"
	}
	lines = append(lines, singleLine("źródło: "+origin, "dim"))
	for i, it := range m.themePicker.items {
		mark := "  "
		if it.name == m.themePicker.prev {
			mark = "● "
		}
		cur := "  "
		if i == m.themePicker.cursor {
			cur = "> "
		}
		role := "fg"
		if i == m.themePicker.cursor {
			role = "accent"
		}
		lines = append(lines, singleLine(fmt.Sprintf("%s%s%s  %s", cur, mark, it.name, it.source), role))
	}
	if monoFor(themeLookupFn) {
		lines = append(lines, singleLine("mono (NO_COLOR) — podgląd kolorów niedostępny", "dim"))
	}
	lines = append(lines, singleLine("↑/↓ nawigacja  enter zatwierdź  esc anuluj", "dim"))
	return lines
}

func (m Model) WithTheme(cfg config.Config, save func(config.Config) error) Model {
	m.themeCfg, m.themeSave = cfg, save
	if cfg.AnimationsSet {
		m.animationsEnabled = cfg.Animations
	}
	return m
}

func themeEditing(m Model) bool {
	if m.overlay != overlayNone || m.preview.open || m.picker {
		return true
	}
	switch m.view {
	case viewConfig:
		return m.config.mode == configEditing && m.config.focus != configLogin
	case viewPlan:
		return true
	case viewDetail:
		return m.detailMode != detailBrowse
	}
	if isWorkspaceScreen(m.currentScreen) && m.wsMode == wsChatComposer {
		return true
	}
	if m.multiActive() {
		if w := m.multi.focused(); w != nil && w.kind == winDetail && m.detailMode != detailBrowse {
			return true
		}
	}
	return false
}

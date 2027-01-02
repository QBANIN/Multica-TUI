package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// Submenu (PRIV-358 §2): rail → area submenu → screen, max depth 2.
// Opened with →/l on a list screen, closed with ←/h/Esc (one Esc =
// one level). Dropdown: row actions only (Space on Issues), cursor
// stays on the row after a choice.

// openSubmenu opens the submenu for the current screen's area.
func (m Model) openSubmenu() (Model, tea.Cmd) {
	a, ok := areaOf(m.currentScreen)
	if !ok || len(a.Screens) < 1 {
		return m, nil
	}
	m.submenuOpen = true
	m.submenuArea = a
	m.submenuCursor = 0
	for i, id := range a.Screens {
		if id == m.currentScreen {
			m.submenuCursor = i
		}
	}
	return m, nil
}

func (m Model) submenuLines(width int) []string {
	lines := []string{headingIcon() + " " + m.submenuArea.Title + " ›"}
	for i, id := range m.submenuArea.Screens {
		prefix := "  "
		if i == m.submenuCursor {
			prefix = "❯ "
		} else if id == m.currentScreen {
			prefix = "▸ "
		}
		lines = append(lines, truncateRunes(prefix+screenTitle(id), max(0, width-4)))
	}
	lines = append(lines, "", "↑/↓ move · →/Enter open · ←/Esc back")
	return lines
}

func (m Model) handleSubmenuKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch {
	case matches(Keys.Close, key) || key == "left" || key == "h":
		m.submenuOpen = false
	case matches(Keys.Up, key):
		if m.submenuCursor > 0 {
			m.submenuCursor--
		}
	case matches(Keys.Down, key):
		if m.submenuCursor < len(m.submenuArea.Screens)-1 {
			m.submenuCursor++
		}
	case key == "right" || key == "l" || matches(Keys.Enter, key):
		id := m.submenuArea.Screens[m.submenuCursor]
		m.submenuOpen = false
		return m.gotoScreen(id)
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Quit, key):
		return m, tea.Quit
	}
	return m, nil
}

// dropdown actions for the Issues row under the cursor.
var dropdownActions = []string{"Open", "Edit", "Archive", "⚠ Delete…"}

func (m Model) openDropdown() (Model, tea.Cmd) {
	if len(m.filtered()) == 0 {
		return m, nil
	}
	m.dropdownOpen, m.dropdownCursor = true, 0
	return m, nil
}

func (m Model) dropdownLines(width int) []string {
	lines := []string{headingIcon() + " Row actions"}
	for i, a := range dropdownActions {
		prefix := "  "
		if i == m.dropdownCursor {
			prefix = "❯ "
		}
		lines = append(lines, truncateRunes(prefix+a, max(0, width-4)))
	}
	lines = append(lines, "", "↑/↓ choose · Enter confirm · Esc close · cursor stays on row")
	return lines
}

func (m Model) handleDropdownKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch {
	case matches(Keys.Quit, key):
		return m, tea.Quit
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Close, key) || key == " ":
		m.dropdownOpen = false
	case matches(Keys.Up, key):
		if m.dropdownCursor > 0 {
			m.dropdownCursor--
		}
	case matches(Keys.Down, key):
		if m.dropdownCursor < len(dropdownActions)-1 {
			m.dropdownCursor++
		}
	case matches(Keys.Enter, key):
		action := m.dropdownCursor
		m.dropdownOpen = false
		switch action {
		case 0: // Open
			if f := m.filtered(); len(f) > 0 && m.cursor < len(f) {
				m2, cmd := m.openDetail(f[m.cursor])
				m2.backStack = append(m2.backStack, ScreenIssues)
				return m2, cmd
			}
		case 1: // Edit: open detail (edit bar lives there)
			if f := m.filtered(); len(f) > 0 && m.cursor < len(f) {
				m2, cmd := m.openDetail(f[m.cursor])
				m2.backStack = append(m2.backStack, ScreenIssues)
				return m2, cmd
			}
		case 2: // Archive: non-destructive notice (no API call here)
			m.notice = "Archive: not wired to API yet"
		case 3: // Delete: confirm modal, cursor stays
			m.pushOverlay(overlayConfirm)
		}
	}
	return m, nil
}

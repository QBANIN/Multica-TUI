package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/config"
)

// Settings sections (PRIV-358 §3). The hub lists sections; each section
// is its own screen with its own focus set. The connection wizard
// (Lead addition) is a fourth hub row reusing Server fields.
type settingsSection int

const (
	sectionHub settingsSection = iota
	sectionServer
	sectionNotifications
	sectionAppearance
	sectionWizard
)

func (s settingsSection) title() string {
	switch s {
	case sectionServer:
		return "Server & access"
	case sectionNotifications:
		return "Notifications"
	case sectionAppearance:
		return "Appearance"
	case sectionWizard:
		return "Connection wizard"
	default:
		return "Settings"
	}
}

// sectionFields returns the configField focus set for a section.
func (s settingsSection) fields() []configField {
	switch s {
	case sectionServer:
		return []configField{configServer, configToken, configWorkspace, configNotifMaster, configNotifRun, configNotifChat, configNotifAPI, configNotifPriority, configNotifTest, configLogin}
	case sectionNotifications:
		return []configField{configNotifMaster, configNotifRun, configNotifChat, configNotifAPI, configNotifPriority, configNotifTest}
	default:
		return nil
	}
}

func (m Model) sectionDirty(s settingsSection) bool {
	switch s {
	case sectionServer, sectionWizard:
		return m.config.values != m.config.snapshot
	case sectionNotifications:
		return m.config.notif != m.config.notifSnap
	default:
		return false
	}
}

// openSettingsHub is the `,` entry point: hub first, not the flat form.
func (m Model) openSettingsHub() (Model, tea.Cmd) {
	m2, _ := m.openConfig()
	m2.config.section = sectionHub
	m2.config.hubCursor = 0
	m2.config.pendingG = false
	return m2, nil
}

func (m Model) settingsSectionBack() (Model, tea.Cmd) {
	if m.sectionDirty(m.config.section) {
		m.config.mode = configDiscard
		m.config.discardToHub, m.config.discardToStep = true, -1
		return m, nil
	}
	m.config.section = sectionHub
	return m, nil
}

func (m Model) openSection(s settingsSection) Model {
	m.config.section = s
	m.config.pendingG = false
	if f := s.fields(); len(f) > 0 {
		m.config.focus = f[0]
	}
	if s == sectionWizard {
		m.config.wizardStep = 0
		m.config.focus = configServer
		m.config.connStatus = "unknown"
	}
	return m
}

// configSaveSection saves only the current section. Server keeps the
// legacy full validation + configSaved flow; Notifications saves
// without requiring a token.
func (m Model) configSaveSection() (Model, tea.Cmd) {
	if m.config.section == sectionNotifications {
		c := &m.config
		if c.save == nil {
			c.errMsg = "no save function"
			return m, nil
		}
		// Save server fields from snapshot: a Notifications save must not
		// silently persist unsaved Server edits (PRIV-360 review).
		if err := c.save(config.Config{ServerURL: c.snapshot[0], Token: c.snapshot[1], WorkspaceID: c.snapshot[2], AppURL: c.appURL, Theme: c.effective.Theme, Notifications: c.notif}); err != nil {
			c.errMsg = "Could not save to " + c.savePath + ": " + err.Error()
			return m, nil
		}
		c.notifSnap, c.errMsg = c.notif, ""
		m.notice = "Saved ✓"
		return m, nil
	}
	return m.configSave()
}

// hubLines renders the Settings hub (mockup 5). Badges: ● when the
// section is dirty, ⚠ when a field error is pending.
func (m Model) hubLines(width int) []string {
	rows := []struct {
		sec   settingsSection
		label string
	}{
		{sectionServer, "Server & access"},
		{sectionNotifications, "Notifications"},
		{sectionAppearance, "Appearance"},
		{sectionWizard, "Connection wizard"},
	}
	lines := []string{headingIcon() + " Settings"}
	if m.config.connStatus == "connected" {
		lines = append(lines, "● Connected to "+m.config.values[0])
	} else if m.config.connStatus == "failed" {
		lines = append(lines, "⚠ Not connected: "+m.config.connErr)
	} else {
		lines = append(lines, "· Connection status unknown — run the wizard (g w)")
	}
	lines = append(lines, "")
	for i, r := range rows {
		prefix := "  "
		if i == m.config.hubCursor {
			prefix = "❯ "
		}
		badge := ""
		if r.sec == sectionServer || r.sec == sectionWizard {
			if m.sectionDirty(sectionServer) {
				badge = "  ● changed"
			} else if len(m.config.fieldErr) > 0 {
				badge = "  ⚠ error"
			}
		} else if r.sec == sectionNotifications && m.sectionDirty(sectionNotifications) {
			badge = "  ● changed"
		}
		lines = append(lines, truncateRunes(prefix+r.label+badge, max(0, width-4)))
	}
	if m.config.errMsg != "" {
		lines = append(lines, "", m.configErrRow("", m.config.errMsg))
	}
	return lines
}

func (m Model) appearanceLines(width int) []string {
	theme := m.config.effective.Theme
	if theme == "" {
		theme = "dark"
	}
	lines := []string{
		headingIcon() + " Appearance",
		"Current theme: " + theme,
		"",
		"Enter / t — open theme picker (↑/↓ preview, Enter save, Esc cancel)",
		"NO_COLOR / TERM=dumb — mono palette, markers ▸ ❯ · ⚠ ● stay.",
	}
	for i := range lines {
		lines[i] = truncateRunes(lines[i], max(0, width-4))
	}
	return lines
}

func (m Model) handleHubKey(msg keyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+right" {
		return m.switchRelative(1)
	}
	if key == "ctrl+left" {
		return m.switchRelative(-1)
	}
	if m.config.pendingG {
		m.config.pendingG = false
		switch key {
		case "s":
			return m.openSection(sectionServer), nil
		case "n":
			return m.openSection(sectionNotifications), nil
		case "a":
			return m.openSection(sectionAppearance), nil
		case "w":
			return m.openSection(sectionWizard), nil
		}
		return m, nil
	}
	switch {
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		return m.configBack()
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case key == "g":
		m.config.pendingG = true
	case matches(Keys.Up, key):
		if m.config.hubCursor > 0 {
			m.config.hubCursor--
		}
	case matches(Keys.Down, key):
		if m.config.hubCursor < 3 {
			m.config.hubCursor++
		}
	case matches(Keys.Enter, key):
		switch m.config.hubCursor {
		case 0:
			return m.openSection(sectionServer), nil
		case 1:
			return m.openSection(sectionNotifications), nil
		case 2:
			return m.openSection(sectionAppearance), nil
		case 3:
			return m.openSection(sectionWizard), nil
		}
	case key == "1", key == "2", key == "3", key == "4":
		return m.openSection(settingsSection(int(sectionHub) + int(key[0]-'1') + 1)), nil
	}
	return m, nil
}

func (m Model) handleAppearanceKey(msg keyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "t":
		m.openThemePicker()
	case "esc", "q":
		m.config.section = sectionHub
	case "?":
		m.overlay = overlayHelp
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func settingsFooter(m Model) string {
	switch m.config.section {
	case sectionHub:
		if m.width < 40 {
			return "↑/↓ Enter · Esc · ? · q"
		}
		return "↑/↓ move · Enter open · g s/n/a/w jump · Esc back · ? help · q quit"
	case sectionAppearance:
		return "Enter/t theme picker · Esc back · ? help · q quit"
	case sectionWizard:
		return wizardFooter(m)
	default:
		return configFooterText(m.width, m)
	}
}

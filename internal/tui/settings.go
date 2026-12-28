package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Settings screen (PRIV-233, matrix rows 84, 85, 90, 91): account
// profile / GitHub / TOTP / delete, preferences (theme, language,
// timezone via updateMe), server notification preferences, and
// taxonomy (labels, issue statuses, properties). Data through
// injected funcs; run.go wires the real API client.

const (
	settingsTabAccount = iota
	settingsTabPrefs
	settingsTabNotifications
	settingsTabTaxonomy
	settingsTabWorkspace
)

const (
	stBrowse = iota
	stAccountForm
	stTotpSetup
	stTotpConfirm
	stTotpDisable
	stDeleteForm
	stTaxForm
	stTaxConfirm
	stDeleteConfirm
	stWorkspaceForm
	stPrefChat
	stShortcutCapture
)

type settingsLoadedMsg struct {
	me        api.User
	workspace api.Workspace
	tf        api.TwoFactorStatus
	notif     api.NotificationPreferences
	labels    []api.Label
	statuses  []api.IssueStatusEntry
	props     []api.IssueProperty
	prefs     api.UserPreferences
	err       error
}

type settingsActionMsg struct {
	me        api.User
	workspace api.Workspace
	tf        api.TwoFactorStatus
	setup     api.TotpSetup
	notif     api.NotificationPreferences
	labels    []api.Label
	statuses  []api.IssueStatusEntry
	props     []api.IssueProperty
	recovery  []string
	notice    string
	prefs     api.UserPreferences
	err       error
	refresh   bool
	ghURL     string
}

func (m Model) settingsEnterCmd() tea.Cmd {
	getMe, tf, notif, labels, statuses, props, prefsGet := m.stGetMe, m.stTFStatus, m.stNotifGet, m.stLabels, m.stStatuses, m.stProps, m.stPrefsGet
	getWS, wsID := m.stGetWorkspace, m.workspaceID
	return func() tea.Msg {
		var msg settingsLoadedMsg
		if getMe == nil {
			msg.err = fmt.Errorf("no settings functions")
			return msg
		}
		msg.me, msg.err = getMe(context.Background())
		if msg.err != nil {
			return msg
		}
		if getWS != nil && wsID != "" {
			if ws, err := getWS(context.Background(), wsID); err == nil {
				msg.workspace = ws
			}
		}
		if tf != nil {
			msg.tf, msg.err = tf(context.Background())
		}
		if msg.err != nil {
			return msg
		}
		if notif != nil {
			msg.notif, msg.err = notif(context.Background())
		}
		if msg.err != nil {
			return msg
		}
		if labels != nil {
			msg.labels, msg.err = labels(context.Background())
		}
		if msg.err != nil {
			return msg
		}
		if statuses != nil {
			msg.statuses, msg.err = statuses(context.Background())
		}
		if msg.err != nil {
			return msg
		}
		if props != nil {
			msg.props, msg.err = props(context.Background())
		}
		if msg.err != nil {
			return msg
		}
		if prefsGet != nil {
			msg.prefs, msg.err = prefsGet(context.Background())
		}
		return msg
	}
}

func (m Model) applySettingsLoaded(msg settingsLoadedMsg) (Model, tea.Cmd) {
	m.settingsLoading, m.settingsErr = false, msg.err
	if msg.err != nil {
		return m, nil
	}
	m.settingsFetched = true
	m.settingsMe, m.settingsTF = msg.me, msg.tf
	if msg.workspace.ID != "" {
		m.settingsWorkspace = msg.workspace
	}
	m.settingsLabels, m.settingsStatuses, m.settingsProps = msg.labels, msg.statuses, msg.props
	m.applyPrefs(msg.prefs)
	if msg.notif.Preferences != nil {
		m.settingsNotif = msg.notif.Preferences
		m.settingsNotifDraft = clonePrefs(msg.notif.Preferences)
	}
	m.settingsCursor = 0
	return m, nil
}

func (m Model) applySettingsAction(msg settingsActionMsg) (Model, tea.Cmd) {
	m.settingsLoading = false
	if msg.err != nil {
		m.settingsErr = msg.err
		return m, nil
	}
	m.settingsErr = nil
	if msg.me.ID != "" {
		m.settingsMe = msg.me
	}
	if msg.workspace.ID != "" {
		m.settingsWorkspace = msg.workspace
	}
	if msg.ghURL != "" {
		m.settingsGHURL = msg.ghURL
	}
	if msg.notice != "" {
		m.settingsNotice = msg.notice
	}
	if msg.recovery != nil {
		m.settingsRecovery = msg.recovery
	}
	if msg.tf.Available || msg.tf.Enabled || msg.tf.TotpEnabled {
		m.settingsTF = msg.tf
	}
	if msg.setup.Secret != "" {
		m.settingsTotp = msg.setup
	}
	if msg.notif.Preferences != nil {
		m.settingsNotif = msg.notif.Preferences
		m.settingsNotifDraft = clonePrefs(msg.notif.Preferences)
	}
	if msg.labels != nil {
		m.settingsLabels = msg.labels
	}
	if msg.statuses != nil {
		m.settingsStatuses = msg.statuses
	}
	if msg.props != nil {
		m.settingsProps = msg.props
	}
	if msg.prefs.Font != "" || msg.prefs.Density != "" || msg.prefs.Layout != "" || msg.prefs.Shortcuts != nil || msg.notice == "Preferences saved" {
		m.applyPrefs(msg.prefs)
	}
	if msg.refresh {
		return m, m.settingsEnterCmd()
	}
	return m, nil
}

// Editable preference rows (PRIV-286): enum rows cycle with
// left/right, chat_agents edits as text, shortcut rows capture a key.
var prefEnumRows = []struct {
	name string
	opts []string
}{{"Font", api.PreferenceFonts}, {"Font size", api.PreferenceFontSizes}, {"Density", api.PreferenceDensities}, {"Region", api.PreferenceRegions}, {"Layout", api.PreferenceLayouts}}

var shortcutActions = []string{"up", "down", "refresh", "help", "quit", "filter", "search", "global_search", "global_actions"}

// prefRowCount is enum rows + chat agents + one row per shortcut.
func prefRowCount() int { return len(prefEnumRows) + 1 + len(shortcutActions) }

func (m *Model) applyPrefs(p api.UserPreferences) {
	m.settingsPrefs = p
	m.settingsPrefsDraft = p
	if p.Shortcuts == nil {
		p.Shortcuts = map[string]string{}
	}
	m.settingsPrefsDraft.Shortcuts = cloneShortcuts(p.Shortcuts)
	m.keyOverrides = cloneShortcuts(p.Shortcuts)
	m.settingsPrefChat.SetValue(strings.Join(p.ChatAgents, ","))
}

func cloneShortcuts(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cycleValue(opts []string, cur string, delta int) string {
	i := 0
	for j, v := range opts {
		if v == cur {
			i = j
		}
	}
	return opts[(i+delta+len(opts))%len(opts)]
}

func parseChatAgents(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (m Model) settingsPrefsKey(key string) (Model, tea.Cmd, bool) {
	if m.settingsPrefCapture != "" {
		return m, nil, true // handled by stShortcutCapture mode
	}
	if m.settingsCursor >= prefRowCount() {
		return m, nil, true
	}
	switch key {
	case "left", "h":
		m.cyclePrefRow(-1)
	case "right", "l":
		m.cyclePrefRow(1)
	case "e":
		if m.settingsCursor == len(prefEnumRows) {
			m.settingsMode = stPrefChat
			m.settingsPrefChat.Focus()
		} else if m.settingsCursor > len(prefEnumRows) {
			m.settingsPrefCapture = shortcutActions[m.settingsCursor-len(prefEnumRows)-1]
			m.settingsMode = stShortcutCapture
		}
	case "ctrl+s":
		p := m.settingsPrefsDraft
		p.ChatAgents = parseChatAgents(m.settingsPrefChat.Value())
		if m.stPrefsSet == nil {
			m.settingsErr = fmt.Errorf("no preferences function")
			return m, nil, true
		}
		m.settingsLoading = true
		return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
			out, err := m.stPrefsSet(context.Background(), p)
			return settingsActionMsg{prefs: out, notice: "Preferences saved"}, err
		}), true
	}
	return m, nil, true
}

func (m *Model) cyclePrefRow(delta int) {
	if m.settingsCursor >= len(prefEnumRows) {
		return
	}
	row := prefEnumRows[m.settingsCursor]
	next := cycleValue(row.opts, prefRowValue(m.settingsPrefsDraft, m.settingsCursor), delta)
	setPrefRowValue(&m.settingsPrefsDraft, m.settingsCursor, next)
}

func prefRowValue(p api.UserPreferences, row int) string {
	switch row {
	case 0:
		return p.Font
	case 1:
		return p.FontSize
	case 2:
		return p.Density
	case 3:
		return p.Region
	case 4:
		return p.Layout
	}
	return ""
}

func setPrefRowValue(p *api.UserPreferences, row int, v string) {
	switch row {
	case 0:
		p.Font = v
	case 1:
		p.FontSize = v
	case 2:
		p.Density = v
	case 3:
		p.Region = v
	case 4:
		p.Layout = v
	}
}

func (m Model) settingsPrefChatKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch msg.String() {
	case "esc":
		m.settingsMode = stBrowse
		return m, nil, true
	case "ctrl+s", "enter":
		m.settingsMode = stBrowse
		return m.settingsPrefsKey("ctrl+s")
	}
	var cmd tea.Cmd
	m.settingsPrefChat, cmd = updTA(m.settingsPrefChat, msg)
	return m, cmd, true
}

func (m Model) settingsShortcutCaptureKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	m.settingsMode = stBrowse
	if key == "esc" || key == "" {
		m.settingsPrefCapture = ""
		return m, nil, true
	}
	if m.settingsPrefsDraft.Shortcuts == nil {
		m.settingsPrefsDraft.Shortcuts = map[string]string{}
	}
	m.settingsPrefsDraft.Shortcuts[m.settingsPrefCapture] = key
	m.keyOverrides[m.settingsPrefCapture] = key
	m.settingsPrefCapture = ""
	return m, nil, true
}

func clonePrefs(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func strOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (m Model) settingsActionCmd(fn func() (settingsActionMsg, error)) tea.Cmd {
	return func() tea.Msg {
		msg, err := fn()
		msg.err = err
		return msg
	}
}

func (m Model) handleSettingsKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.settingsMode {
	case stAccountForm:
		return m.settingsAccountFormKey(msg)
	case stTotpSetup, stTotpConfirm, stTotpDisable, stDeleteForm:
		return m.settingsCodeKey(msg)
	case stTaxForm:
		return m.settingsTaxFormKey(msg)
	case stWorkspaceForm:
		return m.settingsWorkspaceFormKey(msg)
	case stPrefChat:
		return m.settingsPrefChatKey(msg)
	case stShortcutCapture:
		return m.settingsShortcutCaptureKey(msg)
	case stDeleteConfirm:
		switch key {
		case "y":
			m2, c := m.settingsDeleteDo()
			return m2, c, true
		case "n", "esc":
			m.settingsMode = stBrowse
		}
		return m, nil, true
	case stTaxConfirm:
		switch key {
		case "y":
			m2, c := m.settingsTaxDoConfirm()
			return m2, c, true
		case "n", "esc":
			m.settingsMode = stBrowse
		}
		return m, nil, true
	}
	switch {
	case key == "esc" || key == "ctrl+c":
		return m, nil, false
	case key == "tab":
		m.settingsTab = (m.settingsTab + 1) % 5
		m.settingsCursor = 0
		return m, nil, true
	case key == "shift+tab":
		m.settingsTab = (m.settingsTab + 4) % 5
		m.settingsCursor = 0
		return m, nil, true
	case len(key) == 1 && key >= "1" && key <= "5":
		m.settingsTab = int(key[0] - '1')
		m.settingsCursor = 0
		return m, nil, true
	case key == "up" || key == m.keyFor("up") || key == "k":
		if m.settingsCursor > 0 {
			m.settingsCursor--
		}
		return m, nil, true
	case key == "down" || key == m.keyFor("down") || key == "j":
		if max := m.settingsCursorMax(); m.settingsCursor < max {
			m.settingsCursor++
		}
		return m, nil, true
	case key == "r":
		m.settingsLoading = true
		return m, m.settingsEnterCmd(), true
	}
	switch m.settingsTab {
	case settingsTabAccount:
		return m.settingsAccountKey(key)
	case settingsTabPrefs:
		return m.settingsPrefsKey(key)
	case settingsTabNotifications:
		return m.settingsNotifKey(key)
	case settingsTabTaxonomy:
		return m.settingsTaxKey(key)
	case settingsTabWorkspace:
		return m.settingsWorkspaceKey(key)
	}
	return m, nil, false
}

func (m Model) settingsCursorMax() int {
	switch m.settingsTab {
	case settingsTabPrefs:
		return prefRowCount() - 1
	case settingsTabNotifications:
		return len(api.NotificationGroups) - 1
	case settingsTabTaxonomy:
		if n := m.settingsTaxCount(); n > 0 {
			return n - 1
		}
	}
	return 0
}

func (m Model) settingsAccountKey(key string) (Model, tea.Cmd, bool) {
	switch key {
	case "e":
		m.settingsMode = stAccountForm
		m.settingsFormFocus = 0
		m.settingsName.SetValue(m.settingsMe.Name)
		m.settingsDesc.SetValue(m.settingsMe.ProfileDescription)
		m.settingsTimezone.SetValue(strOrEmpty(m.settingsMe.Timezone))
		m.settingsLanguage.SetValue(strOrEmpty(m.settingsMe.Language))
		m.settingsGitName.SetValue(strOrEmpty(m.settingsMe.GitName))
		m.settingsGitEmail.SetValue(strOrEmpty(m.settingsMe.GitEmail))
		m.settingsName.Focus()
		return m, nil, true
	case "g":
		if m.stGHDisc != nil && m.settingsMe.GitHubLogin != nil && *m.settingsMe.GitHubLogin != "" {
			m.settingsLoading = true
			return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
				u, err := m.stGHDisc(context.Background())
				return settingsActionMsg{me: u, notice: "GitHub disconnected"}, err
			}), true
		}
		if m.stGHConnect != nil {
			m.settingsLoading = true
			return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
				r, err := m.stGHConnect(context.Background())
				if err != nil {
					return settingsActionMsg{}, err
				}
				return settingsActionMsg{ghURL: r.URL, notice: "GitHub connect URL: " + r.URL}, nil
			}), true
		}
	case "f":
		if m.settingsTF.TotpEnabled {
			m.settingsMode = stTotpDisable
			m.settingsCode.SetValue("")
			m.settingsCode.Focus()
		} else {
			m.settingsMode = stTotpSetup
			m.settingsCode.SetValue("")
			m.settingsCode.Focus()
		}
		return m, nil, true
	case "d":
		m.settingsMode = stDeleteForm
		m.settingsCode.SetValue("")
		m.settingsCode.Focus()
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) settingsAccountFormKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.settingsLoading {
		return m, nil, true
	}
	switch key {
	case "tab", "shift+tab":
		fields := []*textarea.Model{m.settingsName, m.settingsDesc, m.settingsTimezone, m.settingsLanguage, m.settingsGitName, m.settingsGitEmail}
		for _, f := range fields {
			f.Blur()
		}
		if key == "tab" {
			m.settingsFormFocus = (m.settingsFormFocus + 1) % len(fields)
		} else {
			m.settingsFormFocus = (m.settingsFormFocus + len(fields) - 1) % len(fields)
		}
		fields[m.settingsFormFocus].Focus()
		return m, nil, true
	case "ctrl+s":
		req := api.UpdateMeRequest{
			Name: m.settingsName.Value(), ProfileDescription: m.settingsDesc.Value(),
			Timezone: m.settingsTimezone.Value(), Language: m.settingsLanguage.Value(),
			GitName: m.settingsGitName.Value(), GitEmail: m.settingsGitEmail.Value(),
		}
		m.settingsLoading = true
		m.settingsMode = stBrowse
		return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
			u, err := m.stUpdateMe(context.Background(), req)
			return settingsActionMsg{me: u, notice: "Profile saved"}, err
		}), true
	case "esc":
		m.settingsMode = stBrowse
		return m, nil, true
	}
	fields := []*textarea.Model{m.settingsName, m.settingsDesc, m.settingsTimezone, m.settingsLanguage, m.settingsGitName, m.settingsGitEmail}
	// Locale (field 3) is a selectable list, not free text: arrows cycle
	// through api.SupportedLocales, typing is ignored.
	if m.settingsFormFocus == 3 {
		switch key {
		case "left":
			m.settingsLanguage.SetValue(cycle(api.SupportedLocales, m.settingsLanguage.Value(), -1))
		case "right":
			m.settingsLanguage.SetValue(cycle(api.SupportedLocales, m.settingsLanguage.Value(), 1))
		case "backspace":
			m.settingsLanguage.SetValue("")
		default:
			if len([]rune(key)) == 1 {
				return m, nil, true
			}
		}
		return m, nil, true
	}
	var cmd tea.Cmd
	fields[m.settingsFormFocus], cmd = updTA(fields[m.settingsFormFocus], msg)
	return m, cmd, true
}

func (m Model) settingsCodeKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.settingsLoading {
		return m, nil, true
	}
	switch key {
	case "esc":
		m.settingsMode = stBrowse
		return m, nil, true
	case "ctrl+s", "enter":
		code := m.settingsCode.Value()
		switch m.settingsMode {
		case stTotpSetup:
			if m.settingsTotp.Secret != "" {
				// Secret shown above: second Enter confirms with a fresh code.
				m.settingsMode = stTotpConfirm
				m.settingsCode.SetValue("")
				m.settingsCode.Focus()
				return m, nil, true
			}
			m.settingsLoading = true
			return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
				s, err := m.stTFSetup(context.Background(), code)
				return settingsActionMsg{setup: s, notice: "Scan secret with your authenticator, then press Enter and enter the 6-digit code"}, err
			}), true
		case stTotpConfirm:
			m.settingsLoading, m.settingsMode = true, stBrowse
			return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
				rc, err := m.stTFConfirm(context.Background(), code)
				return settingsActionMsg{recovery: rc, notice: "TOTP enabled"}, err
			}), true
		case stTotpDisable:
			m.settingsLoading, m.settingsMode = true, stBrowse
			return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
				s, err := m.stTFDisable(context.Background(), code)
				return settingsActionMsg{tf: s, notice: "TOTP disabled"}, err
			}), true
		case stDeleteForm:
			m.settingsMode = stDeleteConfirm
			return m, nil, true
		}
	case "up", "down":
		return m, nil, true
	}
	var cmd tea.Cmd
	m.settingsCode, cmd = updTA(m.settingsCode, msg)
	return m, cmd, true
}

func (m Model) hostWorkspaceID() string { return m.workspaceID }
func (m Model) settingsDeleteDo() (Model, tea.Cmd) {
	code := m.settingsCode.Value()
	m.settingsLoading, m.settingsMode = true, stBrowse
	return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
		err := m.stDeleteAcct(context.Background(), m.settingsMe.Email, code, []string{m.hostWorkspaceID()})
		return settingsActionMsg{notice: "Account deleted"}, err
	})
}

// Notification groups: space toggles draft, o cycles others_issues,
// Ctrl+S saves.
func (m Model) settingsNotifKey(key string) (Model, tea.Cmd, bool) {
	switch key {
	case " ":
		if m.settingsNotifDraft == nil {
			m.settingsNotifDraft = clonePrefs(m.settingsNotif)
		}
		if m.settingsCursor < len(api.NotificationGroups) {
			k := api.NotificationGroups[m.settingsCursor]
			if m.settingsNotifDraft[k] == "muted" {
				m.settingsNotifDraft[k] = "all"
			} else {
				m.settingsNotifDraft[k] = "muted"
			}
		}
	case "o":
		if m.settingsNotifDraft == nil {
			m.settingsNotifDraft = clonePrefs(m.settingsNotif)
		}
		if m.settingsNotifDraft["others_issues"] == "all" {
			m.settingsNotifDraft["others_issues"] = "key_updates"
		} else {
			m.settingsNotifDraft["others_issues"] = "all"
		}
	case "ctrl+s":
		draft := clonePrefs(m.settingsNotifDraft)
		m.settingsLoading = true
		return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
			p, err := m.stNotifSet(context.Background(), draft)
			return settingsActionMsg{notif: p, notice: "Notification preferences saved"}, err
		}), true
	}
	return m, nil, false
}

func (m Model) settingsTaxCount() int {
	switch m.settingsTaxKind {
	case 0:
		return len(m.settingsLabels)
	case 1:
		return len(m.settingsStatuses)
	default:
		return len(m.settingsProps)
	}
}

func (m Model) settingsTaxKey(key string) (Model, tea.Cmd, bool) {
	switch key {
	case "l", "L":
		m.settingsTaxKind = 0
		m.settingsCursor = 0
		return m, nil, true
	case "s", "S":
		m.settingsTaxKind = 1
		m.settingsCursor = 0
		return m, nil, true
	case "p", "P":
		m.settingsTaxKind = 2
		m.settingsCursor = 0
		return m, nil, true
	case "n":
		m.settingsTaxEdit, m.settingsTaxID = false, ""
		m.settingsTaxName.SetValue("")
		m.settingsTaxDesc.SetValue("")
		m.settingsTaxColor = "#6b7280"
		m.settingsTaxCategory = "unstarted"
		m.settingsTaxType = "text"
		m.settingsTaxFocus = 0
		m.settingsMode = stTaxForm
		m.settingsTaxName.Focus()
		return m, nil, true
	case "e":
		if m.settingsCursor >= m.settingsTaxCount() {
			return m, nil, true
		}
		m.settingsTaxEdit = true
		m.settingsTaxFocus = 0
		switch m.settingsTaxKind {
		case 0:
			l := m.settingsLabels[m.settingsCursor]
			m.settingsTaxID, m.settingsTaxColor = l.ID, l.Color
			m.settingsTaxName.SetValue(l.Name)
			m.settingsTaxDesc.SetValue(l.Description)
		case 1:
			s := m.settingsStatuses[m.settingsCursor]
			m.settingsTaxID, m.settingsTaxColor, m.settingsTaxCategory = s.ID, s.Color, s.Category
			m.settingsTaxName.SetValue(s.Name)
			m.settingsTaxDesc.SetValue(s.Description)
		default:
			p := m.settingsProps[m.settingsCursor]
			m.settingsTaxID, m.settingsTaxType = p.ID, p.Type
			m.settingsTaxName.SetValue(p.Name)
			m.settingsTaxDesc.SetValue(p.Description)
		}
		m.settingsMode = stTaxForm
		m.settingsTaxName.Focus()
		return m, nil, true
	case "d":
		if m.settingsCursor < m.settingsTaxCount() {
			m.settingsMode = stTaxConfirm
		}
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) settingsTaxFormKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.settingsLoading {
		return m, nil, true
	}
	switch key {
	case "tab", "shift+tab":
		for _, f := range []*textarea.Model{m.settingsTaxName, m.settingsTaxDesc} {
			f.Blur()
		}
		if key == "tab" {
			m.settingsTaxFocus = (m.settingsTaxFocus + 1) % 2
		} else {
			m.settingsTaxFocus = (m.settingsTaxFocus + 1) % 2
		}
		([]*textarea.Model{m.settingsTaxName, m.settingsTaxDesc})[m.settingsTaxFocus].Focus()
		return m, nil, true
	case "C":
		m.settingsTaxColor = cycle([]string{"#6b7280", "#ef4444", "#f59e0b", "#22c55e", "#3b82f6", "#a855f7"}, m.settingsTaxColor, 1)
		return m, nil, true
	case "Y":
		if m.settingsTaxKind == 1 {
			m.settingsTaxCategory = cycle(api.IssueStatusCategories, m.settingsTaxCategory, 1)
		} else if m.settingsTaxKind == 2 {
			m.settingsTaxType = cycle(api.IssuePropertyTypes, m.settingsTaxType, 1)
		}
		return m, nil, true
	case "ctrl+s":
		name, desc := m.settingsTaxName.Value(), m.settingsTaxDesc.Value()
		kind, edit, id := m.settingsTaxKind, m.settingsTaxEdit, m.settingsTaxID
		color, cat, typ := m.settingsTaxColor, m.settingsTaxCategory, m.settingsTaxType
		m.settingsLoading, m.settingsMode = true, stBrowse
		return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
			switch kind {
			case 0:
				if edit {
					l, err := m.stLabelUpdate(context.Background(), id, api.UpdateLabelRequest{Name: name, Description: desc, Color: color})
					_ = l
					return settingsActionMsg{notice: "Label updated", refresh: true}, err
				}
				_, err := m.stLabelCreate(context.Background(), api.CreateLabelRequest{ResourceType: "issue", Name: name, Description: desc, Color: color})
				return settingsActionMsg{notice: "Label created", refresh: true}, err
			case 1:
				if edit {
					_, err := m.stStatusUpdate(context.Background(), id, api.UpdateIssueStatusRequest{Name: name, Description: desc, Category: cat, Color: color})
					return settingsActionMsg{notice: "Status updated", refresh: true}, err
				}
				_, err := m.stStatusCreate(context.Background(), api.CreateIssueStatusRequest{Name: name, Description: desc, Category: cat, Color: color})
				return settingsActionMsg{notice: "Status created", refresh: true}, err
			default:
				if edit {
					_, err := m.stPropUpdate(context.Background(), id, api.UpdatePropertyRequest{Name: name, Description: desc})
					return settingsActionMsg{notice: "Property updated", refresh: true}, err
				}
				_, err := m.stPropCreate(context.Background(), api.CreatePropertyRequest{Name: name, Type: typ, Description: desc})
				return settingsActionMsg{notice: "Property created", refresh: true}, err
			}
		}), true
	case "esc":
		m.settingsMode = stBrowse
		return m, nil, true
	}
	fields := []*textarea.Model{m.settingsTaxName, m.settingsTaxDesc}
	var cmd tea.Cmd
	fields[m.settingsTaxFocus], cmd = updTA(fields[m.settingsTaxFocus], msg)
	return m, cmd, true
}

func (m Model) settingsTaxDoConfirm() (Model, tea.Cmd) {
	kind, id := m.settingsTaxKind, ""
	if m.settingsCursor < m.settingsTaxCount() {
		switch kind {
		case 0:
			id = m.settingsLabels[m.settingsCursor].ID
		case 1:
			id = m.settingsStatuses[m.settingsCursor].ID
		default:
			id = m.settingsProps[m.settingsCursor].ID
		}
	}
	m.settingsLoading, m.settingsMode = true, stBrowse
	return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
		switch kind {
		case 0:
			return settingsActionMsg{notice: "Label deleted", refresh: true}, m.stLabelDel(context.Background(), id)
		case 1:
			_, err := m.stStatusArch(context.Background(), id)
			return settingsActionMsg{notice: "Status archived", refresh: true}, err
		default:
			archived := true
			_, err := m.stPropUpdate(context.Background(), id, api.UpdatePropertyRequest{Archived: &archived})
			return settingsActionMsg{notice: "Property archived", refresh: true}, err
		}
	})
}

func (m Model) settingsLines(width, height int) []string {
	if m.settingsMode == stWorkspaceForm {
		return []string{
			"> Edit workspace",
			"Name: " + m.settingsWSName.Value(),
			"Description: " + m.settingsWSDesc.Value(),
			"Context: " + m.settingsWSContext.Value(),
			"Issue prefix: " + m.settingsWSPrefix.Value(),
			"Tab next field · Ctrl+S save · Esc cancel",
		}
	}
	if m.settingsMode == stAccountForm {
		return []string{
			"> Edit profile",
			"Name: " + m.settingsName.Value(),
			"Profile: " + m.settingsDesc.Value(),
			"Timezone: " + m.settingsTimezone.Value(),
			"Language: " + m.settingsLanguage.Value() + " (left/right choose)",
			"Git name: " + m.settingsGitName.Value(),
			"Git email: " + m.settingsGitEmail.Value(),
			"Tab next field · Ctrl+S save · Esc cancel",
		}
	}
	if m.settingsMode == stPrefChat {
		return []string{"> Chat agents (comma-separated IDs)", "Agents: " + m.settingsPrefChat.Value(), "Ctrl+S save · Esc cancel"}
	}
	if m.settingsMode == stShortcutCapture {
		return []string{"> Press a key for shortcut " + m.settingsPrefCapture, "Esc cancel"}
	}
	if m.settingsMode == stTaxForm {
		lines := []string{"> Taxonomy form"}
		lines = append(lines, "Name: "+m.settingsTaxName.Value(), "Description: "+m.settingsTaxDesc.Value())
		switch m.settingsTaxKind {
		case 0:
			lines = append(lines, "Color: "+m.settingsTaxColor+" (C to cycle)")
		case 1:
			lines = append(lines, "Color: "+m.settingsTaxColor+" (C) · Category: "+m.settingsTaxCategory+" (Y)")
		default:
			lines = append(lines, "Type: "+m.settingsTaxType+" (Y to cycle)")
		}
		return append(lines, "Tab next field · Ctrl+S save · Esc cancel")
	}
	if m.settingsMode == stDeleteConfirm {
		return []string{"> Delete account permanently?", "[y] confirm · [n] cancel"}
	}
	if m.settingsMode == stTaxConfirm {
		return []string{"> Delete/archive this entry?", "[y] confirm · [n] cancel"}
	}
	if m.settingsMode == stTotpSetup || m.settingsMode == stTotpConfirm || m.settingsMode == stTotpDisable || m.settingsMode == stDeleteForm {
		title := map[int]string{stTotpSetup: "> 2FA setup: enter email code", stTotpConfirm: "> 2FA confirm: enter 6-digit code", stTotpDisable: "> 2FA disable: enter 6-digit code", stDeleteForm: "> Delete account: enter email code"}[m.settingsMode]
		lines := []string{title, "Code: " + m.settingsCode.Value()}
		if m.settingsTotp.Secret != "" {
			lines = append(lines, "Secret: "+m.settingsTotp.Secret, "otpauth: "+m.settingsTotp.OtpAuthURL)
		}
		return append(lines, "Enter/Ctrl+S continue · Esc cancel")
	}
	if !m.settingsFetched {
		if m.settingsErr != nil {
			return []string{"> Settings", "Error: " + m.settingsErr.Error(), "r reload"}
		}
		return []string{"> Settings", "Loading…"}
	}
	if m.settingsErr != nil {
		// keep showing data below
	}
	header := []string{"> Settings · tab: 1 Account 2 Preferences 3 Notifications 4 Taxonomy 5 Workspace"}
	if m.settingsNotice != "" {
		header = append(header, m.settingsNotice)
	}
	if m.settingsErr != nil {
		header = append(header, "Error: "+m.settingsErr.Error())
	}
	switch m.settingsTab {
	case settingsTabAccount:
		gh := "—"
		if m.settingsMe.GitHubLogin != nil && *m.settingsMe.GitHubLogin != "" {
			gh = *m.settingsMe.GitHubLogin
		}
		totp := "disabled"
		if m.settingsTF.TotpEnabled {
			totp = fmt.Sprintf("enabled (recovery codes left: %d)", m.settingsTF.RecoveryCodesRemaining)
		}
		lines := append(header,
			fmt.Sprintf("Name: %s · Email: %s", m.settingsMe.Name, m.settingsMe.Email),
			"GitHub: "+gh, "Profile: "+m.settingsMe.ProfileDescription,
			"Timezone: "+strOrEmpty(m.settingsMe.Timezone)+" · Language: "+strOrEmpty(m.settingsMe.Language),
			"Git: "+strOrEmpty(m.settingsMe.GitName)+" <"+strOrEmpty(m.settingsMe.GitEmail)+">",
			"2FA (TOTP): "+totp,
		)
		if m.settingsGHURL != "" {
			lines = append(lines, "GitHub connect: "+m.settingsGHURL)
		}
		if len(m.settingsRecovery) > 0 {
			lines = append(lines, "Recovery codes (shown once):")
			lines = append(lines, m.settingsRecovery...)
		}
		return append(lines, "e edit · g GitHub connect/disconnect · f 2FA setup/disable TOTP · d delete account")
	case settingsTabPrefs:
		d := m.settingsPrefsDraft
		theme := m.themeCfg.Theme
		if theme == "" {
			theme = "default"
		}
		lines := append(header,
			"Preferences (GET/PATCH /api/me/preferences) — ↑/↓ select · ←/→ cycle · e edit · Ctrl+S save",
			"Theme: "+theme+" (t opens the theme picker) · Language: "+strOrEmpty(m.settingsMe.Language)+" · Timezone: "+strOrEmpty(m.settingsMe.Timezone),
			"Local notifications: "+notifState(m.notifCfg.Enabled),
		)
		values := []string{d.Font, d.FontSize, d.Density, d.Region, d.Layout}
		for i, row := range prefEnumRows {
			mark := " "
			if i == m.settingsCursor {
				mark = ">"
			}
			v := values[i]
			if v == "" {
				v = "default"
			}
			lines = append(lines, fmt.Sprintf("%s %s: %s", mark, row.name, v))
		}
		mark := " "
		if m.settingsCursor == len(prefEnumRows) {
			mark = ">"
		}
		lines = append(lines, fmt.Sprintf("%s Chat agents: %s (e to edit)", mark, m.settingsPrefChat.Value()))
		lines = append(lines, "Shortcuts (e to rebind, then Ctrl+S save):")
		for i, action := range shortcutActions {
			mark := " "
			if m.settingsCursor == len(prefEnumRows)+1+i {
				mark = ">"
			}
			bound := d.Shortcuts[action]
			if bound == "" {
				bound = "(default)"
			}
			lines = append(lines, fmt.Sprintf("%s %s: %s", mark, action, bound))
		}
		return lines
	case settingsTabNotifications:
		lines := append(header, "Server notification preferences (PATCH /api/notification-preferences)")
		draft := m.settingsNotifDraft
		if draft == nil {
			draft = m.settingsNotif
		}
		for i, k := range api.NotificationGroups {
			mark := " "
			if i == m.settingsCursor {
				mark = ">"
			}
			v := draft[k]
			if v == "" {
				v = "all"
			}
			lines = append(lines, fmt.Sprintf("%s %s: %s", mark, k, v))
		}
		lines = append(lines, fmt.Sprintf("others_issues: %s (o to cycle)", emptyOr(draft["others_issues"], "key_updates")))
		return append(lines, "space toggle all/muted · o others_issues · Ctrl+S save · r reload")
	case settingsTabTaxonomy:
		names := []string{"labels", "statuses", "properties"}
		lines := append(header, fmt.Sprintf("Taxonomy: %s (l/s/p switch kind) — n new · e edit · d delete/archive", names[m.settingsTaxKind]))
		switch m.settingsTaxKind {
		case 0:
			for i, l := range m.settingsLabels {
				mark := " "
				if i == m.settingsCursor {
					mark = ">"
				}
				lines = append(lines, fmt.Sprintf("%s %s %s %s (used %d)", mark, l.Color, l.Name, l.Description, l.UsageCount))
			}
		case 1:
			for i, s := range m.settingsStatuses {
				mark := " "
				if i == m.settingsCursor {
					mark = ">"
				}
				lines = append(lines, fmt.Sprintf("%s %s %s [%s]%s", mark, s.Color, s.Name, s.Category, sysMark(s.IsSystem)))
			}
		default:
			for i, p := range m.settingsProps {
				mark := " "
				if i == m.settingsCursor {
					mark = ">"
				}
				lines = append(lines, fmt.Sprintf("%s %s (%s)%s", mark, p.Name, p.Type, archMark(p.Archived)))
			}
		}
		if m.settingsTaxCount() == 0 {
			lines = append(lines, "(none)")
		}
		return lines
	case settingsTabWorkspace:
		return m.settingsWorkspaceLines()
	}
	return header
}

func notifState(b bool) string {
	if b {
		return "enabled"
	}
	return "disabled"
}

func emptyOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func sysMark(b bool) string {
	if b {
		return " (system)"
	}
	return ""
}

func archMark(b bool) string {
	if b {
		return " (archived)"
	}
	return ""
}

// settingsLoomRows renders the taxonomy list through loom when in browse
// mode, falling back to plain lines elsewhere.
func (m Model) settingsBody(width, height int) string {
	if m.settingsTab == settingsTabTaxonomy && m.settingsMode == stBrowse && m.settingsFetched && m.settingsTaxCount() > 0 {
		var rows []loomRow
		switch m.settingsTaxKind {
		case 0:
			for _, l := range m.settingsLabels {
				rows = append(rows, loomRow{cells: []loomCell{{text: l.Name}, {text: l.Color}, {text: fmt.Sprintf("used %d", l.UsageCount)}}})
			}
		case 1:
			for _, s := range m.settingsStatuses {
				rows = append(rows, loomRow{cells: []loomCell{{text: s.Name}, {text: s.Category}, {text: s.Color}}})
			}
		default:
			for _, p := range m.settingsProps {
				rows = append(rows, loomRow{cells: []loomCell{{text: p.Name}, {text: p.Type}}})
			}
		}
		return loomRowsBody(rows, m.settingsCursor, 0, width, height, func() string {
			return joinLines(m.settingsLines(width, height))
		})
	}
	lines := m.settingsLines(width, height)
	if len(lines) > height {
		lines = lines[:height]
	}
	return joinLines(lines)
}

var _ = strings.TrimSpace

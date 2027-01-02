package tui

import (
	"context"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/notify"
)

type configField int

const (
	configServer configField = iota
	configToken
	configWorkspace
	configNotifMaster
	configNotifRun
	configNotifChat
	configNotifAPI
	configNotifPriority
	configNotifTest
	configLogin
)

type loginPhase int

const (
	loginIdle loginPhase = iota
	loginEmail
	loginCode
)

type loginSentMsg struct{ err error }
type loginVerifiedMsg struct {
	token string
	err   error
}

type SendCodeFunc func(ctx context.Context, baseURL, email string) error
type VerifyCodeFunc func(ctx context.Context, baseURL, email, code string) (string, error)

type configMode int

const (
	configEditing configMode = iota
	configSaved
	configDiscard
)

// configApplyFunc builds the API client for a validated config and switches
// the model to the main screen (run.go). Kept as a func so tests can stub it.
type configApplyFunc func(Model, config.Config) (Model, tea.Cmd)

type configState struct {
	mode         configMode
	focus        configField
	values       [3]string
	cursors      [3]int
	snapshot     [3]string
	origins      [3]config.FieldOrigin
	fieldErr     map[configField]string
	errMsg       string // save/start error (editing state)
	warning      string // top-of-frame warning at startup
	savePath     string
	save         func(config.Config) error
	reload       func() (config.Config, []config.FieldOrigin, error)
	apply        configApplyFunc
	gate         bool // opened because startup config was incomplete
	returnScreen ScreenID
	returnDetail bool
	returnID     string
	shadow       string
	appURL       string // preserved from the loaded config on save
	effective    config.Config
	// Email login (api.SendCode/VerifyCode, same config.Save on success).
	loginPhase    loginPhase
	loginEmail    string
	loginCode     string
	loginCursor   int
	loginErr      string
	loginBusy     bool
	section       settingsSection
	hubCursor     int
	pendingG      bool
	discardToHub  bool
	discardToStep int // wizard discard: -1 hub, >=0 wizard step
	wizardStep    int
	connStatus    string
	connErr       string
	connTesting   bool
	connTest      connTestFunc
	notif         config.Notifications
	notifSnap     config.Notifications
	notifStatus   string
	notifBackend  notify.Backend
	notifDesktop  string
	sendCode      SendCodeFunc
	verifyCode    VerifyCodeFunc
}

var configLabels = [3]string{"Server URL", "Token", "Workspace ID (optional)"}

// WithConfig puts the model on the config screen prefilled from cfg.
// loadErr != nil means the config file could not be read/parsed: fields
// start empty (URL at the default) and the error is shown as the warning.
func (m Model) WithConfig(cfg config.Config, origins []config.FieldOrigin, savePath string, loadErr error, save func(config.Config) error, reload func() (config.Config, []config.FieldOrigin, error), apply configApplyFunc, gate bool) Model {
	c := configState{
		fieldErr:   map[configField]string{},
		savePath:   savePath,
		save:       save,
		reload:     reload,
		apply:      apply,
		gate:       gate,
		appURL:     cfg.AppURL,
		effective:  cfg,
		notif:      cfg.Notifications,
		sendCode:   api.SendCode,
		verifyCode: api.VerifyCode,
	}
	if loadErr != nil {
		c.values = [3]string{config.DefaultServerURL, "", ""}
		c.warning = loadErr.Error()
	} else {
		c.values = [3]string{cfg.ServerURL, cfg.Token, cfg.WorkspaceID}
		switch {
		case cfg.Token == "":
			c.warning = "Token is not set — configure to continue."
		case !config.ValidServerURL(cfg.ServerURL):
			c.warning = "Server URL is not an absolute http(s) URL."
		}
	}
	if c.notif.Urgency == "" {
		c.notif = config.DefaultNotifications()
	}
	c.notifSnap = c.notif
	c.notifDesktop = notify.DesktopName(os.Getenv)
	if c.notifBackend == nil {
		c.notifBackend = notify.NewDBusBackend()
	}
	c.notifStatus = notify.StatusText(c.notifBackend.HasOwner(), c.notifDesktop, os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "")
	c.snapshot = c.values
	for i := 0; i < 3 && i < len(origins); i++ {
		c.origins[i] = origins[i]
	}
	c.section = sectionServer
	m.config = c
	m.notifCfg = c.notif
	m.view, m.currentScreen = viewConfig, ScreenConfig
	m.overlay, m.notice, m.loading, m.fetched, m.err = overlayNone, "", false, false, nil
	return m
}

// openConfig (re-)opens the editor from the current effective config.
func (m Model) openConfig() (Model, tea.Cmd) {
	if m.view == viewConfig {
		return m, nil
	}
	c := m.config
	c.returnScreen, c.returnDetail, c.returnID = m.currentScreen, m.view == viewDetail, m.detailID
	c.gate, c.mode, c.focus, c.errMsg, c.shadow, c.warning = false, configEditing, configServer, "", "", ""
	c.section, c.hubCursor, c.pendingG, c.discardToHub, c.discardToStep = sectionHub, 0, false, false, -1
	c.fieldErr = map[configField]string{}
	if c.reload != nil {
		if cfg, origins, err := c.reload(); err == nil {
			c.values = [3]string{cfg.ServerURL, cfg.Token, cfg.WorkspaceID}
			if cfg.Notifications.Urgency != "" {
				c.notif = cfg.Notifications
			}
			c.effective, c.appURL = cfg, cfg.AppURL
			for i := 0; i < 3 && i < len(origins); i++ {
				c.origins[i] = origins[i]
			}
		} else {
			c.warning = err.Error()
		}
	}
	c.notifSnap = c.notif
	if c.notifBackend == nil {
		c.notifBackend = notify.NewDBusBackend()
	}
	c.notifStatus = notify.StatusText(c.notifBackend.HasOwner(), c.notifDesktop, os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "")
	c.snapshot = c.values
	c.cursors = [3]int{}
	m.config = c
	m.view, m.currentScreen, m.overlay = viewConfig, ScreenConfig, overlayNone
	return m, nil
}

func (m Model) configBack() (Model, tea.Cmd) {
	if m.config.section != sectionHub {
		return m.settingsSectionBack()
	}
	if m.config.gate {
		return m, tea.Quit
	}
	m.view, m.currentScreen = viewList, m.config.returnScreen
	if m.config.returnDetail {
		m.view, m.detailID = viewDetail, m.config.returnID
		return m, nil
	}
	m.restoreState()
	return m, nil
}

func (c configState) dirty() bool { return c.values != c.snapshot || c.notif != c.notifSnap }

func (c *configState) validateField(f configField) bool {
	switch f {
	case configServer:
		if !config.ValidServerURL(strings.TrimSpace(c.values[f])) {
			c.fieldErr[f] = "Server URL must be an absolute http(s) URL (e.g. https://api.multica.ai)."
		} else {
			delete(c.fieldErr, f)
			return true
		}
	case configToken:
		if strings.TrimSpace(c.values[f]) == "" {
			c.fieldErr[f] = "Token is required."
		} else {
			delete(c.fieldErr, f)
			return true
		}
	default: // workspace is optional and never blocks
		delete(c.fieldErr, f)
		return true
	}
	return false
}

func (m *Model) configMoveFocus(delta int) {
	fields := m.config.section.fields()
	if len(fields) == 0 {
		fields = []configField{configServer, configToken, configWorkspace, configNotifMaster, configNotifRun, configNotifChat, configNotifAPI, configNotifPriority, configNotifTest, configLogin}
	}
	idx := 0
	for i, f := range fields {
		if f == m.config.focus {
			idx = i
		}
	}
	if m.config.focus < configWorkspace {
		m.config.validateField(m.config.focus)
	}
	m.config.focus = fields[(idx+delta+len(fields))%len(fields)]
}

func (m *Model) refreshNotifStatus() {
	if m.config.notifBackend == nil {
		m.config.notifBackend = notify.NewDBusBackend()
	}
	if m.config.notifDesktop == "" {
		m.config.notifDesktop = notify.DesktopName(os.Getenv)
	}
	m.config.notifStatus = notify.StatusText(m.config.notifBackend.HasOwner(), m.config.notifDesktop, os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "")
}

func (m Model) notifToggle() Model {
	switch m.config.focus {
	case configNotifMaster:
		m.config.notif.Enabled = !m.config.notif.Enabled
	case configNotifRun:
		if m.config.notif.Enabled {
			m.config.notif.RunFinished = !m.config.notif.RunFinished
		}
	case configNotifChat:
		if m.config.notif.Enabled {
			m.config.notif.ChatMessage = !m.config.notif.ChatMessage
		}
	case configNotifAPI:
		if m.config.notif.Enabled {
			m.config.notif.APIError = !m.config.notif.APIError
		}
	}
	return m
}

func (m Model) notifCycle(delta int) Model {
	if !m.config.notif.Enabled {
		return m
	}
	order := []string{"low", "normal", "critical"}
	i := 0
	for j, v := range order {
		if v == m.config.notif.Urgency {
			i = j
		}
	}
	m.config.notif.Urgency = order[(i+delta+3)%3]
	return m
}

func (m Model) notifTest() (Model, tea.Cmd) {
	if m.config.notifBackend == nil {
		m.config.notifBackend = notify.NewDBusBackend()
	}
	be, urgency := m.config.notifBackend, notify.UrgencyByte(m.config.notif.Urgency)
	return m, func() tea.Msg {
		return notifyDoneMsg{test: true, err: be.Notify("Multica TUI", "Test notification — daemon OK", urgency)}
	}
}

type notifyDoneMsg struct {
	test bool
	err  error
}

func (m Model) handleNotifKey(key string) (Model, tea.Cmd) {
	switch {
	case matches(Keys.Send, key):
		return m.configSaveSection(), nil
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		return m.settingsSectionBack()
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Next, key):
		m.configMoveFocus(1)
	case matches(Keys.Prev, key):
		m.configMoveFocus(-1)
	}
	switch {
	case (key == "left" || key == "h") && m.config.focus == configNotifPriority:
		return m.notifCycle(-1), nil
	case (key == "right" || key == "l") && m.config.focus == configNotifPriority:
		return m.notifCycle(1), nil
	case matches(Keys.Enter, key):
		switch m.config.focus {
		case configNotifTest:
			return m.notifTest()
		case configNotifPriority:
			return m.notifCycle(1), nil
		default:
			return m.notifToggle(), nil
		}
	case key == " ":
		switch m.config.focus {
		case configNotifTest:
			return m.notifTest()
		case configNotifPriority:
			return m.notifCycle(1), nil
		default:
			return m.notifToggle(), nil
		}
	}
	return m, nil
}

func (m Model) handleConfigKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.config.loginPhase != loginIdle {
		return m.handleLoginKey(msg)
	}
	switch m.config.mode {
	case configDiscard:
		if key == "y" {
			if m.config.discardToStep >= 0 {
				m.config.wizardStep, m.config.mode, m.config.discardToStep = m.config.discardToStep, configEditing, -1
				return m, nil
			}
			if m.config.discardToHub {
				m.config.section, m.config.mode, m.config.discardToHub = sectionHub, configEditing, false
				return m, nil
			}
			return m.configBack()
		}
		m.config.mode = configEditing
		return m, nil
	case configSaved:
		switch {
		case matches(Keys.Enter, key):
			if m.config.gate {
				return m.configStart()
			}
			m.config.section, m.config.mode = sectionHub, configEditing
		case matches(Keys.Close, key):
			if m.config.gate {
				m.config.mode = configEditing
			} else {
				m.config.section, m.config.mode = sectionHub, configEditing
			}
		case matches(Keys.Quit, key):
			return m.configBack()
		case matches(Keys.Help, key):
			m.overlay = overlayHelp
		}
		return m, nil
	}
	switch m.config.section {
	case sectionHub:
		return m.handleHubKey(msg)
	case sectionWizard:
		return m.handleWizardKey(msg)
	case sectionAppearance:
		return m.handleAppearanceKey(msg)
	}
	// Editing.
	if m.config.focus == configLogin {
		switch {
		case matches(Keys.Enter, key):
			return m.configOpenLogin(), nil
		case matches(Keys.Close, key) || matches(Keys.Quit, key):
			return m.settingsSectionBack()
		case matches(Keys.Help, key):
			m.overlay = overlayHelp
		case matches(Keys.Next, key):
			m.configMoveFocus(1)
		case matches(Keys.Prev, key):
			m.configMoveFocus(-1)
		}
		return m, nil
	}
	if m.config.focus >= configNotifMaster && m.config.focus <= configNotifTest {
		return m.handleNotifKey(key)
	}
	switch {
	case matches(Keys.Send, key):
		return m.configSaveSection(), nil
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		return m.settingsSectionBack()
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Next, key): // Tab
		m.configMoveFocus(1)
	case matches(Keys.Prev, key): // Shift+Tab
		m.configMoveFocus(-1)
	case matches(Keys.Enter, key):
		m.configMoveFocus(1)
	case key == "ctrl+u":
		m.config.values[m.config.focus] = ""
		m.config.cursors[m.config.focus] = 0
	case key == "backspace":
		m.configEdit(-1, true)
	case key == "delete":
		m.configEdit(1, false)
	case key == "left":
		if m.config.cursors[m.config.focus] > 0 {
			m.config.cursors[m.config.focus]--
		}
	case key == "right":
		if m.config.cursors[m.config.focus] < len([]rune(m.config.values[m.config.focus])) {
			m.config.cursors[m.config.focus]++
		}
	case key == "home":
		m.config.cursors[m.config.focus] = 0
	case key == "end":
		m.config.cursors[m.config.focus] = len([]rune(m.config.values[m.config.focus]))
	case msg.Type == tea.KeySpace || msg.Type == tea.KeyRunes:
		for _, r := range msg.Runes {
			if r >= ' ' {
				m.configInsert(r)
			}
		}
	}
	return m, nil
}

func (m *Model) configInsert(r rune) {
	f := m.config.focus
	runes := []rune(m.config.values[f])
	cur := m.config.cursors[f]
	if cur > len(runes) {
		cur = len(runes)
	}
	m.config.values[f] = string(runes[:cur]) + string(r) + string(runes[cur:])
	m.config.cursors[f] = cur + 1
	delete(m.config.fieldErr, f)
}

// configEdit deletes one rune before (backspace) or at (delete) the cursor.
func (m *Model) configEdit(delta int, before bool) {
	f := m.config.focus
	runes := []rune(m.config.values[f])
	cur := m.config.cursors[f]
	if before {
		if cur == 0 {
			return
		}
		m.config.values[f] = string(runes[:cur-1]) + string(runes[cur:])
		m.config.cursors[f] = cur - 1
	} else {
		if cur >= len(runes) {
			return
		}
		m.config.values[f] = string(runes[:cur]) + string(runes[cur+1:])
	}
	delete(m.config.fieldErr, f)
}

func (m Model) configSave() Model {
	c := &m.config
	for i := range c.values {
		c.values[i] = strings.TrimSpace(c.values[i])
		c.cursors[i] = len([]rune(c.values[i]))
	}
	c.errMsg, c.fieldErr = "", map[configField]string{}
	for f := configField(0); f < 3; f++ {
		if !c.validateField(f) {
			c.focus = f
			return m
		}
	}
	if c.save == nil {
		c.errMsg = "no save function"
		return m
	}
	if err := c.save(config.Config{ServerURL: c.values[0], Token: c.values[1], WorkspaceID: c.values[2], AppURL: c.appURL, Theme: c.effective.Theme, Notifications: c.notif}); err != nil {
		c.errMsg = "Could not save to " + c.savePath + ": " + err.Error()
		return m
	}
	if c.reload != nil {
		if cfg, origins, err := c.reload(); err == nil {
			c.effective, c.appURL = cfg, cfg.AppURL
			for i := 0; i < 3 && i < len(origins); i++ {
				c.origins[i] = origins[i]
			}
			c.shadow = configShadow(c.origins)
		}
	}
	c.snapshot, c.notifSnap, c.mode = c.values, c.notif, configSaved
	m.refreshNotifStatus()
	return m
}

// Email sign-in: configOpenLogin validates the Server URL, then
// Ctrl+S sends the code (loginEmail) and verifies it (loginCode).
func (m Model) configOpenLogin() Model {
	if !config.ValidServerURL(strings.TrimSpace(m.config.values[configServer])) {
		m.config.fieldErr[configServer] = "Server URL must be an absolute http(s) URL (e.g. https://api.multica.ai)."
		m.config.focus = configServer
		return m
	}
	m.config.loginPhase, m.config.loginEmail, m.config.loginCode = loginEmail, "", ""
	m.config.loginCursor, m.config.loginErr, m.config.loginBusy = 0, "", false
	return m
}

func (m Model) handleLoginKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.config.loginBusy {
		return m, nil
	}
	switch {
	case matches(Keys.Send, key):
		return m.configLoginSubmit()
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		if m.config.loginPhase == loginCode {
			m.config.loginPhase, m.config.loginCode, m.config.loginErr = loginEmail, "", ""
		} else {
			m.config.loginPhase, m.config.loginErr = loginIdle, ""
		}
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case key == "ctrl+u":
		m.configLoginClear()
	case key == "backspace":
		m.configLoginEdit(true)
	case key == "delete":
		m.configLoginEdit(false)
	case key == "left":
		if m.config.loginCursor > 0 {
			m.config.loginCursor--
		}
	case key == "right":
		if m.config.loginCursor < len([]rune(m.configLoginValue())) {
			m.config.loginCursor++
		}
	case key == "home":
		m.config.loginCursor = 0
	case key == "end":
		m.config.loginCursor = len([]rune(m.configLoginValue()))
	case msg.Type == tea.KeySpace || msg.Type == tea.KeyRunes:
		for _, r := range msg.Runes {
			if r >= ' ' {
				m.configLoginInsert(r)
			}
		}
	}
	return m, nil
}

func (m Model) configLoginValue() string {
	if m.config.loginPhase == loginCode {
		return m.config.loginCode
	}
	return m.config.loginEmail
}

func (m *Model) configLoginInsert(r rune) {
	runes := []rune(m.configLoginValue())
	cur := m.config.loginCursor
	if cur > len(runes) {
		cur = len(runes)
	}
	v := string(runes[:cur]) + string(r) + string(runes[cur:])
	if m.config.loginPhase == loginCode {
		m.config.loginCode = v
	} else {
		m.config.loginEmail = v
	}
	m.config.loginCursor, m.config.loginErr = cur+1, ""
}

func (m *Model) configLoginEdit(before bool) {
	runes := []rune(m.configLoginValue())
	cur := m.config.loginCursor
	if before {
		if cur == 0 {
			return
		}
		m.config.loginCursor = cur - 1
		runes = append(runes[:cur-1], runes[cur:]...)
	} else {
		if cur >= len(runes) {
			return
		}
		runes = append(runes[:cur], runes[cur+1:]...)
	}
	if m.config.loginPhase == loginCode {
		m.config.loginCode = string(runes)
	} else {
		m.config.loginEmail = string(runes)
	}
	m.config.loginErr = ""
}

func (m *Model) configLoginClear() {
	if m.config.loginPhase == loginCode {
		m.config.loginCode = ""
	} else {
		m.config.loginEmail = ""
	}
	m.config.loginCursor, m.config.loginErr = 0, ""
}

func (m Model) configLoginSubmit() (Model, tea.Cmd) {
	c := &m.config
	base := strings.TrimSpace(c.values[configServer])
	if c.loginPhase == loginEmail {
		email := strings.TrimSpace(c.loginEmail)
		if email == "" {
			c.loginErr = "Email is required."
			return m, nil
		}
		local, domain, ok := strings.Cut(email, "@")
		if !ok || local == "" || !strings.Contains(domain, ".") {
			c.loginErr = "Enter a valid email address."
			return m, nil
		}
		if c.sendCode == nil {
			c.loginErr = "no send-code function"
			return m, nil
		}
		c.loginEmail, c.loginCursor, c.loginBusy, c.loginErr = email, len([]rune(email)), true, ""
		send := c.sendCode
		return m, func() tea.Msg { return loginSentMsg{err: send(context.Background(), base, email)} }
	}
	code := strings.TrimSpace(c.loginCode)
	if code == "" {
		c.loginErr = "Code is required."
		return m, nil
	}
	if c.verifyCode == nil {
		c.loginErr = "no verify-code function"
		return m, nil
	}
	c.loginCode, c.loginCursor, c.loginBusy, c.loginErr = code, len([]rune(code)), true, ""
	verify := c.verifyCode
	email := c.loginEmail
	return m, func() tea.Msg {
		token, err := verify(context.Background(), base, email, code)
		return loginVerifiedMsg{token: token, err: err}
	}
}

func (m Model) applyLoginSent(msg loginSentMsg) (Model, tea.Cmd) {
	m.config.loginBusy = false
	if msg.err != nil {
		m.config.loginPhase, m.config.loginErr = loginEmail, msg.err.Error()
		return m, nil
	}
	m.config.loginPhase, m.config.loginCode, m.config.loginCursor, m.config.loginErr = loginCode, "", 0, ""
	return m, nil
}

func (m Model) applyLoginVerified(msg loginVerifiedMsg) (Model, tea.Cmd) {
	m.config.loginBusy = false
	if msg.err != nil {
		m.config.loginPhase, m.config.loginErr = loginCode, msg.err.Error()
		return m, nil
	}
	// Same save path as a manual token: file only, then re-resolve.
	m.config.values[configServer] = strings.TrimSpace(m.config.values[configServer])
	m.config.values[configWorkspace] = strings.TrimSpace(m.config.values[configWorkspace])
	m.config.values[configToken] = msg.token
	m.config.cursors = [3]int{len([]rune(m.config.values[0])), len([]rune(msg.token)), len([]rune(m.config.values[2]))}
	if m.config.save != nil {
		if err := m.config.save(config.Config{ServerURL: m.config.values[0], Token: msg.token, WorkspaceID: m.config.values[2], AppURL: m.config.appURL}); err != nil {
			m.config.loginPhase, m.config.errMsg = loginIdle, "Could not save to "+m.config.savePath+": "+err.Error()
			return m, nil
		}
	}
	if m.config.reload != nil {
		if cfg, origins, err := m.config.reload(); err == nil {
			m.config.effective, m.config.appURL = cfg, cfg.AppURL
			for i := 0; i < 3 && i < len(origins); i++ {
				m.config.origins[i] = origins[i]
			}
			m.config.shadow = configShadow(m.config.origins)
		}
	}
	m.config.snapshot, m.config.mode, m.config.loginPhase = m.config.values, configSaved, loginIdle
	return m, nil
}

func configShadow(origins [3]config.FieldOrigin) string {
	labels := [3][2]string{{"--server-url", config.EnvServerURL}, {"--token", config.EnvToken}, {"--workspace", config.EnvWorkspaceID}}
	for i, o := range origins {
		if o == config.OriginFlag || o == config.OriginEnv {
			name := labels[i][1]
			if o == config.OriginFlag {
				name = labels[i][0]
			}
			return "Saved to file — " + name + " still takes precedence."
		}
	}
	return ""
}

func (m Model) configStart() (Model, tea.Cmd) {
	if m.config.apply == nil {
		m.config.mode = configEditing
		m.config.errMsg = "no start function"
		return m, nil
	}
	if err := m.config.effective.Validate(); err != nil {
		m.config.mode = configEditing
		m.config.errMsg = err.Error()
		return m, nil
	}
	return m.config.apply(m, m.config.effective)
}

func (m Model) configBadge(f configField) string {
	if o := m.config.origins[f]; o != "" {
		return " [" + string(o) + "]"
	}
	return ""
}

func (m Model) configBodyLines(width, height int) []string {
	switch m.config.section {
	case sectionHub:
		return m.hubLines(width)
	case sectionWizard:
		return m.wizardLines(width)
	case sectionAppearance:
		return m.appearanceLines(width)
	}
	if m.config.mode == configSaved {
		lines := []string{statusIcon("done") + " Config saved", ""}
		lines = append(lines, "Server URL: "+truncateRunes(m.config.values[0], max(0, width-13)))
		lines = append(lines, "Token: ••••••••")
		if m.config.values[2] != "" {
			lines = append(lines, "Workspace ID: "+truncateRunes(m.config.values[2], max(0, width-16)))
		}
		if m.config.notif.Enabled {
			lines = append(lines, "Notifications: on · urgency: "+m.config.notif.Urgency)
		} else {
			lines = append(lines, "Notifications: off")
		}
		if m.config.shadow != "" {
			lines = append(lines, "", m.config.shadow)
		}
		lines = append(lines, "", "Enter open main screen · Esc edit · q quit")
		return lines
	}
	if m.config.loginPhase != loginIdle {
		return m.configLoginInnerLines(width, height)
	}
	lines, _, _ := m.configInnerLines(width, height)
	return lines
}

// configPrefix returns the focus glyph + label kind for a field.
func (m Model) configPrefix(f configField) string {
	if m.config.focus == f && m.config.mode == configEditing {
		return "┃ "
	}
	return "· "
}

// configValueSegs is the plain value row: mask/placeholder/caret split.
func (m Model) configValueSegs(f configField) string {
	focused := m.config.focus == f && m.config.mode == configEditing
	v := m.config.values[f]
	if f == configToken && !focused && v != "" {
		return "••••••••"
	}
	if v == "" {
		if focused {
			return cursorIcon()
		}
		switch f {
		case configToken:
			return "Paste API token…"
		case configWorkspace:
			return "Optional — leave empty…"
		default:
			return "https://…"
		}
	}
	if focused {
		runes := []rune(v)
		cur := m.config.cursors[f]
		if cur > len(runes) {
			cur = len(runes)
		}
		return string(runes[:cur]) + cursorIcon() + string(runes[cur:])
	}
	return v
}

func (m Model) configErrRow(prefix string, msg string) string {
	return prefix + "! " + msg
}

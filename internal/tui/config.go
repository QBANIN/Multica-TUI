package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/config"
)

type configField int

const (
	configServer configField = iota
	configToken
	configWorkspace
)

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
}

var configLabels = [3]string{"Server URL", "Token", "Workspace ID (optional)"}

// WithConfig puts the model on the config screen prefilled from cfg.
// loadErr != nil means the config file could not be read/parsed: fields
// start empty (URL at the default) and the error is shown as the warning.
func (m Model) WithConfig(cfg config.Config, origins []config.FieldOrigin, savePath string, loadErr error, save func(config.Config) error, reload func() (config.Config, []config.FieldOrigin, error), apply configApplyFunc, gate bool) Model {
	c := configState{
		fieldErr:  map[configField]string{},
		savePath:  savePath,
		save:      save,
		reload:    reload,
		apply:     apply,
		gate:      gate,
		appURL:    cfg.AppURL,
		effective: cfg,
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
	c.snapshot = c.values
	for i := 0; i < 3 && i < len(origins); i++ {
		c.origins[i] = origins[i]
	}
	m.config = c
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
	c.fieldErr = map[configField]string{}
	if c.reload != nil {
		if cfg, origins, err := c.reload(); err == nil {
			c.values = [3]string{cfg.ServerURL, cfg.Token, cfg.WorkspaceID}
			c.effective, c.appURL = cfg, cfg.AppURL
			for i := 0; i < 3 && i < len(origins); i++ {
				c.origins[i] = origins[i]
			}
		} else {
			c.warning = err.Error()
		}
	}
	c.snapshot = c.values
	c.cursors = [3]int{}
	m.config = c
	m.view, m.currentScreen, m.overlay = viewConfig, ScreenConfig, overlayNone
	return m, nil
}

func (m Model) configBack() (Model, tea.Cmd) {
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

func (c configState) dirty() bool { return c.values != c.snapshot }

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
	m.config.validateField(m.config.focus)
	m.config.focus = configField((int(m.config.focus) + delta + 3) % 3)
}

func (m Model) handleConfigKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.config.mode {
	case configDiscard:
		if key == "y" {
			return m.configBack()
		}
		m.config.mode = configEditing
		return m, nil
	case configSaved:
		switch {
		case matches(Keys.Enter, key):
			return m.configStart()
		case matches(Keys.Close, key):
			m.config.mode = configEditing
		case matches(Keys.Quit, key):
			return m.configBack()
		case matches(Keys.Help, key):
			m.overlay = overlayHelp
		}
		return m, nil
	}
	// Editing.
	switch {
	case matches(Keys.Send, key):
		return m.configSave(), nil
	case matches(Keys.Close, key) || matches(Keys.Quit, key):
		if m.config.dirty() {
			m.config.mode = configDiscard
			return m, nil
		}
		return m.configBack()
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
	if err := c.save(config.Config{ServerURL: c.values[0], Token: c.values[1], WorkspaceID: c.values[2], AppURL: c.appURL}); err != nil {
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
	c.snapshot, c.mode = c.values, configSaved
	return m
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

// configDisplay returns the shown value for a field: the token is masked
// unless focused; empty fields show a placeholder.
func (m Model) configDisplay(f configField, inner int) string {
	focused := m.config.focus == f && m.config.mode == configEditing
	v := m.config.values[f]
	if f == configToken && !focused && v != "" {
		if m.dumb {
			return "********"
		}
		return "••••••••"
	}
	if v == "" {
		if focused {
			return "▸"
		}
		switch f {
		case configToken:
			return m.st.muted.Render(truncateRunes("Paste API token…", inner))
		case configWorkspace:
			return m.st.muted.Render(truncateRunes("Optional — leave empty…", inner))
		default:
			return m.st.muted.Render(truncateRunes("https://…", inner))
		}
	}
	if focused {
		runes := []rune(v)
		cur := m.config.cursors[f]
		if cur > len(runes) {
			cur = len(runes)
		}
		return m.st.selected.Render(string(runes[:cur]) + "▸" + string(runes[cur:]))
	}
	return truncateRunes(v, inner)
}

func (m Model) configBadge(f configField) string {
	if o := m.config.origins[f]; o != "" {
		return " [" + string(o) + "]"
	}
	return ""
}

func (m Model) configBodyLines(width, height int) []string {
	if m.config.mode == configSaved {
		lines := []string{m.st.ok.Render(configCheck(m.dumb) + " Config saved"), ""}
		lines = append(lines, "Server URL: "+truncateRunes(m.config.values[0], max(0, width-13)))
		lines = append(lines, "Token: "+configMask(m.dumb))
		if m.config.values[2] != "" {
			lines = append(lines, "Workspace ID: "+truncateRunes(m.config.values[2], max(0, width-16)))
		}
		if m.config.shadow != "" {
			lines = append(lines, "", m.st.warn.Render(m.config.shadow))
		}
		lines = append(lines, "", "Enter open main screen · Esc edit · q quit")
		return lines
	}
	lines, _ := m.configFrame(width, height)
	return lines
}

func configMask(dumb bool) string {
	if dumb {
		return "********"
	}
	return "••••••••"
}
func configCheck(dumb bool) string { return planCheck(dumb) }

// configFrame renders the boxed form; fieldRows are the label-row offsets
// (from the frame's top border) for mouse focus.
func (m Model) configFrame(width, bodyHeight int) ([]string, []int) {
	compact := width < 40 || bodyHeight < 20
	w := m.planWidth(width)
	if w < 12 {
		w = width
	}
	inner := w - 2
	if inner < 4 {
		inner = 4
	}
	h, v := "─", "│"
	if m.dumb {
		h, v = "-", "|"
	}
	pad := 0
	if width >= 40 && !compact {
		pad = (width - w) / 2
	}
	place := func(s string) string {
		if pad > 0 {
			return strings.Repeat(" ", pad) + s
		}
		return s
	}
	var body []string
	var fieldRows []int
	flush := func() {
		if len(body) > 0 && body[len(body)-1] == "" {
			body = body[:len(body)-1]
		}
	}
	if compact {
		for f := configField(0); f < 3; f++ {
			fieldRows = append(fieldRows, len(body)+1)
			prefix := "· "
			if m.config.focus == f {
				prefix = planBar(m.dumb) + " "
			}
			label := configLabels[f]
			line := prefix + label + ": " + m.configDisplay(f, max(4, inner-len([]rune(prefix))-len([]rune(label))-2))
			if errMsg, ok := m.config.fieldErr[f]; ok {
				line += "  ! " + m.st.err.Render(errMsg)
			}
			body = append(body, line)
		}
		if m.config.errMsg != "" {
			body = append(body, "! "+m.st.err.Render(m.config.errMsg))
		}
	} else {
		body = append(body, m.st.accent.Render(planStar(m.dumb)+" Configuration"))
		if m.config.warning != "" {
			body = append(body, "! "+m.st.err.Render(m.config.warning))
		}
		body = append(body, "")
		for f := configField(0); f < 3; f++ {
			fieldRows = append(fieldRows, len(body)+1)
			prefix, labelStyle := "· ", m.st.label
			if m.config.focus == f {
				prefix, labelStyle = planBar(m.dumb)+" ", m.st.accent
			}
			body = append(body, prefix+labelStyle.Render(configLabels[f])+m.st.muted.Render(m.configBadge(f)))
			body = append(body, "  "+m.configDisplay(f, max(4, inner-2)))
			if errMsg, ok := m.config.fieldErr[f]; ok {
				body = append(body, prefix+"! "+m.st.err.Render(errMsg))
			}
			body = append(body, "")
		}
		flush()
		if m.config.errMsg != "" {
			body = append(body, "! "+m.st.err.Render(m.config.errMsg))
		}
	}
	out := []string{place(v + strings.Repeat(h, inner) + v)}
	for _, l := range body {
		out = append(out, place(v+m.padInner(l, inner)+v))
	}
	out = append(out, place(v+strings.Repeat(h, inner)+v))
	if len(out) > bodyHeight && bodyHeight > 0 {
		out = out[:bodyHeight]
	}
	return out, fieldRows
}

func (m Model) handleConfigMouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft || msg.Y <= 0 {
		return m, nil
	}
	if m.config.mode != configEditing {
		return m, nil
	}
	_, fieldRows := m.configFrame(m.width, m.height)
	top := m.bodyTop()
	for f, row := range fieldRows {
		if msg.Y == top+row || msg.Y == top+row+1 {
			m.config.validateField(m.config.focus)
			m.config.focus = configField(f)
			return m, nil
		}
	}
	return m, nil
}

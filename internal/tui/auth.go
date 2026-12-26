package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// Auth/misc screen (PRIV-235, matrix rows #5, #6, #7, #10, #11, #12, #13):
// logout, session refresh, CLI token/code, MCP OAuth, billing checkout,
// onboarding completion and external bindings. All data via injected funcs;
// run.go wires the real API client.

type authAction int

const (
	authRefresh authAction = iota
	authLogout
	authCliToken
	authCliCode
	authMCP
	authBilling
	authOnboarding
	authBind
	authCallback
)

var authActions = []struct {
	action authAction
	label  string
	help   string
}{
	{authRefresh, "Refresh session", "POST /api/auth/refresh (renew if due)"},
	{authLogout, "Logout", "POST /auth/logout, clear saved token"},
	{authCliToken, "CLI token", "POST /api/cli-token"},
	{authCliCode, "CLI login code", "PKCE challenge → POST /api/cli-login-code"},
	{authMCP, "MCP OAuth authorize", "POST /api/oauth/mcp/authorize"},
	{authBilling, "Billing checkout", "POST /api/cloud-subscriptions/checkout-sessions"},
	{authOnboarding, "Complete onboarding", "POST /api/me/onboarding/complete"},
	{authBind, "Bind Slack/Lark/DingTalk/WeCom/Telegram", "POST /api/{provider}/binding/redeem"},
	{authCallback, "OAuth callback", "paste /auth/callback URL → POST /auth/google"},
}

type authMode int

const (
	authList authMode = iota
	authForm
	authProviders
)

type authField struct {
	label string
	value string
}

type authState struct {
	cursor   int
	lastIdx  int // action index to restore after applyAuthDone
	mode     authMode
	fields   []authField
	focus    int
	provider string
	result   string
	errMsg   string
	busy     bool
}

type authFuncs struct {
	Logout       func(ctx context.Context) error
	Refresh      func(ctx context.Context) (api.RefreshSessionResponse, error)
	CliToken     func(ctx context.Context) (string, error)
	CliLoginCode func(ctx context.Context, challenge string) (string, int, error)
	AuthorizeMCP func(ctx context.Context, req api.AuthorizeMcpOAuthRequest) (api.AuthorizeMcpOAuthResponse, error)
	GoogleLogin  func(ctx context.Context, code, redirectURI string) (string, error)
	Checkout     func(ctx context.Context, req api.SubscriptionCheckoutRequest) (api.SubscriptionCheckoutResponse, error)
	Onboard      func(ctx context.Context, workspaceID string) (api.User, error)
	Redeem       func(ctx context.Context, provider, token string) (map[string]string, error)
	Current      func() config.Config
	Save         func(config.Config) error
}

// WithAuth wires the auth/misc functions.
func (m Model) WithAuth(f authFuncs) Model { m.authFn = f; return m }

type authDoneMsg struct {
	action authAction
	result string
	err    error
}

func authFieldVal(fields []authField, label string) string {
	for _, f := range fields {
		if f.label == label {
			return f.value
		}
	}
	return ""
}

func (m Model) handleAuthKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.auth.busy {
		return m, nil
	}
	if matches(Keys.ScreenNext, key) {
		return m.switchRelative(1)
	}
	if matches(Keys.ScreenPrev, key) {
		return m.switchRelative(-1)
	}
	// Tab cycles focus / switches screens, as on workspace lists.
	if key == "tab" || key == "shift+tab" {
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		if m.winFocus == WinTabbar {
			m2, cmd := m.switchRelative(dir)
			m2.winFocus = WinBody
			return m2, cmd
		}
		return m.cycleFocus(dir), nil
	}
	if matches(Keys.Quit, key) {
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		return m, tea.Quit // q quits, matching list screens
	}
	if key == "?" && m.auth.mode == authList {
		return m.handleKey(msg)
	}
	switch m.auth.mode {
	case authForm:
		return m.authFormKey(msg)
	case authProviders:
		switch {
		case matches(Keys.Up, key):
			m.auth.cursor = max(0, m.auth.cursor-1)
		case matches(Keys.Down, key):
			m.auth.cursor = min(len(api.BindingProviders)-1, m.auth.cursor+1)
		case key == "enter":
			m.auth.provider = api.BindingProviders[m.auth.cursor]
			m.auth.mode = authForm
			m.auth.fields = []authField{{label: "Binding token", value: ""}}
			m.auth.focus = 0
		case key == "esc":
			m.auth.mode = authList
			m.auth.cursor = m.auth.lastIdx
		}
		return m, nil
	}
	// authList
	switch {
	case matches(Keys.Up, key):
		m.auth.cursor = max(0, m.auth.cursor-1)
	case matches(Keys.Down, key):
		m.auth.cursor = min(len(authActions)-1, m.auth.cursor+1)
	case key == "esc":
		// No-op: back is via Tab / rail.
	case key == "enter":
		return m.authEnter()
	}
	return m, nil
}

func (m Model) authEnter() (Model, tea.Cmd) {
	a := authActions[m.auth.cursor].action
	m.auth.lastIdx = m.auth.cursor
	m.auth.errMsg = ""
	switch a {
	case authRefresh, authLogout, authCliToken, authCliCode, authOnboarding:
		m.auth.busy = true
		return m, m.authCmd(a, nil)
	case authMCP:
		m.auth.mode = authForm
		m.auth.fields = []authField{
			{label: "Client ID", value: ""},
			{label: "Redirect URI", value: ""},
			{label: "Access (rw|ro)", value: "rw"},
		}
		m.auth.focus = 0
	case authBilling:
		m.auth.mode = authForm
		m.auth.fields = []authField{
			{label: "Plan", value: ""},
			{label: "Interval (monthly|yearly)", value: "monthly"},
		}
		m.auth.focus = 0
	case authBind:
		m.auth.mode = authProviders
		m.auth.cursor = 0
	case authCallback:
		m.auth.mode = authForm
		m.auth.fields = []authField{{label: "Callback URL or code", value: ""}}
		m.auth.focus = 0
	}
	return m, nil
}

func (m Model) authFormKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	f := &m.auth.fields[m.auth.focus]
	switch {
	case key == "esc":
		m.auth.mode = authList
	case key == "tab" || key == "down":
		m.auth.focus = min(len(m.auth.fields)-1, m.auth.focus+1)
	case key == "shift+tab" || key == "up":
		m.auth.focus = max(0, m.auth.focus-1)
	case key == "backspace":
		if f.value != "" {
			f.value = f.value[:len([]rune(f.value))-1]
		}
	case key == "enter":
		if m.auth.focus < len(m.auth.fields)-1 {
			m.auth.focus++
			return m, nil
		}
		return m.authSubmit()
	case len([]rune(key)) == 1:
		f.value += key
	}
	return m, nil
}

func (m Model) authSubmit() (Model, tea.Cmd) {
	switch {
	case m.auth.mode == authForm && len(m.auth.fields) == 1 && m.auth.provider != "":
		if strings.TrimSpace(m.auth.fields[0].value) == "" {
			m.auth.errMsg = "binding token is required"
			return m, nil
		}
		m.auth.busy = true
		return m, m.authCmd(authBind, m.auth.fields)
	case m.auth.fields != nil && len(m.auth.fields) == 1 && m.auth.fields[0].label == "Callback URL or code":
		if strings.TrimSpace(m.auth.fields[0].value) == "" {
			m.auth.errMsg = "callback URL or code is required"
			return m, nil
		}
		m.auth.busy = true
		return m, m.authCmd(authCallback, m.auth.fields)
	case m.auth.fields != nil && m.auth.fields[0].label == "Client ID":
		if strings.TrimSpace(authFieldVal(m.auth.fields, "Client ID")) == "" ||
			strings.TrimSpace(authFieldVal(m.auth.fields, "Redirect URI")) == "" {
			m.auth.errMsg = "client ID and redirect URI are required"
			return m, nil
		}
		m.auth.busy = true
		return m, m.authCmd(authMCP, m.auth.fields)
	case m.auth.fields != nil && m.auth.fields[0].label == "Plan":
		if strings.TrimSpace(authFieldVal(m.auth.fields, "Plan")) == "" {
			m.auth.errMsg = "plan is required"
			return m, nil
		}
		m.auth.busy = true
		return m, m.authCmd(authBilling, m.auth.fields)
	}
	m.auth.mode = authList
	return m, nil
}

func (m Model) authCmd(a authAction, fields []authField) tea.Cmd {
	f := m.authFn
	return func() tea.Msg {
		ctx := context.Background()
		switch a {
		case authRefresh:
			r, err := f.Refresh(ctx)
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			res := fmt.Sprintf("renewed=%v expires_at=%s check_again_in=%ds", r.Renewed, r.ExpiresAt, r.CheckAgainInSeconds)
			if r.Token != "" {
				if ferr := m.saveToken(r.Token); ferr != nil {
					return authDoneMsg{a, res, ferr}
				}
				res += " (token saved)"
			}
			return authDoneMsg{a, res, nil}
		case authLogout:
			if err := f.Logout(ctx); err != nil {
				return authDoneMsg{a, "", err}
			}
			if ferr := m.saveToken(""); ferr != nil {
				return authDoneMsg{a, "", ferr}
			}
			return authDoneMsg{a, "logged out; saved token cleared", nil}
		case authCliToken:
			tok, err := f.CliToken(ctx)
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			return authDoneMsg{a, "CLI token: " + tok, nil}
		case authCliCode:
			verifier, ch, err := api.PKCEChallenge()
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			code, exp, err := f.CliLoginCode(ctx, ch)
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			return authDoneMsg{a, fmt.Sprintf("code: %s (expires in %ds) verifier: %s", code, exp, verifier), nil}
		case authMCP:
			verifier, ch, perr := api.PKCEChallenge()
			if perr != nil {
				return authDoneMsg{a, "", perr}
			}
			resp, err := f.AuthorizeMCP(ctx, api.AuthorizeMcpOAuthRequest{
				ClientID: authFieldVal(fields, "Client ID"), RedirectURI: authFieldVal(fields, "Redirect URI"),
				CodeChallenge: ch, CodeChallengeMethod: "S256", WorkspaceID: m.cfgWorkspace(), Access: authFieldVal(fields, "Access (rw|ro)"),
			})
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			return authDoneMsg{a, "MCP authorize: " + resp.RedirectTo + " (verifier: " + verifier + ")", nil}
		case authBilling:
			resp, err := f.Checkout(ctx, api.SubscriptionCheckoutRequest{
				Plan: authFieldVal(fields, "Plan"), Interval: authFieldVal(fields, "Interval (monthly|yearly)"),
			})
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			return authDoneMsg{a, "checkout: " + resp.URL + " (session " + resp.SessionID + ")", nil}
		case authOnboarding:
			u, err := f.Onboard(ctx, m.cfgWorkspace())
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			onb := "<none>"
			if u.OnboardedAt != nil {
				onb = *u.OnboardedAt
			}
			return authDoneMsg{a, fmt.Sprintf("onboarded: %s <%s> onboarded_at=%s", u.Name, u.Email, onb), nil}
		case authCallback:
			cb, err := api.ParseOAuthCallback(strings.TrimSpace(fields[0].value))
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			tok, err := f.GoogleLogin(ctx, cb.Code, m.authHost()+"/auth/callback")
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			if ferr := m.saveToken(tok); ferr != nil {
				return authDoneMsg{a, "", ferr}
			}
			return authDoneMsg{a, "OAuth callback exchanged; token saved", nil}
		case authBind:
			out, err := f.Redeem(ctx, m.auth.provider, strings.TrimSpace(fields[0].value))
			if err != nil {
				return authDoneMsg{a, "", err}
			}
			parts := make([]string, 0, len(out))
			for k, v := range out {
				if v != "" {
					parts = append(parts, k+"="+v)
				}
			}
			return authDoneMsg{a, m.auth.provider + " bound: " + strings.Join(parts, " "), nil}
		}
		return authDoneMsg{a, "", fmt.Errorf("unknown auth action")}
	}
}

func (m Model) authHost() string {
	if m.authFn.Current != nil {
		return strings.TrimRight(m.authFn.Current().ServerURL, "/")
	}
	return m.host
}

func (m Model) cfgWorkspace() string {
	if m.authFn.Current != nil {
		return m.authFn.Current().WorkspaceID
	}
	return ""
}

func (m Model) saveToken(tok string) error {
	if m.authFn.Current == nil || m.authFn.Save == nil {
		return nil
	}
	cfg := m.authFn.Current()
	cfg.Token = tok
	if err := m.authFn.Save(cfg); err != nil {
		return err
	}
	m.config.effective.Token = tok
	return nil
}

func (m Model) applyAuthDone(msg authDoneMsg) (Model, tea.Cmd) {
	m.auth.busy = false
	m.auth.mode = authList
	m.auth.cursor = m.auth.lastIdx
	if msg.err != nil {
		m.auth.errMsg = msg.err.Error()
		return m, nil
	}
	m.auth.errMsg = ""
	m.auth.result = msg.result
	return m, nil
}

func (m Model) authBodyLines(width, height int) []string {
	_ = height
	var lines []string
	switch m.auth.mode {
	case authProviders:
		lines = append(lines, "Bind provider — Enter to choose, Esc to cancel")
		for i, p := range api.BindingProviders {
			mark := "  "
			if i == m.auth.cursor {
				mark = "> "
			}
			lines = append(lines, truncateRunes(mark+p, width))
		}
	case authForm:
		if m.auth.provider != "" {
			lines = append(lines, "Bind "+m.auth.provider+" — Enter to redeem, Esc to cancel")
		} else {
			lines = append(lines, "Enter next field · Enter submits · Esc cancels")
		}
		for i, f := range m.auth.fields {
			mark := "  "
			if i == m.auth.focus {
				mark = "> "
			}
			val := f.value
			if i == m.auth.focus {
				val += cursorIcon()
			}
			lines = append(lines, truncateRunes(fmt.Sprintf("%s%s: %s", mark, f.label, val), width))
		}
	default:
		lines = append(lines, "Auth — j/k select · Enter run · Tab switch screen")
		for i, a := range authActions {
			mark := "  "
			if i == m.auth.cursor {
				mark = "> "
			}
			lines = append(lines, truncateRunes(fmt.Sprintf("%s%s — %s", mark, a.label, a.help), width))
		}
	}
	if m.auth.busy {
		lines = append(lines, "Working…")
	}
	if m.auth.errMsg != "" {
		lines = append(lines, "Error: "+m.auth.errMsg)
	}
	if m.auth.result != "" {
		lines = append(lines, m.auth.result)
	}
	return lines
}

package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Settings extras (PRIV-239, matrix rows 89, 92–97): one screen, six
// tabs — Channels, Quick/Voice, Plugins/MCP, Tokens, Billing, EE.
// All data comes through injected funcs; no server logic lives here.

var extrasTabs = []string{"Channels", "Quick/Voice", "Plugins/MCP", "Tokens", "Billing", "EE", "API keys", "Developer"}

type SettingsExtraFuncs struct {
	WorkspaceID   string
	Channels      func(ctx context.Context, workspaceID, provider string) ([]api.ChannelInstallation, error)
	DeleteChannel func(ctx context.Context, workspaceID, provider, id string) error
	SlackBYO      func(ctx context.Context, workspaceID, agentID, botToken, appToken string) (api.ChannelInstallation, error)
	DingTalkBYO   func(ctx context.Context, workspaceID, agentID, appKey, appSecret string) (api.ChannelInstallation, error)

	QuickActions func(ctx context.Context) ([]api.QuickAction, error)
	CreateQuick  func(ctx context.Context, req api.CreateQuickActionRequest) (api.QuickAction, error)
	DeleteQuick  func(ctx context.Context, id string) error
	RunQuick     func(ctx context.Context, issueID, quickActionID string) (api.Comment, error)

	Plugins           func(ctx context.Context, workspaceID string) ([]api.PluginInstallation, error)
	UninstallPlugin   func(ctx context.Context, workspaceID, id string) error
	PluginInvocations func(ctx context.Context, workspaceID, installationID string) ([]api.PluginInvocation, error)
	McpServers        func(ctx context.Context, workspaceID string) ([]api.WorkspaceMcpServer, error)
	CreateMcp         func(ctx context.Context, workspaceID, name string, config map[string]any) (api.WorkspaceMcpServer, error)
	DeleteMcp         func(ctx context.Context, workspaceID, id string) error
	Grants            func(ctx context.Context) ([]api.McpOAuthGrant, error)
	RevokeGrant       func(ctx context.Context, id string) error
	AuthorizeMcp      func(ctx context.Context, req api.AuthorizeMcpOAuthRequest) (api.AuthorizeMcpOAuthResponse, error)
	McpLogs           func(ctx context.Context) ([]api.McpCallLog, error)

	Tokens      func(ctx context.Context) ([]api.PersonalAccessToken, error)
	CreateToken func(ctx context.Context, req api.CreatePersonalAccessTokenRequest) (api.PersonalAccessToken, error)
	RevokeToken func(ctx context.Context, id string) error
	CliToken    func(ctx context.Context) (string, error)
	// API keys (PRIV-287): /api/tokens entries with MCP-only scopes,
	// kept separate from personal access tokens above.
	ApiKeys      func(ctx context.Context) ([]api.PersonalAccessToken, error)
	CreateApiKey func(ctx context.Context, req api.CreatePersonalAccessTokenRequest) (api.PersonalAccessToken, error)
	RevokeApiKey func(ctx context.Context, id string) error

	Summary         func(ctx context.Context) (*api.SubscriptionSummary, error)
	Balance         func(ctx context.Context) (api.BillingBalance, error)
	Checkout        func(ctx context.Context, plan, interval string) (api.SubscriptionCheckout, error)
	Portal          func(ctx context.Context) (api.SubscriptionCheckout, error)
	PreviewPlan     func(ctx context.Context, plan string) (api.PlanChangePreview, error)
	ChangePlan      func(ctx context.Context, plan, idempotencyKey string, preview api.PlanChangePreview) (api.ChangePlanResponse, error)
	CancelScheduled func(ctx context.Context) error
	StartTrial      func(ctx context.Context, triggerSource string) (*api.SubscriptionSummary, error)
	// VoicePref persists the voice-input enabled toggle (local config,
	// mirroring the WebUI local voice-settings store).
	VoicePref    func(ctx context.Context, enabled bool) error
	VoiceEnabled bool // initial value from config

	ScanSettings func(ctx context.Context) (api.SecretScanSettings, error)
	SetScanMode  func(ctx context.Context, mode string) (api.SecretScanSettings, error)
	Findings     func(ctx context.Context, status string) (api.SecretFindings, error)
	Redact       func(ctx context.Context, ids []string) error
	Dismiss      func(ctx context.Context, ids []string) error

	Folders      func(ctx context.Context) (api.ProjectFolderList, error)
	CreateFolder func(ctx context.Context, name string, parentID *string) (api.ProjectFolder, error)
	RenameFolder func(ctx context.Context, id, name string) (api.ProjectFolder, error)
	MoveFolder   func(ctx context.Context, id string, parentID *string) (api.ProjectFolder, error)
	DeleteFolder func(ctx context.Context, id string) error
}

type extrasForm struct {
	kind   string
	fields []string
	values []string
	focus  int
	id     string // rename target
}

type extrasState struct {
	tab            int
	cursor         int
	loading        bool
	err            error
	channels       []api.ChannelInstallation
	quick          []api.QuickAction
	plugins        []api.PluginInstallation
	mcpServers     []api.WorkspaceMcpServer
	grants         []api.McpOAuthGrant
	mcpLogs        []api.McpCallLog
	pluginInv      []api.PluginInvocation
	pluginInvID    string
	tokens         []api.PersonalAccessToken
	lastToken      string
	summary        *api.SubscriptionSummary
	balance        api.BillingBalance
	lastURL        string
	scan           api.SecretScanSettings
	findings       api.SecretFindings
	scanStatus     string
	folders        api.ProjectFolderList
	eeSection      int // 0 findings, 1 folders
	form           *extrasForm
	voice          bool
	voiceText      string
	voiceEnabled   bool // persisted toggle (upstream voice-input-tab)
	planPreview    *api.PlanChangePreview
	planPreviewFor string
	apiKeys        []api.PersonalAccessToken
}

type seLoadedMsg struct {
	tab       int
	eeSection int
	status    string
	err       error
	// payload, only fields relevant to tab are set
	channels    []api.ChannelInstallation
	quick       []api.QuickAction
	plugins     []api.PluginInstallation
	mcpServers  []api.WorkspaceMcpServer
	grants      []api.McpOAuthGrant
	mcpLogs     []api.McpCallLog
	tokens      []api.PersonalAccessToken
	apiKeys     []api.PersonalAccessToken
	summary     *api.SubscriptionSummary
	balance     api.BillingBalance
	scan        api.SecretScanSettings
	findings    api.SecretFindings
	folders     api.ProjectFolderList
	pluginInv   []api.PluginInvocation
	pluginInvID string
}
type seActionMsg struct {
	err        error
	notice     string
	secret     string // newly created token value, shown once
	url        string // checkout/portal URL
	reload     bool
	preview    *api.PlanChangePreview
	previewFor string
}

func (m Model) WithSettingsExtra(f SettingsExtraFuncs) Model {
	m.extrasFn = f
	m.extras.voiceEnabled = f.VoiceEnabled
	return m
}

func (m Model) seLoadCmd() tea.Cmd {
	fn := m.extrasFn
	tab, eeSection, status := m.extras.tab, m.extras.eeSection, m.extras.scanStatus
	if status == "" {
		status = "open"
	}
	return func() tea.Msg {
		msg := seLoadedMsg{tab: tab, eeSection: eeSection, status: status}
		if fn.Channels == nil && tab == 0 {
			msg.err = fmt.Errorf("no channels function")
			return msg
		}
		ctx := context.Background()
		switch tab {
		case 0:
			for _, p := range api.ChannelProviders {
				if fn.Channels == nil {
					break
				}
				inst, err := fn.Channels(ctx, fn.WorkspaceID, p)
				if err != nil && msg.err == nil {
					msg.err = err
				}
				msg.channels = append(msg.channels, inst...)
			}
		case 1:
			if fn.QuickActions != nil {
				msg.quick, msg.err = fn.QuickActions(ctx)
			}
		case 2:
			if fn.Plugins != nil {
				msg.plugins, msg.err = fn.Plugins(ctx, fn.WorkspaceID)
			}
			if fn.McpServers != nil {
				if v, err := fn.McpServers(ctx, fn.WorkspaceID); err != nil {
					if msg.err == nil {
						msg.err = err
					}
				} else {
					msg.mcpServers = v
				}
			}
			if fn.Grants != nil {
				if v, err := fn.Grants(ctx); err != nil {
					if msg.err == nil {
						msg.err = err
					}
				} else {
					msg.grants = v
				}
			}
			if fn.McpLogs != nil {
				if v, err := fn.McpLogs(ctx); err != nil {
					if msg.err == nil {
						msg.err = err
					}
				} else {
					msg.mcpLogs = v
				}
			}
		case 3:
			if fn.Tokens != nil {
				msg.tokens, msg.err = fn.Tokens(ctx)
			}
		case 4:
			if fn.Summary != nil {
				msg.summary, msg.err = fn.Summary(ctx)
			}
			if fn.Balance != nil {
				if v, err := fn.Balance(ctx); err != nil {
					if msg.err == nil {
						msg.err = err
					}
				} else {
					msg.balance = v
				}
			}
		case 6:
			if fn.ApiKeys != nil {
				msg.apiKeys, msg.err = fn.ApiKeys(ctx)
			}
		case 7:
			// Developer access (upstream DeveloperAccessTab): aggregate
			// MCP grants/logs + tokens + API keys for the landing rows.
			if fn.Grants != nil {
				msg.grants, msg.err = fn.Grants(ctx)
			}
			if fn.McpLogs != nil {
				if v, err := fn.McpLogs(ctx); err != nil && msg.err == nil {
					msg.err = err
				} else {
					msg.mcpLogs = v
				}
			}
			if fn.Tokens != nil {
				if v, err := fn.Tokens(ctx); err != nil && msg.err == nil {
					msg.err = err
				} else {
					msg.tokens = v
				}
			}
			if fn.ApiKeys != nil {
				if v, err := fn.ApiKeys(ctx); err != nil && msg.err == nil {
					msg.err = err
				} else {
					msg.apiKeys = v
				}
			}
		case 5:
			if eeSection == 1 {
				if fn.Folders != nil {
					msg.folders, msg.err = fn.Folders(ctx)
				}
			} else {
				if fn.ScanSettings != nil {
					if v, err := fn.ScanSettings(ctx); err != nil {
						if msg.err == nil {
							msg.err = err
						}
					} else {
						msg.scan = v
					}
				}
				if fn.Findings != nil {
					if v, err := fn.Findings(ctx, status); err != nil {
						if msg.err == nil {
							msg.err = err
						}
					} else {
						msg.findings = v
					}
				}
			}
		}
		return msg
	}
}

func (m Model) applySeLoaded(msg seLoadedMsg) (Model, tea.Cmd) {
	if msg.tab != m.extras.tab || (msg.tab == 5 && msg.eeSection != m.extras.eeSection) || (msg.tab == 5 && msg.eeSection == 0 && msg.status != m.extras.scanStatus && m.extras.scanStatus != "") {
		return m, nil // stale: a newer load owns the screen
	}
	m.extras.loading = false
	if msg.err != nil {
		m.extras.err = msg.err
		return m, nil
	}
	m.extras.err = nil
	switch msg.tab {
	case 0:
		m.extras.channels = msg.channels
	case 1:
		m.extras.quick = msg.quick
	case 2:
		if msg.pluginInv != nil {
			m.extras.pluginInv, m.extras.pluginInvID = msg.pluginInv, msg.pluginInvID
		} else {
			m.extras.plugins, m.extras.mcpServers, m.extras.grants, m.extras.mcpLogs = msg.plugins, msg.mcpServers, msg.grants, msg.mcpLogs
		}
	case 3:
		m.extras.tokens = msg.tokens
	case 6:
		m.extras.apiKeys = msg.apiKeys
	case 7:
		m.extras.grants, m.extras.mcpLogs, m.extras.tokens, m.extras.apiKeys = msg.grants, msg.mcpLogs, msg.tokens, msg.apiKeys
	case 4:
		m.extras.summary, m.extras.balance = msg.summary, msg.balance
	case 5:
		if msg.eeSection == 1 {
			m.extras.folders = msg.folders
		} else {
			m.extras.scan, m.extras.findings = msg.scan, msg.findings
		}
	}
	if msg.pluginInv == nil {
		m.extras.cursor = 0
	}
	return m, nil
}

func (m Model) applySeAction(msg seActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Settings: " + msg.err.Error()
		return m, nil
	}
	if msg.secret != "" {
		m.extras.lastToken = msg.secret
	}
	if msg.url != "" {
		m.extras.lastURL = msg.url
	}
	if msg.preview != nil {
		m.extras.planPreview, m.extras.planPreviewFor = msg.preview, msg.previewFor
	}
	if msg.notice != "" {
		m.notice = msg.notice
	}
	if msg.reload {
		m.extras.loading = true
		return m, m.seLoadCmd()
	}
	return m, nil
}

type extrasRow struct {
	kind string
	id   string
	text string
	sub  string
}

func (m Model) extrasRows() []extrasRow {
	var rows []extrasRow
	switch m.extras.tab {
	case 0:
		for _, c := range m.extras.channels {
			rows = append(rows, extrasRow{"channel", c.ID, c.Provider + " · " + extrasFirst(c.BotUsername, c.BotName, c.AppID, c.BotID, c.AgentID), c.Status + " " + c.InstalledAt})
		}
	case 1:
		for _, q := range m.extras.quick {
			rows = append(rows, extrasRow{"quick", q.ID, q.Name, fmt.Sprintf("%s %s · %d uses", q.AssigneeType, q.AssigneeID, q.UseCount)})
		}
	case 2:
		for _, p := range m.extras.plugins {
			rows = append(rows, extrasRow{"plugin", p.ID, p.Name + " " + p.Version, fmt.Sprintf("enabled=%v · %s", p.Enabled, p.PluginKey)})
		}
		for _, s := range m.extras.mcpServers {
			rows = append(rows, extrasRow{"mcp", s.ID, s.Name, s.Transport})
		}
		for _, g := range m.extras.grants {
			rows = append(rows, extrasRow{"grant", g.ID, g.ClientID, g.Access})
		}
	case 3:
		for _, t := range m.extras.tokens {
			if t.IsApiKey() {
				continue // API keys live on their own tab
			}
			rows = append(rows, extrasRow{"token", t.ID, t.Name, t.Prefix + " " + t.CreatedAt})
		}
	case 6:
		for _, t := range m.extras.apiKeys {
			rows = append(rows, extrasRow{"apikey", t.ID, t.Name, t.Prefix + " " + strings.Join(t.Scopes, ",") + " " + t.CreatedAt})
		}
	case 7:
		rows = []extrasRow{
			{"dev-mcp", "", fmt.Sprintf("MCP · %d grants", len(m.extras.grants)), "Plugins/MCP"},
			{"dev-logs", "", fmt.Sprintf("Logs · %d entries", len(m.extras.mcpLogs)), "Plugins/MCP"},
			{"dev-tokens", "", fmt.Sprintf("Tokens · %d personal access tokens", len(m.extras.tokens)), "Tokens"},
			{"dev-keys", "", fmt.Sprintf("API keys · %d keys", len(m.extras.apiKeys)), "API keys"},
		}
	case 5:
		if m.extras.eeSection == 0 {
			for _, f := range m.extras.findings.Findings {
				rows = append(rows, extrasRow{"finding", f.ID, f.Masked + " [" + f.Rule + "]", f.IssueIdent + " " + f.Status})
			}
		} else {
			for _, f := range m.extras.folders.Folders {
				rows = append(rows, extrasRow{"folder", f.ID, f.Name, "parent: " + extrasFirst(extrasPtr(f.ParentID), "root")})
			}
		}
	}
	return rows
}

func parseScopes(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func extrasPtr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
func extrasFirst(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return "—"
}

func (m Model) extrasKey(key string) (Model, tea.Cmd) {
	if key == "ctrl+right" {
		return m.switchRelative(1)
	}
	if key == "ctrl+left" {
		return m.switchRelative(-1)
	}
	if m.extras.form != nil {
		return m.extrasFormKey(key)
	}
	if m.extras.voice && m.extras.tab == 1 {
		return m.extrasVoiceKey(key)
	}
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "q":
		return m, tea.Quit
	case "?":
		m.overlay = overlayHelp
		return m, nil
	case "esc":
		return m.goBack()
	case "shift+tab":
		return m.switchRelative(-1)
	case "tab":
		if m.extras.tab == 5 {
			m.extras.eeSection = 1 - m.extras.eeSection
			m.extras.cursor = 0
			m.extras.loading = true
			return m, m.seLoadCmd()
		}
		return m.switchRelative(1)
	case "h", "left":
		if m.extras.tab > 0 {
			m.extras.tab--
			m.extras.cursor, m.extras.loading = 0, true
			return m, m.seLoadCmd()
		}
	case "l", "right":
		if m.extras.tab < len(extrasTabs)-1 {
			m.extras.tab++
			m.extras.cursor, m.extras.loading = 0, true
			return m, m.seLoadCmd()
		}
	case "j", "down":
		if n := len(m.extrasRows()); m.extras.cursor < n-1 {
			m.extras.cursor++
		}
	case "k", "up":
		if m.extras.cursor > 0 {
			m.extras.cursor--
		}
	case "g":
		m.extras.cursor = 0
	case "G":
		m.extras.cursor = max(0, len(m.extrasRows())-1)
	case "r":
		m.extras.loading = true
		return m, m.seLoadCmd()
	case "n":
		return m.extrasNewForm(), nil
	case "d":
		return m.extrasDelete()
	case "x":
		if m.extras.tab == 4 && m.extrasFn.CancelScheduled != nil {
			fn := m.extrasFn
			return m, func() tea.Msg {
				return seActionMsg{err: fn.CancelScheduled(context.Background()), notice: "Scheduled plan change cancelled", reload: true}
			}
		}
		return m.extrasRun()
	case "c":
		if m.extras.tab == 4 && m.extrasFn.PreviewPlan != nil {
			m.extras.form = &extrasForm{kind: "plan-change", fields: []string{"plan (free|pro|business|scale)"}, values: []string{"business"}}
			return m, nil
		}
		if m.extras.tab == 3 && m.extrasFn.CliToken != nil {
			fn := m.extrasFn
			return m, func() tea.Msg {
				tok, err := fn.CliToken(context.Background())
				return seActionMsg{err: err, notice: "CLI token issued", secret: tok, reload: false}
			}
		}
	case "a":
		if m.extras.tab == 2 {
			m.extras.form = &extrasForm{kind: "mcp-oauth", fields: []string{"client_id", "redirect_uri"}, values: []string{"", ""}}
			return m, nil
		}
	case "p":
		if m.extras.tab == 4 && m.extrasFn.Portal != nil {
			fn := m.extrasFn
			return m, func() tea.Msg {
				co, err := fn.Portal(context.Background())
				return seActionMsg{err: err, notice: "Billing portal", url: co.URL}
			}
		}
	case "v":
		if m.extras.tab == 1 {
			m.extras.voice = !m.extras.voice
			if !m.extras.voice {
				m.extras.voiceText = ""
			}
		}
	case "m":
		return m.extrasMode()
	case "e":
		if m.extras.tab == 5 && m.extras.eeSection == 1 {
			if rows := m.extrasRows(); m.extras.cursor < len(rows) {
				m.extras.form = &extrasForm{kind: "folder-rename", fields: []string{"name"}, values: []string{rows[m.extras.cursor].text}, id: rows[m.extras.cursor].id}
				return m, nil
			}
		}
	case "f":
		if m.extras.tab == 5 && m.extras.eeSection == 0 {
			vals := []string{"open", "redacted", "dismissed"}
			idx := 0
			for i, v := range vals {
				if v == m.extras.scanStatus {
					idx = i
				}
			}
			m.extras.scanStatus = vals[(idx+1)%len(vals)]
			m.extras.loading = true
			return m, m.seLoadCmd()
		}
	case "t":
		if m.extras.tab == 4 && m.extrasFn.StartTrial != nil {
			fn := m.extrasFn
			return m, func() tea.Msg {
				sum, err := fn.StartTrial(context.Background(), "tui")
				notice := "Trial started"
				if sum != nil && sum.Trial != nil && sum.Trial.EndsAt != "" {
					notice += " until " + sum.Trial.EndsAt
				}
				return seActionMsg{err: err, notice: notice, reload: true}
			}
		}
		if m.extras.tab == 5 {
			m.extras.eeSection = 1 - m.extras.eeSection
			m.extras.cursor = 0
			m.extras.loading = true
			return m, m.seLoadCmd()
		}
	case "u":
		if m.extras.tab == 1 {
			m.extras.voiceEnabled = !m.extras.voiceEnabled
			enabled, fn := m.extras.voiceEnabled, m.extrasFn.VoicePref
			m.notice = fmt.Sprintf("Voice input %s", map[bool]string{true: "enabled", false: "disabled"}[enabled])
			if fn != nil {
				return m, func() tea.Msg { return seActionMsg{err: fn(context.Background(), enabled), notice: m.notice} }
			}
		}
	case "y":
		if m.extras.tab == 4 && m.extras.planPreview != nil && m.extrasFn.ChangePlan != nil {
			preview, fn, plan := *m.extras.planPreview, m.extrasFn, m.extras.planPreviewFor
			m.extras.planPreview = nil
			return m, func() tea.Msg {
				_, err := fn.ChangePlan(context.Background(), plan, fmt.Sprintf("tui-%d", time.Now().UnixNano()), preview)
				return seActionMsg{err: err, notice: "Plan changed to " + plan, reload: true}
			}
		}
	case "enter":
		return m.extrasEnter()
	}
	return m, nil
}

func (m Model) extrasVoiceKey(key string) (Model, tea.Cmd) {
	switch key {
	case "enter":
		m.notice = "Voice dictation (keyboard): " + m.extras.voiceText
		m.extras.voice, m.extras.voiceText = false, ""
	case "esc":
		m.extras.voice, m.extras.voiceText = false, ""
	case "backspace":
		if r := []rune(m.extras.voiceText); len(r) > 0 {
			m.extras.voiceText = string(r[:len(r)-1])
		}
	case "ctrl+c":
		return m, tea.Quit
	default:
		if len([]rune(key)) == 1 {
			m.extras.voiceText += key
		}
	}
	return m, nil
}

func (m Model) extrasNewForm() Model {
	f := &extrasForm{}
	switch m.extras.tab {
	case 0:
		f = &extrasForm{kind: "channel", fields: []string{"provider (slack|dingtalk)", "agent_id", "secret 1 (bot_token/app_key)", "secret 2 (app_token/app_secret)"}, values: []string{"slack", "", "", ""}}
	case 1:
		f = &extrasForm{kind: "quick", fields: []string{"name", "assignee_id", "prompt"}, values: []string{"", "", ""}}
	case 2:
		f = &extrasForm{kind: "mcp", fields: []string{"name", "url"}, values: []string{"", ""}}
	case 3:
		f = &extrasForm{kind: "token", fields: []string{"name", "scopes (full|mcp:read|mcp:write, comma-separated)"}, values: []string{"", "full"}}
	case 7:
		return m // Developer access is a landing: no new-form
	case 6:
		f = &extrasForm{kind: "apikey", fields: []string{"name", "scopes (mcp:read|mcp:write, comma-separated)"}, values: []string{"", "mcp:read,mcp:write"}}
	case 4:
		f = &extrasForm{kind: "checkout", fields: []string{"plan", "interval"}, values: []string{"pro", "monthly"}}
	case 5:
		if m.extras.eeSection == 1 {
			f = &extrasForm{kind: "folder", fields: []string{"name"}, values: []string{""}}
		} else {
			m.notice = "Secret findings are managed with d (dismiss) / x (redact)"
			return m
		}
	}
	m.extras.form = f
	return m
}

func (m Model) extrasFormKey(key string) (Model, tea.Cmd) {
	f := m.extras.form
	if f == nil || len(f.fields) == 0 {
		return m, nil
	}
	switch key {
	case "esc":
		m.extras.form = nil
	case "enter", "down", "tab":
		if f.focus < len(f.fields)-1 {
			f.focus++
		} else {
			return m.extrasSubmitForm()
		}
	case "up", "shift+tab":
		if f.focus > 0 {
			f.focus--
		}
	case "backspace":
		if r := []rune(f.values[f.focus]); len(r) > 0 {
			f.values[f.focus] = string(r[:len(r)-1])
		}
	case "ctrl+c":
		return m, tea.Quit
	default:
		if len([]rune(key)) == 1 {
			f.values[f.focus] += key
		}
	}
	return m, nil
}

func (m Model) extrasSubmitForm() (Model, tea.Cmd) {
	f, fn := m.extras.form, m.extrasFn
	m.extras.form = nil
	v := func(i int) string {
		if i < len(f.values) {
			return strings.TrimSpace(f.values[i])
		}
		return ""
	}
	switch f.kind {
	case "channel":
		if v(0) == "dingtalk" && fn.DingTalkBYO != nil {
			return m, func() tea.Msg {
				_, err := fn.DingTalkBYO(context.Background(), fn.WorkspaceID, v(1), v(2), v(3))
				return seActionMsg{err: err, notice: "DingTalk channel installed", reload: true}
			}
		}
		if v(0) == "slack" && fn.SlackBYO != nil {
			return m, func() tea.Msg {
				_, err := fn.SlackBYO(context.Background(), fn.WorkspaceID, v(1), v(2), v(3))
				return seActionMsg{err: err, notice: "Slack channel installed", reload: true}
			}
		}
		m.notice = "Provider " + v(0) + " installs via OAuth/QR in the browser; TUI lists/deletes it (n supports slack|dingtalk BYO)"
		return m, nil
	case "quick-run":
		if fn.RunQuick != nil {
			return m, func() tea.Msg {
				cm, err := fn.RunQuick(context.Background(), v(0), f.id)
				return seActionMsg{err: err, notice: "Quick action ran: " + cm.Body}
			}
		}
	case "quick":
		if fn.CreateQuick != nil {
			return m, func() tea.Msg {
				_, err := fn.CreateQuick(context.Background(), api.CreateQuickActionRequest{Name: v(0), AssigneeType: "agent", AssigneeID: v(1), Prompt: v(2)})
				return seActionMsg{err: err, notice: "Quick action created", reload: true}
			}
		}
	case "mcp":
		if fn.CreateMcp != nil {
			return m, func() tea.Msg {
				_, err := fn.CreateMcp(context.Background(), fn.WorkspaceID, v(0), map[string]any{"url": v(1)})
				return seActionMsg{err: err, notice: "MCP server added", reload: true}
			}
		}
	case "mcp-oauth":
		if fn.AuthorizeMcp != nil {
			return m, func() tea.Msg {
				resp, err := fn.AuthorizeMcp(context.Background(), api.AuthorizeMcpOAuthRequest{ClientID: v(0), RedirectURI: v(1), Access: "rw"})
				return seActionMsg{err: err, notice: "MCP OAuth authorized", url: resp.RedirectTo}
			}
		}
	case "token":
		if fn.CreateToken != nil {
			return m, func() tea.Msg {
				tok, err := fn.CreateToken(context.Background(), api.CreatePersonalAccessTokenRequest{Name: v(0), Scopes: parseScopes(v(1))})
				return seActionMsg{err: err, notice: "Token created — shown once below", secret: tok.Token, reload: true}
			}
		}
	case "apikey":
		if fn.CreateApiKey != nil {
			return m, func() tea.Msg {
				tok, err := fn.CreateApiKey(context.Background(), api.CreatePersonalAccessTokenRequest{Name: v(0), Scopes: parseScopes(v(1))})
				return seActionMsg{err: err, notice: "API key created — shown once below", secret: tok.Token, reload: true}
			}
		}
	case "checkout":
		if fn.Checkout != nil {
			return m, func() tea.Msg {
				co, err := fn.Checkout(context.Background(), v(0), v(1))
				return seActionMsg{err: err, notice: "Checkout", url: co.URL}
			}
		}
	case "plan-change":
		if fn.PreviewPlan != nil {
			plan := v(0)
			return m, func() tea.Msg {
				pv, err := fn.PreviewPlan(context.Background(), plan)
				if err == nil {
					return seActionMsg{notice: fmt.Sprintf("Preview %s: proration %.2f %s · effective %s · y apply", plan, pv.ProrationAmount, pv.Currency, pv.EffectiveAt), preview: &pv, previewFor: plan}
				}
				return seActionMsg{err: err}
			}
		}
	case "folder":
		if fn.CreateFolder != nil {
			return m, func() tea.Msg {
				_, err := fn.CreateFolder(context.Background(), v(0), nil)
				return seActionMsg{err: err, notice: "Folder created", reload: true}
			}
		}
	case "folder-rename":
		if fn.RenameFolder != nil {
			return m, func() tea.Msg {
				_, err := fn.RenameFolder(context.Background(), f.id, v(0))
				return seActionMsg{err: err, notice: "Folder renamed", reload: true}
			}
		}
	}
	return m, nil
}

func (m Model) extrasDelete() (Model, tea.Cmd) {
	rows, fn := m.extrasRows(), m.extrasFn
	if m.extras.cursor >= len(rows) {
		return m, nil
	}
	row := rows[m.extras.cursor]
	switch row.kind {
	case "channel":
		if fn.DeleteChannel != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.DeleteChannel(context.Background(), fn.WorkspaceID, strings.Split(row.text, " · ")[0], row.id), notice: "Channel removed", reload: true}
			}
		}
	case "quick":
		if fn.DeleteQuick != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.DeleteQuick(context.Background(), row.id), notice: "Quick action deleted", reload: true}
			}
		}
	case "plugin":
		if fn.UninstallPlugin != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.UninstallPlugin(context.Background(), fn.WorkspaceID, row.id), notice: "Plugin uninstalled", reload: true}
			}
		}
	case "mcp":
		if fn.DeleteMcp != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.DeleteMcp(context.Background(), fn.WorkspaceID, row.id), notice: "MCP server removed", reload: true}
			}
		}
	case "grant":
		if fn.RevokeGrant != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.RevokeGrant(context.Background(), row.id), notice: "Grant revoked", reload: true}
			}
		}
	case "token":
		if fn.RevokeToken != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.RevokeToken(context.Background(), row.id), notice: "Token revoked", reload: true}
			}
		}
	case "apikey":
		if fn.RevokeApiKey != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.RevokeApiKey(context.Background(), row.id), notice: "API key revoked", reload: true}
			}
		}
	case "finding":
		if fn.Dismiss != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.Dismiss(context.Background(), []string{row.id}), notice: "Finding dismissed", reload: true}
			}
		}
	case "folder":
		if fn.DeleteFolder != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.DeleteFolder(context.Background(), row.id), notice: "Folder deleted", reload: true}
			}
		}
	}
	return m, nil
}

func (m Model) extrasRun() (Model, tea.Cmd) {
	rows, fn := m.extrasRows(), m.extrasFn
	if m.extras.cursor >= len(rows) {
		return m, nil
	}
	row := rows[m.extras.cursor]
	switch row.kind {
	case "quick":
		if fn.RunQuick != nil {
			m.extras.form = &extrasForm{kind: "quick-run", fields: []string{"issue_id"}, values: []string{""}, id: row.id}
			return m, nil
		}
	case "finding":
		if fn.Redact != nil {
			return m, func() tea.Msg {
				return seActionMsg{err: fn.Redact(context.Background(), []string{row.id}), notice: "Finding redacted", reload: true}
			}
		}
	}
	return m, nil
}
func (m Model) extrasEnter() (Model, tea.Cmd) {
	if m.extras.tab == 7 {
		target := map[string]int{"dev-mcp": 2, "dev-logs": 2, "dev-tokens": 3, "dev-keys": 6}
		if rows := m.extrasRows(); m.extras.cursor < len(rows) {
			if t, ok := target[rows[m.extras.cursor].kind]; ok {
				m.extras.tab, m.extras.cursor, m.extras.loading = t, 0, true
				return m, m.seLoadCmd()
			}
		}
		return m, nil
	}
	rows, fn := m.extrasRows(), m.extrasFn
	if m.extras.cursor >= len(rows) {
		return m, nil
	}
	row := rows[m.extras.cursor]
	if row.kind == "plugin" && fn.PluginInvocations != nil {
		id := row.id
		return m, func() tea.Msg {
			inv, err := fn.PluginInvocations(context.Background(), fn.WorkspaceID, id)
			return seLoadedMsg{tab: 2, pluginInv: inv, pluginInvID: id, err: err}
		}
	}
	if row.kind == "folder" && fn.MoveFolder != nil {
		id := row.id
		return m, func() tea.Msg {
			_, err := fn.MoveFolder(context.Background(), id, nil)
			return seActionMsg{err: err, notice: "Folder moved to root", reload: true}
		}
	}
	m.notice = row.text
	return m, nil
}

func (m Model) extrasMode() (Model, tea.Cmd) {
	if m.extras.tab != 5 || m.extras.eeSection != 0 || m.extrasFn.SetScanMode == nil {
		return m, nil
	}
	next := map[string]string{"notify": "block", "block": "off", "off": "notify"}[m.extras.scan.Mode]
	if next == "" {
		next = "notify"
	}
	fn := m.extrasFn
	return m, func() tea.Msg {
		st, err := fn.SetScanMode(context.Background(), next)
		return seActionMsg{err: err, notice: "Secret-scan mode: " + st.Mode, reload: true}
	}
}

func (m Model) extrasBodyLines(width, height int) []string {
	e := m.extras
	lines := []string{"> Settings extras · " + extrasTabs[e.tab], "h/l tab · j/k move · n new · d delete · r refresh · ? help · q quit"}
	for i, t := range extrasTabs {
		mark := "  "
		if i == e.tab {
			mark = "▸ "
		}
		lines = append(lines, mark+t)
	}
	if e.loading {
		lines = append(lines, "Loading…")
	}
	if e.err != nil {
		lines = append(lines, "Error: "+e.err.Error())
	}
	if e.lastToken != "" {
		lines = append(lines, "New token (once): "+e.lastToken)
	}
	if e.lastURL != "" {
		lines = append(lines, "URL: "+e.lastURL)
	}
	if e.voice {
		lines = append(lines, "🎤 listening (keyboard): "+e.voiceText+"▌  Enter commit · Esc stop")
	}
	if e.tab == 1 {
		lines = append(lines, fmt.Sprintf("Voice input: %s (u toggle, persisted) · v dictation (keyboard)", map[bool]string{true: "enabled", false: "disabled"}[e.voiceEnabled]))
	}
	switch e.tab {
	case 4:
		if e.summary != nil {
			lines = append(lines, fmt.Sprintf("Plan: %s · interval: %s · members: %d", extrasFirst(e.summary.Entitlement.Plan, "free"), extrasFirst(e.summary.BillingInterval, "—"), e.summary.HumanMembers))
			if e.summary.Trial != nil {
				lines = append(lines, fmt.Sprintf("Trial: %s · ends %s", e.summary.Trial.Kind, e.summary.Trial.EndsAt))
			}
			if e.summary.ScheduledPlanChange != nil {
				lines = append(lines, fmt.Sprintf("Scheduled: %s at %s (x cancels)", e.summary.ScheduledPlanChange.TargetPlan, e.summary.ScheduledPlanChange.EffectiveAt))
			}
			if e.planPreview != nil {
				lines = append(lines, fmt.Sprintf("Preview %s: proration %.2f %s · y apply", e.planPreviewFor, e.planPreview.ProrationAmount, e.planPreview.Currency))
			}
			if e.summary.SeatCapacity != nil {
				lines = append(lines, fmt.Sprintf("Seats: %d purchased · %d used", e.summary.SeatCapacity.Purchased, e.summary.SeatCapacity.Used))
			}
		} else {
			lines = append(lines, "No subscription (free / not loaded).")
		}
		lines = append(lines, fmt.Sprintf("Balance: %.2f %s", e.balance.Balance, e.balance.Currency))
		lines = append(lines, "n checkout · c change plan (preview, then y) · t start trial · x cancel scheduled · p portal")
	case 5:
		if e.eeSection == 0 {
			lines = append(lines, fmt.Sprintf("Secret scanning (EE) · mode=%s · status=%s · open=%d redacted=%d dismissed=%d", e.scan.Mode, e.scanStatus, e.findings.Counts.Open, e.findings.Counts.Redacted, e.findings.Counts.Dismissed))
			lines = append(lines, "d dismiss · x redact · f status · m mode · t folders")
		} else {
			lines = append(lines, "Project folders (EE) · n create · e rename · Enter move to root · d delete · t findings")
		}
	case 6:
		lines = append(lines, "API keys (MCP): n create · d revoke")
	case 7:
		lines = append(lines, "Developer access · Enter jumps to the target tab")
		if e.tab == 1 {
		}
	default:
		if len(e.mcpLogs) > 0 && e.tab == 2 {
			lines = append(lines, fmt.Sprintf("MCP logs: %d (latest: %s %s %s)", len(e.mcpLogs), e.mcpLogs[0].ClientName, e.mcpLogs[0].Action, e.mcpLogs[0].Status))
		}
		if len(e.pluginInv) > 0 {
			lines = append(lines, fmt.Sprintf("Plugin %s invocations: %d", e.pluginInvID, len(e.pluginInv)))
		}
	}
	rows := m.extrasRows()
	for i, row := range rows {
		mark := "  "
		if i == e.cursor {
			mark = "> "
		}
		lines = append(lines, truncateRunes(mark+row.text+" · "+row.sub, width))
	}
	if len(rows) == 0 && !e.loading {
		lines = append(lines, "Nothing here yet. n creates, r refreshes.")
	}
	if e.form != nil {
		lines = append(lines, "")
		for i, f := range e.form.fields {
			mark := "  "
			if i == e.form.focus {
				mark = "▸ "
			}
			lines = append(lines, mark+f+": "+e.form.values[i]+"▌")
		}
		lines = append(lines, "Tab/Enter next · Enter submit · Esc cancel")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

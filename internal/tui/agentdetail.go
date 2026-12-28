package tui

// PRIV-226 rows 51/53/54/55: agent details tabs (General / Instructions /
// Env / Skills / MCP / Custom args / Runtime config / Apps / Activity),
// env read/write, skills set/add/toggle/remove, apps. All data through
// injected funcs; run.go wires the real api.Client.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

type AgentDetailFunc func(ctx context.Context, id string) (api.Agent, error)
type AgentUpdateFunc func(ctx context.Context, id string, req api.UpdateAgentRequest) (api.Agent, error)
type AgentEnvGetFunc func(ctx context.Context, id string) (api.AgentEnv, error)
type AgentEnvPutFunc func(ctx context.Context, id string, env map[string]string) (api.AgentEnv, error)
type AgentSkillsFunc func(ctx context.Context, id string) ([]api.AgentSkillSummary, error)
type AgentCatalogFunc func(ctx context.Context) ([]api.AgentSkillSummary, error)
type AgentSkillsSetFunc func(ctx context.Context, id string, ids []string) error
type AgentSkillsAddFunc func(ctx context.Context, id string, ids []string) error
type AgentSkillToggleFunc func(ctx context.Context, id, skillID string, enabled bool) error
type AgentSkillRemoveFunc func(ctx context.Context, id, skillID string) error
type AgentAppsGetFunc func(ctx context.Context, id string) ([]api.AgentApp, error)
type AgentAppsPutFunc func(ctx context.Context, id string, apps []api.AgentApp) ([]api.AgentApp, error)

func (m Model) WithAgentDetail(get AgentDetailFunc, upd AgentUpdateFunc, envGet AgentEnvGetFunc, envPut AgentEnvPutFunc, skills AgentSkillsFunc, catalog AgentCatalogFunc, setSkills AgentSkillsSetFunc, addSkills AgentSkillsAddFunc, toggle AgentSkillToggleFunc, remove AgentSkillRemoveFunc, appsGet AgentAppsGetFunc, appsPut AgentAppsPutFunc) Model {
	m.adGetFn, m.adUpdFn, m.adEnvGetFn, m.adEnvPutFn = get, upd, envGet, envPut
	m.adSkillsFn, m.adCatalogFn, m.adSetFn, m.adAddFn = skills, catalog, setSkills, addSkills
	m.adToggleFn, m.adRemoveFn, m.adAppsGetFn, m.adAppsPutFn = toggle, remove, appsGet, appsPut
	return m
}

const (
	wsAgentEdit wsMode = 230 + iota
	wsAgentPickSkill
)

type adLoadedMsg struct {
	agent       api.Agent
	runs        []api.Run
	env         api.AgentEnv
	skills      []api.AgentSkillSummary
	apps        []api.AgentApp
	channels    []api.ChannelInstallation
	agents      []api.Agent
	err         error
	channelsErr error // first Channels provider failure; detail stays usable
}
type adActionMsg struct {
	err    error
	notice string
	apps   []api.AgentApp
}
type adCatalogMsg struct {
	skills []api.AgentSkillSummary
	err    error
}

var agentTabs = []string{"General", "Instructions", "Env", "Skills", "MCP", "Custom args", "Runtime config", "Qoder", "Apps", "Activity", "Channels", "Access"}

// adOpen loads detail + runs + env + skills + apps. Nil funcs fall back
// to the pre-PRIV-226 list lookup so old tests keep working.
func (m Model) adOpen(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsTab, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsAgentDetail, id, 0, 0, 0, true
	get, runs, envGet, skills, appsGet := m.adGetFn, m.wsAgentRunsFn, m.adEnvGetFn, m.adSkillsFn, m.adAppsGetFn
	extras := m.extrasFn
	agents := m.wsAgentsFn
	return m, func() tea.Msg {
		var msg adLoadedMsg
		if get != nil {
			msg.agent, msg.err = get(context.Background(), id)
		} else if agents != nil {
			msg.agents, msg.err = agents(context.Background())
			for _, a := range msg.agents {
				if a.ID == id {
					msg.agent = a
				}
			}
		} else {
			msg.err = fmt.Errorf("no agent function")
		}
		if msg.err == nil && runs != nil {
			msg.runs, msg.err = runs(context.Background(), id)
		}
		if msg.err == nil && envGet != nil {
			msg.env, msg.err = envGet(context.Background(), id)
		}
		if msg.err == nil && skills != nil {
			msg.skills, msg.err = skills(context.Background(), id)
		}
		if msg.err == nil && appsGet != nil {
			msg.apps, msg.err = appsGet(context.Background(), id)
		}
		if msg.err == nil && extras.Channels != nil {
			for _, p := range api.ChannelProviders {
				inst, err := extras.Channels(context.Background(), extras.WorkspaceID, p)
				if err != nil {
					if msg.channelsErr == nil {
						msg.channelsErr = err
					}
					continue
				}
				for _, c := range inst {
					if c.AgentID == id {
						msg.channels = append(msg.channels, c)
					}
				}
			}
		}
		if msg.err == nil && msg.agent.ID == "" {
			msg.err = fmt.Errorf("agent not found")
		}
		return msg
	}
}

func (m Model) applyADLoaded(msg adLoadedMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	m.wsAgent, m.wsAgentRuns, m.wsEnv, m.wsAgentSkills, m.wsAgentApps, m.wsChannels = msg.agent, msg.runs, msg.env, msg.skills, msg.apps, msg.channels
	m.adErr = msg.channelsErr
	if len(msg.agents) > 0 {
		m.wsAgents = msg.agents
	}
	return m, nil
}

func (m Model) adReload() (Model, tea.Cmd) {
	tab, cur := m.wsTab, m.wsCursor
	m2, cmd := m.adOpen(m.wsDetailID)
	m2.wsTab, m2.wsCursor = tab, cur
	return m2, cmd
}

// adCycleTab moves between tabs; d = add-skill picker, e = edit.
func (m Model) adKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsAgentEdit:
		if m.adSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s":
			m2, cmd := m.adSubmit()
			return m2, cmd, true
		case "esc":
			m.wsMode = wsAgentDetail
			return m, nil, true
		}
		var cmd tea.Cmd
		m.adEditor, cmd = updTA(m.adEditor, msg)
		return m, cmd, true
	case wsAgentPickSkill:
		switch key {
		case "esc":
			m.wsMode = wsAgentDetail
			return m, nil, true
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
			return m, nil, true
		case "down", "j":
			if m.wsCursor < len(m.adPick)-1 {
				m.wsCursor++
			}
			return m, nil, true
		case "enter":
			if m.adPickSet {
				m2, cmd := m.adDoSet()
				return m2, cmd, true
			}
			if m.wsCursor < len(m.adPick) {
				m2, cmd := m.adDoAdd(m.adPick[m.wsCursor])
				return m2, cmd, true
			}
		case " ", "space":
			if m.adPickSet && m.wsCursor < len(m.adPick) {
				id := m.adPick[m.wsCursor].ID
				if m.adPickSel[id] {
					delete(m.adPickSel, id)
				} else {
					m.adPickSel[id] = true
				}
			}
			return m, nil, true
		}
		return m, nil, true
	}
	if m.wsMode != wsAgentDetail {
		return m, nil, false
	}
	switch key {
	case "e":
		if m.wsTab == 3 || m.wsTab == 8 || m.wsTab == 9 || m.wsTab == 10 { // Skills/Apps/Activity/Channels: no single-value editor
			return m, nil, true
		}
		return m.adEditCmd(), nil, true
	case "x": // cancel run on Activity, remove skill on Skills
		if m.wsTab == 9 && m.wsCursor < len(m.wsAgentRuns) && m.wsAgentRuns[m.wsCursor].IssueID != "" && m.relCancel != nil {
			r, fn := m.wsAgentRuns[m.wsCursor], m.relCancel
			return m, func() tea.Msg {
				_, err := fn(context.Background(), r.IssueID, r.ID)
				return adActionMsg{err: err, notice: "Run cancelled"}
			}, true
		}
		if m.wsTab != 3 || m.wsCursor >= len(m.wsAgentSkills) {
			return m, nil, false
		}
		m2, cmd := m.adDoRemove(m.wsAgentSkills[m.wsCursor])
		return m2, cmd, true
	case "d": // add skill
		if m.wsTab != 3 {
			return m, nil, false
		}
		m.adPickSet, m.wsMode, m.wsCursor, m.adPickLoading = false, wsAgentPickSkill, 0, true
		f := m.adCatalogFn
		return m, func() tea.Msg {
			if f == nil {
				return adCatalogMsg{err: fmt.Errorf("no skills catalog function")}
			}
			s, err := f(context.Background())
			return adCatalogMsg{skills: s, err: err}
		}, true
	case "S": // set skills: multi-select picker
		if m.wsTab != 3 {
			return m, nil, false
		}
		m.adPickSel = map[string]bool{}
		for _, s := range m.wsAgentSkills {
			m.adPickSel[s.ID] = true
		}
		m.adPickSet, m.wsMode, m.wsCursor, m.adPickLoading = true, wsAgentPickSkill, 0, true
		f := m.adCatalogFn
		return m, func() tea.Msg {
			if f == nil {
				return adCatalogMsg{err: fmt.Errorf("no skills catalog function")}
			}
			s, err := f(context.Background())
			return adCatalogMsg{skills: s, err: err}
		}, true
	}
	return m, nil, false
}

func (m Model) adDoAdd(s api.AgentSkillSummary) (Model, tea.Cmd) {
	add, id := m.adAddFn, m.wsDetailID
	return m, func() tea.Msg {
		if add == nil {
			return adActionMsg{err: fmt.Errorf("no add-skills function")}
		}
		return adActionMsg{err: add(context.Background(), id, []string{s.ID}), notice: "Skill added"}
	}
}
func (m Model) adDoSet() (Model, tea.Cmd) {
	ids := make([]string, 0, len(m.adPickSel))
	for id := range m.adPickSel {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	set, id := m.adSetFn, m.wsDetailID
	return m, func() tea.Msg {
		if set == nil {
			return adActionMsg{err: fmt.Errorf("no set-skills function")}
		}
		return adActionMsg{err: set(context.Background(), id, ids), notice: "Skills set"}
	}
}
func (m Model) adDoRemove(s api.AgentSkillSummary) (Model, tea.Cmd) {
	rem, id := m.adRemoveFn, m.wsDetailID
	return m, func() tea.Msg {
		if rem == nil {
			return adActionMsg{err: fmt.Errorf("no remove-skill function")}
		}
		return adActionMsg{err: rem(context.Background(), id, s.ID), notice: "Skill removed"}
	}
}

// adEnter handles Enter on Skills (toggle) and Apps (cycle level).
func (m Model) adEnter() (Model, tea.Cmd, bool) {
	if m.wsMode != wsAgentDetail {
		return m, nil, false
	}
	switch m.wsTab {
	case 3: // Skills: toggle enabled
		if m.wsCursor >= len(m.wsAgentSkills) || m.adToggleFn == nil {
			return m, nil, false
		}
		s, id, fn := m.wsAgentSkills[m.wsCursor], m.wsDetailID, m.adToggleFn
		return m, func() tea.Msg {
			return adActionMsg{err: fn(context.Background(), id, s.ID, !s.IsEnabled()), notice: "Skill toggled"}
		}, true
	case 8: // Apps: cycle read -> confirm_writes -> write -> remove
		if m.wsCursor >= len(m.wsAgentApps) || m.adAppsPutFn == nil {
			return m, nil, false
		}
		apps := append([]api.AgentApp(nil), m.wsAgentApps...)
		if apps[m.wsCursor].Level == "write" {
			apps = append(apps[:m.wsCursor], apps[m.wsCursor+1:]...)
		} else {
			apps[m.wsCursor].Level = cycleAppLevel(apps[m.wsCursor].Level)
		}
		id, fn := m.wsDetailID, m.adAppsPutFn
		return m, func() tea.Msg {
			got, err := fn(context.Background(), id, apps)
			return adActionMsg{err: err, notice: "Apps updated", apps: got}
		}, true
	}
	return m, nil, false
}

func cycleAppLevel(level string) string {
	switch level {
	case "read":
		return "confirm_writes"
	case "confirm_writes":
		return "write"
	}
	return "write"
}

// qoderFields extracts qoder_agent_id + repository from runtime_config.
func qoderFields(cfg json.RawMessage) []string {
	var m map[string]any
	if json.Unmarshal(cfg, &m) != nil {
		return nil
	}
	var out []string
	if v, _ := m["qoder_agent_id"].(string); v != "" {
		out = append(out, "qoder_agent_id="+v)
	}
	if repo, ok := m["repository"].(map[string]any); ok {
		if u, _ := repo["url"].(string); u != "" {
			out = append(out, "repository_url="+u)
		}
		if r, _ := repo["ref"].(string); r != "" {
			out = append(out, "repository_ref="+r)
		}
	}
	return out
}

// adEditCmd opens the single-textarea editor for the current tab.
func (m Model) adEditCmd() Model {
	m.wsMode, m.adSaving, m.adErr = wsAgentEdit, false, nil
	ta := textarea.New()
	ta.Placeholder = "Value (ctrl+s to save, esc to cancel)"
	switch m.wsTab {
	case 0: // General: name\nmodel
		ta.SetValue(m.wsAgent.Name + "\n" + m.wsAgent.Model)
	case 1: // Instructions
		ta.SetValue(m.wsAgent.Instructions)
	case 2: // Env: KEY=VALUE lines
		keys := make([]string, 0, len(m.wsEnv.CustomEnv))
		for k := range m.wsEnv.CustomEnv {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, "%s=%s\n", k, m.wsEnv.CustomEnv[k])
		}
		ta.SetValue(strings.TrimRight(b.String(), "\n"))
	case 4: // MCP (JSON)
		ta.SetValue(string(m.wsAgent.MCPConfig))
	case 5: // Custom args, space-separated
		ta.SetValue(strings.Join(m.wsAgent.CustomArgs, " "))
	case 6: // Runtime config (JSON)
		ta.SetValue(string(m.wsAgent.RuntimeConfig))
	case 7: // Qoder: qoder_agent_id / repository_url / repository_ref lines
		ta.SetValue(strings.Join(qoderFields(m.wsAgent.RuntimeConfig), "\n"))
	case 11: // Access: visibility= / permission_mode=
		ta.SetValue("visibility=" + m.wsAgent.Visibility + "\npermission_mode=" + m.wsAgent.PermissionMode)
	}
	ta.Focus()
	m.adEditor = &ta
	return m
}

func (m Model) adSubmit() (Model, tea.Cmd) {
	val := m.adEditor.Value()
	id, tab := m.wsDetailID, m.wsTab
	m.adSaving = true
	parseJSON := func() (json.RawMessage, error) {
		v := strings.TrimSpace(val)
		if v == "" {
			return nil, nil // clear (null) upstream
		}
		if !json.Valid([]byte(v)) {
			return nil, fmt.Errorf("invalid JSON")
		}
		return json.RawMessage(v), nil
	}
	return m, func() tea.Msg {
		var err error
		var notice string
		switch tab {
		case 0:
			parts := strings.SplitN(val, "\n", 2)
			req := api.UpdateAgentRequest{}
			if n := strings.TrimSpace(parts[0]); n != "" {
				req.Name = &n
			}
			if len(parts) > 1 {
				mdl := strings.TrimSpace(parts[1])
				req.Model = &mdl
			}
			if m.adUpdFn == nil {
				err = fmt.Errorf("no update function")
			} else {
				_, err = m.adUpdFn(context.Background(), id, req)
			}
			notice = "Agent updated"
		case 1:
			if m.adUpdFn == nil {
				err = fmt.Errorf("no update function")
			} else {
				_, err = m.adUpdFn(context.Background(), id, api.UpdateAgentRequest{Instructions: &val})
			}
			notice = "Instructions updated"
		case 2:
			env := map[string]string{}
			for _, line := range strings.Split(val, "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				k, v, ok := strings.Cut(line, "=")
				if !ok || strings.TrimSpace(k) == "" {
					err = fmt.Errorf("invalid env line %q (want KEY=VALUE)", line)
					break
				}
				env[strings.TrimSpace(k)] = v
			}
			if err == nil {
				if m.adEnvPutFn == nil {
					err = fmt.Errorf("no env function")
				} else {
					_, err = m.adEnvPutFn(context.Background(), id, env)
				}
			}
			notice = "Env updated"
		case 4, 6:
			raw, jerr := parseJSON()
			if jerr != nil {
				err = jerr
			} else if m.adUpdFn == nil {
				err = fmt.Errorf("no update function")
			} else {
				req := api.UpdateAgentRequest{}
				if tab == 4 {
					req.MCPConfig = raw
				} else {
					req.RuntimeConfig = raw
				}
				_, err = m.adUpdFn(context.Background(), id, req)
			}
			notice = "Config updated"
		case 7:
			if m.adUpdFn == nil {
				err = fmt.Errorf("no update function")
			} else {
				var cfg map[string]any
				_ = json.Unmarshal(m.wsAgent.RuntimeConfig, &cfg)
				if cfg == nil {
					cfg = map[string]any{}
				}
				for _, line := range strings.Split(val, "\n") {
					k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
					if !ok {
						continue
					}
					switch strings.TrimSpace(k) {
					case "qoder_agent_id":
						cfg["qoder_agent_id"] = strings.TrimSpace(v)
					case "repository_url":
						if strings.TrimSpace(v) != "" {
							repo, _ := cfg["repository"].(map[string]any)
							if repo == nil {
								repo = map[string]any{}
							}
							repo["url"] = strings.TrimSpace(v)
							cfg["repository"] = repo
						}
					case "repository_ref":
						if repo, ok := cfg["repository"].(map[string]any); ok {
							repo["ref"] = strings.TrimSpace(v)
						}
					}
				}
				raw, _ := json.Marshal(cfg)
				_, err = m.adUpdFn(context.Background(), id, api.UpdateAgentRequest{RuntimeConfig: raw})
			}
			notice = "Qoder updated"
		case 11: // Access
			if m.adUpdFn == nil {
				err = fmt.Errorf("no update function")
			} else {
				req := api.UpdateAgentRequest{}
				for _, line := range strings.Split(val, "\n") {
					k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
					if !ok {
						continue
					}
					switch strings.TrimSpace(k) {
					case "visibility":
						req.Visibility = api.StrPtr(strings.TrimSpace(v))
					case "permission_mode":
						req.PermissionMode = api.StrPtr(strings.TrimSpace(v))
					}
				}
				_, err = m.adUpdFn(context.Background(), id, req)
			}
			notice = "Access updated"
		case 5:
			if m.adUpdFn == nil {
				err = fmt.Errorf("no update function")
			} else {
				_, err = m.adUpdFn(context.Background(), id, api.UpdateAgentRequest{CustomArgs: strings.Fields(val)})
			}
			notice = "Custom args updated"
		}
		return adActionMsg{err: err, notice: notice}
	}
}

func (m Model) applyADAction(msg adActionMsg) (Model, tea.Cmd) {
	m.adSaving = false
	m.wsMode = wsAgentDetail
	if msg.err != nil {
		m.adErr = msg.err
		return m, nil
	}
	m.adErr, m.wsNotice = nil, msg.notice
	return m.adReload()
}

// wsAgentDetailLines renders the tabbed detail (replaces the old
// profile+runs view; Activity keeps the runs list).
func (m Model) wsAgentDetailLines(width, height int) []string {
	a := m.wsAgent
	name := a.Name
	if name == "" {
		name = a.ID
	}
	head := name
	if st := a.StatusText(); st != "" {
		head += " · [" + st + "]"
	}
	lines := []string{truncateRunes(head, width), "— " + agentTabs[m.wsTab] + " (a/A tabs, e edit) —"}
	if m.wsNotice != "" {
		lines = append(lines, truncateRunes("✓ "+m.wsNotice, width))
	}
	if m.adErr != nil {
		lines = append(lines, truncateRunes("Error: "+m.adErr.Error(), width))
	}
	avail := height - len(lines)
	if avail <= 0 {
		return lines[:min(height, len(lines))]
	}
	rows := m.adTabRows(width)
	if len(rows) == 0 {
		lines = append(lines, m.adEmptyText())
		return lines
	}
	end := min(len(rows), m.wsOffset+avail)
	for i := m.wsOffset; i < end; i++ {
		prefix := "  "
		if i == m.wsCursor {
			prefix = "> "
		}
		lines = append(lines, truncateRunes(prefix+rows[i], width))
	}
	return lines
}

func (m Model) adEmptyText() string {
	switch m.wsTab {
	case 1:
		return "No instructions."
	case 2:
		return "No custom env."
	case 3:
		return "No skills. Press d to add one."
	case 4:
		return "No MCP config."
	case 5:
		return "No custom args."
	case 6:
		return "No runtime config."
	case 7:
		return "No Qoder agent. Press e to set qoder_agent_id."
	case 8:
		return "No apps."
	case 9:
		return "No runs yet."
	case 10:
		return "No channels for this agent."
	case 11:
		return "No access settings."
	}
	return ""
}

func (m Model) adTabRows(width int) []string {
	a := m.wsAgent
	switch m.wsTab {
	case 0:
		rows := []struct{ k, v string }{
			{"runtime", a.RuntimeID}, {"model", a.Model}, {"workspace", a.WorkspaceID},
			{"visibility", a.Visibility}, {"max_concurrent", fmt.Sprint(a.MaxConcurrentTasks)},
			{"created", formatUpdated(a.CreatedAt)}, {"updated", formatUpdated(a.UpdatedAt)},
		}
		var out []string
		if a.Description != "" {
			out = append(out, wrapText(a.Description, width)...)
		}
		if a.HasCustomEnv {
			out = append(out, fmt.Sprintf("custom_env: %d key(s)", a.CustomEnvKeyCount))
		}
		for _, kv := range rows {
			if kv.v != "" && kv.v != "0" {
				out = append(out, kv.k+": "+kv.v)
			}
		}
		return out
	case 1:
		if a.Instructions == "" {
			return nil
		}
		return wrapText(a.Instructions, width)
	case 2:
		keys := make([]string, 0, len(m.wsEnv.CustomEnv))
		for k := range m.wsEnv.CustomEnv {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []string
		for _, k := range keys {
			out = append(out, k+"="+m.wsEnv.CustomEnv[k])
		}
		return out
	case 3:
		var out []string
		for _, s := range m.wsAgentSkills {
			state := "on"
			if !s.IsEnabled() {
				state = "off"
			}
			out = append(out, fmt.Sprintf("%s [%s]", s.Name, state))
		}
		return out
	case 4:
		if len(a.MCPConfig) == 0 {
			return nil
		}
		return wrapText(string(a.MCPConfig), width)
	case 5:
		if len(a.CustomArgs) == 0 {
			return nil
		}
		return []string{strings.Join(a.CustomArgs, " ")}
	case 6:
		if len(a.RuntimeConfig) == 0 {
			return nil
		}
		return wrapText(string(a.RuntimeConfig), width)
	case 7:
		if q := qoderFields(a.RuntimeConfig); len(q) > 0 {
			return q
		}
		return nil
	case 8:
		var out []string
		for _, app := range m.wsAgentApps {
			out = append(out, fmt.Sprintf("%s [%s, %s]", app.ToolkitSlug, app.AccountScope, app.Level))
		}
		return out
	case 9:
		var out []string
		for _, r := range m.wsAgentRuns {
			row := runStart(r)
			if r.Status != "" {
				row += " · [" + r.Status + "]"
			}
			if r.IssueIdentifier != "" {
				row += " · " + r.IssueIdentifier
			}
			out = append(out, row)
		}
		return out
	case 10: // Channels
		var out []string
		for _, c := range m.wsChannels {
			name := c.BotUsername
			if name == "" {
				name = c.BotName
			}
			if name == "" {
				name = c.ID
			}
			out = append(out, fmt.Sprintf("%s · %s [%s]", c.Provider, name, c.Status))
		}
		return out
	case 11: // Access: visibility + permission mode
		return []string{"visibility: " + orDash(a.Visibility), "permission_mode: " + orDash(a.PermissionMode)}
	}
	return nil
}

func (m Model) wsAgentEditLines() []string {
	lines := []string{"— Edit " + agentTabs[m.wsTab] + " (ctrl+s save, esc cancel) —"}
	if m.adErr != nil {
		lines = append(lines, "Error: "+m.adErr.Error())
	}
	lines = append(lines, m.adEditor.View())
	return lines
}

func (m Model) wsAgentPickLines() []string {
	title := "— Add skill (enter to add, esc to cancel) —"
	if m.adPickSet {
		title = "— Set skills (space to toggle, enter to save, esc to cancel) —"
	}
	lines := []string{title}
	if m.adPickLoading {
		return append(lines, "Loading…")
	}
	if len(m.adPick) == 0 {
		return append(lines, "No skills in catalog.")
	}
	for i, s := range m.adPick {
		prefix := "  "
		if i == m.wsCursor {
			prefix = "> "
		}
		mark := " "
		if m.adPickSet && m.adPickSel[s.ID] {
			mark = "x"
		}
		lines = append(lines, prefix+mark+" "+s.Name)
	}
	return lines
}

package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Code settings screen (PRIV-234, matrix row #88): upstream
// settings/code-tab.tsx — GitHub installations, workspace repos,
// VCS connections, git identity / PR-linking toggles, plugins.
// Data through injected funcs; run.go wires the real API client.

type CurrentWorkspaceFunc func(ctx context.Context) (api.Workspace, error)
type UpdateWorkspaceFunc func(ctx context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error)
type GHInstallationsFunc func(ctx context.Context, workspaceID string) (api.GitHubInstallationsResponse, error)
type GHConnectURLFunc func(ctx context.Context, workspaceID, mode string) (api.GitHubConnectResponse, error)
type GHDeleteFunc func(ctx context.Context, workspaceID, installationID string) error
type GHReposFunc func(ctx context.Context, workspaceID, installationID string) (api.GitHubRepositoriesResponse, error)
type VCSListFunc func(ctx context.Context, workspaceID string) (api.VCSConnectionsResponse, error)
type VCSConnectFunc func(ctx context.Context, workspaceID string, req api.ConnectVCSRequest) (api.ConnectVCSResponse, error)
type VCSDeleteFunc func(ctx context.Context, workspaceID, connectionID string) error
type VCSRotateFunc func(ctx context.Context, workspaceID, connectionID string) (api.ConnectVCSResponse, error)
type PluginsFunc func(ctx context.Context, workspaceID string) ([]api.PluginInstallation, error)

func (m Model) WithCode(ws CurrentWorkspaceFunc, upd UpdateWorkspaceFunc, ghList GHInstallationsFunc, ghConnect GHConnectURLFunc, ghDel GHDeleteFunc, ghRepos GHReposFunc, vcsList VCSListFunc, vcsConnect VCSConnectFunc, vcsDel VCSDeleteFunc, vcsRotate VCSRotateFunc, plugins PluginsFunc) Model {
	m.codeWsFn, m.codeUpdFn, m.codeGHListFn, m.codeGHConnectFn, m.codeGHDelFn = ws, upd, ghList, ghConnect, ghDel
	m.codeGHReposFn, m.codeVCSListFn, m.codeVCSConnectFn, m.codeVCSDelFn, m.codeVCSRotateFn, m.codePluginsFn = ghRepos, vcsList, vcsConnect, vcsDel, vcsRotate, plugins
	return m
}

const (
	wsCode wsMode = 400 + iota
	wsCodeForm
	wsCodeConfirm
	wsCodePicker
)

type codeLoadedMsg struct {
	ws      api.Workspace
	gh      api.GitHubInstallationsResponse
	vcs     api.VCSConnectionsResponse
	plugins []api.PluginInstallation
	err     error
}

type codeActionMsg struct {
	err    error
	notice string
	reload bool
	secret string // one-time VCS webhook secret
	ws     api.Workspace
}

type codeRow struct {
	kind     string
	id       string
	label    string
	hint     string
	disabled bool
}

func (m Model) codeEnter() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.wsOffset, m.wsNotice, m.wsRefreshing, m.wsErr = wsCode, 0, 0, "", false, nil
	return m, m.codeLoadCmd()
}

func (m Model) codeLoadCmd() tea.Cmd {
	wsFn, ghFn, vcsFn, plugFn := m.codeWsFn, m.codeGHListFn, m.codeVCSListFn, m.codePluginsFn
	return func() tea.Msg {
		var msg codeLoadedMsg
		if wsFn == nil {
			msg.err = fmt.Errorf("no workspace function")
			return msg
		}
		if msg.ws, msg.err = wsFn(context.Background()); msg.err != nil {
			return msg
		}
		if ghFn != nil {
			if msg.gh, msg.err = ghFn(context.Background(), msg.ws.ID); msg.err != nil {
				return msg
			}
		}
		if vcsFn != nil {
			if msg.vcs, msg.err = vcsFn(context.Background(), msg.ws.ID); msg.err != nil {
				return msg
			}
		}
		if plugFn != nil {
			if msg.plugins, msg.err = plugFn(context.Background(), msg.ws.ID); msg.err != nil {
				return msg
			}
		}
		return msg
	}
}

func (m Model) applyCodeLoaded(msg codeLoadedMsg) (Model, tea.Cmd) {
	m.wsRefreshing = false
	if msg.err != nil {
		m.wsErr = msg.err
		return m, m.apiErrorCmd("code", msg.err)
	}
	m.wsWorkspace, m.codeGH, m.codeVCS, m.codePlugins = msg.ws, msg.gh, msg.vcs, msg.plugins
	m.wsErr, m.wsCursor = nil, 0
	return m, nil
}

func (m Model) applyCodeAction(msg codeActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.codeErr = msg.err
		return m, nil
	}
	m.codeErr = nil
	if msg.ws.ID != "" {
		m.wsWorkspace = msg.ws
	}
	if msg.secret != "" {
		m.wsNotice = "Webhook secret (one-time): " + msg.secret
	} else if msg.notice != "" {
		m.wsNotice = msg.notice
	}
	if msg.reload {
		return m, m.codeLoadCmd()
	}
	return m, nil
}

// codeRows flattens the settings into one cursorable list.
func (m Model) codeRows() []codeRow {
	ws := m.wsWorkspace
	if ws.ID == "" {
		return nil
	}
	fs := ws.GitHubSettings()
	on := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	var rows []codeRow
	rows = append(rows,
		codeRow{kind: "gh-enabled", label: "GitHub integration", hint: on(fs.Enabled)},
	)
	if len(m.codeGH.Installations) == 0 {
		rows = append(rows, codeRow{kind: "gh-connect", label: "Connect GitHub", hint: "existing", disabled: !m.codeGH.Configured})
	} else {
		for _, in := range m.codeGH.Installations {
			rows = append(rows, codeRow{kind: "gh-info", id: in.ID, label: "GitHub: " + in.AccountLogin, hint: in.AccountType, disabled: true})
			rows = append(rows, codeRow{kind: "gh-disconnect", id: in.ID, label: "Disconnect " + in.AccountLogin, disabled: !m.codeGH.CanManage})
		}
	}
	rows = append(rows,
		codeRow{kind: "gh-pr-sidebar", label: "PR sidebar", hint: on(fs.PRSidebar), disabled: !fs.Enabled},
		codeRow{kind: "gh-auto-link", label: "Auto-link PRs to issues", hint: on(fs.AutoLinkPRs), disabled: !fs.Enabled},
		codeRow{kind: "gh-co-author", label: "Co-authored-by trailer", hint: on(fs.CoAuthor), disabled: !fs.Enabled},
		codeRow{kind: "gh-identity", label: "Agent git identity", hint: fs.AgentGitIdentityMode},
		codeRow{kind: "gh-merge", label: "On PR merge, issue status", hint: ws.PRMergeStatus()},
	)
	rows = append(rows, codeRow{kind: "repo-add", label: "Add repository"})
	if m.codeGH.RepositoryBrowseConfigured && len(m.codeGH.Installations) > 0 {
		rows = append(rows, codeRow{kind: "repo-browse", label: "Browse GitHub repositories"})
	}
	for _, r := range ws.Repos {
		rows = append(rows, codeRow{kind: "repo-info", id: r.URL, label: r.URL, hint: r.Description, disabled: true})
		rows = append(rows, codeRow{kind: "repo-remove", id: r.URL, label: "Remove " + r.URL})
	}
	if m.codeVCS.Available == nil || *m.codeVCS.Available {
		rows = append(rows, codeRow{kind: "vcs-add", label: "Connect VCS (Forgejo/Gitea/GitLab)", disabled: m.codeVCS.Configured != nil && !*m.codeVCS.Configured})
		for _, c := range m.codeVCS.Connections {
			rows = append(rows, codeRow{kind: "vcs-info", id: c.ID, label: string(c.Provider) + ": " + c.InstanceURL, hint: c.AccountLogin, disabled: true})
			rows = append(rows, codeRow{kind: "vcs-rotate", id: c.ID, label: "Rotate webhook " + c.InstanceURL})
			rows = append(rows, codeRow{kind: "vcs-delete", id: c.ID, label: "Disconnect " + c.InstanceURL})
		}
	}
	for _, p := range m.codePlugins {
		state := "disabled"
		if p.Enabled {
			state = "enabled"
		}
		rows = append(rows, codeRow{kind: "plugin", id: p.ID, label: p.Name + " " + p.Version, hint: state, disabled: true})
	}
	return rows
}

func (m Model) codeSettingsUpdate(key string, val any) tea.Cmd {
	ws, upd := m.wsWorkspace, m.codeUpdFn
	return func() tea.Msg {
		if upd == nil {
			return codeActionMsg{err: fmt.Errorf("no update function")}
		}
		merged := make(map[string]any, len(ws.Settings)+1)
		for k, v := range ws.Settings {
			merged[k] = v
		}
		merged[key] = val
		w, err := upd(context.Background(), ws.ID, api.UpdateWorkspaceRequest{Settings: merged})
		return codeActionMsg{err: err, ws: w, notice: "Saved"}
	}
}

func (m Model) codeActivate(r codeRow) (Model, tea.Cmd) {
	if r.disabled {
		return m, nil
	}
	ws := m.wsWorkspace
	switch r.kind {
	case "gh-enabled":
		return m, m.codeSettingsUpdate("github_enabled", !ws.GitHubSettings().Enabled)
	case "gh-pr-sidebar":
		return m, m.codeSettingsUpdate("github_pr_sidebar_enabled", !ws.GitHubSettings().PRSidebar)
	case "gh-auto-link":
		return m, m.codeSettingsUpdate("github_auto_link_prs_enabled", !ws.GitHubSettings().AutoLinkPRs)
	case "gh-co-author":
		return m, m.codeSettingsUpdate("co_authored_by_enabled", !ws.GitHubSettings().CoAuthor)
	case "gh-identity":
		mode := "bot"
		if ws.GitHubSettings().AgentGitIdentityMode == "bot" {
			mode = "host"
		}
		return m, m.codeSettingsUpdate("agent_git_identity_mode", mode)
	case "gh-merge":
		next := "none"
		if ws.PRMergeStatus() == "none" {
			next = "done"
		}
		return m, m.codeSettingsUpdate("pr_merge_status", next)
	case "gh-connect":
		fn := m.codeGHConnectFn
		return m, func() tea.Msg {
			if fn == nil {
				return codeActionMsg{err: fmt.Errorf("no connect function")}
			}
			r, err := fn(context.Background(), ws.ID, "existing")
			if err != nil {
				return codeActionMsg{err: err}
			}
			if r.URL == "" {
				return codeActionMsg{notice: "GitHub not configured"}
			}
			return codeActionMsg{notice: "Open in browser: " + r.URL}
		}
	case "gh-disconnect":
		m.wsMode, m.codeConfirm, m.codeConfirmID = wsCodeConfirm, "gh-disconnect", r.id
	case "repo-add":
		return m.codeFormCmd("repo"), nil
	case "repo-browse":
		fn := m.codeGHReposFn
		instID := m.codeGH.Installations[0].ID
		return m, func() tea.Msg {
			if fn == nil {
				return codeActionMsg{err: fmt.Errorf("no repos function")}
			}
			r, err := fn(context.Background(), ws.ID, instID)
			if err != nil {
				return codeActionMsg{err: err}
			}
			return codePickerMsg{repos: r.Repositories}
		}
	case "repo-remove":
		m.wsMode, m.codeConfirm, m.codeConfirmID = wsCodeConfirm, "repo-remove", r.id
	case "vcs-add":
		return m.codeFormCmd("vcs"), nil
	case "vcs-delete":
		m.wsMode, m.codeConfirm, m.codeConfirmID = wsCodeConfirm, "vcs-delete", r.id
	case "vcs-rotate":
		fn := m.codeVCSRotateFn
		return m, func() tea.Msg {
			if fn == nil {
				return codeActionMsg{err: fmt.Errorf("no rotate function")}
			}
			r, err := fn(context.Background(), ws.ID, r.id)
			return codeActionMsg{err: err, secret: r.WebhookSecret, reload: true}
		}
	}
	return m, nil
}

type codePickerMsg struct{ repos []api.GitHubRepository }

func (m Model) codeFormCmd(kind string) Model {
	m.wsMode, m.codeFormKind, m.codeFormFocus, m.codeErr = wsCodeForm, kind, 0, nil
	m.codeProvider = api.VCSForgejo
	f0, f1 := textarea.New(), textarea.New()
	if kind == "vcs" {
		f0.Placeholder, f1.Placeholder = "Instance URL (e.g. https://forgejo.example.com)", "Access token"
	} else {
		f0.Placeholder, f1.Placeholder = "Repository URL (https://…)", "Description (optional)"
	}
	m.codeF0, m.codeF1 = f0, f1
	m.codeF0.Focus()
	return m
}

func (m Model) codeSubmitForm() (Model, tea.Cmd) {
	ws := m.wsWorkspace
	switch m.codeFormKind {
	case "vcs":
		req := api.ConnectVCSRequest{Provider: m.codeProvider, InstanceURL: strings.TrimSpace(m.codeF0.Value()), AccessToken: strings.TrimSpace(m.codeF1.Value())}
		if req.InstanceURL == "" || req.AccessToken == "" {
			m.codeErr = fmt.Errorf("instance URL and access token are required")
			return m, nil
		}
		m.wsMode = wsCode
		fn := m.codeVCSConnectFn
		return m, func() tea.Msg {
			if fn == nil {
				return codeActionMsg{err: fmt.Errorf("no connect function")}
			}
			r, err := fn(context.Background(), ws.ID, req)
			return codeActionMsg{err: err, secret: r.WebhookSecret, reload: true}
		}
	default:
		u := strings.TrimSpace(m.codeF0.Value())
		if u == "" {
			m.codeErr = fmt.Errorf("repository URL is required")
			return m, nil
		}
		repos := append(append([]api.WorkspaceRepo{}, ws.Repos...), api.WorkspaceRepo{URL: u, Description: strings.TrimSpace(m.codeF1.Value())})
		m.wsMode = wsCode
		upd := m.codeUpdFn
		return m, func() tea.Msg {
			if upd == nil {
				return codeActionMsg{err: fmt.Errorf("no update function")}
			}
			w, err := upd(context.Background(), ws.ID, api.UpdateWorkspaceRequest{Repos: &repos})
			return codeActionMsg{err: err, ws: w, notice: "Repository added"}
		}
	}
}

func (m Model) codeDoConfirm() (Model, tea.Cmd) {
	ws, action, id := m.wsWorkspace, m.codeConfirm, m.codeConfirmID
	m.wsMode = wsCode
	switch action {
	case "gh-disconnect":
		fn := m.codeGHDelFn
		return m, func() tea.Msg {
			if fn == nil {
				return codeActionMsg{err: fmt.Errorf("no delete function")}
			}
			return codeActionMsg{err: fn(context.Background(), ws.ID, id), reload: true}
		}
	case "vcs-delete":
		fn := m.codeVCSDelFn
		return m, func() tea.Msg {
			if fn == nil {
				return codeActionMsg{err: fmt.Errorf("no delete function")}
			}
			return codeActionMsg{err: fn(context.Background(), ws.ID, id), reload: true}
		}
	case "repo-remove":
		next := []api.WorkspaceRepo{}
		for _, r := range ws.Repos {
			if r.URL != id {
				next = append(next, r)
			}
		}
		upd := m.codeUpdFn
		return m, func() tea.Msg {
			if upd == nil {
				return codeActionMsg{err: fmt.Errorf("no update function")}
			}
			w, err := upd(context.Background(), ws.ID, api.UpdateWorkspaceRequest{Repos: &next})
			return codeActionMsg{err: err, ws: w, notice: "Repository removed"}
		}
	}
	return m, nil
}

func (m Model) handleCodeKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsCodeForm:
		switch key {
		case "tab", "shift+tab":
			if m.codeFormFocus == 0 {
				m.codeF0.Blur()
				m.codeF1.Focus()
				m.codeFormFocus = 1
			} else {
				m.codeF1.Blur()
				m.codeF0.Focus()
				m.codeFormFocus = 0
			}
			return m, nil, true
		case "ctrl+s":
			m2, c := m.codeSubmitForm()
			return m2, c, true
		case "esc":
			m.wsMode = wsCode
			return m, nil, true
		case "S":
			if m.codeFormFocus == 0 && m.codeFormKind == "vcs" {
				vals := make([]string, len(api.VCSProviders))
				for i, p := range api.VCSProviders {
					vals[i] = string(p)
				}
				m.codeProvider = api.VCSProvider(cycle(vals, string(m.codeProvider), 1))
				return m, nil, true
			}
		}
		if m.codeFormFocus == 0 {
			var cmd tea.Cmd
			m.codeF0, cmd = m.codeF0.Update(msg)
			return m, cmd, true
		}
		var cmd tea.Cmd
		m.codeF1, cmd = m.codeF1.Update(msg)
		return m, cmd, true
	case wsCodeConfirm:
		switch key {
		case "y":
			m2, c := m.codeDoConfirm()
			return m2, c, true
		case "n", "esc":
			m.wsMode = wsCode
		}
		return m, nil, true
	case wsCodePicker:
		switch key {
		case "esc":
			m.wsMode = wsCode
		case "up":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down":
			if m.wsCursor < len(m.codePickRepos)-1 {
				m.wsCursor++
			}
		case "enter", "space":
			if m.wsCursor < len(m.codePickRepos) {
				id := m.codePickRepos[m.wsCursor].ID
				if m.codePickSel == nil {
					m.codePickSel = map[int64]bool{}
				}
				m.codePickSel[id] = !m.codePickSel[id]
			}
		case "ctrl+s":
			ws, upd := m.wsWorkspace, m.codeUpdFn
			sel := m.codePickSel
			m.wsMode = wsCode
			pickRepos := m.codePickRepos
			return m, func() tea.Msg {
				if upd == nil {
					return codeActionMsg{err: fmt.Errorf("no update function")}
				}
				have := map[string]bool{}
				for _, r := range ws.Repos {
					have[r.URL] = true
				}
				next := append([]api.WorkspaceRepo{}, ws.Repos...)
				for _, r := range pickRepos {
					if sel[r.ID] && !have[r.CloneURL] {
						next = append(next, api.WorkspaceRepo{URL: r.CloneURL})
					}
				}
				w, err := upd(context.Background(), ws.ID, api.UpdateWorkspaceRequest{Repos: &next})
				return codeActionMsg{err: err, ws: w, notice: "Repositories saved"}
			}, true
		}
		return m, nil, true
	}
	// Main list.
	rows := m.codeRows()
	switch key {
	case "up", "k":
		if m.wsCursor > 0 {
			m.wsCursor--
		}
		return m, nil, true
	case "down", "j":
		if m.wsCursor < len(rows)-1 {
			m.wsCursor++
		}
		return m, nil, true
	case "enter", "space":
		if m.wsCursor < len(rows) {
			m2, c := m.codeActivate(rows[m.wsCursor])
			return m2, c, true
		}
	case "g":
		if r := findCodeRow(rows, "gh-connect"); r != nil {
			m2, c := m.codeActivate(*r)
			return m2, c, true
		}
	case "n":
		if r := findCodeRow(rows, "vcs-add"); r != nil {
			m2, c := m.codeActivate(*r)
			return m2, c, true
		}
	case "r":
		m.wsRefreshing = true
		return m, m.codeLoadCmd(), true
	}
	return m, nil, false
}

func findCodeRow(rows []codeRow, kind string) *codeRow {
	for i := range rows {
		if rows[i].kind == kind && !rows[i].disabled {
			return &rows[i]
		}
	}
	return nil
}

func (m Model) codeBodyLines(width, height int) []string {
	if m.wsWorkspace.ID == "" {
		if m.wsErr != nil {
			return []string{m.wsErr.Error(), "Press r to retry."}
		}
		return []string{"Loading code settings…"}
	}
	var lines []string
	if m.wsNotice != "" {
		lines = append(lines, m.wsNotice)
	}
	if m.codeErr != nil {
		lines = append(lines, "! "+m.codeErr.Error())
	}
	switch m.wsMode {
	case wsCodeForm:
		if m.codeFormKind == "vcs" {
			lines = append(lines, "Connect VCS — provider: "+string(m.codeProvider)+" (S to cycle)")
		} else {
			lines = append(lines, "Add repository")
		}
		lines = append(lines, "Field 1: "+m.codeF0.Value(), "Field 2: "+m.codeF1.Value())
		lines = append(lines, "Tab switch · Ctrl+S save · Esc cancel")
		return lines
	case wsCodeConfirm:
		lines = append(lines, "Confirm: "+m.codeConfirm+" "+m.codeConfirmID+"? y/n")
		return lines
	case wsCodePicker:
		lines = append(lines, "Select repositories (Enter toggles, Ctrl+S saves)")
		for i, r := range m.codePickRepos {
			mark := "  "
			if m.codePickSel[r.ID] {
				mark = "[x]"
			}
			prefix := "  "
			if i == m.wsCursor {
				prefix = "> "
			}
			lines = append(lines, prefix+mark+" "+r.FullName)
		}
		return lines
	}
	rows := m.codeRows()
	if m.wsCursor >= len(rows) {
		m.wsCursor = max(0, len(rows)-1)
	}
	for i, r := range rows {
		prefix := "  "
		if i == m.wsCursor {
			prefix = "> "
		}
		line := prefix + r.label
		if r.hint != "" {
			line += "  (" + r.hint + ")"
		}
		lines = append(lines, line)
	}
	if len(rows) == 0 {
		lines = append(lines, "No code settings.")
	}
	return lines
}

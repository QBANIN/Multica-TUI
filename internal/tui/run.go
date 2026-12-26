package tui

import (
	"context"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// Run resolves flags/env/file and starts the Bubble Tea program (alt
// screen, mouse cell motion). With an incomplete or unparsable config it
// opens the config screen first — no API client, no fetch — and only
// builds the client after a saved config validates.
func Run(flags config.Flags) error {
	if flags.Color != nil {
		setColorOverride(*flags.Color)
	}
	path := config.SavePath(flags)
	cfg, origins, loadErr := config.ResolveWithOrigins(flags, os.Getenv, path)
	if loadErr != nil {
		cfg = config.Config{ServerURL: config.DefaultServerURL}
	}
	setThemeSources(flags.Theme, cfg.Theme)
	st, dumb := defaultStyles()
	m := newModelWithWrite(nil, nil, nil, nil, nil, nil, cfg.ServerURL, st, dumb)
	m = m.WithTheme(cfg, func(c config.Config) error { return config.Save(path, c) }).WithConfig(cfg, origins, path, loadErr,
		func(c config.Config) error { return config.Save(path, c) },
		func() (config.Config, []config.FieldOrigin, error) {
			return config.ResolveWithOrigins(flags, os.Getenv, path)
		},
		func(m Model, c config.Config) (Model, tea.Cmd) { return m.applyClient(c) },
		true)
	if loadErr == nil && cfg.Validate() == nil {
		// Valid startup config: main screen, no config gate.
		// Init re-issues the first fetch.
		m, _ = m.applyClient(cfg)
		opts := []tea.ProgramOption{tea.WithAltScreen()}
		if os.Getenv("TERM") != "dumb" {
			opts = append(opts, tea.WithMouseAllMotion())
		}
		_, err := tea.NewProgram(m, opts...).Run()
		return err
	}
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if os.Getenv("TERM") != "dumb" {
		opts = append(opts, tea.WithMouseAllMotion())
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}

// applyClient wires every fetch/write function to a client for cfg and
// switches to the main screen with a first fetch. On client construction
// failure it stays on the config screen with the error shown.
func (m Model) applyClient(cfg config.Config) (Model, tea.Cmd) {
	client, err := api.New(cfg)
	if err != nil {
		m.config.mode, m.config.errMsg = configEditing, err.Error()
		return m, nil
	}
	fetch := func(ctx context.Context) ([]api.Issue, error) {
		return client.ListIssues(ctx, api.DefaultIssueLimit)
	}
	detail := func(ctx context.Context, id string) (Detail, error) {
		iss, err := client.GetIssue(ctx, id)
		if err != nil {
			return Detail{}, err
		}
		comments, err := client.ListComments(ctx, id, api.DefaultIssueLimit)
		if err != nil {
			return Detail{Issue: iss}, err
		}
		activity, actErr := client.ListActivity(ctx, id, api.DefaultIssueLimit)
		if len(iss.Attachments) == 0 {
			if atts, err := client.ListAttachments(ctx, id); err == nil {
				iss.Attachments = atts
			}
		}
		return Detail{Issue: iss, Comments: comments, Activity: activity, ActivityErr: actErr != nil}, nil
	}
	post := func(ctx context.Context, id, body string, ids []string) (api.Comment, error) {
		return client.PostCommentWithAttachments(ctx, id, body, ids)
	}
	upload := func(ctx context.Context, path, id string) (api.Attachment, error) {
		return client.UploadFile(ctx, path, api.UploadOptions{IssueID: id})
	}
	del := func(ctx context.Context, id string) error { return client.DeleteAttachment(ctx, id) }
	create := func(ctx context.Context, req api.CreateIssueRequest) (api.Issue, error) {
		return client.CreateIssue(ctx, req)
	}
	download := func(ctx context.Context, att api.Attachment) ([]byte, error) {
		if att.ThumbnailURL != "" {
			return client.DownloadThumbnail(ctx, att)
		}
		return client.DownloadAttachment(ctx, att)
	}
	m.fetch, m.detailFetch, m.postComment, m.createIssue = fetch, detail, post, create
	m.updateIssue, m.assigneesFn = client.UpdateIssue, client.ListAssignees
	m.upload, m.deleteAttachment = upload, del
	m.deleteIssue = client.DeleteIssue
	m.download, m.openFn, m.saveFn = download, OpenExternal, SaveDownload
	m.wsAgentsFn, m.wsAgentRunsFn, m.wsSquadsFn, m.wsMembersFn = client.ListAgents, func(ctx context.Context, id string) ([]api.Run, error) {
		return client.ListAgentRuns(ctx, id, api.DefaultIssueLimit)
	}, client.ListSquads, client.ListSquadMembers
	m.wsRunsFn, m.wsRunMsgsFn, m.wsSessionsFn, m.wsMessagesFn, m.wsSendFn = client.ListRuns, client.ListRunMessages, client.ListChatSessions, client.ListChatMessages, client.SendChatMessage
	m = m.WithProjects(func(ctx context.Context) ([]api.Project, error) { return client.ListProjects(ctx, true) }, client.GetProject, client.CreateProject, client.UpdateProject, client.DeleteProject, client.ArchiveProject, client.RestoreProject, func(ctx context.Context, id string) ([]api.Issue, error) {
		return client.ListProjectIssues(ctx, id, api.DefaultIssueLimit)
	}, client.SetIssueProject)
	m = m.WithSettingsExtra(SettingsExtraFuncs{
		WorkspaceID: cfg.WorkspaceID,
		Channels:    client.ListChannelInstallations, DeleteChannel: client.DeleteChannelInstallation,
		SlackBYO: client.RegisterSlackBYO, DingTalkBYO: client.RegisterDingTalkBYO,
		QuickActions: func(ctx context.Context) ([]api.QuickAction, error) { return client.ListQuickActions(ctx, false) },
		CreateQuick:  client.CreateQuickAction, DeleteQuick: client.DeleteQuickAction, RunQuick: client.RunQuickAction,
		Plugins: client.ListPluginInstallations, UninstallPlugin: client.UninstallPlugin, PluginInvocations: client.ListPluginInvocations,
		McpServers: client.ListWorkspaceMcpServers, CreateMcp: client.CreateWorkspaceMcpServer, DeleteMcp: client.DeleteWorkspaceMcpServer,
		Grants: client.ListMcpOAuthGrants, RevokeGrant: client.RevokeMcpOAuthGrant, AuthorizeMcp: client.AuthorizeMcpOAuth, McpLogs: client.ListMcpCallLogs,
		Tokens: client.ListPersonalAccessTokens, CreateToken: client.CreatePersonalAccessToken, RevokeToken: client.RevokePersonalAccessToken, CliToken: client.IssueCliToken,
		Summary: client.GetWorkspaceSubscriptionSummary, Balance: client.GetCloudBillingBalance,
		Checkout: client.CreateWorkspaceSubscriptionCheckout, Portal: client.CreateWorkspaceSubscriptionPortal,
		ScanSettings: client.GetSecretScanSettings, SetScanMode: client.SetSecretScanMode, Findings: client.ListSecretFindings,
		Redact: client.RedactSecretFindings, Dismiss: client.DismissSecretFindings,
		Folders: client.ListProjectFolders, CreateFolder: client.CreateProjectFolder, RenameFolder: client.RenameProjectFolder,
		MoveFolder: client.MoveProjectFolder, DeleteFolder: client.DeleteProjectFolder,
	})
	m.host = cfg.ServerURL
	m.notifCfg = cfg.Notifications
	m.view, m.currentScreen = viewList, InitialScreen()
	m.config.gate, m.config.errMsg = false, ""
	m.loading, m.fetched, m.err = true, false, nil
	return m, m.fetchCmd()
}

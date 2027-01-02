package tui

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// Run resolves flags/env/file and starts the Bubble Tea program (alt
// screen, mouse cell motion). With an incomplete or unparsable config it
// opens the config screen first — no API client, no fetch — and only
// builds the client after a saved config validates.
// startupGateErr gates MULTICA_HTTP_TIMEOUT before NewProgram, not
// only in api.New: an invalid value must reach the config screen.
func startupGateErr(cfg config.Config, loadErr error, timeoutFromEnv func(func(string) string) (time.Duration, error)) error {
	if loadErr != nil || cfg.Validate() != nil {
		return loadErr
	}
	if _, err := timeoutFromEnv(os.Getenv); err != nil {
		return err
	}
	return nil
}

func Run(flags config.Flags) error {
	if flags.Color != nil {
		setColorOverride(*flags.Color)
	}
	path := config.SavePath(flags)
	cfg, origins, loadErr := config.ResolveWithOrigins(flags, os.Getenv, path)
	loadErr = startupGateErr(cfg, loadErr, api.TimeoutFromEnv)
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
		_, err := tea.NewProgram(m).Run()
		return err
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

// applyClient wires every fetch/write function to a client for cfg and
// switches to the main screen with a first fetch. On client construction
// failure it stays on the config screen with the error shown.
func (m Model) applyClient(cfg config.Config) (Model, tea.Cmd) {
	return m.applyClientAt(cfg, config.SavePath(config.Flags{}))
}

func (m Model) applyClientAt(cfg config.Config, path string) (Model, tea.Cmd) {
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
		pulls, pullErr := client.IssuePullRequests(ctx, id)
		return Detail{Issue: iss, Comments: comments, Activity: activity, ActivityErr: actErr != nil, PullRequests: pulls, PullErr: pullErr != nil}, nil
	}
	post := func(ctx context.Context, id, body string, ids []string) (api.Comment, error) {
		return client.PostCommentWithAttachments(ctx, id, body, ids)
	}
	commentAction := func(ctx context.Context, id, action string) (api.Comment, error) {
		switch action {
		case "resolve":
			return client.SetCommentResolved(ctx, id, true)
		case "unresolve":
			return client.SetCommentResolved(ctx, id, false)
		case "pin":
			return client.SetCommentPinned(ctx, id, true)
		case "unpin":
			return client.SetCommentPinned(ctx, id, false)
		default: // "restore"
			return client.RestoreComment(ctx, id)
		}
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
	m.fetch, m.detailFetch, m.postComment, m.createIssue, m.commentAction = fetch, detail, post, create, commentAction
	m.updateIssue, m.assigneesFn = client.UpdateIssue, client.ListAssignees
	m.labelsFn = func(ctx context.Context) ([]api.Label, error) { return client.ListLabels(ctx, "issue") }
	m.issueLabelsFn = client.ListIssueLabels
	m.propsFn = func(ctx context.Context) ([]api.IssueProperty, error) { return client.ListProperties(ctx, false) }
	m.setLabelsFn, m.setPropFn, m.unsetPropFn = client.SetIssueLabels, client.SetIssueProperty, client.UnsetIssueProperty
	m.upload, m.deleteAttachment = upload, del
	m.deleteIssue = client.DeleteIssue
	m = m.WithExtras(client.MarkIssueRead, client.MarkIssueUnread, client.SubscribeToIssue, client.UnsubscribeFromIssue, client.AddIssueReaction, client.RemoveIssueReaction, client.AddCommentReaction, client.RemoveCommentReaction, client.ListIssueViews, client.CreateIssueView, client.UpdateIssueView, client.DeleteIssueView, client.ListIssueWorkflows, client.CreateIssueWorkflow, client.DeleteIssueWorkflow, client.SetWorkflowHandoff, client.PreviewWorkflowHandoff, client.ListIssueSubscribers, client.ListCommentReactions, client.UnsubscribeFromIssueSubtree)
	m.fetchQuery, m.moveIssue, m.batchDelete, m.quickCreate = client.ListIssuesQuery, client.MoveIssue, client.BatchDeleteIssues, client.QuickCreateIssue
	m.updateCommentFn, m.deleteCommentFn, m.meFn = client.UpdateComment, client.DeleteComment, client.GetMe
	m.download, m.openFn, m.saveFn = download, OpenExternal, SaveDownload
	m.wsAgentsFn, m.wsAgentRunsFn, m.wsSquadsFn, m.wsMembersFn = client.ListAgents, func(ctx context.Context, id string) ([]api.Run, error) {
		return client.ListAgentRuns(ctx, id, api.DefaultIssueLimit)
	}, client.ListSquads, client.ListSquadMembers
	m.wsRunsFn, m.wsRunMsgsFn, m.wsSessionsFn, m.wsMessagesFn, m.wsSendFn = client.ListRuns, client.ListRunMessages, client.ListChatSessions, client.ListChatMessages, client.SendChatMessage
	m = m.WithInbox(client.ListInbox,
		func(ctx context.Context, id string) error { _, err := client.MarkInboxRead(ctx, id); return err },
		func(ctx context.Context, id string) error { _, err := client.MarkInboxUnread(ctx, id); return err },
		func(ctx context.Context, id string) error { _, err := client.ArchiveInbox(ctx, id); return err },
		client.SnoozeInbox, client.MarkAllInboxRead)
	m = m.WithGlobalSearch(func(ctx context.Context, q string) ([]api.SearchIssueResult, []api.SearchProjectResult, []api.SearchDocResult, error) {
		return client.SearchAll(ctx, q, api.DefaultSearchLimit)
	})
	m = m.WithAgentDetail(client.GetAgentDetail, client.UpdateAgent, client.GetAgentEnv, client.UpdateAgentEnv, client.ListAgentSkills, client.ListSkills, client.SetAgentSkills, client.AddAgentSkills, client.SetAgentSkillEnabled, client.RemoveAgentSkill, client.ListAgentApps, client.UpdateAgentApps)
	m = m.WithMembers(client.ListMembers, client.CreateMember, client.UpdateMember, client.SetMemberProjects, client.DeleteMember, client.LeaveCurrentWorkspace, client.ListWorkspaceInvitations, client.RevokeInvitation, client.ListMyInvitations, client.GetInvitation, client.AcceptInvitation, client.DeclineInvitation, client.CreateShareLink, client.ListShareLinks, client.RevokeShareLink)
	m = m.WithRuntimes(client.ListRuntimes, client.GetRuntime, client.UpdateRuntime, client.DeleteRuntime, client.UnbindAgentsAndDeleteRuntime, client.GetRuntimeUsage, client.GetRuntimeUsageByAgent, client.GetRuntimeRateLimits)
	m = m.WithRuntimeProfiles(client.ListRuntimeProfiles)
	m = m.WithUsage(client.UsageAll)
	m = m.WithPins(client.ListPins, client.CreatePin, client.DeletePin, client.ReorderPins, client.CreateFeedback, client.MarkWhatsNewSeen)
	m = m.WithProjects(func(ctx context.Context) ([]api.Project, error) { return client.ListProjects(ctx, true) }, client.GetProject, client.CreateProject, client.UpdateProject, client.DeleteProject, client.ArchiveProject, client.RestoreProject, func(ctx context.Context, id string) ([]api.Issue, error) {
		return client.ListProjectIssues(ctx, id, api.DefaultIssueLimit)

	}, client.SetIssueProject, client.ListProjectMembers, client.AddProjectMembers, client.RemoveProjectMember, client.ListWorkspaceMembers, client.ListProjectResources, client.CreateProjectResource, client.UpdateProjectResource, client.DeleteProjectResource)
	m = m.WithSettingsExtra(SettingsExtraFuncs{
		WorkspaceID: cfg.WorkspaceID,
		Channels:    client.ListChannelInstallations, DeleteChannel: client.DeleteChannelInstallation,
		SlackBYO: client.RegisterSlackBYO, DingTalkBYO: client.RegisterDingTalkBYO,
		QuickActions: func(ctx context.Context) ([]api.QuickAction, error) { return client.ListQuickActions(ctx, false) },
		CreateQuick:  client.CreateQuickAction, DeleteQuick: client.DeleteQuickAction, RunQuick: client.RunQuickAction,
		Plugins: client.ListPlugins, UninstallPlugin: client.UninstallPlugin, PluginInvocations: client.ListPluginInvocations,
		McpServers: client.ListWorkspaceMcpServers, CreateMcp: client.CreateWorkspaceMcpServer, DeleteMcp: client.DeleteWorkspaceMcpServer,
		Grants: client.ListMcpOAuthGrants, RevokeGrant: client.RevokeMcpOAuthGrant, AuthorizeMcp: client.AuthorizeMcpOAuth, McpLogs: client.ListMcpCallLogs,
		Tokens: client.ListPersonalAccessTokens, CreateToken: client.CreatePersonalAccessToken, RevokeToken: client.RevokePersonalAccessToken, CliToken: client.IssueCliToken,
		ApiKeys: client.ListApiKeys, CreateApiKey: client.CreateApiKey, RevokeApiKey: client.RevokeApiKey,
		Summary: client.GetWorkspaceSubscriptionSummary, Balance: client.GetCloudBillingBalance,
		Checkout: client.CreateWorkspaceSubscriptionCheckout, Portal: client.CreateWorkspaceSubscriptionPortal,
		PreviewPlan: client.PreviewPlanChange, ChangePlan: client.ChangePlan,
		CancelScheduled: client.CancelScheduledPlanChange, StartTrial: client.StartTrial,
		VoiceEnabled: cfg.VoiceEnabled,
		VoicePref: func(_ context.Context, enabled bool) error {
			c := cfg
			c.VoiceEnabled = enabled
			if m.config.save != nil {
				return m.config.save(c)
			}
			return nil
		},
		ScanSettings: client.GetSecretScanSettings, SetScanMode: client.SetSecretScanMode, Findings: client.ListSecretFindings,
		Redact: client.RedactSecretFindings, Dismiss: client.DismissSecretFindings,
		Folders: client.ListProjectFolders, CreateFolder: client.CreateProjectFolder, RenameFolder: client.RenameProjectFolder,
		MoveFolder: client.MoveProjectFolder, DeleteFolder: client.DeleteProjectFolder,
	})
	m = m.WithProjectExtras(func(ctx context.Context) ([]api.WorkspaceMember, []api.Agent, error) {
		members, err := client.ListWorkspaceMembers(ctx)
		if err != nil {
			return nil, nil, err
		}
		agents, err := client.ListAgents(ctx)
		return members, agents, err
	}, client.GetProjectCheckin, client.RunProjectCheckin)
	m = m.WithDocs(client.ListDocTree, client.GetDoc, client.CreateDoc, client.UpdateDoc, client.MoveDoc, client.DeleteDoc, client.ListDocComments, client.CreateDocComment, client.SetDocCommentResolved, client.DeleteDocComment, client.ListDocVersions, client.GetDocVersion, client.CreateDocFolder, client.RenameDocFolder, client.MoveDocFolder, client.DeleteDocFolder, client.ReorderDocTree)
	m = m.WithDocCollab(client.DocCollabTicket)
	m = m.WithCode(client.CurrentWorkspace, client.UpdateWorkspace, client.ListGitHubInstallations, client.GitHubConnectURL, client.DeleteGitHubInstallation, client.ListGitHubInstallationRepositories, client.ListVCSConnections, client.ConnectVCS, client.DeleteVCSConnection, client.RotateVCSWebhook, client.ListPlugins)
	m = m.WithWorkspaces(client.ListWorkspaces, client.UpdateWorkspace, client.DeleteWorkspace, client.LeaveWorkspace, func(m Model, id string) (Model, tea.Cmd) {
		c := cfg
		c.WorkspaceID = id
		if m.config.save != nil {
			_ = m.config.save(c)
		}
		m.currentWorkspaceID = id
		return m.applyClient(c)
	})
	m.currentWorkspaceID = cfg.WorkspaceID

	m = m.WithRelations(client.ListChildIssues, client.ListIssueDuplicates, client.SetParent, client.AddBlocker, client.RemoveBlocker, client.AddBlocking, client.RemoveBlocking, client.MarkDuplicate)
	m = m.WithTasks(client.ListIssueTasks, client.RerunIssue, client.CancelTask)
	m = m.WithWakeups(client.ListIssueWakeups, client.ListIssueSystemWakeups, client.CreateIssueWakeup, client.EnableIssueWakeup, func(ctx context.Context, id, w string, _ int) error { return client.DisableIssueWakeup(ctx, id, w) }, client.RestoreIssueWakeup, func(ctx context.Context, id, w string, _ int) error { return client.TriggerIssueWakeup(ctx, id, w) }, func(ctx context.Context, id, w string, _ int) error { return client.DeleteIssueWakeup(ctx, id, w) }, client.EditIssueWakeupInstruction, client.UpdateIssueSystemWakeup)
	m = m.WithAgents(client.CreateAgent, client.UpdateAgent, client.ArchiveAgent, client.RestoreAgent, client.CancelAgentTasks, client.ListRuntimes, client.CreateAgentBuilderSession)
	m = m.WithP2(client.ListAgentTemplates, client.AgentBuilderSend, client.AgentBuilderMessages, client.SendChatMessageWithContext, client.ListSquadActivity)
	m = m.WithSquads(client.CreateSquad, client.UpdateSquad, client.DeleteSquad, client.AddSquadMember, client.RemoveSquadMember, client.UpdateSquadMemberRole)
	m = m.WithSquadExtras(
		func(ctx context.Context, id string) (string, []byte, error) { return client.ExportSquad(ctx, id, nil) }, client.ImportSquad,
		client.GetQoderConnection, client.SaveQoderConnection, client.ResumeQoderConnection, client.CheckQoderConnection,
		client.StopQoderConnection, client.DisconnectQoderConnection, client.ListQoderEnvironments,
		func(ctx context.Context, runtimeID string) ([]api.RuntimeLocalSkillSummary, error) {
			req, err := client.InitiateListLocalSkills(ctx, runtimeID)
			if err != nil {
				return nil, err
			}
			for i := 0; i < 10; i++ {
				time.Sleep(100 * time.Millisecond)
				req, err = client.GetListLocalSkillsResult(ctx, runtimeID, req.ID)
				if err != nil {
					return nil, err
				}
				if req.Status == "failed" || req.Status == "timeout" {
					return nil, fmt.Errorf("local skills list %s: %s", req.Status, req.Error)
				}
				if req.Status == "completed" {
					return req.Skills, nil
				}
			}
			return req.Skills, nil
		},
		func(ctx context.Context, runtimeID, skillKey string) (string, error) {
			req, err := client.InitiateImportLocalSkill(ctx, runtimeID, api.ImportLocalSkillRequest{SkillKey: skillKey, Action: "overwrite"})
			if err != nil {
				return "", err
			}
			for i := 0; i < 10; i++ {
				time.Sleep(100 * time.Millisecond)
				req, err = client.GetImportLocalSkillResult(ctx, runtimeID, req.ID)
				if err != nil {
					return "", err
				}
				if req.Status == "failed" || req.Status == "timeout" {
					return "", fmt.Errorf("local skill import %s: %s", req.Status, req.Error)
				}
				if req.Status == "completed" {
					return req.Status, nil
				}
			}
			return req.Status, nil
		},
		client.ListChatSessionWakeups, client.ListMyChatWakeups,
		func(ctx context.Context, sessionID, wakeupID, action string) error {
			if strings.HasPrefix(action, "reschedule:") {
				iv, _ := strconv.Atoi(strings.TrimPrefix(action, "reschedule:"))
				return client.RescheduleChatWakeup(ctx, sessionID, wakeupID, api.ChatWakeupTiming{IntervalSeconds: &iv})
			}
			switch action {
			case "cancel":
				return client.CancelChatWakeup(ctx, sessionID, wakeupID)
			case "restore":
				return client.RestoreChatWakeup(ctx, sessionID, wakeupID)
			case "retry":
				return client.RetryChatWakeup(ctx, sessionID, wakeupID)
			case "fire":
				return client.FireChatWakeup(ctx, sessionID, wakeupID)
			}
			return nil
		},
		client.ListChatPinnedAgents, func(ctx context.Context, id string) error { _, err := client.PinChatAgent(ctx, id); return err }, client.UnpinChatAgent,
		func(ctx context.Context) ([]api.PendingChatTaskItem, error) {
			r, err := client.ListPendingChatTasks(ctx)
			return r.Tasks, err
		}, client.ClearQueuedChatTasks,
		cfg.WorkspaceID)
	m = m.WithChat(client.CreateChatSession, client.DeleteChatSession, client.UpdateChatSession, client.SetChatSessionPinned, client.SetChatSessionArchived)
	m = m.WithWorkspaceCreate(client.CreateWorkspace, func(m Model, id string) (Model, tea.Cmd) {
		c := cfg
		c.WorkspaceID = id
		if m.config.save != nil {
			_ = m.config.save(c)
		}
		m.currentWorkspaceID = id
		return m.applyClient(c)
	})
	m = m.WithAutopilots(func(ctx context.Context, status string) ([]api.Autopilot, error) {
		return client.ListAutopilots(ctx, status)
	}, client.GetAutopilot, client.CreateAutopilot, client.UpdateAutopilot, client.DeleteAutopilot, client.CreateAutopilotTrigger, client.DeleteAutopilotTrigger, client.ListAutopilotRuns, client.GetAutopilotRun, client.TriggerAutopilot, client.ListWorkspaceSystemWakeups)
	m = m.WithAutopilotDeliveries(client.ListAutopilotDeliveries)
	m = m.WithChatExtras(client.RegenerateChatQuickActions, func(ctx context.Context, agentID string) (api.ChatSession, error) {
		return client.CreateChatSession(ctx, agentID, "")
	}, TranscribeVoice)
	m = m.WithSkills(client.ListSkillSummaries, client.GetSkill, client.CreateSkill, client.UpdateSkill, client.DeleteSkill, client.ImportSkill, client.RefreshSkill, client.ListSkillVersions, client.GetSkillVersion, client.RestoreSkillVersion)
	m = m.WithApps(client.GetAppsOverview, client.ListAppCatalog, client.ConnectTeamApp, client.ConnectPersonalApp, client.DisconnectTeamApp, client.RequestTeamApp, client.DismissTeamAppRequest)
	m = m.WithAuth(authFuncs{
		Logout: client.Logout, Refresh: client.RefreshSession, CliToken: client.IssueCliToken,
		CliLoginCode: client.CreateCliLoginCode, AuthorizeMCP: client.AuthorizeMcpOAuth, GoogleLogin: client.GoogleLogin,
		Checkout: client.CreateWorkspaceSubscriptionCheckoutRequest, Onboard: client.MarkOnboardingComplete,
		Redeem:  client.RedeemBinding,
		Current: func() config.Config { return cfg },
		Save:    func(c config.Config) error { return config.Save(path, c) },
	})
	m.host = cfg.ServerURL
	m.workspaceID = cfg.WorkspaceID
	m.stGetMe, m.stUpdateMe = client.GetMe, client.UpdateMe
	m.stGHConnect, m.stGHDisc, m.stDeleteAcct = client.MeGitHubConnectURL, client.DisconnectGitHub, client.DeleteAccount
	m.stTFStatus, m.stTFSetup, m.stTFConfirm, m.stTFDisable = client.GetTwoFactorStatus, client.SetupTotp, client.ConfirmTotp, client.DisableTotp
	m.stNotifGet, m.stNotifSet = client.GetNotificationPreferences, client.UpdateNotificationPreferences
	m.stPrefsGet, m.stPrefsSet = client.GetUserPreferences, client.UpdateUserPreferences
	m.stLabels = func(ctx context.Context) ([]api.Label, error) { return client.ListLabels(ctx, "issue") }
	m.stLabelCreate, m.stLabelUpdate, m.stLabelDel = client.CreateLabel, client.UpdateLabel, client.DeleteLabel
	m.stStatuses = func(ctx context.Context) ([]api.IssueStatusEntry, error) { return client.ListIssueStatuses(ctx, false) }
	m.stStatusCreate, m.stStatusUpdate, m.stStatusArch = client.CreateIssueStatus, client.UpdateIssueStatus, client.ArchiveIssueStatus
	m.stProps = func(ctx context.Context) ([]api.IssueProperty, error) { return client.ListProperties(ctx, false) }
	m.stGetWorkspace, m.stUpdateWorkspace = client.GetWorkspace, client.UpdateWorkspace
	m.stPropCreate, m.stPropUpdate = client.CreateProperty, client.UpdateProperty
	m.notifCfg = cfg.Notifications
	m.view, m.currentScreen = viewList, InitialScreen()
	m.config.gate, m.config.errMsg = false, ""
	m.loading, m.fetched, m.err = true, false, nil
	// Home aggregates need agents+runs too: homeEnter sets wsLoading
	// and returns the fetch cmd (Run wraps it via batchInitModel;
	// configStart returns it directly). Init skips a duplicate.
	m, homeCmd := m.homeEnter()
	return m, tea.Batch(m.fetchCmd(), homeCmd)
}

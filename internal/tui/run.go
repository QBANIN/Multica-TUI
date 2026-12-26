package tui

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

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
	m = m.WithSquads(client.CreateSquad, client.UpdateSquad, client.DeleteSquad, client.AddSquadMember, client.RemoveSquadMember, client.UpdateSquadMemberRole)
	m = m.WithExtras(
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
	m.host = cfg.ServerURL
	m.notifCfg = cfg.Notifications
	m.view, m.currentScreen = viewList, InitialScreen()
	m.config.gate, m.config.errMsg = false, ""
	m.loading, m.fetched, m.err = true, false, nil
	return m, m.fetchCmd()
}

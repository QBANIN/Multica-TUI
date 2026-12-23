package tui

import (
	"context"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// Run builds the API client from cfg and starts the Bubble Tea program
// (alt screen, mouse cell motion). It blocks until the user quits.
func Run(cfg config.Config) error {
	client, err := api.New(cfg)
	if err != nil {
		return err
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
	// All-motion mouse: the M7.1 map needs presses, double-clicks and the
	// wheel; TERM=dumb terminals get no mouse at all.
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if os.Getenv("TERM") != "dumb" {
		opts = append(opts, tea.WithMouseAllMotion())
	}
	download := func(ctx context.Context, att api.Attachment) ([]byte, error) {
		if att.ThumbnailURL != "" {
			return client.DownloadThumbnail(ctx, att)
		}
		return client.DownloadAttachment(ctx, att)
	}
	_, err = tea.NewProgram(NewModelWithWorkspace(fetch, detail, post, create, client.UpdateIssue, client.ListAssignees, client.ListAgents, func(ctx context.Context, id string) ([]api.Run, error) {
		return client.ListAgentRuns(ctx, id, api.DefaultIssueLimit)
	}, client.ListSquads, client.ListSquadMembers, client.ListRuns, client.ListRunMessages, client.ListChatSessions, client.ListChatMessages, client.SendChatMessage, cfg.ServerURL).WithUpload(upload, ClipboardImagePath).WithDelete(del).WithDownload(download, OpenExternal, SaveDownload), opts...).Run()
	return err
}

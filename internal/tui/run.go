package tui

import (
	"context"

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
		return Detail{Issue: iss, Comments: comments, Activity: activity, ActivityErr: actErr != nil}, nil
	}
	post := func(ctx context.Context, id, body string) (api.Comment, error) {
		return client.PostComment(ctx, id, body)
	}
	_, err = tea.NewProgram(NewModelWithWrite(fetch, detail, post,
		client.CreateIssue, client.UpdateIssue, client.ListAssignees, cfg.ServerURL),
		tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

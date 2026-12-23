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
	_, err = tea.NewProgram(NewModel(fetch, cfg.ServerURL),
		tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

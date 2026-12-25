package main

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// cliClient builds an API client from the persistent flags/env/file.
func cliClient(cmd *cobra.Command) (*api.Client, error) {
	flags, err := config.LoadConfig(config.Flags{
		ServerURL:   flagString(cmd, "server-url"),
		Token:       flagString(cmd, "token"),
		WorkspaceID: flagString(cmd, "workspace"),
	})
	if err != nil {
		return nil, err
	}
	return api.New(flags)
}

func flagString(cmd *cobra.Command, name string) string {
	if v, _ := cmd.Flags().GetString(name); v != "" {
		return v
	}
	v, _ := cmd.Root().PersistentFlags().GetString(name)
	return v
}

func cliCmd() []*cobra.Command {
	search := &cobra.Command{
		Use:   "search <query>",
		Short: "Search issues server-side (GET /api/issues/search)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cliClient(cmd)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			iss, err := c.SearchIssues(ctx, args[0], 20)
			if err != nil {
				return err
			}
			for _, i := range iss {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", i.Identifier, i.Status, i.Title)
			}
			return nil
		},
	}
	project := &cobra.Command{Use: "project", Short: "Manage projects"}
	project.AddCommand(&cobra.Command{
		Use:   "create <title>",
		Short: "Create a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cliClient(cmd)
			if err != nil {
				return err
			}
			p, err := c.CreateProject(context.Background(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), p.ID)
			return nil
		},
	})
	runtime := &cobra.Command{Use: "runtime", Short: "Manage runtimes"}
	runtime.AddCommand(&cobra.Command{
		Use:   "rename <id> <custom-name>",
		Short: "Set a runtime custom name (PATCH /api/runtimes/{id})",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cliClient(cmd)
			if err != nil {
				return err
			}
			rt, err := c.UpdateRuntime(context.Background(), args[0], args[1])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), rt.DisplayName())
			return nil
		},
	})
	return []*cobra.Command{search, project, runtime}
}

// Command multicatui is the terminal UI client for Multica.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/tui"
	"github.com/QBANIN/multicatui/internal/version"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

// newRootCmd builds the CLI. It takes no arguments so tests can construct
// isolated instances; no network or config is touched until a subcommand
// asks for it.
func newRootCmd() *cobra.Command { return newRootCmdWithFactory(defaultClientFactory) }

func newRootCmdWithFactory(factory clientFactory) *cobra.Command {
	var serverURL, token, workspace, theme, configPath string
	var color, noColor bool
	f := func() flagsFrom {
		return flagsFrom{serverURL: serverURL, token: token, workspace: workspace, theme: theme}
	}
	root := &cobra.Command{
		Use:           "multicatui",
		SilenceUsage:  true,
		SilenceErrors: true,
		Short:         "Terminal UI client for Multica",
		Long: "multicatui is a keyboard-first terminal client for the Multica " +
			"team workspace for coding agents (issues, agents, squads, " +
			"projects, chat and runs).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if stat, err := os.Stdout.Stat(); err != nil || stat.Mode()&os.ModeCharDevice == 0 {
				return cmd.Help()
			}
			// Config resolution and the incomplete-config gate live in
			// tui.Run, so a TTY without a token opens the config
			// screen instead of failing here.
			var colorPtr *bool
			switch {
			case color:
				v := true
				colorPtr = &v
			case noColor:
				v := false
				colorPtr = &v
			}
			return tui.Run(config.Flags{
				ServerURL:   serverURL,
				Token:       token,
				WorkspaceID: workspace,
				Theme:       theme,
				ConfigPath:  configPath,
				Color:       colorPtr,
			})
		},
	}
	root.PersistentFlags().StringVar(&serverURL, "server-url", "", "Multica server URL (env: MULTICA_SERVER_URL)")
	root.PersistentFlags().StringVar(&token, "token", "", "API token (env: MULTICA_TOKEN)")
	root.PersistentFlags().StringVar(&workspace, "workspace", "", "Workspace ID (env: MULTICA_WORKSPACE_ID)")
	root.PersistentFlags().StringVar(&theme, "theme", "", "Colour theme name or .json path (env: MULTICATUI_THEME)")
	root.PersistentFlags().StringVar(&configPath, "config", "", "Config file path (skips .multica/config.json discovery)")
	root.PersistentFlags().BoolVar(&color, "color", false, "Force colour, overriding NO_COLOR and TERM=dumb (frames stay Unicode)")
	root.PersistentFlags().BoolVar(&noColor, "no-color", false, "Force mono (no colour), overriding COLORTERM/TERM")
	root.MarkFlagsMutuallyExclusive("color", "no-color")

	root.AddCommand(authCmd(func() config.Flags {
		return config.Flags{ServerURL: serverURL, Token: token, WorkspaceID: workspace, Theme: theme}
	}))
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintln(cmd.OutOrStdout(), version.Info())
		},
	})
	root.AddCommand(cliCmd()...)

	for _, c := range crudCommands(f, factory) {
		root.AddCommand(c)
	}

	return root
}

package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// authCmd adds the non-interactive `auth` subcommands (PRIV-235):
// logout, callback (OAuth/Google code exchange), refresh, cli-token,
// cli-code, mcp authorize, billing-checkout, onboard, bind.
// Persistent flags (--server-url/--token/--workspace) apply as usual.
func authCmd(getFlags func() config.Flags) *cobra.Command {
	var callbackURL, provider, token, plan, interval, clientID, redirectURI, access string
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Auth/misc: logout, OAuth callback, CLI/MCP, billing, bindings",
	}
	load := func() (*api.Client, config.Config, error) {
		cfg, err := config.LoadConfig(getFlags())
		if err != nil {
			return nil, cfg, err
		}
		c, err := api.New(cfg)
		return c, cfg, err
	}
	save := func(cfg config.Config) error { return config.Save(config.SavePath(getFlags()), cfg) }
	ctx := context.Background()
	cmd.AddCommand(&cobra.Command{
		Use: "logout", Short: "End server session and clear saved token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, cfg, err := load()
			if err != nil {
				return err
			}
			if err := c.Logout(ctx); err != nil {
				return err
			}
			cfg.Token = ""
			return save(cfg)
		},
	})
	callbackCmd := &cobra.Command{
		Use: "callback", Short: "Exchange /auth/callback URL (Google OAuth code) for a token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cb, err := api.ParseOAuthCallback(callbackURL)
			if err != nil {
				return err
			}
			c, cfg, err := load()
			if err != nil {
				return err
			}
			tok, err := c.GoogleLogin(ctx, cb.Code, strings.TrimRight(cfg.ServerURL, "/")+"/auth/callback")
			if err != nil {
				return err
			}
			cfg.Token = tok
			return save(cfg)
		},
	}
	callbackCmd.Flags().StringVar(&callbackURL, "url", "", "callback URL (or bare code)")
	_ = callbackCmd.MarkFlagRequired("url")
	cmd.AddCommand(callbackCmd)
	cmd.AddCommand(&cobra.Command{
		Use: "refresh", Short: "Renew session if due; save new token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, cfg, err := load()
			if err != nil {
				return err
			}
			r, err := c.RefreshSession(ctx)
			if err != nil {
				return err
			}
			if r.Token != "" {
				cfg.Token = r.Token
				if err := save(cfg); err != nil {
					return err
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "renewed=%v expires_at=%s\n", r.Renewed, r.ExpiresAt)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use: "cli-token", Short: "Print a new CLI token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, _, err := load()
			if err != nil {
				return err
			}
			tok, err := c.IssueCliToken(ctx)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), tok)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use: "cli-code", Short: "Print a one-time CLI login code (PKCE-bound)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			verifier, ch, err := api.PKCEChallenge()
			if err != nil {
				return err
			}
			c, _, err := load()
			if err != nil {
				return err
			}
			code, exp, err := c.CreateCliLoginCode(ctx, ch)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", code)
			fmt.Fprintf(os.Stderr, "expires in %ds; verifier: %s\n", exp, verifier)
			return nil
		},
	})
	mcp := &cobra.Command{Use: "mcp", Short: "MCP OAuth"}
	authorizeCmd := &cobra.Command{
		Use: "authorize", Short: "Authorize an MCP OAuth client", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			verifier, ch, err := api.PKCEChallenge()
			if err != nil {
				return err
			}
			c, cfg, err := load()
			if err != nil {
				return err
			}
			resp, err := c.AuthorizeMcpOAuth(ctx, api.AuthorizeMcpOAuthRequest{
				ClientID: clientID, RedirectURI: redirectURI, CodeChallenge: ch,
				CodeChallengeMethod: "S256", WorkspaceID: cfg.WorkspaceID, Access: access,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "verifier: %s\n", verifier)
			fmt.Fprintln(cmd.OutOrStdout(), resp.RedirectTo)
			return nil
		},
	}
	authorizeCmd.Flags().StringVar(&clientID, "client-id", "", "MCP client ID")
	authorizeCmd.Flags().StringVar(&redirectURI, "redirect-uri", "", "redirect URI")
	authorizeCmd.Flags().StringVar(&access, "access", "rw", "access: rw|ro")
	mcp.AddCommand(authorizeCmd)
	cmd.AddCommand(mcp)
	billingCmd := &cobra.Command{
		Use: "billing-checkout", Short: "Create a subscription checkout; print its URL", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, _, err := load()
			if err != nil {
				return err
			}
			resp, err := c.CreateWorkspaceSubscriptionCheckoutRequest(ctx, api.SubscriptionCheckoutRequest{Plan: plan, Interval: interval})
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), resp.URL)
			return nil
		},
	}
	billingCmd.Flags().StringVar(&plan, "plan", "", "subscription plan")
	billingCmd.Flags().StringVar(&interval, "interval", "monthly", "interval: monthly|yearly")
	cmd.AddCommand(billingCmd)
	cmd.AddCommand(&cobra.Command{
		Use: "onboard", Short: "Mark onboarding complete for the current workspace", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, cfg, err := load()
			if err != nil {
				return err
			}
			u, err := c.MarkOnboardingComplete(ctx, cfg.WorkspaceID)
			if err != nil {
				return err
			}
			onb := "<none>"
			if u.OnboardedAt != nil {
				onb = *u.OnboardedAt
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s onboarded_at=%s\n", u.Email, onb)
			return nil
		},
	})
	bindCmd := &cobra.Command{
		Use: "bind", Short: "Redeem a Slack/Lark/DingTalk/WeCom/Telegram binding token", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, _, err := load()
			if err != nil {
				return err
			}
			out, err := c.RedeemBinding(ctx, provider, token)
			if err != nil {
				return err
			}
			for k, v := range out {
				fmt.Fprintf(cmd.OutOrStdout(), "%s=%s\n", k, v)
			}
			return nil
		},
	}
	bindCmd.Flags().StringVar(&provider, "provider", "", "slack|lark|dingtalk|wecom|telegram")
	bindCmd.Flags().StringVar(&token, "token", "", "binding token")
	cmd.AddCommand(bindCmd)
	return cmd
}

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// clientFactory builds an *api.Client from the root command's flags.
// Injected so tests can point the CLI at an httptest server without
// touching the process environment or the config file.
type clientFactory func(config.Flags) (*api.Client, error)

func defaultClientFactory(flags config.Flags) (*api.Client, error) {
	cfg, err := config.LoadConfig(flags)
	if err != nil {
		return nil, err
	}
	return api.New(cfg)
}

// flagsFrom captures the root persistent flags for the client factory.
type flagsFrom struct {
	serverURL, token, workspace, theme string
}

func (f flagsFrom) Flags() config.Flags {
	return config.Flags{ServerURL: f.serverURL, Token: f.token, WorkspaceID: f.workspace, Theme: f.theme}
}

// crudCommands returns the non-interactive CRUD subcommands. Every leaf
// builds its client lazily (only when run) and returns API errors, so
// main() exits non-zero and no TUI is ever started.
func crudCommands(getFlags func() flagsFrom, factory clientFactory) []*cobra.Command {
	newClient := func() (*api.Client, error) {
		c, err := factory(getFlags().Flags())
		if err != nil {
			return nil, fmt.Errorf("load config: %w", err)
		}
		return c, nil
	}
	addOutput := func(cmd *cobra.Command) {
		cmd.Flags().String("output", "text", "Output format: text or json")
	}
	format := func(out *string) (string, error) {
		switch strings.ToLower(*out) {
		case "text", "json":
			return strings.ToLower(*out), nil
		default:
			return "", fmt.Errorf("--output must be text or json, got %q", *out)
		}
	}
	printJSON := func(cmd *cobra.Command, v any) error {
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return fmt.Errorf("encode output: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), string(raw))
		return nil
	}
	// printText renders rows with a tabwriter; empty lists print one line.
	printText := func(cmd *cobra.Command, header []string, rows [][]string, empty string) error {
		if len(rows) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), empty)
			return nil
		}
		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, strings.Join(header, "\t"))
		for _, r := range rows {
			fmt.Fprintln(tw, strings.Join(r, "\t"))
		}
		return tw.Flush()
	}

	issues := &cobra.Command{
		Use:   "issues",
		Short: "Manage issues (non-interactive)",
		Long:  "List, read, create and update issues via the Multica API, without starting the TUI.",
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}

	// --- issues list ---
	var listLimit int
	var listStatus, listPriority string
	issuesList := &cobra.Command{
		Use:   "list",
		Short: "List issues",
		Args:  cobra.NoArgs,
		Example: "  multicatui issues list --output json\n" +
			"  multicatui issues list --status in_progress --limit 20",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			got, err := c.ListIssues(cmd.Context(), listLimit)
			if err != nil {
				return fmt.Errorf("list issues: %w", err)
			}
			filtered := got[:0]
			for _, iss := range got {
				if listStatus != "" && iss.Status != listStatus {
					continue
				}
				if listPriority != "" && iss.Priority != listPriority {
					continue
				}
				filtered = append(filtered, iss)
			}
			if filtered == nil {
				filtered = []api.Issue{}
			}
			if fm == "json" {
				return printJSON(cmd, filtered)
			}
			rows := make([][]string, 0, len(filtered))
			for _, iss := range filtered {
				rows = append(rows, []string{iss.Identifier, iss.ID, iss.Status, iss.Priority, iss.Title})
			}
			return printText(cmd, []string{"IDENTIFIER", "ID", "STATUS", "PRIORITY", "TITLE"}, rows, "(no issues)")
		},
	}
	issuesList.Flags().IntVar(&listLimit, "limit", api.DefaultIssueLimit, "Maximum number of issues to fetch")
	issuesList.Flags().StringVar(&listStatus, "status", "", "Only show issues with this status (client-side filter)")
	issuesList.Flags().StringVar(&listPriority, "priority", "", "Only show issues with this priority (client-side filter)")
	addOutput(issuesList)

	// --- issues get ---
	issuesGet := &cobra.Command{
		Use:     "get <id>",
		Short:   "Show one issue",
		Args:    cobra.ExactArgs(1),
		Example: "  multicatui issues get PRIV-1",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			iss, err := c.GetIssue(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("get issue %s: %w", args[0], err)
			}
			if fm == "json" {
				return printJSON(cmd, iss)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\t"+iss.ID)
			fmt.Fprintln(tw, "Identifier\t"+iss.Identifier)
			fmt.Fprintln(tw, "Title\t"+iss.Title)
			fmt.Fprintln(tw, "Status\t"+iss.Status)
			fmt.Fprintln(tw, "Priority\t"+iss.Priority)
			if iss.AssigneeID != nil {
				fmt.Fprintln(tw, "Assignee\t"+*iss.AssigneeID+" ("+iss.AssigneeType+")")
			}
			if iss.Description != "" {
				fmt.Fprintln(tw, "Description\t"+iss.Description)
			}
			if iss.ProjectID != nil {
				fmt.Fprintln(tw, "Project\t"+*iss.ProjectID)
			}
			if iss.UpdatedAt != "" {
				fmt.Fprintln(tw, "Updated\t"+iss.UpdatedAt)
			}
			return tw.Flush()
		},
	}
	addOutput(issuesGet)

	// --- issues create ---
	var crTitle, crDesc, crStatus, crPriority, crAssigneeID, crAssigneeType, crProjectID string
	issuesCreate := &cobra.Command{
		Use:     "create",
		Short:   "Create an issue",
		Args:    cobra.NoArgs,
		Example: "  multicatui issues create --title \"Fix login\" --priority high",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			req := api.CreateIssueRequest{Title: crTitle, Status: crStatus, Priority: crPriority}
			if crDesc != "" {
				req.Description = &crDesc
			}
			if crAssigneeID != "" {
				req.AssigneeID = &crAssigneeID
				t := crAssigneeType
				req.AssigneeType = &t
			}
			if crProjectID != "" {
				req.ProjectID = &crProjectID
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			iss, err := c.CreateIssue(cmd.Context(), req)
			if err != nil {
				return fmt.Errorf("create issue: %w", err)
			}
			if fm == "json" {
				return printJSON(cmd, iss)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s\n", iss.Identifier, iss.Status, iss.Title)
			return nil
		},
	}
	issuesCreate.Flags().StringVar(&crTitle, "title", "", "Issue title (required)")
	issuesCreate.Flags().StringVar(&crDesc, "description", "", "Issue description")
	issuesCreate.Flags().StringVar(&crStatus, "status", "todo", "Issue status")
	issuesCreate.Flags().StringVar(&crPriority, "priority", "none", "Issue priority")
	issuesCreate.Flags().StringVar(&crAssigneeID, "assignee-id", "", "Assignee ID")
	issuesCreate.Flags().StringVar(&crAssigneeType, "assignee-type", "member", "Assignee type: member or agent")
	issuesCreate.Flags().StringVar(&crProjectID, "project-id", "", "Project ID")
	_ = issuesCreate.MarkFlagRequired("title")
	addOutput(issuesCreate)

	// --- issues update ---
	var upTitle, upDesc, upStatus, upPriority, upAssigneeID, upAssigneeType, upProjectID string
	var upUnassign bool
	issuesUpdate := &cobra.Command{
		Use:   "update <id>",
		Short: "Update an issue",
		Args:  cobra.ExactArgs(1),
		Example: "  multicatui issues update PRIV-1 --status done\n" +
			"  multicatui issues update PRIV-1 --title \"New title\" --unassign",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			f := cmd.Flags()
			anyField := f.Changed("title") || f.Changed("description") || f.Changed("status") ||
				f.Changed("priority") || f.Changed("assignee-id") || f.Changed("assignee-type") ||
				f.Changed("project-id") || f.Changed("unassign")
			if !anyField {
				return fmt.Errorf("update issue %s: no fields to update", args[0])
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			cur, err := c.GetIssue(ctx, args[0])
			if err != nil {
				return fmt.Errorf("get issue %s: %w", args[0], err)
			}
			// Free-form fields go through UpdateIssueFields; status /
			// priority / assignee go through UpdateIssue (PUT), which
			// preserves the current values for flags left unset.
			fields := map[string]any{}
			if f.Changed("title") {
				fields["title"] = upTitle
			}
			if f.Changed("description") {
				fields["description"] = upDesc
			}
			if f.Changed("project-id") {
				if upProjectID == "" {
					fields["project_id"] = nil // --project-id "" unassigns the project
				} else {
					fields["project_id"] = upProjectID
				}
			}
			var iss api.Issue
			if len(fields) > 0 {
				iss, err = c.UpdateIssueFields(ctx, args[0], fields)
				if err != nil {
					return fmt.Errorf("update issue %s: %w", args[0], err)
				}
				cur = iss
			}
			if upUnassign && f.Changed("assignee-id") {
				return fmt.Errorf("update issue %s: --unassign and --assignee-id are mutually exclusive", args[0])
			}
			if f.Changed("status") || f.Changed("priority") || f.Changed("assignee-id") || f.Changed("assignee-type") || f.Changed("unassign") {
				status, priority := cur.Status, cur.Priority
				if f.Changed("status") {
					status = upStatus
				}
				if f.Changed("priority") {
					priority = upPriority
				}
				assigneeID, assigneeType := cur.AssigneeID, cur.AssigneeType
				if upUnassign {
					assigneeID, assigneeType = nil, ""
				} else if f.Changed("assignee-id") {
					id := upAssigneeID
					assigneeID = &id
					assigneeType = upAssigneeType
				} else if f.Changed("assignee-type") && assigneeID != nil {
					assigneeType = upAssigneeType
				}
				iss, err = c.UpdateIssue(ctx, args[0], status, priority, assigneeID, assigneeType, cur.StartDate, cur.DueDate, cur.Stage)
				if err != nil {
					return fmt.Errorf("update issue %s: %w", args[0], err)
				}
			}
			if fm == "json" {
				return printJSON(cmd, iss)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s\n", iss.Identifier, iss.Status, iss.Title)
			return nil
		},
	}
	issuesUpdate.Flags().StringVar(&upTitle, "title", "", "New title")
	issuesUpdate.Flags().StringVar(&upDesc, "description", "", "New description")
	issuesUpdate.Flags().StringVar(&upStatus, "status", "", "New status")
	issuesUpdate.Flags().StringVar(&upPriority, "priority", "", "New priority")
	issuesUpdate.Flags().StringVar(&upAssigneeID, "assignee-id", "", "New assignee ID")
	issuesUpdate.Flags().StringVar(&upAssigneeType, "assignee-type", "member", "Assignee type: member or agent")
	issuesUpdate.Flags().StringVar(&upProjectID, "project-id", "", "New project ID")
	issuesUpdate.Flags().BoolVar(&upUnassign, "unassign", false, "Clear the assignee")
	addOutput(issuesUpdate)

	issues.AddCommand(issuesList, issuesGet, issuesCreate, issuesUpdate)

	// --- projects ---
	var projArchived bool
	projects := &cobra.Command{
		Use:   "projects",
		Short: "Manage projects (non-interactive)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	projectsList := &cobra.Command{
		Use:     "list",
		Short:   "List projects",
		Args:    cobra.NoArgs,
		Example: "  multicatui projects list --include-archived",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			got, err := c.ListProjects(cmd.Context(), projArchived)
			if err != nil {
				return fmt.Errorf("list projects: %w", err)
			}
			if fm == "json" {
				return printJSON(cmd, got)
			}
			rows := make([][]string, 0, len(got))
			for _, p := range got {
				rows = append(rows, []string{p.ID, p.Title, p.Status, p.Priority, fmt.Sprint(p.IssueCount)})
			}
			return printText(cmd, []string{"ID", "TITLE", "STATUS", "PRIORITY", "ISSUES"}, rows, "(no projects)")
		},
	}
	projectsList.Flags().BoolVar(&projArchived, "include-archived", false, "Include archived projects")
	addOutput(projectsList)

	projectsGet := &cobra.Command{
		Use:     "get <id>",
		Short:   "Show one project",
		Args:    cobra.ExactArgs(1),
		Example: "  multicatui projects get <project-id>",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			p, err := c.GetProject(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("get project %s: %w", args[0], err)
			}
			if fm == "json" {
				return printJSON(cmd, p)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\t"+p.ID)
			fmt.Fprintln(tw, "Title\t"+p.Title)
			fmt.Fprintln(tw, "Status\t"+p.Status)
			fmt.Fprintln(tw, "Priority\t"+p.Priority)
			fmt.Fprintln(tw, "Visibility\t"+p.Visibility)
			if p.Description != nil {
				fmt.Fprintln(tw, "Description\t"+*p.Description)
			}
			fmt.Fprintln(tw, "Issues\t"+fmt.Sprint(p.IssueCount)+" (done "+fmt.Sprint(p.DoneCount)+")")
			return tw.Flush()
		},
	}
	addOutput(projectsGet)

	var pcTitle, pcDesc, pcIcon, pcStatus, pcPriority, pcVisibility string
	projectsCreate := &cobra.Command{
		Use:     "create",
		Short:   "Create a project",
		Args:    cobra.NoArgs,
		Example: "  multicatui projects create --title \"Alpha\" --priority high",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			p, err := c.CreateProject(cmd.Context(), api.CreateProjectRequest{
				Title: pcTitle, Description: pcDesc, Icon: pcIcon,
				Status: pcStatus, Priority: pcPriority, Visibility: pcVisibility,
			})
			if err != nil {
				return fmt.Errorf("create project: %w", err)
			}
			if fm == "json" {
				return printJSON(cmd, p)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s\n", p.ID, p.Status, p.Title)
			return nil
		},
	}
	projectsCreate.Flags().StringVar(&pcTitle, "title", "", "Project title (required)")
	projectsCreate.Flags().StringVar(&pcDesc, "description", "", "Project description")
	projectsCreate.Flags().StringVar(&pcIcon, "icon", "", "Project icon")
	projectsCreate.Flags().StringVar(&pcStatus, "status", "", "Project status")
	projectsCreate.Flags().StringVar(&pcPriority, "priority", "", "Project priority")
	projectsCreate.Flags().StringVar(&pcVisibility, "visibility", "", "Project visibility")
	_ = projectsCreate.MarkFlagRequired("title")
	addOutput(projectsCreate)
	projects.AddCommand(projectsList, projectsGet, projectsCreate)

	// --- agents ---
	agents := &cobra.Command{
		Use:   "agents",
		Short: "List and inspect agents (non-interactive)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	agentsList := &cobra.Command{
		Use:     "list",
		Short:   "List agents",
		Args:    cobra.NoArgs,
		Example: "  multicatui agents list --output json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			got, err := c.ListAgents(cmd.Context())
			if err != nil {
				return fmt.Errorf("list agents: %w", err)
			}
			if fm == "json" {
				return printJSON(cmd, got)
			}
			rows := make([][]string, 0, len(got))
			for _, a := range got {
				rows = append(rows, []string{a.ID, a.Name, a.StatusText(), a.Model})
			}
			return printText(cmd, []string{"ID", "NAME", "STATUS", "MODEL"}, rows, "(no agents)")
		},
	}
	addOutput(agentsList)
	agentsGet := &cobra.Command{
		Use:     "get <id>",
		Short:   "Show one agent",
		Args:    cobra.ExactArgs(1),
		Example: "  multicatui agents get <agent-id>",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			a, err := c.GetAgent(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("get agent %s: %w", args[0], err)
			}
			if fm == "json" {
				return printJSON(cmd, a)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\t"+a.ID)
			fmt.Fprintln(tw, "Name\t"+a.Name)
			fmt.Fprintln(tw, "Status\t"+a.StatusText())
			fmt.Fprintln(tw, "Model\t"+a.Model)
			fmt.Fprintln(tw, "Runtime\t"+a.RuntimeID)
			if a.Description != "" {
				fmt.Fprintln(tw, "Description\t"+a.Description)
			}
			return tw.Flush()
		},
	}
	addOutput(agentsGet)
	agents.AddCommand(agentsList, agentsGet)

	// --- docs ---
	docs := &cobra.Command{
		Use:   "docs",
		Short: "List and inspect workspace docs (non-interactive)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	docsList := &cobra.Command{
		Use:     "list",
		Short:   "List docs",
		Args:    cobra.NoArgs,
		Example: "  multicatui docs list --output json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			tree, err := c.ListDocTree(cmd.Context())
			if err != nil {
				return fmt.Errorf("list docs: %w", err)
			}
			got := tree.Docs
			if fm == "json" {
				return printJSON(cmd, got)
			}
			rows := make([][]string, 0, len(got))
			for _, d := range got {
				rows = append(rows, []string{d.ID, d.Title, d.UpdatedAt})
			}
			return printText(cmd, []string{"ID", "TITLE", "UPDATED"}, rows, "(no docs)")
		},
	}
	addOutput(docsList)
	docsGet := &cobra.Command{
		Use:     "get <id>",
		Short:   "Show one doc",
		Args:    cobra.ExactArgs(1),
		Example: "  multicatui docs get <doc-id>",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.Flags().Lookup("output").Value.String()
			fm, err := format(&out)
			if err != nil {
				return err
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			d, err := c.GetDoc(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("get doc %s: %w", args[0], err)
			}
			if fm == "json" {
				return printJSON(cmd, d)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n", d.ID, d.Title)
			if d.Content != "" {
				fmt.Fprintln(cmd.OutOrStdout(), d.Content)
			}
			return nil
		},
	}
	addOutput(docsGet)
	docs.AddCommand(docsList, docsGet)

	return []*cobra.Command{issues, projects, agents, docs}
}

func cliCmd() []*cobra.Command {
	return []*cobra.Command{}
}

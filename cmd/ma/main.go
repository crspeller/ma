package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/christopher/co/config"
	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
	"github.com/christopher/co/ticket"
	"github.com/christopher/co/workspace"
	"github.com/spf13/cobra"
)

func main() {
	if err := run(); err != nil {
		code := exitCodeFor(err)
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(code)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return wrapExit(ExitConfigError, fmt.Errorf("load config: %w", err))
	}

	// Init logger: JSON mode when --headless or config requests it
	headless := hasArg(os.Args, "--headless")
	initLogger(headless || cfg.LogJSON)

	app := &App{
		Config: cfg,
		Fetcher: &ticket.JIRAFetcher{
			BaseURL:  cfg.JIRABaseURL,
			Email:    cfg.JIRAEmail,
			APIToken: cfg.JIRAAPIToken,
		},
	}

	return newRootCmd(app).Execute()
}

// hasArg checks if a flag appears in the command-line args.
func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// resolveWorkspace sets up app.Workspace from --project flag, cwd detection,
// or auto-setup from ticket prefix. Skips if workspace is already set.
func resolveWorkspace(ctx context.Context, app *App, projectFlag string, ticketID string) error {
	if app.Workspace != nil {
		return nil
	}

	store, err := storage.DefaultStore()
	if err != nil {
		return nil
	}
	opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
	coord := coordinator.New(store, opener)
	app.Coord = coord

	// 1. If --project flag given, load that project directly
	if projectFlag != "" {
		proj, err := coord.Store.LoadProject(projectFlag)
		if err == nil {
			app.Workspace = workspace.NewCoordinatorManager(coord, proj)
			app.ProjectName = proj.Name
			app.ProjectRoot = proj.RootPath
		}
		return nil
	}

	// 2. Try to detect from cwd
	cwd, err := os.Getwd()
	if err == nil {
		proj, err := coord.GetProject(ctx, cwd)
		if err == nil {
			app.Workspace = workspace.NewCoordinatorManager(coord, proj)
			app.ProjectName = proj.Name
			app.ProjectRoot = proj.RootPath
			return nil
		}
	}

	// 3. Try auto-setup from ticket prefix
	if ticketID != "" {
		projectName, err := ensureDefaultProject(ctx, app.Config, ticketID, coord, gitClone)
		if err != nil {
			return fmt.Errorf("auto-setup: %w", err)
		}
		if projectName != "" {
			proj, err := coord.Store.LoadProject(projectName)
			if err == nil {
				app.Workspace = workspace.NewCoordinatorManager(coord, proj)
				app.ProjectName = proj.Name
				app.ProjectRoot = proj.RootPath
			}
		}

		// Set container image from template
		if prefix := ticketPrefix(ticketID); prefix != "" {
			if dp := config.ProjectForPrefix(app.Config, prefix); dp != nil {
				app.ContainerImage = dp.ContainerImage
			}
		}
	}

	return nil
}

// currentWorkspaceID infers the workspace name (ticket ID) from the current
// working directory. Returns empty string if not in a workspace.
func currentWorkspaceID(ctx context.Context, app *App) string {
	if app.Coord == nil {
		return ""
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	_, name, err := app.Coord.GetCurrentWorkspace(ctx, cwd)
	if err != nil || name == "" {
		return ""
	}
	return name
}

// completeWorkspaceNames provides shell completion for workspace names.
func completeWorkspaceNames(app *App) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		if app.Workspace == nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		workspaces, err := app.Workspace.List()
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		var names []string
		for _, ws := range workspaces {
			names = append(names, ws.ID)
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

func newRootCmd(app *App) *cobra.Command {
	var (
		autoPR       bool
		cont         bool
		interactive  bool
		headless     bool
		agentFlag    string
		project      string
		dryRun       bool
		sandboxImage string
		outputFormat string
	)

	rootCmd := &cobra.Command{
		Use:   "ma [ticket-id]",
		Short: "Run an agent on a JIRA ticket",
		Long: `ma orchestrates JIRA tickets through coding agents.

Run with no arguments to list workspaces.

Given a ticket ID, ma fetches the ticket, creates an isolated workspace,
and runs a coding agent inside a Docker sandbox to implement the ticket.

The agent can create PRs, run tests, and follow project-specific guidelines
automatically.`,
		Example: `  # List all workspaces
  ma

  # Run agent on a ticket
  ma MM-1234

  # Run with automatic PR creation
  ma MM-1234 --auto-pr

  # Preview what would happen
  ma MM-1234 --dry-run

  # Continue a previous session
  ma MM-1234 --continue "Use React hooks instead"

  # Drop into interactive mode
  ma MM-1234 --interactive

  # Check workspace status
  ma status MM-1234

  # Review agent changes
  ma review MM-1234`,
		Args:          cobra.MaximumNArgs(2),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runListWorkspaces(cmd, app, outputFormat)
			}
			opts := RunTicketOptions{
				TicketID:     args[0],
				Project:      project,
				Agent:        agentFlag,
				AutoPR:       autoPR,
				Continue:     cont,
				DryRun:       dryRun,
				Interactive:  interactive,
				SandboxImage: sandboxImage,
				OutputJSON:   outputFormat == "json",
			}
			if headless {
				opts.AutoPR = true
				opts.OutputJSON = true
				opts.Headless = true
			}
			if cont && len(args) > 1 {
				opts.ContinueInput = args[1]
			}
			return app.RunTicket(cmd.Context(), opts)
		},
	}

	// Persistent flags (available to all subcommands)
	rootCmd.PersistentFlags().StringVar(&project, "project", "", "project name (default: auto-detect from current directory)")
	rootCmd.PersistentFlags().BoolVar(&app.Quiet, "quiet", false, "suppress progress output")

	// Root-only flags
	rootCmd.Flags().BoolVar(&autoPR, "auto-pr", false, "create PR automatically")
	rootCmd.Flags().BoolVar(&cont, "continue", false, "resume previous session")
	rootCmd.Flags().BoolVar(&interactive, "interactive", false, "drop into interactive mode")
	rootCmd.Flags().BoolVar(&headless, "headless", false, "CI/CD mode: JSON stdout, structured exit codes, auto-PR")
	rootCmd.Flags().StringVar(&agentFlag, "agent", "", "override default agent")
	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be done")
	rootCmd.Flags().StringVar(&sandboxImage, "sandbox-image", "", "override sandbox container image")
	rootCmd.PersistentFlags().StringVar(&outputFormat, "output", "text", "output format: text or json")

	// Resolve workspace for all subcommands that need it
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		// Validate --output flag
		if outputFormat != "text" && outputFormat != "json" {
			return fmt.Errorf("invalid output format %q: must be \"text\" or \"json\"", outputFormat)
		}

		switch cmd.Name() {
		case "init", "version":
			return nil
		}
		ticketID := ""
		if len(args) > 0 {
			ticketID = args[0]
		}
		return resolveWorkspace(cmd.Context(), app, project, ticketID)
	}

	rootCmd.AddCommand(newListCmd(app, &outputFormat))
	rootCmd.AddCommand(newCleanupCmd(app))
	rootCmd.AddCommand(newSyncCmd(app))
	rootCmd.AddCommand(newStatusCmd(app))
	rootCmd.AddCommand(newDiffCmd(app))
	rootCmd.AddCommand(newReviewCmd(app))
	rootCmd.AddCommand(newRetryCmd(app))
	rootCmd.AddCommand(newInitCmd(app))
	rootCmd.AddCommand(newVersionCmd())
	rootCmd.AddCommand(newBatchCmd(app))
	rootCmd.AddCommand(newServeCmd(app))

	return rootCmd
}

type listEntry struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Path    string `json:"path"`
	Branch  string `json:"branch"`
}

func runListWorkspaces(cmd *cobra.Command, app *App, outputFormat string) error {
	w := cmd.OutOrStdout()

	// Collect entries grouped by project (preserving order)
	type projectGroup struct {
		Name    string
		Entries []listEntry
	}
	var groups []projectGroup

	if app.Workspace != nil {
		// Single project context
		workspaces, err := app.ListWorkspaces()
		if err != nil {
			return err
		}
		g := projectGroup{Name: app.ProjectName}
		for _, ws := range workspaces {
			g.Entries = append(g.Entries, listEntry{
				Name:    ws.ID,
				Project: app.ProjectName,
				Path:    ws.Path,
				Branch:  ws.BranchName,
			})
		}
		groups = append(groups, g)
	} else {
		// No project context — list across all projects
		store, err := storage.DefaultStore()
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		names, err := store.ListProjects()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			if outputFormat == "json" {
				fmt.Fprintln(w, "[]")
			} else {
				fmt.Fprintln(w, "No projects found")
			}
			return nil
		}
		opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
		coord := coordinator.New(store, opener)
		for _, name := range names {
			proj, err := store.LoadProject(name)
			if err != nil {
				continue
			}
			g := projectGroup{Name: name}
			for _, ws := range coord.ListWorkspaces(proj) {
				branch := ""
				for _, rs := range ws.RepoStates {
					if rs.BranchName != "" {
						branch = rs.BranchName
						break
					}
				}
				g.Entries = append(g.Entries, listEntry{
					Name:    ws.Name,
					Project: name,
					Path:    ws.Path,
					Branch:  branch,
				})
			}
			groups = append(groups, g)
		}
	}

	if outputFormat == "json" {
		var all []listEntry
		for _, g := range groups {
			all = append(all, g.Entries...)
		}
		if all == nil {
			all = []listEntry{}
		}
		data, _ := json.MarshalIndent(all, "", "  ")
		fmt.Fprintln(w, string(data))
		return nil
	}

	for i, g := range groups {
		if i > 0 {
			fmt.Fprintln(w)
		}
		if len(g.Entries) == 0 {
			fmt.Fprintf(w, "Project '%s': (no workspaces)\n", g.Name)
			continue
		}
		fmt.Fprintf(w, "Workspaces in project '%s':\n\n", g.Name)
		for _, e := range g.Entries {
			fmt.Fprintf(w, "  %s\n", e.Name)
			fmt.Fprintf(w, "    Path:   %s\n", e.Path)
			fmt.Fprintf(w, "    Branch: %s\n", e.Branch)
		}
	}
	return nil
}

func newListCmd(app *App, outputFormat *string) *cobra.Command {
	return &cobra.Command{
		Use:           "list",
		Short:         "List workspaces",
		Long:          "List all active workspaces managed by ma, showing workspace name, project, path, and branch.",
		Example:       "  ma list",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListWorkspaces(cmd, app, *outputFormat)
		},
	}
}

func newCleanupCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "cleanup [workspace-id]",
		Short: "Remove a workspace",
		Long: `Remove a workspace and its associated worktrees. Runs any post-delete hooks configured for the project.

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma cleanup MM-1234
  ma cleanup`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeWorkspaceNames(app),
		SilenceUsage:      true,
		SilenceErrors:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			id := ""
			if len(args) > 0 {
				id = args[0]
			} else {
				id = currentWorkspaceID(cmd.Context(), app)
			}
			if id == "" {
				return fmt.Errorf("no workspace specified and not in a workspace directory")
			}
			return app.CleanupWorkspace(id)
		},
	}
}

func newSyncCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:           "sync",
		Short:         "Sync workspaces",
		Long:          "Synchronize all workspaces with the upstream repository, pulling latest changes into each workspace branch.",
		Example:       "  ma sync",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if app.Workspace != nil {
				return app.SyncWorkspaces(cmd.Context())
			}

			// No project context — sync across all projects.
			store, err := storage.DefaultStore()
			if err != nil {
				return fmt.Errorf("open store: %w", err)
			}
			names, err := store.ListProjects()
			if err != nil {
				return err
			}
			opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
			coord := coordinator.New(store, opener)
			for _, name := range names {
				proj, err := store.LoadProject(name)
				if err != nil {
					continue
				}
				mgr := workspace.NewCoordinatorManager(coord, proj)
				if err := mgr.Sync(cmd.Context()); err != nil {
					return fmt.Errorf("sync project %s: %w", name, err)
				}
			}
			return nil
		},
	}
}

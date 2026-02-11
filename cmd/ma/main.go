package main

import (
	"context"
	"fmt"
	"os"

	"github.com/christopher/co/config"
	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/exitcode"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
	"github.com/christopher/co/ticket"
	"github.com/christopher/co/workspace"
	"github.com/spf13/cobra"
)

func main() {
	if err := run(); err != nil {
		code := exitcode.CodeFor(err)
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(code)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return exitcode.Wrap(exitcode.ConfigError, fmt.Errorf("load config: %w", err))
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
	opener := git.NewGoGitOpener()
	coord := coordinator.New(store, opener)
	app.Coord = coord

	// 1. If --project flag given, load that project directly
	if projectFlag != "" {
		proj, err := coord.Store.LoadProject(projectFlag)
		if err == nil {
			app.Workspace = workspace.New(coord, proj)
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
			app.Workspace = workspace.New(coord, proj)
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
				app.Workspace = workspace.New(coord, proj)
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
			names = append(names, ws.Name)
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

func newRootCmd(app *App) *cobra.Command {
	var (
		project      string
		outputFormat string
	)

	rootCmd := &cobra.Command{
		Use:   "ma [ticket-id]",
		Short: "JIRA-driven coding agent orchestrator",
		Long: `ma orchestrates JIRA tickets through coding agents.

Run with no arguments to show the dashboard.
Given a ticket ID, ma runs the agent (shorthand for 'ma run <ticket-id>').

Use subcommands for specific operations: run, interactive, continue, review.`,
		Example: `  # Show dashboard
  ma

  # Run agent on a ticket (shorthand)
  ma MM-1234

  # Run with flags
  ma run MM-1234 --auto-pr --headless

  # Interactive and continue sessions
  ma interactive MM-1234
  ma continue MM-1234 "Use React hooks instead"

  # Review agent changes
  ma review MM-1234

  # Workspace management
  ma rm MM-1234
  ma diff MM-1234`,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runDashboard(cmd, app, outputFormat)
			}
			// Single arg: if it looks like a ticket ID, run it
			if ticketPrefix(args[0]) != "" {
				return app.RunTicket(cmd.Context(), RunTicketOptions{
					TicketID:   args[0],
					OutputJSON: outputFormat == "json",
				})
			}
			return fmt.Errorf("unknown command %q; run 'ma --help' for usage", args[0])
		},
	}

	// Persistent flags (available to all subcommands)
	rootCmd.PersistentFlags().StringVarP(&project, "project", "p", "", "project name (default: auto-detect from current directory)")
	rootCmd.PersistentFlags().BoolVarP(&app.Quiet, "quiet", "q", false, "suppress progress output")
	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output", "o", "text", "output format: text or json")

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

	// Command groups
	rootCmd.AddGroup(
		&cobra.Group{ID: "agent", Title: "Agent Commands:"},
		&cobra.Group{ID: "workspace", Title: "Workspace Commands:"},
		&cobra.Group{ID: "infra", Title: "Infrastructure Commands:"},
		&cobra.Group{ID: "setup", Title: "Setup Commands:"},
	)

	// Agent commands
	rootCmd.AddCommand(newRunCmd(app, &outputFormat))
	rootCmd.AddCommand(newInteractiveCmd(app))
	rootCmd.AddCommand(newContinueCmd(app))
	rootCmd.AddCommand(newReviewCmd(app))

	// Workspace commands
	rootCmd.AddCommand(newDiffCmd(app))
	rootCmd.AddCommand(newRmCmd(app))
	rootCmd.AddCommand(newSyncCmd(app))

	// Infrastructure commands
	rootCmd.AddCommand(newBatchCmd(app))
	rootCmd.AddCommand(newServeCmd(app))

	// Setup commands
	rootCmd.AddCommand(newInitCmd(app))
	rootCmd.AddCommand(newVersionCmd())

	// Hidden aliases
	rootCmd.AddCommand(newListCmd(app, &outputFormat))

	return rootCmd
}

func newListCmd(app *App, outputFormat *string) *cobra.Command {
	return &cobra.Command{
		Use:           "list",
		Aliases:       []string{"ls"},
		Short:         "List workspaces",
		Long:          "List all active workspaces managed by ma, showing workspace name, project, path, and branch.",
		Example:       "  ma list",
		Hidden:        true,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDashboard(cmd, app, *outputFormat)
		},
	}
}

func newRmCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "rm [ticket-id]",
		Aliases: []string{"cleanup", "delete"},
		Short:   "Remove a workspace",
		Long: `Remove a workspace and its associated worktrees. Runs any post-delete hooks configured for the project.

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma rm MM-1234
  ma rm`,
		GroupID:           "workspace",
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
			return app.CleanupWorkspace(cmd.Context(), id)
		},
	}
}

func newSyncCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:           "sync",
		Short:         "Sync workspaces",
		GroupID:       "workspace",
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
			opener := git.NewGoGitOpener()
			coord := coordinator.New(store, opener)
			for _, name := range names {
				proj, err := store.LoadProject(name)
				if err != nil {
					continue
				}
				mgr := workspace.New(coord, proj)
				if err := mgr.Sync(cmd.Context()); err != nil {
					return fmt.Errorf("sync project %s: %w", name, err)
				}
			}
			return nil
		},
	}
}

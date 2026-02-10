package main

import (
	"context"
	"fmt"
	"os"

	"github.com/christopher/co/agent"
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
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	app := &App{
		Config: cfg,
		Fetcher: &ticket.JIRAFetcher{
			BaseURL:  cfg.JIRABaseURL,
			Email:    cfg.JIRAEmail,
			APIToken: cfg.JIRAAPIToken,
		},
		Runner: &agent.ClaudeCodeRunner{},
	}

	return newRootCmd(app).Execute()
}

// resolveWorkspace sets up app.Workspace from --project flag or cwd detection.
func resolveWorkspace(app *App, projectFlag string) {
	store, err := storage.DefaultStore()
	if err != nil {
		return
	}
	opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
	coord := coordinator.New(store, opener)

	// If --project flag given, load that project directly
	if projectFlag != "" {
		proj, err := coord.Store.LoadProject(projectFlag)
		if err == nil {
			app.Workspace = workspace.NewCoordinatorManager(coord, proj)
		}
		return
	}

	// Otherwise try to detect from cwd
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	proj, err := coord.GetProject(context.Background(), cwd)
	if err == nil {
		app.Workspace = workspace.NewCoordinatorManager(coord, proj)
	}
}

func newRootCmd(app *App) *cobra.Command {
	var (
		autoPR          bool
		cont            bool
		interactive     bool
		agentFlag       string
		project         string
		dryRun          bool
		skipPermissions bool
	)

	rootCmd := &cobra.Command{
		Use:           "ma <ticket-id>",
		Short:         "Run an agent on a JIRA ticket",
		Args:          cobra.RangeArgs(1, 2),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			resolveWorkspace(app, project)
			if skipPermissions {
				if r, ok := app.Runner.(*agent.ClaudeCodeRunner); ok {
					r.SkipPermissions = true
				}
			}
			opts := RunTicketOptions{
				TicketID:    args[0],
				Project:     project,
				Agent:       agentFlag,
				AutoPR:      autoPR,
				Continue:    cont,
				DryRun:      dryRun,
				Interactive: interactive,
			}
			if cont && len(args) > 1 {
				opts.ContinueInput = args[1]
			}
			return app.RunTicket(cmd.Context(), opts)
		},
	}

	rootCmd.Flags().BoolVar(&autoPR, "auto-pr", false, "create PR automatically")
	rootCmd.Flags().BoolVar(&cont, "continue", false, "resume previous session")
	rootCmd.Flags().BoolVar(&interactive, "interactive", false, "drop into interactive mode")
	rootCmd.Flags().StringVar(&agentFlag, "agent", "", "override default agent")
	rootCmd.Flags().StringVar(&project, "project", "", "project name (default: auto-detect from current directory)")
	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be done")
	rootCmd.Flags().BoolVar(&skipPermissions, "skip-permissions", false, "allow agent to edit files without approval")

	rootCmd.AddCommand(newListCmd(app))
	rootCmd.AddCommand(newCleanupCmd(app))
	rootCmd.AddCommand(newSyncCmd(app))

	return rootCmd
}

func newListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:           "list",
		Short:         "List workspaces",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaces, err := app.ListWorkspaces()
			if err != nil {
				return err
			}
			for _, ws := range workspaces {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", ws.ID, ws.Path, ws.BranchName)
			}
			return nil
		},
	}
}

func newCleanupCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:           "cleanup <workspace-id>",
		Short:         "Remove a workspace",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.CleanupWorkspace(args[0])
		},
	}
}

func newSyncCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:           "sync",
		Short:         "Sync workspaces",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.SyncWorkspaces(cmd.Context())
		},
	}
}

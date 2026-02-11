package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
	"github.com/spf13/cobra"
)

// newRootCmd creates and returns the fully constructed co command tree.
func newRootCmd(app *App) *cobra.Command {
	var (
		projectName   string
		fromWorkspace string
		baseBranch    string
		outputFormat  string
	)

	rootCmd := &cobra.Command{
		Use:   "co [workspace]",
		Short: "Git project and workspace management tool",
		Long: `Coordinator (co) manages git projects and workspaces.

Run with no arguments to list workspaces.
Run with a workspace name to create or switch to it.`,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if outputFormat != "text" && outputFormat != "json" {
				return fmt.Errorf("invalid output format %q: must be \"text\" or \"json\"", outputFormat)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runList(cmd, app, &projectName, &outputFormat)
			}

			ctx := cmd.Context()
			workspaceName := args[0]

			proj, err := getProject(app, projectName, ctx)
			if err != nil {
				return err
			}

			// Check if workspace already exists
			ws, err := app.Coord.GetWorkspace(proj, workspaceName)
			if err == nil {
				// Workspace exists — switch to it
				printAutoCD(ws.Path)
				return nil
			}
			if !errors.Is(err, co.ErrWorkspaceNotFound) {
				return err
			}

			// Workspace doesn't exist — create it
			result, err := app.Coord.CreateWorkspace(ctx, proj, workspaceName, coordinator.CreateWorkspaceOptions{
				FromWorkspace: fromWorkspace,
				BaseBranch:    baseBranch,
			})
			if err != nil {
				return err
			}

			w := cmd.OutOrStdout()

			for repoName, state := range result.Workspace.RepoStates {
				if state.Status == co.RepoStatusCreated {
					fmt.Fprintf(w, "Created worktree for %s at %s\n", repoName, state.WorktreePath)
				}
			}

			fmt.Fprintf(w, "\nWorkspace '%s' created\n", workspaceName)
			fmt.Fprintf(w, "Path: %s\n", result.Workspace.Path)
			if len(result.FailedRepos) > 0 {
				fmt.Fprintf(w, "Warning: failed to create worktrees for: %v\n", result.FailedRepos)
			}

			if cr := result.CopyResult; cr != nil {
				if cr.Copied > 0 || len(cr.Errors) > 0 {
					fmt.Fprintf(w, "Copied files to %d repositories", cr.Copied)
					if cr.Skipped > 0 {
						fmt.Fprintf(w, ", skipped %d", cr.Skipped)
					}
					fmt.Fprintln(w)
				}
				for path, copyErr := range cr.Errors {
					fmt.Fprintf(os.Stderr, "Copy warning: %s: %v\n", path, copyErr)
				}
			}

			for _, hr := range result.HookResults {
				if hr.Error != nil {
					fmt.Fprintf(os.Stderr, "Hook failed: %s: %v\n", hr.Command, hr.Error)
				} else if hr.Output != "" {
					fmt.Fprint(w, hr.Output)
				}
			}

			printAutoCD(result.Workspace.Path)
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return completeWorkspaceNames(app, projectName, cmd, args, toComplete)
		},
	}

	rootCmd.PersistentFlags().StringVarP(&projectName, "project", "p", "", "Project name (default: detect from current directory)")
	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output", "o", "text", "Output format (text or json)")
	rootCmd.Flags().StringVar(&fromWorkspace, "from", "", "Branch from an existing workspace")
	rootCmd.Flags().StringVar(&baseBranch, "base", "", "Base branch for the new workspace")

	rootCmd.RegisterFlagCompletionFunc("from", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeWorkspaceNames(app, projectName, cmd, args, toComplete)
	})

	// Add subcommands
	rootCmd.AddCommand(newLsCmd(app, &projectName, &outputFormat))
	rootCmd.AddCommand(newRmCmd(app, &projectName))
	rootCmd.AddCommand(newStatusCmd(app, &projectName, &outputFormat))
	rootCmd.AddCommand(newInitCmd(app))
	rootCmd.AddCommand(newCopyCmd(app, &projectName))
	rootCmd.AddCommand(newRootNavCmd(app, &projectName))
	rootCmd.AddCommand(newInstallCmd())
	rootCmd.AddCommand(newCompletionCmd())

	return rootCmd
}

// getProject resolves the project from the -p flag or current directory.
func getProject(app *App, projectName string, ctx context.Context) (*co.Project, error) {
	if projectName != "" {
		proj, err := app.Coord.Store.LoadProject(projectName)
		if err != nil {
			return nil, fmt.Errorf("load project %q: %w", projectName, err)
		}
		return proj, nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}

	proj, err := app.Coord.GetProject(ctx, cwd)
	if err != nil {
		return nil, fmt.Errorf("find project: %w", err)
	}
	return proj, nil
}

// completeWorkspaceNames provides shell completion for workspace names.
func completeWorkspaceNames(app *App, projectName string, cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	ctx := cmd.Context()
	proj, err := getProject(app, projectName, ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	workspaces := app.Coord.ListWorkspaces(proj)
	var names []string
	for _, w := range workspaces {
		names = append(names, w.Name)
	}

	return names, cobra.ShellCompDirectiveNoFileComp
}

package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newRmCmd(app *App, projectName *string) *cobra.Command {
	var forceDelete bool

	cmd := &cobra.Command{
		Use:   "rm [name]",
		Short: "Delete a workspace",
		Long: `Delete a workspace by removing all worktrees and branches.

If no name is given and you are in a workspace directory,
deletes the current workspace.

Use --force to delete even if there are uncommitted changes.`,
		Aliases:       []string{"cleanup", "delete"},
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			w := cmd.OutOrStdout()

			proj, err := getProject(app, *projectName, ctx)
			if err != nil {
				return err
			}

			// Determine workspace name from args or current directory
			var workspaceName string
			if len(args) > 0 {
				workspaceName = args[0]
			} else {
				cwd, _ := os.Getwd()
				_, name, _ := app.Coord.GetCurrentWorkspace(ctx, cwd)
				workspaceName = name
			}

			if workspaceName == "" {
				return fmt.Errorf("no workspace specified and not in a workspace directory")
			}

			// Delete workspace using coordinator
			result, err := app.Coord.DeleteWorkspace(ctx, proj, workspaceName, forceDelete)

			// Print hook output and warnings from result even if there was an error
			if result != nil {
				for _, hr := range result.HookResults {
					if hr.Output != "" {
						fmt.Fprint(w, hr.Output)
					}
					if hr.Error != nil {
						fmt.Fprintf(os.Stderr, "Hook failed: %s: %v\n", hr.Command, hr.Error)
					}
				}
				for _, repoName := range result.FailedWorktrees {
					fmt.Fprintf(os.Stderr, "Warning: could not remove worktree for %s\n", repoName)
				}
				for _, repoName := range result.FailedBranches {
					fmt.Fprintf(os.Stderr, "Warning: could not delete branch in %s\n", repoName)
				}
				if result.FailedDirRemoval {
					fmt.Fprintf(os.Stderr, "Warning: could not remove workspace directory\n")
				}
			}

			if err != nil {
				return err
			}

			fmt.Fprintf(w, "Deleted workspace '%s'\n", workspaceName)
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return completeWorkspaceNames(app, *projectName, cmd, args, toComplete)
		},
	}

	cmd.Flags().BoolVar(&forceDelete, "force", false, "Force delete even with uncommitted changes")

	return cmd
}

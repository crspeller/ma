package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var forceDelete bool

var rmCmd = &cobra.Command{
	Use:   "rm [name]",
	Short: "Delete a workspace",
	Long: `Delete a workspace by removing all worktrees and branches.

If no name is given and you are in a workspace directory,
deletes the current workspace.

Use --force to delete even if there are uncommitted changes.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runRm,
	ValidArgsFunction: completeWorkspaceNames,
}

func init() {
	rootCmd.AddCommand(rmCmd)
	rmCmd.Flags().BoolVar(&forceDelete, "force", false, "Force delete even with uncommitted changes")
}

func runRm(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	proj, err := getProject(ctx)
	if err != nil {
		return err
	}

	// Determine workspace name from args or current directory
	var workspaceName string
	if len(args) > 0 {
		workspaceName = args[0]
	} else {
		cwd, _ := os.Getwd()
		_, name, _ := coord.GetCurrentWorkspace(ctx, cwd)
		workspaceName = name
	}

	if workspaceName == "" {
		return fmt.Errorf("no workspace specified and not in a workspace directory")
	}

	// Delete workspace using coordinator
	result, err := coord.DeleteWorkspace(ctx, proj, workspaceName, forceDelete)

	// Print hook output and warnings from result even if there was an error
	if result != nil {
		for _, hr := range result.HookResults {
			if hr.Output != "" {
				fmt.Print(hr.Output)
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

	fmt.Printf("Deleted workspace '%s'\n", workspaceName)
	return nil
}

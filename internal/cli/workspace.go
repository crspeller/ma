package cli

import (
	"context"
	"fmt"
	"os"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
	"github.com/spf13/cobra"
)

var workspaceCmd = &cobra.Command{
	Use:   "workspace",
	Short: "Manage workspaces in the project",
	Long:  `Create, delete, and list workspaces in the current project.`,
}

var workspaceCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a new workspace",
	Long: `Create a new workspace by creating worktrees in all project repositories.

By default, branches are created from the default branch (usually main).
Use --from to branch from an existing workspace instead.`,
	Args: cobra.ExactArgs(1),
	RunE: runWorkspaceCreate,
}

var workspaceDeleteCmd = &cobra.Command{
	Use:     "delete [name]",
	Aliases: []string{"remove", "rm"},
	Short:   "Delete a workspace",
	Long: `Delete a workspace by removing all worktrees and branches.

If no name is given and you are in a workspace directory,
deletes the current workspace.

Use --force to delete even if there are uncommitted changes.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runWorkspaceDelete,
	ValidArgsFunction: completeWorkspaceNames,
}

var workspaceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all workspaces",
	RunE:  runWorkspaceList,
}

var (
	fromWorkspace string
	baseBranch    string
	forceDelete   bool
)

func init() {
	rootCmd.AddCommand(workspaceCmd)
	workspaceCmd.AddCommand(workspaceCreateCmd)
	workspaceCmd.AddCommand(workspaceDeleteCmd)
	workspaceCmd.AddCommand(workspaceListCmd)

	workspaceCreateCmd.Flags().StringVar(&fromWorkspace, "from", "", "Branch from an existing workspace")
	workspaceCreateCmd.Flags().StringVar(&baseBranch, "base", "", "Base branch for the new workspace")
	workspaceDeleteCmd.Flags().BoolVar(&forceDelete, "force", false, "Force delete even with uncommitted changes")

	// Register completion for --from flag
	workspaceCreateCmd.RegisterFlagCompletionFunc("from", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeWorkspaceNames(cmd, args, toComplete)
	})
}

func runWorkspaceCreate(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	workspaceName := args[0]

	// Find project from current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	proj, err := coord.GetProject(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find project: %w", err)
	}

	// Create workspace using coordinator
	result, err := coord.CreateWorkspace(ctx, proj, workspaceName, coordinator.CreateWorkspaceOptions{
		FromWorkspace: fromWorkspace,
		BaseBranch:    baseBranch,
	})
	if err != nil {
		return err
	}

	// Format output
	for repoName, state := range result.Workspace.RepoStates {
		if state.Status == co.RepoStatusCreated {
			fmt.Printf("Created worktree for %s at %s\n", repoName, state.WorktreePath)
		}
	}

	fmt.Printf("\nWorkspace '%s' created\n", workspaceName)
	fmt.Printf("Path: %s\n", result.Workspace.Path)
	if len(result.FailedRepos) > 0 {
		fmt.Printf("Warning: failed to create worktrees for: %v\n", result.FailedRepos)
	}

	for _, hr := range result.HookResults {
		if hr.Error != nil {
			fmt.Fprintf(os.Stderr, "Hook failed: %s: %v\n", hr.Command, hr.Error)
		} else if hr.Output != "" {
			fmt.Print(hr.Output)
		}
	}

	printAutoCD(result.Workspace.Path)
	return nil
}

func runWorkspaceDelete(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Find project from current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	proj, err := coord.GetProject(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find project: %w", err)
	}

	// Determine workspace name from args or current directory
	var workspaceName string
	if len(args) > 0 {
		workspaceName = args[0]
	} else {
		// Try to detect current workspace
		_, name, _ := coord.GetCurrentWorkspace(ctx, cwd)
		workspaceName = name
	}

	if workspaceName == "" {
		return fmt.Errorf("no workspace specified and not in a workspace directory")
	}

	// Delete workspace using coordinator
	result, err := coord.DeleteWorkspace(ctx, proj, workspaceName, forceDelete)

	// Print warnings from result even if there was an error
	if result != nil {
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

func runWorkspaceList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Find project from current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	proj, err := coord.GetProject(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find project: %w", err)
	}

	workspaces := coord.ListWorkspaces(proj)

	if len(workspaces) == 0 {
		fmt.Println("No workspaces in project")
		return nil
	}

	fmt.Printf("Workspaces in project '%s':\n\n", proj.Name)
	for _, w := range workspaces {
		parent := ""
		if w.ParentWorkspace != "" {
			parent = fmt.Sprintf(" (from %s)", w.ParentWorkspace)
		}
		fmt.Printf("  %s%s\n", w.Name, parent)
		fmt.Printf("    Path: %s\n", w.Path)
		fmt.Printf("    Created: %s\n", w.CreatedAt.Format("2006-01-02 15:04:05"))

		// Count successful repos
		var created, failed int
		for _, state := range w.RepoStates {
			if state.Status == co.RepoStatusCreated {
				created++
			} else {
				failed++
			}
		}
		fmt.Printf("    Repos: %d created", created)
		if failed > 0 {
			fmt.Printf(", %d failed", failed)
		}
		fmt.Println()
	}

	return nil
}

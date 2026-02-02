package cli

import (
	"context"
	"fmt"
	"os"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
	"github.com/spf13/cobra"
)

var projectCmd = &cobra.Command{
	Use:   "project",
	Short: "Manage projects in the workspace",
	Long:  `Create, delete, and list projects in the current workspace.`,
}

var projectCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a new project",
	Long: `Create a new project by creating worktrees in all workspace repositories.

By default, branches are created from the default branch (usually main).
Use --from to branch from an existing project instead.`,
	Args: cobra.ExactArgs(1),
	RunE: runProjectCreate,
}

var projectDeleteCmd = &cobra.Command{
	Use:     "delete [name]",
	Aliases: []string{"remove", "rm"},
	Short:   "Delete a project",
	Long: `Delete a project by removing all worktrees and branches.

If no name is given and you are in a project directory,
deletes the current project.

Use --force to delete even if there are uncommitted changes.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runProjectDelete,
	ValidArgsFunction: completeProjectNames,
}

var projectListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all projects",
	RunE:  runProjectList,
}

var (
	fromProject string
	forceDelete bool
)

func init() {
	rootCmd.AddCommand(projectCmd)
	projectCmd.AddCommand(projectCreateCmd)
	projectCmd.AddCommand(projectDeleteCmd)
	projectCmd.AddCommand(projectListCmd)

	projectCreateCmd.Flags().StringVar(&fromProject, "from", "", "Branch from an existing project")
	projectDeleteCmd.Flags().BoolVar(&forceDelete, "force", false, "Force delete even with uncommitted changes")

	// Register completion for --from flag
	projectCreateCmd.RegisterFlagCompletionFunc("from", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeProjectNames(cmd, args, toComplete)
	})
}

func runProjectCreate(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	projectName := args[0]

	// Find workspace from current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	ws, err := coord.GetWorkspace(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find workspace: %w", err)
	}

	// Create project using coordinator
	result, err := coord.CreateProject(ctx, ws, projectName, coordinator.CreateProjectOptions{
		FromProject: fromProject,
	})
	if err != nil {
		return err
	}

	// Format output
	for repoName, state := range result.Project.RepoStates {
		if state.Status == co.RepoStatusCreated {
			fmt.Printf("Created worktree for %s at %s\n", repoName, state.WorktreePath)
		}
	}

	fmt.Printf("\nProject '%s' created\n", projectName)
	fmt.Printf("Path: %s\n", result.Project.Path)
	if len(result.FailedRepos) > 0 {
		fmt.Printf("Warning: failed to create worktrees for: %v\n", result.FailedRepos)
	}

	return nil
}

func runProjectDelete(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Find workspace from current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	ws, err := coord.GetWorkspace(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find workspace: %w", err)
	}

	// Determine project name from args or current directory
	var projectName string
	if len(args) > 0 {
		projectName = args[0]
	} else {
		// Try to detect current project
		_, name, _ := coord.GetCurrentProject(ctx, cwd)
		projectName = name
	}

	if projectName == "" {
		return fmt.Errorf("no project specified and not in a project directory")
	}

	// Delete project using coordinator
	result, err := coord.DeleteProject(ctx, ws, projectName, forceDelete)
	if err != nil {
		return err
	}

	// Format output
	for _, repoName := range result.FailedWorktrees {
		fmt.Fprintf(os.Stderr, "Warning: could not remove worktree for %s\n", repoName)
	}
	for _, repoName := range result.FailedBranches {
		fmt.Fprintf(os.Stderr, "Warning: could not delete branch in %s\n", repoName)
	}

	fmt.Printf("Deleted project '%s'\n", projectName)
	return nil
}

func runProjectList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Find workspace from current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	ws, err := coord.GetWorkspace(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find workspace: %w", err)
	}

	projects := coord.ListProjects(ws)

	if len(projects) == 0 {
		fmt.Println("No projects in workspace")
		return nil
	}

	fmt.Printf("Projects in workspace '%s':\n\n", ws.Name)
	for _, p := range projects {
		parent := ""
		if p.ParentProject != "" {
			parent = fmt.Sprintf(" (from %s)", p.ParentProject)
		}
		fmt.Printf("  %s%s\n", p.Name, parent)
		fmt.Printf("    Path: %s\n", p.Path)
		fmt.Printf("    Created: %s\n", p.CreatedAt.Format("2006-01-02 15:04:05"))

		// Count successful repos
		var created, failed int
		for _, state := range p.RepoStates {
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

package cli

import (
	"context"
	"fmt"
	"os"

	co "github.com/christopher/co"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status [workspace]",
	Short: "Show status of project or workspace",
	Long: `Show the status of the current project or a specific workspace.

Without arguments, shows project overview (or workspace status if in a workspace directory).
With a workspace name, shows detailed status for that workspace.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runStatus,
	ValidArgsFunction: completeWorkspaceNames,
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

func runStatus(cmd *cobra.Command, args []string) error {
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
		return showProjectStatus(ctx, proj)
	}

	return showWorkspaceStatus(ctx, proj, workspaceName)
}

func showProjectStatus(ctx context.Context, proj *co.Project) error {
	status, err := coord.GetProjectStatus(ctx, proj)
	if err != nil {
		return err
	}

	fmt.Printf("Project: %s\n", status.Project.Name)
	if status.Project.Description != "" {
		fmt.Printf("Description: %s\n", status.Project.Description)
	}
	fmt.Printf("Root path: %s\n", status.Project.RootPath)
	if status.Project.CopyPath != "" {
		fmt.Printf("Copy path: %s\n", status.Project.CopyPath)
	}
	fmt.Println()

	fmt.Printf("Repositories (%d):\n", len(status.RepoStatuses))
	for _, rs := range status.RepoStatuses {
		statusStr := "ok"
		if rs.Error != "" {
			statusStr = "error: " + rs.Error
		} else if rs.Dirty {
			statusStr = "dirty"
		}
		fmt.Printf("  - %s [%s] (%s)\n", rs.Name, rs.Branch, statusStr)
	}
	fmt.Println()

	fmt.Printf("Workspaces (%d):\n", len(status.Project.Workspaces))
	if len(status.Project.Workspaces) == 0 {
		fmt.Println("  (none)")
	}
	for _, w := range status.Project.Workspaces {
		var created, failed int
		for _, state := range w.RepoStates {
			if state.Status == co.RepoStatusCreated {
				created++
			} else {
				failed++
			}
		}
		statusStr := fmt.Sprintf("%d repos", created)
		if failed > 0 {
			statusStr += fmt.Sprintf(", %d failed", failed)
		}
		fmt.Printf("  - %s (%s)\n", w.Name, statusStr)
	}

	return nil
}

func showWorkspaceStatus(ctx context.Context, proj *co.Project, workspaceName string) error {
	status, err := coord.GetWorkspaceStatus(ctx, proj, workspaceName)
	if err != nil {
		return err
	}

	fmt.Printf("Workspace: %s\n", status.Workspace.Name)
	if status.Workspace.ParentWorkspace != "" {
		fmt.Printf("Parent: %s\n", status.Workspace.ParentWorkspace)
	}
	fmt.Printf("Path: %s\n", status.Workspace.Path)
	fmt.Printf("Created: %s\n", status.Workspace.CreatedAt.Format("2006-01-02 15:04:05"))
	fmt.Println()

	fmt.Println("Repositories:")
	for _, rs := range status.RepoStatuses {
		if rs.Status == "failed" {
			fmt.Printf("  - %s: FAILED\n", rs.Name)
			continue
		}

		fmt.Printf("  - %s\n", rs.Name)
		fmt.Printf("      Branch: %s\n", rs.Branch)
		fmt.Printf("      Path: %s\n", rs.WorktreePath)
		fmt.Printf("      Status: %s\n", rs.Status)
	}

	return nil
}

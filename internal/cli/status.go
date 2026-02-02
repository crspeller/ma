package cli

import (
	"context"
	"fmt"
	"os"

	co "github.com/christopher/co"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status [project]",
	Short: "Show status of workspace or project",
	Long: `Show the status of the current workspace or a specific project.

Without arguments, shows workspace overview (or project status if in a project directory).
With a project name, shows detailed status for that project.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runStatus,
	ValidArgsFunction: completeProjectNames,
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

func runStatus(cmd *cobra.Command, args []string) error {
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
		return showWorkspaceStatus(ctx, ws)
	}

	return showProjectStatus(ctx, ws, projectName)
}

func showWorkspaceStatus(ctx context.Context, ws *co.Workspace) error {
	status, err := coord.GetWorkspaceStatus(ctx, ws)
	if err != nil {
		return err
	}

	fmt.Printf("Workspace: %s\n", status.Workspace.Name)
	if status.Workspace.Description != "" {
		fmt.Printf("Description: %s\n", status.Workspace.Description)
	}
	fmt.Printf("Root path: %s\n", status.Workspace.RootPath)
	if status.Workspace.CopyPath != "" {
		fmt.Printf("Copy path: %s\n", status.Workspace.CopyPath)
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

	fmt.Printf("Projects (%d):\n", len(status.Workspace.Projects))
	if len(status.Workspace.Projects) == 0 {
		fmt.Println("  (none)")
	}
	for _, p := range status.Workspace.Projects {
		var created, failed int
		for _, state := range p.RepoStates {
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
		fmt.Printf("  - %s (%s)\n", p.Name, statusStr)
	}

	return nil
}

func showProjectStatus(ctx context.Context, ws *co.Workspace, projectName string) error {
	status, err := coord.GetProjectStatus(ctx, ws, projectName)
	if err != nil {
		return err
	}

	fmt.Printf("Project: %s\n", status.Project.Name)
	if status.Project.ParentProject != "" {
		fmt.Printf("Parent: %s\n", status.Project.ParentProject)
	}
	fmt.Printf("Path: %s\n", status.Project.Path)
	fmt.Printf("Created: %s\n", status.Project.CreatedAt.Format("2006-01-02 15:04:05"))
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

package cli

import (
	"context"
	"fmt"

	co "github.com/christopher/co"
	"github.com/spf13/cobra"
)

var lsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List all workspaces",
	RunE:  runList,
}

func init() {
	rootCmd.AddCommand(lsCmd)
}

func runList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	proj, err := getProject(ctx)
	if err != nil {
		// If no explicit -p flag, fall back to listing all projects
		if projectName == "" {
			return runListAll()
		}
		return err
	}

	workspaces := coord.ListWorkspaces(proj)

	if len(workspaces) == 0 {
		fmt.Println("No workspaces in project")
		return nil
	}

	printProjectWorkspaces(proj.Name, workspaces)

	return nil
}

func runListAll() error {
	names, err := coord.Store.ListProjects()
	if err != nil || len(names) == 0 {
		fmt.Println("No projects found")
		return nil
	}

	for i, name := range names {
		proj, err := coord.Store.LoadProject(name)
		if err != nil {
			continue
		}
		if i > 0 {
			fmt.Println()
		}
		workspaces := coord.ListWorkspaces(proj)
		if len(workspaces) == 0 {
			fmt.Printf("Project '%s': (no workspaces)\n", proj.Name)
			continue
		}
		printProjectWorkspaces(proj.Name, workspaces)
	}
	return nil
}

func printProjectWorkspaces(projectName string, workspaces []co.Workspace) {
	fmt.Printf("Workspaces in project '%s':\n\n", projectName)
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
}

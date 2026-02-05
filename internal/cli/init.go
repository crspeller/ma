package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init [name]",
	Short: "Initialize a project from the current directory",
	Long: `Initialize a project by discovering git repositories in the current directory.

If no name is provided, the directory name is used as the project name.
Re-running init on an existing project will update the repository list.`,
	Args: cobra.MaximumNArgs(1),
	RunE: runInit,
}

func init() {
	rootCmd.AddCommand(initCmd)
}

func runInit(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Get current directory
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	// Determine project name
	name := filepath.Base(cwd)
	if len(args) > 0 {
		name = args[0]
	}

	// Initialize project using coordinator
	result, err := coord.InitProject(ctx, name, cwd)
	if err != nil {
		return err
	}

	// Format output
	if result.IsUpdate {
		fmt.Printf("Updated project '%s' with %d repositories\n", result.Project.Name, len(result.Project.Repositories))
	} else {
		fmt.Printf("Initialized project '%s' with %d repositories\n", result.Project.Name, len(result.Project.Repositories))
	}

	for _, repo := range result.Project.Repositories {
		fmt.Printf("  - %s (%s)\n", repo.Name, repo.DefaultBranch)
	}

	fmt.Printf("\nProject config: %s\n", coord.Store.ProjectPath(name))
	return nil
}

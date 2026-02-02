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
	Short: "Initialize a workspace from the current directory",
	Long: `Initialize a workspace by discovering git repositories in the current directory.

If no name is provided, the directory name is used as the workspace name.
Re-running init on an existing workspace will update the repository list.`,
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

	// Determine workspace name
	name := filepath.Base(cwd)
	if len(args) > 0 {
		name = args[0]
	}

	// Initialize workspace using coordinator
	result, err := coord.InitWorkspace(ctx, name, cwd)
	if err != nil {
		return err
	}

	// Format output
	if result.IsUpdate {
		fmt.Printf("Updated workspace '%s' with %d repositories\n", result.Workspace.Name, len(result.Workspace.Repositories))
	} else {
		fmt.Printf("Initialized workspace '%s' with %d repositories\n", result.Workspace.Name, len(result.Workspace.Repositories))
	}

	for _, repo := range result.Workspace.Repositories {
		fmt.Printf("  - %s (%s)\n", repo.Name, repo.DefaultBranch)
	}

	fmt.Printf("\nWorkspace config: %s\n", coord.Store.WorkspacePath(name))
	return nil
}

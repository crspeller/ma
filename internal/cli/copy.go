package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/christopher/co/coordinator"
	"github.com/spf13/cobra"
)

var copyCmd = &cobra.Command{
	Use:   "copy [project]",
	Short: "Copy the copy_path from root repos to project",
	Long: `Copy files specified by copy_path from each root repository to the corresponding
project worktree.

The copy_path is configured in the workspace and specifies a path relative to
each repository root (e.g., "shared/config.yaml").

If no project name is given and you are in a project directory,
copies to the current project.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runCopy,
	ValidArgsFunction: completeProjectNames,
}

func init() {
	rootCmd.AddCommand(copyCmd)
}

func runCopy(cmd *cobra.Command, args []string) error {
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

	// Copy files using coordinator
	result, err := coord.CopyProjectFiles(ctx, ws, projectName)
	if err != nil {
		if err == coordinator.ErrNoCopyPath {
			return fmt.Errorf("no copy_path configured for workspace '%s'", ws.Name)
		}
		return err
	}

	// Format output
	for repoName, repoErr := range result.Errors {
		fmt.Fprintf(os.Stderr, "Warning: %s: %v\n", repoName, repoErr)
	}

	fmt.Printf("\nCopied to %d repositories", result.Copied)
	if result.Skipped > 0 {
		fmt.Printf(", skipped %d", result.Skipped)
	}
	fmt.Println()

	return nil
}

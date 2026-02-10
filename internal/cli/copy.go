package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/christopher/co/coordinator"
	"github.com/spf13/cobra"
)

var copyCmd = &cobra.Command{
	Use:   "copy [workspace]",
	Short: "Copy the copy_path from root repos to workspace",
	Long: `Copy files specified by copy_path/copy_paths from each root repository to the
corresponding workspace worktree.

Configure copy_path (single path) or copy_paths (multiple paths) in the project.
Both can be set and will be merged. Paths are relative to each repository root
(e.g., "shared/config.yaml", "server/config/config.json").

Files are also copied automatically during workspace creation.

If no workspace name is given and you are in a workspace directory,
copies to the current workspace.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runCopy,
	ValidArgsFunction: completeWorkspaceNames,
}

func init() {
	rootCmd.AddCommand(copyCmd)
}

func runCopy(cmd *cobra.Command, args []string) error {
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

	// Copy files using coordinator
	result, err := coord.CopyWorkspaceFiles(ctx, proj, workspaceName)
	if err != nil {
		if err == coordinator.ErrNoCopyPath {
			return fmt.Errorf("no copy_path/copy_paths configured for project '%s'", proj.Name)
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

package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootNavigateCmd = &cobra.Command{
	Use:   "root",
	Short: "Navigate to the project root directory",
	Long:  `Print the project root directory path (with auto-cd marker for shell integration).`,
	RunE:  runRootNavigate,
}

func init() {
	rootCmd.AddCommand(rootNavigateCmd)
}

func runRootNavigate(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	proj, err := getProject(ctx)
	if err != nil {
		// Maybe we're in a workspace — try to find workspace first
		cwd, cwdErr := os.Getwd()
		if cwdErr != nil {
			return fmt.Errorf("not in a project or workspace directory")
		}
		wsProj, _, wsErr := coord.GetCurrentWorkspace(ctx, cwd)
		if wsErr != nil || wsProj == nil {
			return fmt.Errorf("not in a project or workspace directory")
		}
		proj = wsProj
	}

	printAutoCD(proj.RootPath)
	return nil
}

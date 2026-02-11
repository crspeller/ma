package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newRootNavCmd(app *App, projectName *string) *cobra.Command {
	return &cobra.Command{
		Use:           "root",
		Short:         "Navigate to the project root directory",
		Long:          `Print the project root directory path (with auto-cd marker for shell integration).`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			proj, err := getProject(app, *projectName, ctx)
			if err != nil {
				// Maybe we're in a workspace — try to find workspace first
				cwd, cwdErr := os.Getwd()
				if cwdErr != nil {
					return fmt.Errorf("not in a project or workspace directory")
				}
				wsProj, _, wsErr := app.Coord.GetCurrentWorkspace(ctx, cwd)
				if wsErr != nil || wsProj == nil {
					return fmt.Errorf("not in a project or workspace directory")
				}
				proj = wsProj
			}

			printAutoCD(proj.RootPath)
			return nil
		},
	}
}

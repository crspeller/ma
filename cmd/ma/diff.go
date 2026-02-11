package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newDiffCmd(app *App) *cobra.Command {
	var stat bool

	cmd := &cobra.Command{
		Use:     "diff [ticket-id]",
		Short:   "Show changes made by the agent",
		GroupID: "workspace",
		Long: `Show git diff across all repositories in the workspace.

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma diff MM-1234
  ma diff MM-1234 --stat
  ma diff`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeWorkspaceNames(app),
		SilenceUsage:      true,
		SilenceErrors:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ticketID := ""
			if len(args) > 0 {
				ticketID = args[0]
			} else {
				ticketID = currentWorkspaceID(cmd.Context(), app)
			}
			if ticketID == "" {
				return fmt.Errorf("no workspace specified and not in a workspace directory")
			}
			return app.ShowDiff(cmd.Context(), ticketID, stat)
		},
	}

	cmd.Flags().BoolVar(&stat, "stat", false, "show diffstat only")
	return cmd
}

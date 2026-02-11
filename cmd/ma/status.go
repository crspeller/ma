package main

import (
	"github.com/spf13/cobra"
)

func newStatusCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "status [ticket-id]",
		Short: "Show workspace and agent status for a ticket",
		Long: `Show workspace path, branch, session ID, PR URLs, PR status,
and a git diff summary for the given ticket's workspace.

Without arguments, infers the workspace from the current directory.
If not in a workspace, shows a project overview.`,
		Example: `  ma status MM-1234
  ma status`,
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
				return app.ShowProjectOverview(cmd.Context())
			}
			return app.ShowStatus(cmd.Context(), ticketID)
		},
	}
}

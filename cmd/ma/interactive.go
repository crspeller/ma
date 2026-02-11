package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newInteractiveCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "interactive [ticket-id]",
		Short: "Drop into interactive agent session",
		Long: `Open an interactive agent session in the workspace.

If the workspace exists, resumes with the existing session.
If not, fetches the ticket, creates the workspace, and enters interactive mode with the ticket prompt.

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma interactive MM-1234
  ma interactive`,
		Args:              cobra.MaximumNArgs(1),
		GroupID:           "agent",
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
				return fmt.Errorf("no ticket specified and not in a workspace directory")
			}
			return app.interactiveTicket(cmd.Context(), RunTicketOptions{
				TicketID:    ticketID,
				Interactive: true,
			})
		},
	}
}

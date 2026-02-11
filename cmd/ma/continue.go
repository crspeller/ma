package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newContinueCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "continue [ticket-id] [message]",
		Short: "Resume a previous agent session",
		Long: `Resume the coding agent on an existing workspace.

Argument disambiguation:
  0 args: infer ticket from current workspace directory
  1 arg:  if it looks like a ticket ID (e.g. MM-1234), use as ticket; otherwise treat as message with cwd inference
  2 args: first is ticket ID, second is message

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma continue MM-1234
  ma continue MM-1234 "Use React hooks instead"
  ma continue "Fix the tests"
  ma continue`,
		Args:              cobra.MaximumNArgs(2),
		GroupID:           "agent",
		ValidArgsFunction: completeWorkspaceNames(app),
		SilenceUsage:      true,
		SilenceErrors:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			var ticketID, message string

			switch len(args) {
			case 0:
				ticketID = currentWorkspaceID(cmd.Context(), app)
			case 1:
				if ticketPrefix(args[0]) != "" {
					ticketID = args[0]
				} else {
					message = args[0]
					ticketID = currentWorkspaceID(cmd.Context(), app)
				}
			case 2:
				ticketID = args[0]
				message = args[1]
			}

			if ticketID == "" {
				return fmt.Errorf("no ticket specified and not in a workspace directory")
			}

			return app.continueTicket(cmd.Context(), RunTicketOptions{
				TicketID:      ticketID,
				Continue:      true,
				ContinueInput: message,
			})
		},
	}
}

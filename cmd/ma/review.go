package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newReviewCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "review [ticket-id]",
		Short:   "Review agent changes interactively",
		GroupID: "agent",
		Long: `Open an interactive agent session in the workspace for reviewing changes.

If an existing session is found, it resumes that session.
Otherwise starts a fresh session with a review-oriented prompt.

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma review MM-1234
  ma review`,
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
			return app.ReviewTicket(cmd.Context(), ticketID)
		},
	}
}

package main

import (
	"github.com/spf13/cobra"
)

func newReviewCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "review <ticket-id>",
		Short: "Review agent changes interactively",
		Long: `Open an interactive agent session in the workspace for reviewing changes.

If an existing session is found, it resumes that session.
Otherwise starts a fresh session with a review-oriented prompt.`,
		Example:       "  ma review MM-1234",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.ReviewTicket(cmd.Context(), args[0])
		},
	}
}

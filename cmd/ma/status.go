package main

import (
	"github.com/spf13/cobra"
)

func newStatusCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "status <ticket-id>",
		Short: "Show workspace and agent status for a ticket",
		Long: `Show workspace path, branch, session ID, PR URLs, PR status,
and a git diff summary for the given ticket's workspace.`,
		Example:       "  ma status MM-1234",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.ShowStatus(cmd.Context(), args[0])
		},
	}
}

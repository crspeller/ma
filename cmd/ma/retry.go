package main

import (
	"github.com/spf13/cobra"
)

func newRetryCmd(app *App) *cobra.Command {
	var sandboxImage string

	cmd := &cobra.Command{
		Use:   "retry <ticket-id>",
		Short: "Re-run agent on existing workspace",
		Long: `Re-run the coding agent on an existing workspace with a fresh prompt.
The ticket is re-fetched from JIRA to pick up any updated description or comments.`,
		Example: `  ma retry MM-1234
  ma retry MM-1234 --sandbox-image custom:v2`,
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.RetryTicket(cmd.Context(), args[0], sandboxImage)
		},
	}

	cmd.Flags().StringVar(&sandboxImage, "sandbox-image", "", "override sandbox container image")
	return cmd
}

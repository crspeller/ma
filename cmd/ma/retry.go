package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newRetryCmd(app *App) *cobra.Command {
	var sandboxImage string

	cmd := &cobra.Command{
		Use:   "retry [ticket-id]",
		Short: "Re-run agent on existing workspace",
		Long: `Re-run the coding agent on an existing workspace with a fresh prompt.
The ticket is re-fetched from JIRA to pick up any updated description or comments.

Without arguments, infers the workspace from the current directory.`,
		Example: `  ma retry MM-1234
  ma retry MM-1234 --sandbox-image custom:v2
  ma retry`,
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
			return app.RetryTicket(cmd.Context(), ticketID, sandboxImage)
		},
	}

	cmd.Flags().StringVar(&sandboxImage, "sandbox-image", "", "override sandbox container image")
	return cmd
}

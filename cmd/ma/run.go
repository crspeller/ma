package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newRunCmd(app *App, outputFormat *string) *cobra.Command {
	var (
		autoPR   bool
		headless bool
		dryRun   bool
	)

	cmd := &cobra.Command{
		Use:   "run [ticket-id]",
		Short: "Run agent on a JIRA ticket",
		Long: `Fetch a JIRA ticket, create a workspace, and run a coding agent.

If the workspace already exists, it is reused with a warning.
Without arguments, infers the ticket from the current workspace directory.`,
		Example: `  ma run MM-1234
  ma run MM-1234 --auto-pr
  ma run MM-1234 --headless
  ma run --dry-run`,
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

			opts := RunTicketOptions{
				TicketID:   ticketID,
				AutoPR:     autoPR,
				DryRun:     dryRun,
				OutputJSON: *outputFormat == "json",
			}
			if headless {
				opts.AutoPR = true
				opts.OutputJSON = true
				opts.Headless = true
			}
			return app.RunTicket(cmd.Context(), opts)
		},
	}

	cmd.Flags().BoolVar(&autoPR, "auto-pr", false, "create PR automatically")
	cmd.Flags().BoolVar(&headless, "headless", false, "CI/CD mode: JSON stdout, structured exit codes, auto-PR")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be done")

	return cmd
}

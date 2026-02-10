package main

import (
	"github.com/spf13/cobra"
)

func newDiffCmd(app *App) *cobra.Command {
	var stat bool

	cmd := &cobra.Command{
		Use:   "diff <ticket-id>",
		Short: "Show changes made by the agent",
		Long:  "Show git diff across all repositories in the workspace.",
		Example: `  ma diff MM-1234
  ma diff MM-1234 --stat`,
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.ShowDiff(cmd.Context(), args[0], stat)
		},
	}

	cmd.Flags().BoolVar(&stat, "stat", false, "show diffstat only")
	return cmd
}

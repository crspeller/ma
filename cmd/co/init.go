package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newInitCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "init [name]",
		Short: "Initialize a project from the current directory",
		Long: `Initialize a project by discovering git repositories in the current directory.

If no name is provided, the directory name is used as the project name.
Re-running init on an existing project will update the repository list.`,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			w := cmd.OutOrStdout()

			// Get current directory
			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("get working directory: %w", err)
			}

			// Determine project name
			name := filepath.Base(cwd)
			if len(args) > 0 {
				name = args[0]
			}

			// Initialize project using coordinator
			result, err := app.Coord.InitProject(ctx, name, cwd)
			if err != nil {
				return err
			}

			// Format output
			if result.IsUpdate {
				fmt.Fprintf(w, "Updated project '%s' with %d repositories\n", result.Project.Name, len(result.Project.Repositories))
			} else {
				fmt.Fprintf(w, "Initialized project '%s' with %d repositories\n", result.Project.Name, len(result.Project.Repositories))
			}

			for _, repo := range result.Project.Repositories {
				fmt.Fprintf(w, "  - %s (%s)\n", repo.Name, repo.DefaultBranch)
			}

			fmt.Fprintf(w, "\nProject config: %s\n", app.Coord.Store.ProjectPath(name))
			return nil
		},
	}
}

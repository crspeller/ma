package cli

import (
	"fmt"
	"os"

	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
	"github.com/spf13/cobra"
)

var coord *coordinator.Coordinator

// rootCmd represents the base command
var rootCmd = &cobra.Command{
	Use:   "co",
	Short: "Git workspace and project management tool",
	Long: `Coordinator (co) manages git workspaces and projects.

A workspace is a collection of related git repositories.
A project is a set of worktrees branched together across all repos.

This allows you to work on features that span multiple repositories
while keeping your root repos clean on main/master.`,
}

// Execute runs the root command
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
}

func initConfig() {
	var store *storage.Store
	var err error

	if coHome := os.Getenv("CO_HOME"); coHome != "" {
		store = storage.NewStore(coHome)
	} else {
		store, err = storage.DefaultStore()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error initializing storage: %v\n", err)
			os.Exit(1)
		}
	}

	opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
	coord = coordinator.New(store, opener)
}

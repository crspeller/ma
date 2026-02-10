package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
	"github.com/spf13/cobra"
)

var coord *coordinator.Coordinator

var (
	projectName   string
	fromWorkspace string
	baseBranch    string
)

// rootCmd represents the base command
var rootCmd = &cobra.Command{
	Use:   "co [workspace]",
	Short: "Git project and workspace management tool",
	Long: `Coordinator (co) manages git projects and workspaces.

Run with no arguments to list workspaces.
Run with a workspace name to create or switch to it.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runRoot,
	ValidArgsFunction: completeWorkspaceNames,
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
	rootCmd.PersistentFlags().StringVarP(&projectName, "project", "p", "", "Project name (default: detect from current directory)")
	rootCmd.Flags().StringVar(&fromWorkspace, "from", "", "Branch from an existing workspace")
	rootCmd.Flags().StringVar(&baseBranch, "base", "", "Base branch for the new workspace")

	rootCmd.RegisterFlagCompletionFunc("from", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeWorkspaceNames(cmd, args, toComplete)
	})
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

// getProject resolves the project from the -p flag or current directory.
func getProject(ctx context.Context) (*co.Project, error) {
	if projectName != "" {
		proj, err := coord.Store.LoadProject(projectName)
		if err != nil {
			return nil, fmt.Errorf("load project %q: %w", projectName, err)
		}
		return proj, nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}

	proj, err := coord.GetProject(ctx, cwd)
	if err != nil {
		return nil, fmt.Errorf("find project: %w", err)
	}
	return proj, nil
}

func runRoot(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return runList(cmd, args)
	}

	// Create-or-switch to workspace
	ctx := context.Background()
	workspaceName := args[0]

	proj, err := getProject(ctx)
	if err != nil {
		return err
	}

	// Check if workspace already exists
	ws, err := coord.GetWorkspace(proj, workspaceName)
	if err == nil {
		// Workspace exists — switch to it
		printAutoCD(ws.Path)
		return nil
	}
	if !errors.Is(err, co.ErrWorkspaceNotFound) {
		return err
	}

	// Workspace doesn't exist — create it
	result, err := coord.CreateWorkspace(ctx, proj, workspaceName, coordinator.CreateWorkspaceOptions{
		FromWorkspace: fromWorkspace,
		BaseBranch:    baseBranch,
	})
	if err != nil {
		return err
	}

	for repoName, state := range result.Workspace.RepoStates {
		if state.Status == co.RepoStatusCreated {
			fmt.Printf("Created worktree for %s at %s\n", repoName, state.WorktreePath)
		}
	}

	fmt.Printf("\nWorkspace '%s' created\n", workspaceName)
	fmt.Printf("Path: %s\n", result.Workspace.Path)
	if len(result.FailedRepos) > 0 {
		fmt.Printf("Warning: failed to create worktrees for: %v\n", result.FailedRepos)
	}

	if cr := result.CopyResult; cr != nil {
		if cr.Copied > 0 || len(cr.Errors) > 0 {
			fmt.Printf("Copied files to %d repositories", cr.Copied)
			if cr.Skipped > 0 {
				fmt.Printf(", skipped %d", cr.Skipped)
			}
			fmt.Println()
		}
		for path, copyErr := range cr.Errors {
			fmt.Fprintf(os.Stderr, "Copy warning: %s: %v\n", path, copyErr)
		}
	}

	for _, hr := range result.HookResults {
		if hr.Error != nil {
			fmt.Fprintf(os.Stderr, "Hook failed: %s: %v\n", hr.Command, hr.Error)
		} else if hr.Output != "" {
			fmt.Print(hr.Output)
		}
	}

	printAutoCD(result.Workspace.Path)
	return nil
}

// completeWorkspaceNames provides shell completion for workspace names
func completeWorkspaceNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	ctx := context.Background()
	proj, err := getProject(ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	workspaces := coord.ListWorkspaces(proj)
	var names []string
	for _, w := range workspaces {
		names = append(names, w.Name)
	}

	return names, cobra.ShellCompDirectiveNoFileComp
}

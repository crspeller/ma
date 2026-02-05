package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var cdCmd = &cobra.Command{
	Use:   "cd [workspace]",
	Short: "Print workspace path for cd",
	Long: `Print the path to a workspace directory for use with cd.

Usage with shell: cd "$(co cd workspacename)"

If no workspace name is given and you are in a workspace directory,
prints the current workspace's root path.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runCd,
	ValidArgsFunction: completeWorkspaceNames,
}

func init() {
	rootCmd.AddCommand(cdCmd)
}

func runCd(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	var workspaceName string
	if len(args) > 0 {
		workspaceName = args[0]
	}

	// If no workspace name given, try to detect current workspace
	if workspaceName == "" {
		proj, name, err := coord.GetCurrentWorkspace(ctx, cwd)
		if err != nil {
			return fmt.Errorf("get current workspace: %w", err)
		}
		if name == "" {
			return fmt.Errorf("not in a workspace directory and no workspace name specified")
		}
		// Get the workspace to print its path
		workspace, err := coord.GetWorkspace(proj, name)
		if err != nil {
			return err
		}
		fmt.Println(workspace.Path)
		return nil
	}

	// Workspace name given - find project first
	proj, err := coord.GetProject(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find project: %w", err)
	}

	workspace, err := coord.GetWorkspace(proj, workspaceName)
	if err != nil {
		return err
	}

	fmt.Println(workspace.Path)
	return nil
}

// completeWorkspaceNames provides shell completion for workspace names
func completeWorkspaceNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	ctx := context.Background()
	cwd, err := os.Getwd()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	proj, err := coord.GetProject(ctx, cwd)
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

package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var cdCmd = &cobra.Command{
	Use:   "cd [project]",
	Short: "Print project path for cd",
	Long: `Print the path to a project directory for use with cd.

Usage with shell: cd "$(co cd projectname)"

If no project name is given and you are in a project directory,
prints the current project's root path.`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              runCd,
	ValidArgsFunction: completeProjectNames,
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

	var projectName string
	if len(args) > 0 {
		projectName = args[0]
	}

	// If no project name given, try to detect current project
	if projectName == "" {
		ws, name, err := coord.GetCurrentProject(ctx, cwd)
		if err != nil {
			return fmt.Errorf("get current project: %w", err)
		}
		if name == "" {
			return fmt.Errorf("not in a project directory and no project name specified")
		}
		// Get the project to print its path
		project, err := coord.GetProject(ws, name)
		if err != nil {
			return err
		}
		fmt.Println(project.Path)
		return nil
	}

	// Project name given - find workspace first
	ws, err := coord.GetWorkspace(ctx, cwd)
	if err != nil {
		return fmt.Errorf("find workspace: %w", err)
	}

	project, err := coord.GetProject(ws, projectName)
	if err != nil {
		return err
	}

	fmt.Println(project.Path)
	return nil
}

// completeProjectNames provides shell completion for project names
func completeProjectNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	ctx := context.Background()
	cwd, err := os.Getwd()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	ws, err := coord.GetWorkspace(ctx, cwd)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	projects := coord.ListProjects(ws)
	var names []string
	for _, p := range projects {
		names = append(names, p.Name)
	}

	return names, cobra.ShellCompDirectiveNoFileComp
}

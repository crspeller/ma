package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	co "github.com/christopher/co"
	"github.com/spf13/cobra"
)

func newStatusCmd(app *App, projectName *string, outputFormat *string) *cobra.Command {
	return &cobra.Command{
		Use:   "status [workspace]",
		Short: "Show status of project or workspace",
		Long: `Show the status of the current project or a specific workspace.

Without arguments, shows project overview (or workspace status if in a workspace directory).
With a workspace name, shows detailed status for that workspace.`,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			proj, err := getProject(app, *projectName, ctx)
			if err != nil {
				return err
			}

			// Determine workspace name from args or current directory
			var workspaceName string
			if len(args) > 0 {
				workspaceName = args[0]
			} else {
				cwd, _ := os.Getwd()
				_, name, _ := app.Coord.GetCurrentWorkspace(ctx, cwd)
				workspaceName = name
			}

			if workspaceName == "" {
				return showProjectStatus(cmd, app, ctx, proj, outputFormat)
			}

			return showWorkspaceStatus(cmd, app, ctx, proj, workspaceName, outputFormat)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return completeWorkspaceNames(app, *projectName, cmd, args, toComplete)
		},
	}
}

func showProjectStatus(cmd *cobra.Command, app *App, ctx context.Context, proj *co.Project, outputFormat *string) error {
	w := cmd.OutOrStdout()

	status, err := app.Coord.GetProjectStatus(ctx, proj)
	if err != nil {
		return err
	}

	if *outputFormat == "json" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(status)
	}

	fmt.Fprintf(w, "Project: %s\n", status.Project.Name)
	if status.Project.Description != "" {
		fmt.Fprintf(w, "Description: %s\n", status.Project.Description)
	}
	fmt.Fprintf(w, "Root path: %s\n", status.Project.RootPath)
	if len(status.Project.CopyPaths) > 0 {
		fmt.Fprintf(w, "Copy paths: %s\n", strings.Join(status.Project.CopyPaths, ", "))
	}
	fmt.Fprintln(w)

	fmt.Fprintf(w, "Repositories (%d):\n", len(status.RepoStatuses))
	for _, rs := range status.RepoStatuses {
		statusStr := "ok"
		if rs.Error != "" {
			statusStr = "error: " + rs.Error
		} else if rs.Dirty {
			statusStr = "dirty"
		}
		fmt.Fprintf(w, "  - %s [%s] (%s)\n", rs.Name, rs.Branch, statusStr)
	}
	fmt.Fprintln(w)

	fmt.Fprintf(w, "Workspaces (%d):\n", len(status.Project.Workspaces))
	if len(status.Project.Workspaces) == 0 {
		fmt.Fprintln(w, "  (none)")
	}
	for _, ws := range status.Project.Workspaces {
		var created, failed int
		for _, state := range ws.RepoStates {
			if state.Status == co.RepoStatusCreated {
				created++
			} else {
				failed++
			}
		}
		statusStr := fmt.Sprintf("%d repos", created)
		if failed > 0 {
			statusStr += fmt.Sprintf(", %d failed", failed)
		}
		fmt.Fprintf(w, "  - %s (%s)\n", ws.Name, statusStr)
	}

	return nil
}

func showWorkspaceStatus(cmd *cobra.Command, app *App, ctx context.Context, proj *co.Project, workspaceName string, outputFormat *string) error {
	w := cmd.OutOrStdout()

	status, err := app.Coord.GetWorkspaceStatus(ctx, proj, workspaceName)
	if err != nil {
		return err
	}

	if *outputFormat == "json" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(status)
	}

	fmt.Fprintf(w, "Workspace: %s\n", status.Workspace.Name)
	if status.Workspace.ParentWorkspace != "" {
		fmt.Fprintf(w, "Parent: %s\n", status.Workspace.ParentWorkspace)
	}
	fmt.Fprintf(w, "Path: %s\n", status.Workspace.Path)
	fmt.Fprintf(w, "Created: %s\n", status.Workspace.CreatedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintln(w)

	fmt.Fprintln(w, "Repositories:")
	for _, rs := range status.RepoStatuses {
		if rs.Status == "failed" {
			fmt.Fprintf(w, "  - %s: FAILED\n", rs.Name)
			continue
		}

		fmt.Fprintf(w, "  - %s\n", rs.Name)
		fmt.Fprintf(w, "      Branch: %s\n", rs.Branch)
		fmt.Fprintf(w, "      Path: %s\n", rs.WorktreePath)
		fmt.Fprintf(w, "      Status: %s\n", rs.Status)
	}

	return nil
}

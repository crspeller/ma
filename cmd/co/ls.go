package main

import (
	"encoding/json"
	"fmt"

	co "github.com/christopher/co"
	"github.com/spf13/cobra"
)

func newLsCmd(app *App, projectName *string, outputFormat *string) *cobra.Command {
	return &cobra.Command{
		Use:           "ls",
		Aliases:       []string{"list"},
		Short:         "List all workspaces",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd, app, projectName, outputFormat)
		},
	}
}

func runList(cmd *cobra.Command, app *App, projectName *string, outputFormat *string) error {
	ctx := cmd.Context()
	w := cmd.OutOrStdout()

	proj, err := getProject(app, *projectName, ctx)
	if err != nil {
		// If no explicit -p flag, fall back to listing all projects
		if *projectName == "" {
			return runListAll(cmd, app, outputFormat)
		}
		return err
	}

	workspaces := app.Coord.ListWorkspaces(proj)

	if *outputFormat == "json" {
		return printWorkspacesJSON(cmd, proj.Name, workspaces)
	}

	if len(workspaces) == 0 {
		fmt.Fprintln(w, "No workspaces in project")
		return nil
	}

	printProjectWorkspaces(cmd, proj.Name, workspaces)
	return nil
}

func runListAll(cmd *cobra.Command, app *App, outputFormat *string) error {
	w := cmd.OutOrStdout()

	names, err := app.Coord.Store.ListProjects()
	if err != nil || len(names) == 0 {
		if *outputFormat == "json" {
			fmt.Fprintln(w, "[]")
			return nil
		}
		fmt.Fprintln(w, "No projects found")
		return nil
	}

	if *outputFormat == "json" {
		var allEntries []workspaceEntry
		for _, name := range names {
			proj, err := app.Coord.Store.LoadProject(name)
			if err != nil {
				continue
			}
			workspaces := app.Coord.ListWorkspaces(proj)
			for _, ws := range workspaces {
				allEntries = append(allEntries, workspaceEntry{
					Name:    ws.Name,
					Project: proj.Name,
					Path:    ws.Path,
					Branch:  branchForWorkspace(ws),
				})
			}
		}
		if allEntries == nil {
			allEntries = []workspaceEntry{}
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(allEntries)
	}

	for i, name := range names {
		proj, err := app.Coord.Store.LoadProject(name)
		if err != nil {
			continue
		}
		if i > 0 {
			fmt.Fprintln(w)
		}
		workspaces := app.Coord.ListWorkspaces(proj)
		if len(workspaces) == 0 {
			fmt.Fprintf(w, "Project '%s': (no workspaces)\n", proj.Name)
			continue
		}
		printProjectWorkspaces(cmd, proj.Name, workspaces)
	}
	return nil
}

type workspaceEntry struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Path    string `json:"path"`
	Branch  string `json:"branch"`
}

func branchForWorkspace(ws co.Workspace) string {
	// Use the first repo's branch as representative
	for _, state := range ws.RepoStates {
		if state.BranchName != "" {
			return state.BranchName
		}
	}
	return ""
}

func printWorkspacesJSON(cmd *cobra.Command, projectName string, workspaces []co.Workspace) error {
	w := cmd.OutOrStdout()
	var entries []workspaceEntry
	for _, ws := range workspaces {
		entries = append(entries, workspaceEntry{
			Name:    ws.Name,
			Project: projectName,
			Path:    ws.Path,
			Branch:  branchForWorkspace(ws),
		})
	}
	if entries == nil {
		entries = []workspaceEntry{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(entries)
}

func printProjectWorkspaces(cmd *cobra.Command, projectName string, workspaces []co.Workspace) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "Workspaces in project '%s':\n\n", projectName)
	for _, ws := range workspaces {
		parent := ""
		if ws.ParentWorkspace != "" {
			parent = fmt.Sprintf(" (from %s)", ws.ParentWorkspace)
		}
		fmt.Fprintf(w, "  %s%s\n", ws.Name, parent)
		fmt.Fprintf(w, "    Path: %s\n", ws.Path)
		fmt.Fprintf(w, "    Created: %s\n", ws.CreatedAt.Format("2006-01-02 15:04:05"))

		// Count successful repos
		var created, failed int
		for _, state := range ws.RepoStates {
			if state.Status == co.RepoStatusCreated {
				created++
			} else {
				failed++
			}
		}
		fmt.Fprintf(w, "    Repos: %d created", created)
		if failed > 0 {
			fmt.Fprintf(w, ", %d failed", failed)
		}
		fmt.Fprintln(w)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
	"github.com/christopher/co/workspace"
	"github.com/spf13/cobra"
)

type dashboardEntry struct {
	Name      string `json:"name"`
	Project   string `json:"project"`
	Path      string `json:"path"`
	Branch    string `json:"branch"`
	SessionID string `json:"session_id,omitempty"`
	PRURLs    string `json:"pr_urls,omitempty"`
	PRStatus  string `json:"pr_status,omitempty"`
}

func runDashboard(cmd *cobra.Command, app *App, outputFormat string) error {
	w := cmd.OutOrStdout()

	type projectGroup struct {
		Name    string
		Root    string
		Entries []dashboardEntry
	}
	var groups []projectGroup

	if app.Workspace != nil {
		// Single project — rich detail with PR status
		workspaces, err := app.ListWorkspaces()
		if err != nil {
			return err
		}
		g := projectGroup{Name: app.ProjectName, Root: app.ProjectRoot}
		for _, ws := range workspaces {
			entry := dashboardEntry{
				Name:    ws.Name,
				Project: app.ProjectName,
				Path:    ws.Path,
				Branch:  workspace.ExtractBranchName(ws),
			}
			if sid := ws.Metadata["session_id"]; sid != "" {
				entry.SessionID = sid
			}
			if prURLs := ws.Metadata["pr_urls"]; prURLs != "" {
				entry.PRURLs = prURLs
				// Query status of first PR
				first := strings.SplitN(prURLs, ",", 2)[0]
				if status := queryPRStatus(cmd.Context(), first); status != "" {
					entry.PRStatus = status
				}
			}
			g.Entries = append(g.Entries, entry)
		}
		groups = append(groups, g)
	} else {
		// Multi-project — lighter detail, skip PR status
		store, err := storage.DefaultStore()
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		names, err := store.ListProjects()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			if outputFormat == "json" {
				fmt.Fprintln(w, "[]")
			} else {
				fmt.Fprintln(w, "No projects found")
			}
			return nil
		}
		opener := git.NewGoGitOpener()
		coord := coordinator.New(store, opener)
		for _, name := range names {
			proj, err := store.LoadProject(name)
			if err != nil {
				continue
			}
			g := projectGroup{Name: name, Root: proj.RootPath}
			for _, ws := range coord.ListWorkspaces(proj) {
				branch := ""
				for _, rs := range ws.RepoStates {
					if rs.BranchName != "" {
						branch = rs.BranchName
						break
					}
				}
				entry := dashboardEntry{
					Name:    ws.Name,
					Project: name,
					Path:    ws.Path,
					Branch:  branch,
				}
				if sid := ws.Metadata["session_id"]; sid != "" {
					entry.SessionID = sid
				}
				if prURLs := ws.Metadata["pr_urls"]; prURLs != "" {
					entry.PRURLs = prURLs
				}
				g.Entries = append(g.Entries, entry)
			}
			groups = append(groups, g)
		}
	}

	if outputFormat == "json" {
		var all []dashboardEntry
		for _, g := range groups {
			all = append(all, g.Entries...)
		}
		if all == nil {
			all = []dashboardEntry{}
		}
		data, _ := json.MarshalIndent(all, "", "  ")
		fmt.Fprintln(w, string(data))
		return nil
	}

	for i, g := range groups {
		if i > 0 {
			fmt.Fprintln(w)
		}
		if len(g.Entries) == 0 {
			fmt.Fprintf(w, "Project '%s': (no workspaces)\n", g.Name)
			continue
		}
		fmt.Fprintf(w, "Project '%s'", g.Name)
		if g.Root != "" {
			fmt.Fprintf(w, " (%s)", g.Root)
		}
		fmt.Fprintln(w)
		fmt.Fprintln(w)
		for _, e := range g.Entries {
			fmt.Fprintf(w, "  %s\n", e.Name)
			fmt.Fprintf(w, "    Path:   %s\n", e.Path)
			fmt.Fprintf(w, "    Branch: %s\n", e.Branch)
			if e.SessionID != "" {
				fmt.Fprintf(w, "    Session: %s\n", e.SessionID)
			}
			if e.PRURLs != "" {
				for _, url := range strings.Split(e.PRURLs, ",") {
					fmt.Fprintf(w, "    PR:     %s\n", url)
				}
				if e.PRStatus != "" {
					fmt.Fprintf(w, "    Status: %s\n", e.PRStatus)
				}
			}
		}
	}
	return nil
}

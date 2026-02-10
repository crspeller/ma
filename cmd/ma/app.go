package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/christopher/co/agent"
	"github.com/christopher/co/config"
	"github.com/christopher/co/prompt"
	"github.com/christopher/co/ticket"
	"github.com/christopher/co/workspace"
)

type App struct {
	Config    *config.Config
	Fetcher   ticket.Fetcher
	Runner    agent.Runner
	Workspace workspace.Manager
}

type RunTicketOptions struct {
	TicketID      string
	Project       string
	Agent         string
	AutoPR        bool
	Continue      bool
	ContinueInput string
	DryRun        bool
	Interactive   bool
}

func (a *App) RunTicket(ctx context.Context, opts RunTicketOptions) error {
	// Continue an existing session
	if opts.Continue {
		return a.continueTicket(ctx, opts)
	}

	// Interactive mode on existing workspace
	if opts.Interactive {
		return a.interactiveTicket(ctx, opts)
	}

	// Fetch ticket from JIRA
	tk, err := a.Fetcher.Fetch(ctx, opts.TicketID)
	if err != nil {
		return fmt.Errorf("fetch ticket: %w", err)
	}

	// Dry run — just fetch and build prompt, don't create workspace or run agent
	if opts.DryRun {
		p := prompt.Build(tk, prompt.Options{AutoPR: opts.AutoPR})
		fmt.Fprintf(os.Stdout, "Ticket: %s\nSummary: %s\n\n%s", tk.ID, tk.Summary, p)
		return nil
	}

	// Create workspace
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	branchName := buildBranchName(tk.ID, tk.Summary)
	ws, err := a.Workspace.Create(ctx, workspace.CreateOptions{
		ID:         tk.ID,
		ProjectID:  opts.Project,
		BranchName: branchName,
		Metadata:   workspace.Metadata{"ticket_id": tk.ID},
	})
	if err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}

	// Build prompt with workspace context
	promptOpts := prompt.Options{AutoPR: opts.AutoPR}
	if repos, err := listRepoDirs(ws.Path); err == nil {
		promptOpts.Repos = repos
	}
	p := prompt.Build(tk, promptOpts)

	// Run agent
	fmt.Fprintf(os.Stderr, "Running agent in %s...\n", ws.Path)
	result, err := a.Runner.Run(ctx, agent.RunOptions{
		WorkDir: ws.Path,
		Prompt:  p,
	})
	if err != nil {
		return fmt.Errorf("run agent: %w", err)
	}

	// Print agent output
	if result.Output != "" {
		fmt.Fprintln(os.Stdout, result.Output)
	}

	// Save session ID to workspace metadata
	if result.SessionID != "" {
		a.Workspace.UpdateMetadata(tk.ID, workspace.Metadata{"session_id": result.SessionID})
	}

	return nil
}

func (a *App) continueTicket(ctx context.Context, opts RunTicketOptions) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	ws, err := a.Workspace.Get(opts.TicketID)
	if err != nil {
		return fmt.Errorf("get workspace: %w", err)
	}

	sessionID := ws.Metadata["session_id"]

	result, err := a.Runner.Continue(ctx, sessionID, opts.ContinueInput)
	if err != nil {
		return fmt.Errorf("continue agent: %w", err)
	}

	if result.SessionID != "" {
		a.Workspace.UpdateMetadata(opts.TicketID, workspace.Metadata{"session_id": result.SessionID})
	}

	return nil
}

func (a *App) interactiveTicket(ctx context.Context, opts RunTicketOptions) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}

	// Try existing workspace first
	ws, err := a.Workspace.Get(opts.TicketID)
	if err == nil {
		// Workspace exists — resume with session ID
		sessionID := ws.Metadata["session_id"]
		return a.Runner.Interactive(ctx, ws.Path, sessionID, "")
	}

	// No workspace — fetch ticket, create workspace, enter interactive with prompt
	tk, err := a.Fetcher.Fetch(ctx, opts.TicketID)
	if err != nil {
		return fmt.Errorf("fetch ticket: %w", err)
	}

	branchName := buildBranchName(tk.ID, tk.Summary)
	ws, err = a.Workspace.Create(ctx, workspace.CreateOptions{
		ID:         tk.ID,
		ProjectID:  opts.Project,
		BranchName: branchName,
		Metadata:   workspace.Metadata{"ticket_id": tk.ID},
	})
	if err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}

	promptOpts := prompt.Options{AutoPR: opts.AutoPR}
	if repos, err := listRepoDirs(ws.Path); err == nil {
		promptOpts.Repos = repos
	}
	p := prompt.Build(tk, promptOpts)

	return a.Runner.Interactive(ctx, ws.Path, "", p)
}

func (a *App) ListWorkspaces() ([]*workspace.Workspace, error) {
	if a.Workspace == nil {
		return nil, fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	return a.Workspace.List()
}

func (a *App) CleanupWorkspace(id string) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	return a.Workspace.Cleanup(id)
}

func (a *App) SyncWorkspaces(ctx context.Context) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	return a.Workspace.Sync(ctx)
}

func listRepoDirs(wsPath string) ([]string, error) {
	entries, err := os.ReadDir(wsPath)
	if err != nil {
		return nil, err
	}
	var repos []string
	for _, e := range entries {
		if e.IsDir() {
			repos = append(repos, e.Name())
		}
	}
	return repos, nil
}

func buildBranchName(ticketID, summary string) string {
	// Lowercase, replace spaces with hyphens, strip non-alphanumeric
	slug := strings.ToLower(summary)
	slug = strings.ReplaceAll(slug, " ", "-")

	var clean []byte
	for _, c := range []byte(slug) {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			clean = append(clean, c)
		}
	}
	slug = string(clean)

	// Trim trailing hyphens and limit length
	slug = strings.Trim(slug, "-")
	if len(slug) > 40 {
		slug = slug[:40]
		slug = strings.TrimRight(slug, "-")
	}

	return ticketID + "-" + slug
}

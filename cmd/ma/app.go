package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/christopher/co"
	"github.com/christopher/co/agent"
	"github.com/christopher/co/config"
	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/exitcode"
	"github.com/christopher/co/prompt"
	"github.com/christopher/co/sandbox"
	"github.com/christopher/co/ticket"
	"github.com/christopher/co/workspace"
)

type App struct {
	Config         *config.Config
	Fetcher        ticket.Fetcher
	Runner         agent.Runner // nil in production (built per-run); set in tests
	Workspace      workspace.Manager
	Coord          *coordinator.Coordinator // for cwd workspace lookup
	ProjectName    string                   // set by resolveWorkspace
	ProjectRoot    string                   // set by resolveWorkspace
	ContainerImage string                   // from template or config, overridable by CLI flag
	Quiet          bool                     // suppress progress output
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
	SandboxImage  string
	OutputJSON    bool
	Headless      bool
}

// runner returns the test runner if set, otherwise builds a DockerRunner.
func (a *App) runner(workspacePath string, imageOverride string) agent.Runner {
	if a.Runner != nil {
		return a.Runner
	}

	image := imageOverride // 1. CLI --sandbox-image flag
	if image == "" {
		image = a.ContainerImage // 2. Template's ContainerImage
	}
	if image == "" {
		image = a.Config.Sandbox.Image // 3. Config sandbox.image
	}
	if image == "" {
		image = sandbox.DefaultImage // 4. Hardcoded default
	}

	return &agent.DockerRunner{
		Container: &sandbox.Container{
			Image:         image,
			WorkspacePath: workspacePath,
			ProjectRoot:   a.ProjectRoot,
			ExtraMounts:   a.Config.Sandbox.ExtraMounts,
			EnvVars:       a.Config.Sandbox.ExtraEnv,
		},
	}
}

// RunTicketWithResult is the core execution logic that returns a RunResult.
// RunTicket() wraps this with output printing.
func (a *App) RunTicketWithResult(ctx context.Context, opts RunTicketOptions) (*RunResult, error) {
	start := time.Now()

	// Fetch ticket from JIRA
	if !a.Quiet {
		fmt.Fprintf(os.Stderr, "Fetching ticket %s...\n", opts.TicketID)
	}
	tk, err := a.Fetcher.Fetch(ctx, opts.TicketID)
	if err != nil {
		return &RunResult{TicketID: opts.TicketID, Error: err.Error()},
			exitcode.Wrap(exitcode.TicketFetchError, fmt.Errorf("fetch ticket: %w", err))
	}

	// Create workspace
	if a.Workspace == nil {
		err := fmt.Errorf("no project found in current directory; run 'co init' first")
		return &RunResult{TicketID: opts.TicketID, Error: err.Error()},
			exitcode.Wrap(exitcode.WorkspaceError, err)
	}
	if !a.Quiet {
		fmt.Fprintf(os.Stderr, "Creating workspace...\n")
	}
	branchName := buildBranchName(tk.ID, tk.Summary)
	ws, err := a.Workspace.Create(ctx, workspace.CreateOptions{
		ID:         tk.ID,
		ProjectID:  opts.Project,
		BranchName: branchName,
		Metadata:   workspace.Metadata{"ticket_id": tk.ID},
	})
	if err != nil {
		return &RunResult{TicketID: opts.TicketID, Error: err.Error()},
			exitcode.Wrap(exitcode.WorkspaceError, fmt.Errorf("create workspace: %w", err))
	}

	// Build runner (construct Docker container with workspace path)
	runner := a.runner(ws.Path, opts.SandboxImage)

	// Ensure sandbox image is available
	if dr, ok := runner.(*agent.DockerRunner); ok {
		if !a.Quiet {
			fmt.Fprintf(os.Stderr, "Ensuring sandbox image %s...\n", dr.Container.Image)
		}
		slog.Info("ensuring sandbox image", "image", dr.Container.Image)
		if err := dr.Container.Ensure(ctx); err != nil {
			return &RunResult{TicketID: opts.TicketID, WorkspacePath: ws.Path, Error: err.Error()},
				exitcode.Wrap(exitcode.SandboxError, fmt.Errorf("ensure sandbox image: %w", err))
		}
	}

	// Build prompt with workspace context
	if !a.Quiet {
		fmt.Fprintf(os.Stderr, "Building prompt...\n")
	}
	promptOpts := prompt.Options{AutoPR: opts.AutoPR}
	if repos, err := listRepoDirs(ws.Path); err == nil {
		promptOpts.Repos = repos
	}

	// Load project-specific prompt config
	if dp := defaultProjectForTicket(opts.TicketID); dp != nil {
		promptOpts.ContribGuidelines = dp.ContribGuidelines
		promptOpts.PreCommitChecks = dp.PreCommitChecks
		promptOpts.DraftPR = dp.DraftPR
		promptOpts.MultiRepo = len(dp.Repos) > 1
		promptOpts.PRTemplate = loadPRTemplate(ws.Path, promptOpts.Repos, dp.PRTemplatePath)
	}

	// Always include JIRA link when auto-PR
	if opts.AutoPR && a.Config.JIRABaseURL != "" {
		promptOpts.TicketURL = fmt.Sprintf("%s/browse/%s", a.Config.JIRABaseURL, opts.TicketID)
	}

	p := prompt.Build(tk, promptOpts)

	// Run agent
	if !a.Quiet {
		fmt.Fprintf(os.Stderr, "Running agent in %s...\n", ws.Path)
	}
	slog.Info("running agent", "workspace", ws.Path, "ticket", opts.TicketID)
	result, err := runner.Run(ctx, agent.RunOptions{
		WorkDir: ws.Path,
		Prompt:  p,
		Quiet:   a.Quiet,
	})
	if err != nil {
		return &RunResult{
			TicketID:      opts.TicketID,
			WorkspacePath: ws.Path,
			BranchName:    branchName,
			Error:         err.Error(),
		}, exitcode.Wrap(exitcode.GeneralError, fmt.Errorf("run agent: %w", err))
	}

	// Build run result
	runResult := &RunResult{
		TicketID:      opts.TicketID,
		WorkspacePath: ws.Path,
		BranchName:    branchName,
		SessionID:     result.SessionID,
		PRURLs:        result.PRURLs,
		AgentOutput:   result.Output,
		Success:       result.Completed,
	}

	// Save session ID to workspace metadata
	if result.SessionID != "" {
		a.Workspace.UpdateMetadata(tk.ID, workspace.Metadata{"session_id": result.SessionID})
	}

	// Post-run actions
	a.postRunActions(ctx, opts, runResult)

	// Send completion notification if configured
	if a.Config.NotifyWebhook != "" {
		notifyCompletion(a.Config.NotifyWebhook, runResult, time.Since(start))
	}

	return runResult, nil
}

func (a *App) RunTicket(ctx context.Context, opts RunTicketOptions) error {
	// Validate ticket ID format (e.g. "MM-1234")
	if ticketPrefix(opts.TicketID) == "" {
		return fmt.Errorf("invalid ticket ID %q: expected format like PROJECT-12345", opts.TicketID)
	}

	// Continue an existing session
	if opts.Continue {
		return a.continueTicket(ctx, opts)
	}

	// Interactive mode on existing workspace
	if opts.Interactive {
		return a.interactiveTicket(ctx, opts)
	}

	// Dry run — just fetch and build prompt, don't create workspace or run agent
	if opts.DryRun {
		tk, err := a.Fetcher.Fetch(ctx, opts.TicketID)
		if err != nil {
			return exitcode.Wrap(exitcode.TicketFetchError, fmt.Errorf("fetch ticket: %w", err))
		}
		p := prompt.Build(tk, prompt.Options{AutoPR: opts.AutoPR})
		if opts.OutputJSON {
			out := struct {
				Ticket  string `json:"ticket"`
				Summary string `json:"summary"`
				Prompt  string `json:"prompt"`
			}{
				Ticket:  tk.ID,
				Summary: tk.Summary,
				Prompt:  p,
			}
			data, _ := json.MarshalIndent(out, "", "  ")
			fmt.Fprintln(os.Stdout, string(data))
		} else {
			fmt.Fprintf(os.Stdout, "Ticket: %s\nSummary: %s\n\n%s", tk.ID, tk.Summary, p)
		}
		return nil
	}

	result, err := a.RunTicketWithResult(ctx, opts)

	// In headless mode, always output JSON even on error
	if opts.Headless && result != nil {
		if err != nil {
			result.Error = err.Error()
		}
		fmt.Fprintln(os.Stdout, result.JSON())
		return err
	}

	if err != nil {
		return err
	}

	// Output
	if opts.OutputJSON {
		fmt.Fprintln(os.Stdout, result.JSON())
	} else {
		if result.AgentOutput != "" {
			fmt.Fprintln(os.Stdout, result.AgentOutput)
		}
		fmt.Fprintln(os.Stderr, "\n"+result.Summary())
	}

	return nil
}

func (a *App) postRunActions(ctx context.Context, opts RunTicketOptions, result *RunResult) {
	// 1. Post PR URLs as JIRA comment
	if len(result.PRURLs) > 0 && a.Fetcher != nil {
		comment := formatJIRAComment(result)
		if err := a.Fetcher.PostComment(ctx, opts.TicketID, comment); err != nil {
			slog.Warn("failed to post JIRA comment", "error", err)
		} else {
			result.JIRACommented = true
		}
	}

	// 2. Store PR URLs in workspace metadata
	if len(result.PRURLs) > 0 && a.Workspace != nil {
		a.Workspace.UpdateMetadata(opts.TicketID, workspace.Metadata{
			"pr_urls": strings.Join(result.PRURLs, ","),
		})
	}

	// 3. Transition JIRA ticket (if configured and PR was created)
	dp := defaultProjectForTicket(opts.TicketID)
	if dp != nil && dp.PostRunTransition != "" && len(result.PRURLs) > 0 && a.Fetcher != nil {
		if err := a.Fetcher.TransitionTicket(ctx, opts.TicketID, dp.PostRunTransition); err != nil {
			slog.Warn("failed to transition JIRA ticket", "error", err)
		}
	}
}

func formatJIRAComment(result *RunResult) string {
	var b strings.Builder
	b.WriteString("Agent completed work on this ticket.\n\n")
	if len(result.PRURLs) > 0 {
		b.WriteString("Pull requests created:\n")
		for _, url := range result.PRURLs {
			fmt.Fprintf(&b, "- %s\n", url)
		}
	}
	return b.String()
}

// defaultProjectForTicket returns the ProjectTemplate matching the ticket prefix, or nil.
func defaultProjectForTicket(ticketID string) *config.ProjectTemplate {
	prefix := ticketPrefix(ticketID)
	if prefix == "" {
		return nil
	}
	return config.DefaultProjectForPrefix(prefix)
}

// loadPRTemplate reads the PR template from the first repo that has it.
func loadPRTemplate(wsPath string, repos []string, tmplRelPath string) string {
	if tmplRelPath == "" {
		return ""
	}
	for _, repo := range repos {
		path := filepath.Join(wsPath, repo, tmplRelPath)
		data, err := os.ReadFile(path)
		if err == nil {
			return string(data)
		}
	}
	return ""
}

func (a *App) continueTicket(ctx context.Context, opts RunTicketOptions) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	ws, err := a.Workspace.Get(opts.TicketID)
	if err != nil {
		return fmt.Errorf("get workspace: %w", err)
	}

	runner := a.runner(ws.Path, opts.SandboxImage)
	sessionID := ws.Metadata["session_id"]

	result, err := runner.Continue(ctx, sessionID, opts.ContinueInput)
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
		if _, statErr := os.Stat(ws.Path); os.IsNotExist(statErr) {
			return fmt.Errorf("workspace %q not found; run the ticket first", opts.TicketID)
		}
		// Workspace exists — resume with session ID
		runner := a.runner(ws.Path, opts.SandboxImage)
		sessionID := ws.Metadata["session_id"]
		return runner.Interactive(ctx, ws.Path, sessionID, "")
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

	runner := a.runner(ws.Path, opts.SandboxImage)

	promptOpts := prompt.Options{AutoPR: opts.AutoPR}
	if repos, err := listRepoDirs(ws.Path); err == nil {
		promptOpts.Repos = repos
	}
	p := prompt.Build(tk, promptOpts)

	return runner.Interactive(ctx, ws.Path, "", p)
}

func (a *App) ListWorkspaces() ([]*co.Workspace, error) {
	if a.Workspace == nil {
		return nil, fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	return a.Workspace.List()
}

func (a *App) CleanupWorkspace(ctx context.Context, id string) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	if _, err := a.Workspace.Get(id); err != nil {
		return fmt.Errorf("workspace %q not found; run the ticket first", id)
	}
	return a.Workspace.Cleanup(ctx, id)
}

func (a *App) SyncWorkspaces(ctx context.Context) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found in current directory; run 'co init' first")
	}
	return a.Workspace.Sync(ctx)
}

const reviewPrompt = `You are in review mode. The agent previously worked on this ticket.
Review the changes that have been made:
1. Run git diff to see what changed
2. Summarize the changes
3. Identify any issues or concerns
4. Suggest improvements if needed

Wait for the developer's questions and feedback.`

func (a *App) ShowProjectOverview(ctx context.Context) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found; run 'ma init' first or specify a ticket ID")
	}

	fmt.Printf("Project: %s\n", a.ProjectName)
	if a.ProjectRoot != "" {
		fmt.Printf("Root:    %s\n", a.ProjectRoot)
	}
	fmt.Println()

	workspaces, err := a.Workspace.List()
	if err != nil {
		return err
	}

	if len(workspaces) == 0 {
		fmt.Println("No workspaces")
		return nil
	}

	fmt.Printf("Workspaces (%d):\n", len(workspaces))
	for _, ws := range workspaces {
		fmt.Printf("\n  %s\n", ws.Name)
		fmt.Printf("    Path:   %s\n", ws.Path)
		fmt.Printf("    Branch: %s\n", workspace.ExtractBranchName(ws))
		if sid := ws.Metadata["session_id"]; sid != "" {
			fmt.Printf("    Session: %s\n", sid)
		}
		if prURLs := ws.Metadata["pr_urls"]; prURLs != "" {
			for _, url := range strings.Split(prURLs, ",") {
				fmt.Printf("    PR:     %s\n", url)
			}
		}
	}

	return nil
}

func (a *App) ShowStatus(ctx context.Context, ticketID string) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found; run 'ma init' first")
	}

	ws, err := a.Workspace.Get(ticketID)
	if err != nil {
		return fmt.Errorf("workspace %q not found; run the ticket first", ticketID)
	}

	fmt.Printf("Ticket:    %s\n", ticketID)
	fmt.Printf("Workspace: %s\n", ws.Path)
	fmt.Printf("Branch:    %s\n", workspace.ExtractBranchName(ws))

	if sid := ws.Metadata["session_id"]; sid != "" {
		fmt.Printf("Session:   %s\n", sid)
	} else {
		fmt.Printf("Session:   (none)\n")
	}

	if prURLs := ws.Metadata["pr_urls"]; prURLs != "" {
		for _, url := range strings.Split(prURLs, ",") {
			fmt.Printf("PR:        %s\n", url)
			if status := queryPRStatus(ctx, url); status != "" {
				fmt.Printf("PR Status: %s\n", status)
			}
		}
	} else {
		fmt.Printf("PR:        (none)\n")
	}

	if diffStat := gitDiffStat(ctx, ws.Path); diffStat != "" {
		fmt.Printf("\nChanges:\n%s\n", diffStat)
	}

	return nil
}

func (a *App) ShowDiff(ctx context.Context, ticketID string, statOnly bool) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found; run 'ma init' first")
	}

	ws, err := a.Workspace.Get(ticketID)
	if err != nil {
		return fmt.Errorf("workspace %q not found; run the ticket first", ticketID)
	}

	if _, err := os.Stat(ws.Path); os.IsNotExist(err) {
		return fmt.Errorf("workspace %q not found; run the ticket first", ticketID)
	}

	repos, _ := listRepoDirs(ws.Path)

	if len(repos) == 0 {
		return runGitDiff(ctx, ws.Path, statOnly)
	}

	for _, repo := range repos {
		repoPath := filepath.Join(ws.Path, repo)
		if !isGitDir(repoPath) {
			continue
		}
		fmt.Fprintf(os.Stdout, "=== %s ===\n", repo)
		if err := runGitDiff(ctx, repoPath, statOnly); err != nil {
			fmt.Fprintf(os.Stderr, "warning: diff failed for %s: %v\n", repo, err)
		}
		fmt.Println()
	}

	return nil
}

func (a *App) ReviewTicket(ctx context.Context, ticketID string) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found; run 'ma init' first")
	}

	ws, err := a.Workspace.Get(ticketID)
	if err != nil {
		return fmt.Errorf("workspace %q not found; run the ticket first", ticketID)
	}

	if _, err := os.Stat(ws.Path); os.IsNotExist(err) {
		return fmt.Errorf("workspace %q not found; run the ticket first", ticketID)
	}

	runner := a.runner(ws.Path, "")
	sessionID := ws.Metadata["session_id"]

	if sessionID != "" {
		return runner.Interactive(ctx, ws.Path, sessionID, "")
	}

	return runner.Interactive(ctx, ws.Path, "", reviewPrompt)
}

func (a *App) RetryTicket(ctx context.Context, ticketID string, imageOverride string) error {
	if a.Workspace == nil {
		return fmt.Errorf("no project found; run 'ma init' first")
	}

	ws, err := a.Workspace.Get(ticketID)
	if err != nil {
		return fmt.Errorf("workspace %q not found; run the ticket first", ticketID)
	}

	tk, err := a.Fetcher.Fetch(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("fetch ticket: %w", err)
	}

	runner := a.runner(ws.Path, imageOverride)

	if dr, ok := runner.(*agent.DockerRunner); ok {
		if err := dr.Container.Ensure(ctx); err != nil {
			return fmt.Errorf("ensure sandbox image: %w", err)
		}
	}

	promptOpts := prompt.Options{AutoPR: true}
	if repos, err := listRepoDirs(ws.Path); err == nil {
		promptOpts.Repos = repos
	}
	p := prompt.Build(tk, promptOpts)

	if !a.Quiet {
		fmt.Fprintf(os.Stderr, "Retrying agent in %s...\n", ws.Path)
	}
	result, err := runner.Run(ctx, agent.RunOptions{
		WorkDir: ws.Path,
		Prompt:  p,
		Quiet:   a.Quiet,
	})
	if err != nil {
		return fmt.Errorf("run agent: %w", err)
	}

	if result.Output != "" {
		fmt.Fprintln(os.Stdout, result.Output)
	}

	if result.SessionID != "" {
		a.Workspace.UpdateMetadata(ticketID, workspace.Metadata{"session_id": result.SessionID})
	}

	return nil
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

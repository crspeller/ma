package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/christopher/co/agent"
	"github.com/christopher/co/config"
	"github.com/christopher/co/ticket"
	"github.com/christopher/co/workspace"
)

// mockFetcher implements ticket.Fetcher for testing.
type mockFetcher struct {
	tickets        map[string]*ticket.Ticket
	fetchErr       error
	commentErr     error
	transitionErr  error
	postedComments []struct {
		ticketID string
		comment  string
	}
	transitionCalls []struct {
		ticketID       string
		transitionName string
	}
}

func newMockFetcher() *mockFetcher {
	return &mockFetcher{
		tickets: make(map[string]*ticket.Ticket),
	}
}

func (m *mockFetcher) Fetch(ctx context.Context, ticketID string) (*ticket.Ticket, error) {
	if m.fetchErr != nil {
		return nil, m.fetchErr
	}
	t, ok := m.tickets[ticketID]
	if !ok {
		return nil, errors.New("ticket not found")
	}
	return t, nil
}

func (m *mockFetcher) PostComment(ctx context.Context, ticketID string, comment string) error {
	if m.commentErr != nil {
		return m.commentErr
	}
	m.postedComments = append(m.postedComments, struct {
		ticketID string
		comment  string
	}{ticketID, comment})
	return nil
}

func (m *mockFetcher) TransitionTicket(ctx context.Context, ticketID string, transitionName string) error {
	m.transitionCalls = append(m.transitionCalls, struct {
		ticketID       string
		transitionName string
	}{ticketID, transitionName})
	return m.transitionErr
}

// mockRunner implements agent.Runner for testing.
// Thread-safe for concurrent batch tests.
type mockRunner struct {
	mu             sync.Mutex
	runResult      *agent.Result
	runErr         error
	continueResult *agent.Result
	continueErr    error

	runCalls      []agent.RunOptions
	continueCalls []struct {
		sessionID string
		prompt    string
	}
	interactiveCalls []struct {
		workDir       string
		sessionID     string
		initialPrompt string
	}
}

func newMockRunner() *mockRunner {
	return &mockRunner{
		runResult: &agent.Result{
			Completed: true,
			Output:    "Implementation complete",
			SessionID: "sess-123",
		},
	}
}

func (m *mockRunner) Run(ctx context.Context, opts agent.RunOptions) (*agent.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runCalls = append(m.runCalls, opts)
	if m.runErr != nil {
		return nil, m.runErr
	}
	return m.runResult, nil
}

func (m *mockRunner) Continue(ctx context.Context, sessionID string, prompt string) (*agent.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.continueCalls = append(m.continueCalls, struct {
		sessionID string
		prompt    string
	}{sessionID, prompt})
	if m.continueErr != nil {
		return nil, m.continueErr
	}
	if m.continueResult != nil {
		return m.continueResult, nil
	}
	return m.runResult, nil
}

func (m *mockRunner) Interactive(ctx context.Context, workDir string, sessionID string, initialPrompt string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.interactiveCalls = append(m.interactiveCalls, struct {
		workDir       string
		sessionID     string
		initialPrompt string
	}{workDir, sessionID, initialPrompt})
	return nil
}

// mockWorkspaceManager implements workspace.Manager for testing.
// Thread-safe for concurrent batch tests.
type mockWorkspaceManager struct {
	mu          sync.Mutex
	workspaces  map[string]*workspace.Workspace
	createErr   error
	cleanupErr  error
	syncErr     error
	createCalls []workspace.CreateOptions
	syncCalls   int
}

func newMockWorkspaceManager() *mockWorkspaceManager {
	return &mockWorkspaceManager{
		workspaces: make(map[string]*workspace.Workspace),
	}
}

func (m *mockWorkspaceManager) Create(ctx context.Context, opts workspace.CreateOptions) (*workspace.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.createCalls = append(m.createCalls, opts)
	if m.createErr != nil {
		return nil, m.createErr
	}
	ws := &workspace.Workspace{
		ID:         opts.ID,
		Path:       "/tmp/workspaces/" + opts.ID,
		BranchName: opts.BranchName,
		Metadata:   opts.Metadata,
	}
	m.workspaces[opts.ID] = ws
	return ws, nil
}

func (m *mockWorkspaceManager) Get(id string) (*workspace.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ws, ok := m.workspaces[id]
	if !ok {
		return nil, errors.New("workspace not found")
	}
	return ws, nil
}

func (m *mockWorkspaceManager) List() ([]*workspace.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]*workspace.Workspace, 0, len(m.workspaces))
	for _, ws := range m.workspaces {
		result = append(result, ws)
	}
	return result, nil
}

func (m *mockWorkspaceManager) Cleanup(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cleanupErr != nil {
		return m.cleanupErr
	}
	if _, ok := m.workspaces[id]; !ok {
		return errors.New("workspace not found")
	}
	delete(m.workspaces, id)
	return nil
}

func (m *mockWorkspaceManager) UpdateMetadata(id string, metadata workspace.Metadata) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ws, ok := m.workspaces[id]
	if !ok {
		return errors.New("workspace not found")
	}
	if ws.Metadata == nil {
		ws.Metadata = make(workspace.Metadata)
	}
	for k, v := range metadata {
		ws.Metadata[k] = v
	}
	return nil
}

func (m *mockWorkspaceManager) Sync(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.syncCalls++
	if m.syncErr != nil {
		return m.syncErr
	}
	return nil
}

// --- Tests for the main workflow ---

func TestRunTicket_FullFlow(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-12345"] = &ticket.Ticket{
		ID:          "MM-12345",
		Summary:     "Fix login bug",
		Description: "Users cannot log in with SSO",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	cfg := &config.Config{
		JIRAEmail:    "dev@example.com",
		JIRAAPIToken: "token",
		Agent:        "claude-code",
	}

	app := &App{
		Config:    cfg,
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-12345",
		Project:  "default",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// Verify workspace was created
	if len(wsMgr.createCalls) != 1 {
		t.Fatalf("expected 1 workspace create call, got %d", len(wsMgr.createCalls))
	}
	createOpts := wsMgr.createCalls[0]
	if createOpts.ID != "MM-12345" {
		t.Errorf("expected workspace ID 'MM-12345', got %q", createOpts.ID)
	}
	if createOpts.ProjectID != "default" {
		t.Errorf("expected project ID 'default', got %q", createOpts.ProjectID)
	}

	// Verify agent was run
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 agent run call, got %d", len(runner.runCalls))
	}
	runOpts := runner.runCalls[0]
	if !strings.Contains(runOpts.Prompt, "MM-12345") {
		t.Errorf("expected prompt to contain ticket ID, got %q", runOpts.Prompt)
	}
	if !strings.Contains(runOpts.Prompt, "Fix login bug") {
		t.Errorf("expected prompt to contain summary, got %q", runOpts.Prompt)
	}
}

func TestRunTicket_WithAutoPR(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-100"] = &ticket.Ticket{
		ID:      "MM-100",
		Summary: "Add feature",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-100",
		Project:  "default",
		AutoPR:   true,
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// Prompt should include PR creation instructions
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	prompt := runner.runCalls[0].Prompt
	if !strings.Contains(prompt, "gh pr create") {
		t.Errorf("expected auto-PR instructions in prompt, got %q", prompt)
	}
}

func TestRunTicket_WithoutAutoPR(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-200"] = &ticket.Ticket{
		ID:      "MM-200",
		Summary: "Bug fix",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-200",
		Project:  "default",
		AutoPR:   false,
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	prompt := runner.runCalls[0].Prompt
	if strings.Contains(prompt, "gh pr create") {
		t.Errorf("expected no PR instructions without auto-PR, got %q", prompt)
	}
	if !strings.Contains(prompt, "NOT") {
		t.Errorf("expected explicit 'NOT create a PR' in prompt, got %q", prompt)
	}
}

func TestRunTicket_TicketFetchError(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.fetchErr = errors.New("JIRA connection failed")

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-999",
		Project:  "default",
	})
	if err == nil {
		t.Fatal("expected error when ticket fetch fails")
	}

	// Agent should NOT have been called
	if len(runner.runCalls) != 0 {
		t.Error("agent should not be called when ticket fetch fails")
	}
}

func TestRunTicket_WorkspaceCreateError(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-300"] = &ticket.Ticket{
		ID:      "MM-300",
		Summary: "Some task",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()
	wsMgr.createErr = errors.New("disk full")

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-300",
		Project:  "default",
	})
	if err == nil {
		t.Fatal("expected error when workspace creation fails")
	}

	// Agent should NOT have been called
	if len(runner.runCalls) != 0 {
		t.Error("agent should not be called when workspace creation fails")
	}
}

func TestRunTicket_AgentError(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-400"] = &ticket.Ticket{
		ID:      "MM-400",
		Summary: "Failing task",
	}

	runner := newMockRunner()
	runner.runErr = errors.New("agent crashed")
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-400",
		Project:  "default",
	})
	if err == nil {
		t.Fatal("expected error when agent fails")
	}

	// Workspace should still have been created (agent ran after workspace)
	if len(wsMgr.createCalls) != 1 {
		t.Error("workspace should have been created before agent ran")
	}
}

func TestRunTicket_Continue(t *testing.T) {
	fetcher := newMockFetcher()
	runner := newMockRunner()
	runner.continueResult = &agent.Result{
		Completed: true,
		Output:    "Continued successfully",
		SessionID: "sess-456",
	}
	wsMgr := newMockWorkspaceManager()

	// Pre-create workspace to simulate existing session
	wsMgr.workspaces["MM-500"] = &workspace.Workspace{
		ID:         "MM-500",
		Path:       "/tmp/workspaces/MM-500",
		BranchName: "MM-500-branch",
		Metadata:   workspace.Metadata{"session_id": "sess-original"},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID:      "MM-500",
		Continue:      true,
		ContinueInput: "Use OAuth2 instead of SAML",
	})
	if err != nil {
		t.Fatalf("RunTicket continue failed: %v", err)
	}

	// Should use Continue, not Run
	if len(runner.continueCalls) != 1 {
		t.Fatalf("expected 1 continue call, got %d", len(runner.continueCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls when continuing")
	}

	continueCall := runner.continueCalls[0]
	if continueCall.sessionID != "sess-original" {
		t.Errorf("expected session ID 'sess-original', got %q", continueCall.sessionID)
	}
	if !strings.Contains(continueCall.prompt, "Use OAuth2 instead of SAML") {
		t.Errorf("expected continue prompt to contain user input, got %q", continueCall.prompt)
	}

	// Should NOT have created a new workspace
	if len(wsMgr.createCalls) != 0 {
		t.Error("should not create workspace when continuing")
	}
}

func TestRunTicket_Continue_NoExistingWorkspace(t *testing.T) {
	fetcher := newMockFetcher()
	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-600",
		Continue: true,
	})
	if err == nil {
		t.Fatal("expected error when continuing without existing workspace")
	}
}

func TestRunTicket_DryRun(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-700"] = &ticket.Ticket{
		ID:          "MM-700",
		Summary:     "Dry run task",
		Description: "Test dry run mode",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-700",
		Project:  "default",
		DryRun:   true,
	})
	if err != nil {
		t.Fatalf("RunTicket dry-run failed: %v", err)
	}

	// Agent should NOT have been called in dry run
	if len(runner.runCalls) != 0 {
		t.Error("agent should not be called in dry-run mode")
	}

	// Workspace should NOT have been created in dry run
	if len(wsMgr.createCalls) != 0 {
		t.Error("workspace should not be created in dry-run mode")
	}
}

func TestRunTicket_AgentWorkDir(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-800"] = &ticket.Ticket{
		ID:      "MM-800",
		Summary: "Workdir test",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-800",
		Project:  "default",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// Agent should be run in the workspace directory
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	if runner.runCalls[0].WorkDir == "" {
		t.Error("expected agent WorkDir to be set")
	}
	if !strings.Contains(runner.runCalls[0].WorkDir, "MM-800") {
		t.Errorf("expected WorkDir to reference workspace, got %q", runner.runCalls[0].WorkDir)
	}
}

func TestRunTicket_MetadataStored(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-900"] = &ticket.Ticket{
		ID:      "MM-900",
		Summary: "Metadata test",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-900",
		Project:  "default",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// Verify metadata includes ticket_id
	if len(wsMgr.createCalls) != 1 {
		t.Fatalf("expected 1 create call, got %d", len(wsMgr.createCalls))
	}
	md := wsMgr.createCalls[0].Metadata
	if md == nil {
		t.Fatal("expected metadata to be set")
	}
	if md["ticket_id"] != "MM-900" {
		t.Errorf("expected metadata ticket_id 'MM-900', got %q", md["ticket_id"])
	}
}

func TestRunTicket_SessionIDSaved(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-1000"] = &ticket.Ticket{
		ID:      "MM-1000",
		Summary: "Session test",
	}

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Done",
		SessionID: "sess-new-abc",
	}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-1000",
		Project:  "default",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// Session ID should be saved to workspace metadata for future --continue
	ws, err := wsMgr.Get("MM-1000")
	if err != nil {
		t.Fatalf("Get workspace failed: %v", err)
	}
	if ws.Metadata["session_id"] != "sess-new-abc" {
		t.Errorf("expected session_id 'sess-new-abc' in metadata, got %q", ws.Metadata["session_id"])
	}
}

func TestRunTicket_Interactive(t *testing.T) {
	wsDir := filepath.Join(t.TempDir(), "MM-1200")
	os.MkdirAll(wsDir, 0755)
	fetcher := newMockFetcher()
	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	// Pre-create workspace to simulate existing session
	wsMgr.workspaces["MM-1200"] = &workspace.Workspace{
		ID:         "MM-1200",
		Path:       wsDir,
		BranchName: "MM-1200-branch",
		Metadata:   workspace.Metadata{"session_id": "sess-interactive"},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID:    "MM-1200",
		Interactive: true,
	})
	if err != nil {
		t.Fatalf("RunTicket interactive failed: %v", err)
	}

	// Should call Interactive, not Run or Continue
	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls in interactive mode")
	}
	if len(runner.continueCalls) != 0 {
		t.Error("expected no Continue calls in interactive mode")
	}

	interactiveCall := runner.interactiveCalls[0]
	if !strings.Contains(interactiveCall.workDir, "MM-1200") {
		t.Errorf("expected workDir to reference workspace, got %q", interactiveCall.workDir)
	}
	if interactiveCall.sessionID != "sess-interactive" {
		t.Errorf("expected session ID 'sess-interactive', got %q", interactiveCall.sessionID)
	}
	if interactiveCall.initialPrompt != "" {
		t.Errorf("expected empty initial prompt for resume, got %q", interactiveCall.initialPrompt)
	}

	// Should NOT have created a new workspace
	if len(wsMgr.createCalls) != 0 {
		t.Error("should not create workspace in interactive mode")
	}
}

func TestRunTicket_InteractiveCreatesWorkspace(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-1300"] = &ticket.Ticket{
		ID:          "MM-1300",
		Summary:     "New interactive task",
		Description: "Test interactive workspace creation",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID:    "MM-1300",
		Interactive: true,
	})
	if err != nil {
		t.Fatalf("RunTicket interactive with creation failed: %v", err)
	}

	// Should have created a workspace
	if len(wsMgr.createCalls) != 1 {
		t.Fatalf("expected 1 workspace create call, got %d", len(wsMgr.createCalls))
	}
	if wsMgr.createCalls[0].ID != "MM-1300" {
		t.Errorf("expected workspace ID 'MM-1300', got %q", wsMgr.createCalls[0].ID)
	}

	// Should call Interactive with the prompt, not Run
	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls in interactive mode")
	}

	interactiveCall := runner.interactiveCalls[0]
	if interactiveCall.sessionID != "" {
		t.Errorf("expected empty session ID for new workspace, got %q", interactiveCall.sessionID)
	}
	if !strings.Contains(interactiveCall.initialPrompt, "MM-1300") {
		t.Errorf("expected initial prompt to contain ticket ID, got %q", interactiveCall.initialPrompt)
	}
}

func TestRunTicket_BranchNameFromTicket(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-1100"] = &ticket.Ticket{
		ID:      "MM-1100",
		Summary: "Add user validation",
	}

	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "MM-1100",
		Project:  "default",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// Branch name should incorporate the ticket ID
	if len(wsMgr.createCalls) != 1 {
		t.Fatalf("expected 1 create call, got %d", len(wsMgr.createCalls))
	}
	branchName := wsMgr.createCalls[0].BranchName
	if !strings.Contains(branchName, "MM-1100") {
		t.Errorf("expected branch name to contain ticket ID, got %q", branchName)
	}
}

// --- Phase 3 tests ---

func TestRunTicket_PostsJIRAComment(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["PROJ-100"] = &ticket.Ticket{
		ID:      "PROJ-100",
		Summary: "Add feature",
	}

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Done! Created https://github.com/mattermost/mattermost/pull/999",
		SessionID: "sess-1",
		PRURLs:    []string{"https://github.com/mattermost/mattermost/pull/999"},
	}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code", JIRABaseURL: "https://mattermost.atlassian.net"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "PROJ-100",
		AutoPR:   true,
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// JIRA comment should have been posted
	if len(fetcher.postedComments) != 1 {
		t.Fatalf("expected 1 JIRA comment, got %d", len(fetcher.postedComments))
	}
	if !strings.Contains(fetcher.postedComments[0].comment, "github.com/mattermost/mattermost/pull/999") {
		t.Errorf("expected PR URL in JIRA comment, got %q", fetcher.postedComments[0].comment)
	}
}

func TestRunTicket_NoPRURLs_NoJIRAComment(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["PROJ-200"] = &ticket.Ticket{
		ID:      "PROJ-200",
		Summary: "No PR task",
	}

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Done, no PR created",
		SessionID: "sess-2",
	}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "PROJ-200",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	// No JIRA comment should have been posted (no PR URLs)
	if len(fetcher.postedComments) != 0 {
		t.Errorf("expected no JIRA comments when no PR URLs, got %d", len(fetcher.postedComments))
	}
}

func TestRunTicket_PRURLsStoredInMetadata(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["PROJ-300"] = &ticket.Ticket{
		ID:      "PROJ-300",
		Summary: "PR metadata test",
	}

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Created PR",
		SessionID: "sess-3",
		PRURLs:    []string{"https://github.com/org/repo/pull/1", "https://github.com/org/repo2/pull/2"},
	}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "PROJ-300",
	})
	if err != nil {
		t.Fatalf("RunTicket failed: %v", err)
	}

	ws, err := wsMgr.Get("PROJ-300")
	if err != nil {
		t.Fatalf("Get workspace failed: %v", err)
	}
	if !strings.Contains(ws.Metadata["pr_urls"], "pull/1") {
		t.Errorf("expected PR URLs in metadata, got %q", ws.Metadata["pr_urls"])
	}
	if !strings.Contains(ws.Metadata["pr_urls"], "pull/2") {
		t.Errorf("expected both PR URLs in metadata, got %q", ws.Metadata["pr_urls"])
	}
}

func TestRunTicket_JIRACommentError_NoFail(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["PROJ-400"] = &ticket.Ticket{
		ID:      "PROJ-400",
		Summary: "Comment error test",
	}
	fetcher.commentErr = errors.New("JIRA API error")

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Done",
		SessionID: "sess-4",
		PRURLs:    []string{"https://github.com/org/repo/pull/1"},
	}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	// Should not fail even when JIRA comment fails
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID: "PROJ-400",
	})
	if err != nil {
		t.Fatalf("RunTicket should not fail on JIRA comment error: %v", err)
	}
}

func TestFormatJIRAComment(t *testing.T) {
	result := &RunResult{
		TicketID: "MM-100",
		PRURLs:   []string{"https://github.com/org/repo/pull/1", "https://github.com/org/repo2/pull/2"},
	}
	comment := formatJIRAComment(result)
	if !strings.Contains(comment, "Agent completed work") {
		t.Errorf("expected agent completion message, got %q", comment)
	}
	if !strings.Contains(comment, "pull/1") {
		t.Errorf("expected first PR URL, got %q", comment)
	}
	if !strings.Contains(comment, "pull/2") {
		t.Errorf("expected second PR URL, got %q", comment)
	}
}

// --- Phase 6 App method tests ---

func TestShowStatus_ExistingWorkspace(t *testing.T) {
	fetcher := newMockFetcher()
	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:         "MM-100",
		Path:       "/tmp/ws/MM-100",
		BranchName: "MM-100-fix",
		Metadata: workspace.Metadata{
			"session_id": "sess-1",
			"pr_urls":    "https://github.com/org/repo/pull/42",
		},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	err := app.ShowStatus(context.Background(), "MM-100")
	if err != nil {
		t.Fatalf("ShowStatus failed: %v", err)
	}
}

func TestShowStatus_NoWorkspace(t *testing.T) {
	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Workspace: newMockWorkspaceManager(),
	}

	err := app.ShowStatus(context.Background(), "MM-999")
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got %q", err.Error())
	}
}

func TestShowStatus_NoWorkspaceManager(t *testing.T) {
	app := &App{Config: &config.Config{Agent: "claude-code"}}

	err := app.ShowStatus(context.Background(), "MM-100")
	if err == nil {
		t.Fatal("expected error when no workspace manager")
	}
}

func TestShowDiff_NoWorkspace(t *testing.T) {
	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Workspace: newMockWorkspaceManager(),
	}

	err := app.ShowDiff(context.Background(), "MM-999", false)
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
}

func TestShowDiff_NoWorkspaceManager(t *testing.T) {
	app := &App{Config: &config.Config{Agent: "claude-code"}}

	err := app.ShowDiff(context.Background(), "MM-100", false)
	if err == nil {
		t.Fatal("expected error when no workspace manager")
	}
}

func TestReviewTicket_ExistingSession(t *testing.T) {
	wsDir := t.TempDir()
	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     wsDir,
		Metadata: workspace.Metadata{"session_id": "sess-review"},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Runner:    runner,
		Workspace: wsMgr,
	}

	err := app.ReviewTicket(context.Background(), "MM-100")
	if err != nil {
		t.Fatalf("ReviewTicket failed: %v", err)
	}

	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if runner.interactiveCalls[0].sessionID != "sess-review" {
		t.Errorf("expected session ID 'sess-review', got %q", runner.interactiveCalls[0].sessionID)
	}
	// When resuming, initial prompt should be empty
	if runner.interactiveCalls[0].initialPrompt != "" {
		t.Errorf("expected empty initial prompt for resume, got %q", runner.interactiveCalls[0].initialPrompt)
	}
}

func TestReviewTicket_NoSession(t *testing.T) {
	wsDir := t.TempDir()
	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     wsDir,
		Metadata: workspace.Metadata{},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Runner:    runner,
		Workspace: wsMgr,
	}

	err := app.ReviewTicket(context.Background(), "MM-100")
	if err != nil {
		t.Fatalf("ReviewTicket failed: %v", err)
	}

	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if !strings.Contains(runner.interactiveCalls[0].initialPrompt, "review mode") {
		t.Errorf("expected review prompt, got %q", runner.interactiveCalls[0].initialPrompt)
	}
}

func TestReviewTicket_NoWorkspace(t *testing.T) {
	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Workspace: newMockWorkspaceManager(),
	}

	err := app.ReviewTicket(context.Background(), "MM-999")
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
}

func TestRetryTicket_FullFlow(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["MM-100"] = &ticket.Ticket{
		ID:          "MM-100",
		Summary:     "Retry test",
		Description: "Test retry flow",
	}

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Retried successfully",
		SessionID: "sess-retry",
	}
	wsMgr := newMockWorkspaceManager()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     "/tmp/ws/MM-100",
		Metadata: workspace.Metadata{},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	err := app.RetryTicket(context.Background(), "MM-100", "")
	if err != nil {
		t.Fatalf("RetryTicket failed: %v", err)
	}

	// Should call Run (fresh session)
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}

	// Should save session ID
	ws, _ := wsMgr.Get("MM-100")
	if ws.Metadata["session_id"] != "sess-retry" {
		t.Errorf("expected session_id 'sess-retry', got %q", ws.Metadata["session_id"])
	}

	// Prompt should include auto-PR
	if !strings.Contains(runner.runCalls[0].Prompt, "gh pr create") {
		t.Error("expected retry prompt to include auto-PR instructions")
	}
}

func TestRetryTicket_NoWorkspace(t *testing.T) {
	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Workspace: newMockWorkspaceManager(),
	}

	err := app.RetryTicket(context.Background(), "MM-999", "")
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
}

func TestRetryTicket_TicketFetchError(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.fetchErr = errors.New("JIRA down")

	wsMgr := newMockWorkspaceManager()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     "/tmp/ws/MM-100",
		Metadata: workspace.Metadata{},
	}

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Workspace: wsMgr,
	}

	err := app.RetryTicket(context.Background(), "MM-100", "")
	if err == nil {
		t.Fatal("expected error when ticket fetch fails")
	}
}

func TestRunTicket_OutputJSON(t *testing.T) {
	fetcher := newMockFetcher()
	fetcher.tickets["PROJ-500"] = &ticket.Ticket{
		ID:      "PROJ-500",
		Summary: "JSON output test",
	}

	runner := newMockRunner()
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Done",
		SessionID: "sess-5",
		PRURLs:    []string{"https://github.com/org/repo/pull/1"},
	}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	ctx := context.Background()
	// OutputJSON doesn't affect the return value, just output format
	err := app.RunTicket(ctx, RunTicketOptions{
		TicketID:   "PROJ-500",
		OutputJSON: true,
	})
	if err != nil {
		t.Fatalf("RunTicket with JSON output failed: %v", err)
	}

	// Verify the run completed successfully
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
}

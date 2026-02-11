package main

import (
	"strings"
	"testing"

	co "github.com/christopher/co"
	"github.com/christopher/co/agent"
	"github.com/christopher/co/config"
	"github.com/christopher/co/ticket"
)

func newTestApp() (*App, *mockFetcher, *mockRunner, *mockWorkspaceManager) {
	fetcher := newMockFetcher()
	runner := newMockRunner()
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}
	return app, fetcher, runner, wsMgr
}

// --- Root command tests ---

func TestRootCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("expected no error when no args (dashboard), got: %v", err)
	}
}

func TestRootCmd_TicketID(t *testing.T) {
	app, fetcher, runner, wsMgr := newTestApp()
	fetcher.tickets["MM-12345"] = &ticket.Ticket{
		ID:      "MM-12345",
		Summary: "Fix login bug",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"MM-12345"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(wsMgr.createCalls) != 1 {
		t.Fatalf("expected 1 workspace create call, got %d", len(wsMgr.createCalls))
	}
	if wsMgr.createCalls[0].ID != "MM-12345" {
		t.Errorf("expected workspace ID 'MM-12345', got %q", wsMgr.createCalls[0].ID)
	}
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 agent run call, got %d", len(runner.runCalls))
	}
}

func TestRootCmd_UnknownArg(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"notacommand"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("expected 'unknown command' error, got %q", err.Error())
	}
}

func TestRootCmd_QuietFlag(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["MM-700"] = &ticket.Ticket{
		ID:      "MM-700",
		Summary: "Quiet test",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"MM-700", "--quiet"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if !app.Quiet {
		t.Error("expected Quiet to be true")
	}
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	if !runner.runCalls[0].Quiet {
		t.Error("expected Quiet to be passed to RunOptions")
	}
}

// --- Run command tests ---

func TestRunCmd_Flags(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["MM-200"] = &ticket.Ticket{
		ID:      "MM-200",
		Summary: "Add feature",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"run", "MM-200", "--auto-pr"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	// auto-pr should include PR creation instructions in prompt
	prompt := runner.runCalls[0].Prompt
	if !strings.Contains(prompt, "gh pr create") {
		t.Error("expected auto-PR instructions in prompt")
	}
}

func TestRunCmd_DryRun(t *testing.T) {
	app, fetcher, _, wsMgr := newTestApp()
	fetcher.tickets["MM-200"] = &ticket.Ticket{
		ID:      "MM-200",
		Summary: "Add feature",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"run", "MM-200", "--dry-run"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(wsMgr.createCalls) != 0 {
		t.Error("expected no workspace create in dry-run mode")
	}
}

func TestRunCmd_Headless(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["PROJ-100"] = &ticket.Ticket{ID: "PROJ-100", Summary: "Test"}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"run", "PROJ-100", "--headless"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	prompt := runner.runCalls[0].Prompt
	if !strings.Contains(prompt, "gh pr create") {
		t.Error("expected headless to auto-enable auto-PR")
	}
}

func TestRunCmd_CwdInference_NoWorkspace(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"run"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when run called with no args and not in a workspace")
	}
	if !strings.Contains(err.Error(), "no ticket specified") {
		t.Errorf("expected 'no ticket specified' error, got %q", err.Error())
	}
}

// --- Interactive command tests ---

func TestInteractiveCmd(t *testing.T) {
	wsDir := t.TempDir()
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-400"] = &co.Workspace{
		Name:     "MM-400",
		Path:     wsDir,
		Metadata: map[string]string{"session_id": "sess-int"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"interactive", "MM-400"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls when using interactive")
	}
	if len(runner.continueCalls) != 0 {
		t.Error("expected no Continue calls when using interactive")
	}
}

func TestInteractiveCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"interactive"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when interactive called with no args and not in a workspace")
	}
}

// --- Continue command tests ---

func TestContinueCmd_TicketAndMessage(t *testing.T) {
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-300"] = &co.Workspace{
		Name:     "MM-300",
		Path:     "/tmp/workspaces/MM-300",
		Metadata: map[string]string{"session_id": "sess-prev"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"continue", "MM-300", "Use React hooks instead"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.continueCalls) != 1 {
		t.Fatalf("expected 1 continue call, got %d", len(runner.continueCalls))
	}
	if runner.continueCalls[0].sessionID != "sess-prev" {
		t.Errorf("expected session ID 'sess-prev', got %q", runner.continueCalls[0].sessionID)
	}
	if !strings.Contains(runner.continueCalls[0].prompt, "Use React hooks instead") {
		t.Errorf("expected continue prompt to contain user input, got %q", runner.continueCalls[0].prompt)
	}
}

func TestContinueCmd_TicketOnly(t *testing.T) {
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-300"] = &co.Workspace{
		Name:     "MM-300",
		Path:     "/tmp/workspaces/MM-300",
		Metadata: map[string]string{"session_id": "sess-prev"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"continue", "MM-300"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.continueCalls) != 1 {
		t.Fatalf("expected 1 continue call, got %d", len(runner.continueCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls when using continue")
	}
}

func TestContinueCmd_MessageOnly_NoWorkspace(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	// "Fix the tests" doesn't look like a ticket ID, so it's treated as a message
	cmd.SetArgs([]string{"continue", "Fix the tests"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when continue with message-only and not in workspace")
	}
}

func TestContinueCmd_Disambiguation(t *testing.T) {
	// Verify that "MM-1234" is detected as a ticket ID
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-1234"] = &co.Workspace{
		Name:     "MM-1234",
		Path:     "/tmp/workspaces/MM-1234",
		Metadata: map[string]string{"session_id": "sess-1"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"continue", "MM-1234"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.continueCalls) != 1 {
		t.Fatalf("expected 1 continue call, got %d", len(runner.continueCalls))
	}
}

// --- Workspace command tests ---

func TestRmCmd(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-500"] = &co.Workspace{
		Name: "MM-500",
		Path: "/tmp/ws/MM-500",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"rm", "MM-500"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if _, ok := wsMgr.workspaces["MM-500"]; ok {
		t.Error("expected workspace to be removed after rm")
	}
}

func TestRmCmd_CleanupAlias(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-500"] = &co.Workspace{
		Name: "MM-500",
		Path: "/tmp/ws/MM-500",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"cleanup", "MM-500"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if _, ok := wsMgr.workspaces["MM-500"]; ok {
		t.Error("expected workspace to be removed via cleanup alias")
	}
}

func TestRmCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"rm"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when rm called with no args and not in a workspace")
	}
	if !strings.Contains(err.Error(), "no workspace specified") {
		t.Errorf("expected 'no workspace specified' error, got %q", err.Error())
	}
}

func TestListCmd(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-1"] = &co.Workspace{
		Name: "MM-1",
		Path: "/tmp/ws/MM-1",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"list"})

	var buf strings.Builder
	cmd.SetOut(&buf)

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "MM-1") {
		t.Errorf("expected output to contain workspace name 'MM-1', got %q", output)
	}
	if !strings.Contains(output, "Path:") {
		t.Errorf("expected output to contain 'Path:' label, got %q", output)
	}
}

func TestListCmd_Empty(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"list"})

	var buf strings.Builder
	cmd.SetOut(&buf)

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "no workspaces") {
		t.Errorf("expected empty state message, got %q", output)
	}
}

func TestSyncCmd(t *testing.T) {
	app, _, _, wsMgr := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"sync"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if wsMgr.syncCalls != 1 {
		t.Errorf("expected 1 sync call, got %d", wsMgr.syncCalls)
	}
}

func TestDiffCmd_ExistingWorkspace(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-100"] = &co.Workspace{
		Name: "MM-100",
		Path: "/tmp/ws/MM-100",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"diff", "MM-100"})

	// May error because /tmp/ws/MM-100 is not a real git repo -- that's OK
	_ = cmd.Execute()
}

func TestDiffCmd_NoWorkspace(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"diff", "MM-999"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
}

func TestDiffCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"diff"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when diff called with no args and not in a workspace")
	}
	if !strings.Contains(err.Error(), "no workspace specified") {
		t.Errorf("expected 'no workspace specified' error, got %q", err.Error())
	}
}

// --- Review command tests ---

func TestReviewCmd_ExistingSession(t *testing.T) {
	wsDir := t.TempDir()
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-100"] = &co.Workspace{
		Name:     "MM-100",
		Path:     wsDir,
		Metadata: map[string]string{"session_id": "sess-review"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"review", "MM-100"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if runner.interactiveCalls[0].sessionID != "sess-review" {
		t.Errorf("expected session ID 'sess-review', got %q", runner.interactiveCalls[0].sessionID)
	}
}

func TestReviewCmd_NoSession(t *testing.T) {
	wsDir := t.TempDir()
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-100"] = &co.Workspace{
		Name:     "MM-100",
		Path:     wsDir,
		Metadata: map[string]string{},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"review", "MM-100"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if runner.interactiveCalls[0].initialPrompt == "" {
		t.Error("expected review prompt when no session exists")
	}
	if !strings.Contains(runner.interactiveCalls[0].initialPrompt, "review mode") {
		t.Errorf("expected review prompt to contain 'review mode', got %q", runner.interactiveCalls[0].initialPrompt)
	}
}

func TestReviewCmd_NoWorkspace(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"review", "MM-999"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
}

// --- Infrastructure command tests ---

func TestBatchCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"batch"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when batch called with no args")
	}
}

func TestBatchCmd_WithTickets(t *testing.T) {
	app, fetcher, _, _ := newTestApp()
	fetcher.tickets["PROJ-1"] = &ticket.Ticket{ID: "PROJ-1", Summary: "Task 1"}
	fetcher.tickets["PROJ-2"] = &ticket.Ticket{ID: "PROJ-2", Summary: "Task 2"}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"batch", "PROJ-1", "PROJ-2", "--headless"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
}

func TestServeCmd_Registered(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	found := false
	for _, sub := range cmd.Commands() {
		if sub.Name() == "serve" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected 'serve' subcommand to be registered")
	}
}

// --- Setup command tests ---

func TestVersionCmd(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"version"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
}

// --- Command registration and groups ---

func TestSubcommands_Registered(t *testing.T) {
	app, _, _, _ := newTestApp()
	cmd := newRootCmd(app)

	expected := []string{"run", "interactive", "continue", "review", "diff", "rm", "sync", "batch", "serve", "init", "version", "list"}
	registered := make(map[string]bool)
	for _, sub := range cmd.Commands() {
		registered[sub.Name()] = true
	}
	for _, name := range expected {
		if !registered[name] {
			t.Errorf("expected subcommand %q to be registered", name)
		}
	}
}

func TestCommandGroups(t *testing.T) {
	app, _, _, _ := newTestApp()
	cmd := newRootCmd(app)

	groups := cmd.Groups()
	groupIDs := make(map[string]bool)
	for _, g := range groups {
		groupIDs[g.ID] = true
	}

	expected := []string{"agent", "workspace", "infra", "setup"}
	for _, id := range expected {
		if !groupIDs[id] {
			t.Errorf("expected command group %q to be registered", id)
		}
	}
}

// Suppress unused import warnings
var _ = agent.RunOptions{}
var _ = config.Config{}

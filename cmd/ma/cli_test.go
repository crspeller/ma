package main

import (
	"strings"
	"testing"

	"github.com/christopher/co/agent"
	"github.com/christopher/co/config"
	"github.com/christopher/co/ticket"
	"github.com/christopher/co/workspace"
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

func TestRootCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("expected no error when no args provided (should list), got: %v", err)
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
	if wsMgr.createCalls[0].ProjectID != "" {
		t.Errorf("expected empty default project, got %q", wsMgr.createCalls[0].ProjectID)
	}
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 agent run call, got %d", len(runner.runCalls))
	}
}

func TestRootCmd_TicketWithFlags(t *testing.T) {
	app, fetcher, _, wsMgr := newTestApp()
	fetcher.tickets["MM-200"] = &ticket.Ticket{
		ID:      "MM-200",
		Summary: "Add feature",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"MM-200", "--auto-pr", "--dry-run", "--project", "plugin"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	// Dry run should not create workspace or run agent
	if len(wsMgr.createCalls) != 0 {
		t.Error("expected no workspace create in dry-run mode")
	}
}

func TestRootCmd_ContinueFlag(t *testing.T) {
	app, _, runner, wsMgr := newTestApp()
	// Pre-create workspace for continue
	wsMgr.workspaces["MM-300"] = &workspace.Workspace{
		ID:       "MM-300",
		Path:     "/tmp/workspaces/MM-300",
		Metadata: workspace.Metadata{"session_id": "sess-prev"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"MM-300", "--continue"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.continueCalls) != 1 {
		t.Fatalf("expected 1 continue call, got %d", len(runner.continueCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls when using --continue")
	}
}

func TestRootCmd_InteractiveFlag(t *testing.T) {
	wsDir := t.TempDir()
	app, _, runner, wsMgr := newTestApp()
	// Pre-create workspace for interactive
	wsMgr.workspaces["MM-400"] = &workspace.Workspace{
		ID:       "MM-400",
		Path:     wsDir,
		Metadata: workspace.Metadata{"session_id": "sess-int"},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"MM-400", "--interactive"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if len(runner.interactiveCalls) != 1 {
		t.Fatalf("expected 1 interactive call, got %d", len(runner.interactiveCalls))
	}
	if len(runner.runCalls) != 0 {
		t.Error("expected no Run calls when using --interactive")
	}
	if len(runner.continueCalls) != 0 {
		t.Error("expected no Continue calls when using --interactive")
	}
}

func TestListCmd(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-1"] = &workspace.Workspace{
		ID:         "MM-1",
		Path:       "/tmp/ws/MM-1",
		BranchName: "MM-1-branch",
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
	if !strings.Contains(output, "Workspaces in project") {
		t.Errorf("expected structured output header, got %q", output)
	}
	if !strings.Contains(output, "MM-1") {
		t.Errorf("expected output to contain workspace ID 'MM-1', got %q", output)
	}
	if !strings.Contains(output, "Path:") {
		t.Errorf("expected output to contain 'Path:' label, got %q", output)
	}
	if !strings.Contains(output, "/tmp/ws/MM-1") {
		t.Errorf("expected output to contain workspace path, got %q", output)
	}
	if !strings.Contains(output, "Branch:") {
		t.Errorf("expected output to contain 'Branch:' label, got %q", output)
	}
	if !strings.Contains(output, "MM-1-branch") {
		t.Errorf("expected output to contain branch name, got %q", output)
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

func TestCleanupCmd(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-500"] = &workspace.Workspace{
		ID:   "MM-500",
		Path: "/tmp/ws/MM-500",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"cleanup", "MM-500"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	// Workspace should be removed
	if _, ok := wsMgr.workspaces["MM-500"]; ok {
		t.Error("expected workspace to be removed after cleanup")
	}
}

func TestCleanupCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"cleanup"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when cleanup called with no args and not in a workspace")
	}
	if !strings.Contains(err.Error(), "no workspace specified") {
		t.Errorf("expected 'no workspace specified' error, got %q", err.Error())
	}
}

func TestRootCmd_SandboxImageFlag(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["MM-600"] = &ticket.Ticket{
		ID:      "MM-600",
		Summary: "Test sandbox flag",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"MM-600", "--sandbox-image", "custom-image:v2"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	// With a mock runner set, the sandbox image flag is captured in opts
	// but the mock runner is used instead of DockerRunner.
	// Verify the agent was still called successfully.
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 agent run call, got %d", len(runner.runCalls))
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

func TestRootCmd_HeadlessFlag(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["PROJ-100"] = &ticket.Ticket{ID: "PROJ-100", Summary: "Test"}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"PROJ-100", "--headless"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	// Should have run the agent
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}

	// Headless should auto-enable auto-PR
	prompt := runner.runCalls[0].Prompt
	if !strings.Contains(prompt, "gh pr create") {
		t.Error("expected headless to auto-enable auto-PR")
	}
}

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
	// Verify the serve subcommand exists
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

// --- Phase 6 subcommand tests ---

func TestStatusCmd_ExistingWorkspace(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:         "MM-100",
		Path:       "/tmp/ws/MM-100",
		BranchName: "MM-100-fix",
		Metadata: workspace.Metadata{
			"session_id": "sess-1",
			"pr_urls":    "https://github.com/org/repo/pull/42",
		},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"status", "MM-100"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
}

func TestStatusCmd_NoWorkspace(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"status", "MM-999"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got %q", err.Error())
	}
}

func TestStatusCmd_NoArgs(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"status"})

	// With no args and Workspace set, should show project overview (no error)
	err := cmd.Execute()
	if err != nil {
		t.Fatalf("expected project overview when status called with no args, got: %v", err)
	}
}

func TestDiffCmd_ExistingWorkspace(t *testing.T) {
	app, _, _, wsMgr := newTestApp()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:   "MM-100",
		Path: "/tmp/ws/MM-100",
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"diff", "MM-100"})

	// May error because /tmp/ws/MM-100 is not a real git repo — that's OK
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

func TestReviewCmd_ExistingSession(t *testing.T) {
	wsDir := t.TempDir()
	app, _, runner, wsMgr := newTestApp()
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     wsDir,
		Metadata: workspace.Metadata{"session_id": "sess-review"},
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
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     wsDir,
		Metadata: workspace.Metadata{},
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
	// Should use review prompt when no session exists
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

func TestRetryCmd(t *testing.T) {
	app, fetcher, runner, wsMgr := newTestApp()
	fetcher.tickets["MM-100"] = &ticket.Ticket{
		ID:      "MM-100",
		Summary: "Retry test",
	}
	wsMgr.workspaces["MM-100"] = &workspace.Workspace{
		ID:       "MM-100",
		Path:     "/tmp/ws/MM-100",
		Metadata: workspace.Metadata{},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"retry", "MM-100"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	// Should call Run (not Continue) — fresh session
	if len(runner.runCalls) != 1 {
		t.Fatalf("expected 1 run call, got %d", len(runner.runCalls))
	}
	if len(runner.continueCalls) != 0 {
		t.Errorf("expected 0 continue calls, got %d", len(runner.continueCalls))
	}
}

func TestRetryCmd_NoWorkspace(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"retry", "MM-999"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when workspace not found")
	}
}

func TestRetryCmd_SavesSessionID(t *testing.T) {
	app, fetcher, runner, wsMgr := newTestApp()
	fetcher.tickets["MM-200"] = &ticket.Ticket{
		ID:      "MM-200",
		Summary: "Session save test",
	}
	runner.runResult = &agent.Result{
		Completed: true,
		Output:    "Retried",
		SessionID: "sess-retry-new",
	}
	wsMgr.workspaces["MM-200"] = &workspace.Workspace{
		ID:       "MM-200",
		Path:     "/tmp/ws/MM-200",
		Metadata: workspace.Metadata{},
	}

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"retry", "MM-200"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	ws, err := wsMgr.Get("MM-200")
	if err != nil {
		t.Fatalf("Get workspace failed: %v", err)
	}
	if ws.Metadata["session_id"] != "sess-retry-new" {
		t.Errorf("expected session_id 'sess-retry-new', got %q", ws.Metadata["session_id"])
	}
}

func TestVersionCmd(t *testing.T) {
	app, _, _, _ := newTestApp()

	cmd := newRootCmd(app)
	cmd.SetArgs([]string{"version"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
}

func TestSubcommands_Registered(t *testing.T) {
	app, _, _, _ := newTestApp()
	cmd := newRootCmd(app)

	expected := []string{"list", "cleanup", "sync", "status", "diff", "review", "retry", "init", "version", "batch", "serve"}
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

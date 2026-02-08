package main

import (
	"strings"
	"testing"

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
	if err == nil {
		t.Fatal("expected error when no args provided")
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
	if wsMgr.createCalls[0].ProjectID != "default" {
		t.Errorf("expected default project 'default', got %q", wsMgr.createCalls[0].ProjectID)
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
	app, _, runner, wsMgr := newTestApp()
	// Pre-create workspace for interactive
	wsMgr.workspaces["MM-400"] = &workspace.Workspace{
		ID:       "MM-400",
		Path:     "/tmp/workspaces/MM-400",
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
	if !strings.Contains(output, "MM-1") {
		t.Errorf("expected output to contain workspace ID 'MM-1', got %q", output)
	}
	if !strings.Contains(output, "/tmp/ws/MM-1") {
		t.Errorf("expected output to contain workspace path, got %q", output)
	}
	if !strings.Contains(output, "MM-1-branch") {
		t.Errorf("expected output to contain branch name, got %q", output)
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
		t.Fatal("expected error when cleanup called with no args")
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

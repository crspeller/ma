package workspace

import (
	"context"
	"testing"
)

func TestCreate_Success(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	ws, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-12345",
		ProjectID:  "default",
		BranchName: "MM-12345-add-user-validation",
		Metadata:   Metadata{"ticket_id": "MM-12345", "agent": "claude-code"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if ws.ID != "MM-12345" {
		t.Errorf("expected ID 'MM-12345', got %q", ws.ID)
	}
	if ws.BranchName != "MM-12345-add-user-validation" {
		t.Errorf("expected branch 'MM-12345-add-user-validation', got %q", ws.BranchName)
	}
	if ws.Path == "" {
		t.Error("expected non-empty path")
	}
	if ws.Metadata["ticket_id"] != "MM-12345" {
		t.Errorf("expected metadata ticket_id 'MM-12345', got %q", ws.Metadata["ticket_id"])
	}
	if ws.Metadata["agent"] != "claude-code" {
		t.Errorf("expected metadata agent 'claude-code', got %q", ws.Metadata["agent"])
	}
}

func TestCreate_DuplicateID(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-12345",
		ProjectID:  "default",
		BranchName: "MM-12345-first",
	})
	if err != nil {
		t.Fatalf("first Create failed: %v", err)
	}

	_, err = mgr.Create(ctx, CreateOptions{
		ID:         "MM-12345",
		ProjectID:  "default",
		BranchName: "MM-12345-second",
	})
	if err == nil {
		t.Fatal("expected error for duplicate workspace ID")
	}
}

func TestCreate_UnknownProject(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-100",
		ProjectID:  "nonexistent-project",
		BranchName: "MM-100-branch",
	})
	if err == nil {
		t.Fatal("expected error for unknown project ID")
	}
}

func TestCreate_EmptyID(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "",
		ProjectID:  "default",
		BranchName: "some-branch",
	})
	if err == nil {
		t.Fatal("expected error for empty workspace ID")
	}
}

func TestCreate_EmptyBranchName(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-200",
		ProjectID:  "default",
		BranchName: "",
	})
	if err == nil {
		t.Fatal("expected error for empty branch name")
	}
}

func TestGet_Success(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	created, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-12345",
		ProjectID:  "default",
		BranchName: "MM-12345-branch",
		Metadata:   Metadata{"ticket_id": "MM-12345"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	ws, err := mgr.Get("MM-12345")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	if ws.ID != created.ID {
		t.Errorf("expected ID %q, got %q", created.ID, ws.ID)
	}
	if ws.BranchName != created.BranchName {
		t.Errorf("expected branch %q, got %q", created.BranchName, ws.BranchName)
	}
	if ws.Path != created.Path {
		t.Errorf("expected path %q, got %q", created.Path, ws.Path)
	}
	if ws.Metadata["ticket_id"] != "MM-12345" {
		t.Errorf("expected metadata preserved, got %v", ws.Metadata)
	}
}

func TestGet_NotFound(t *testing.T) {
	mgr := newTestManager(t)

	_, err := mgr.Get("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent workspace")
	}
}

func TestList_Empty(t *testing.T) {
	mgr := newTestManager(t)

	workspaces, err := mgr.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	if len(workspaces) != 0 {
		t.Errorf("expected 0 workspaces, got %d", len(workspaces))
	}
}

func TestList_MultipleWorkspaces(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, _ = mgr.Create(ctx, CreateOptions{ID: "MM-1", ProjectID: "default", BranchName: "MM-1-branch"})
	_, _ = mgr.Create(ctx, CreateOptions{ID: "MM-2", ProjectID: "default", BranchName: "MM-2-branch"})
	_, _ = mgr.Create(ctx, CreateOptions{ID: "MM-3", ProjectID: "default", BranchName: "MM-3-branch"})

	workspaces, err := mgr.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	if len(workspaces) != 3 {
		t.Errorf("expected 3 workspaces, got %d", len(workspaces))
	}

	// Verify all IDs present
	ids := make(map[string]bool)
	for _, ws := range workspaces {
		ids[ws.ID] = true
	}
	for _, expected := range []string{"MM-1", "MM-2", "MM-3"} {
		if !ids[expected] {
			t.Errorf("expected workspace %s in list", expected)
		}
	}
}

func TestCleanup_Success(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-12345",
		ProjectID:  "default",
		BranchName: "MM-12345-branch",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	err = mgr.Cleanup("MM-12345")
	if err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}

	// Should no longer be gettable
	_, err = mgr.Get("MM-12345")
	if err == nil {
		t.Fatal("expected error after cleanup")
	}

	// Should not be in list
	workspaces, err := mgr.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	for _, ws := range workspaces {
		if ws.ID == "MM-12345" {
			t.Error("expected workspace to be removed from list after cleanup")
		}
	}
}

func TestCleanup_NotFound(t *testing.T) {
	mgr := newTestManager(t)

	err := mgr.Cleanup("nonexistent")
	if err == nil {
		t.Fatal("expected error for cleanup of nonexistent workspace")
	}
}

func TestUpdateMetadata_Success(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-12345",
		ProjectID:  "default",
		BranchName: "MM-12345-branch",
		Metadata:   Metadata{"ticket_id": "MM-12345"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	err = mgr.UpdateMetadata("MM-12345", Metadata{
		"session_id": "sess-abc",
		"agent":      "claude-code",
	})
	if err != nil {
		t.Fatalf("UpdateMetadata failed: %v", err)
	}

	ws, err := mgr.Get("MM-12345")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	if ws.Metadata["session_id"] != "sess-abc" {
		t.Errorf("expected session_id 'sess-abc', got %q", ws.Metadata["session_id"])
	}
	if ws.Metadata["agent"] != "claude-code" {
		t.Errorf("expected agent 'claude-code', got %q", ws.Metadata["agent"])
	}
	// Original metadata should be preserved
	if ws.Metadata["ticket_id"] != "MM-12345" {
		t.Errorf("expected original ticket_id preserved, got %q", ws.Metadata["ticket_id"])
	}
}

func TestUpdateMetadata_NotFound(t *testing.T) {
	mgr := newTestManager(t)

	err := mgr.UpdateMetadata("nonexistent", Metadata{"key": "value"})
	if err == nil {
		t.Fatal("expected error for updating metadata of nonexistent workspace")
	}
}

func TestCreate_DefaultProject(t *testing.T) {
	// Verify that "default" project ID works (the MVP hard-coded config)
	mgr := newTestManager(t)

	ctx := context.Background()
	ws, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-500",
		ProjectID:  "default",
		BranchName: "MM-500-feature",
	})
	if err != nil {
		t.Fatalf("Create with default project failed: %v", err)
	}

	if ws.ID != "MM-500" {
		t.Errorf("expected ID 'MM-500', got %q", ws.ID)
	}
}

func TestCreate_NilMetadata(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	ws, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-600",
		ProjectID:  "default",
		BranchName: "MM-600-branch",
		Metadata:   nil,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// Should handle nil metadata gracefully
	if ws.ID != "MM-600" {
		t.Errorf("expected ID 'MM-600', got %q", ws.ID)
	}
}

func TestCleanup_ThenRecreate(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-700",
		ProjectID:  "default",
		BranchName: "MM-700-branch",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	err = mgr.Cleanup("MM-700")
	if err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}

	// Should be able to recreate with same ID
	ws, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-700",
		ProjectID:  "default",
		BranchName: "MM-700-branch-v2",
	})
	if err != nil {
		t.Fatalf("Recreate failed: %v", err)
	}

	if ws.BranchName != "MM-700-branch-v2" {
		t.Errorf("expected new branch name, got %q", ws.BranchName)
	}
}

func TestSync_Success(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	_, err := mgr.Create(ctx, CreateOptions{
		ID:         "MM-1",
		ProjectID:  "default",
		BranchName: "MM-1-branch",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	_, err = mgr.Create(ctx, CreateOptions{
		ID:         "MM-2",
		ProjectID:  "default",
		BranchName: "MM-2-branch",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	err = mgr.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
}

func TestSync_EmptyManager(t *testing.T) {
	mgr := newTestManager(t)

	ctx := context.Background()
	err := mgr.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync on empty manager should succeed, got: %v", err)
	}
}

func TestSync_CancelledContext(t *testing.T) {
	mgr := newTestManager(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := mgr.Sync(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

// newTestManager creates a Manager suitable for testing.
// The implementation should provide a constructor that accepts a base path
// for storage, so tests can use t.TempDir().
func newTestManager(t *testing.T) Manager {
	t.Helper()
	baseDir := t.TempDir()
	return NewManager(baseDir)
}

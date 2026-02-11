package workspace

import (
	"context"
	"strings"
	"testing"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
)

func TestCoordinatorManager_Get_NotFound(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name:       "test",
		Workspaces: []co.Workspace{},
	}

	mgr := New(coord, proj)

	_, err := mgr.Get("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent workspace")
	}
}

func TestCoordinatorManager_List_WithWorkspaces(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name: "test",
		Workspaces: []co.Workspace{
			{Name: "ws-1", Path: "/tmp/ws/ws-1", RepoStates: map[string]co.RepoState{
				"repo1": {BranchName: "co/ws-1", Status: co.RepoStatusCreated},
			}},
			{Name: "ws-2", Path: "/tmp/ws/ws-2", RepoStates: map[string]co.RepoState{
				"repo1": {BranchName: "co/ws-2", Status: co.RepoStatusCreated},
			}},
		},
	}

	mgr := New(coord, proj)

	workspaces, err := mgr.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(workspaces) != 2 {
		t.Errorf("expected 2 workspaces, got %d", len(workspaces))
	}
}

func TestCoordinatorManager_Get_Success(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name: "test",
		Workspaces: []co.Workspace{
			{Name: "ws-1", Path: "/tmp/ws/ws-1", RepoStates: map[string]co.RepoState{
				"repo1": {BranchName: "co/ws-1", Status: co.RepoStatusCreated},
			}},
		},
	}

	mgr := New(coord, proj)

	ws, err := mgr.Get("ws-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if ws.Name != "ws-1" {
		t.Errorf("expected Name 'ws-1', got %q", ws.Name)
	}
	if ws.Path != "/tmp/ws/ws-1" {
		t.Errorf("expected path '/tmp/ws/ws-1', got %q", ws.Path)
	}
}

func TestCoordinatorManager_UpdateMetadata(t *testing.T) {
	tmpDir := t.TempDir()
	store := storage.NewStore(tmpDir)

	proj := &co.Project{
		Name: "test",
		Workspaces: []co.Workspace{
			{Name: "ws-1", Path: "/tmp/ws/ws-1"},
		},
	}
	if err := store.SaveProject(proj); err != nil {
		t.Fatalf("save project: %v", err)
	}
	proj, err := store.LoadProject("test")
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	coord := coordinator.New(store, nil)
	mgr := New(coord, proj)

	err = mgr.UpdateMetadata("ws-1", Metadata{"session_id": "sess-123"})
	if err != nil {
		t.Fatalf("UpdateMetadata failed: %v", err)
	}

	// Verify metadata is retrievable via Get
	ws, err := mgr.Get("ws-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if ws.Metadata["session_id"] != "sess-123" {
		t.Errorf("expected session_id 'sess-123', got %q", ws.Metadata["session_id"])
	}
}

func TestCoordinatorManager_UpdateMetadata_NotFound(t *testing.T) {
	tmpDir := t.TempDir()
	store := storage.NewStore(tmpDir)

	proj := &co.Project{
		Name:       "test",
		Workspaces: []co.Workspace{},
	}
	if err := store.SaveProject(proj); err != nil {
		t.Fatalf("save project: %v", err)
	}
	proj, err := store.LoadProject("test")
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	coord := coordinator.New(store, nil)
	mgr := New(coord, proj)

	err = mgr.UpdateMetadata("nonexistent", Metadata{"key": "value"})
	if err == nil {
		t.Fatal("expected error for nonexistent workspace")
	}
}

// setupBridgeWithCoordinator creates a CoordinatorManager backed by a real
// storage.Store and git.MockOpener for testing Create and Cleanup.
func setupBridgeWithCoordinator(t *testing.T) (Manager, *co.Project) {
	t.Helper()

	tmpDir := t.TempDir()
	store := storage.NewStore(tmpDir)

	repoPath := "/mock/repo1"
	mockRepo := git.NewMockRepository(repoPath, "main", "abc123def456789012345678901234567890abcd")
	mockOpener := git.NewMockOpener()
	mockOpener.AddRepo(mockRepo)
	gitOpener := mockOpener

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/mock",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoPath, DefaultBranch: "main"},
		},
	}
	if err := store.SaveProject(proj); err != nil {
		t.Fatalf("save project: %v", err)
	}
	// Reload so we have the store's copy
	proj, err := store.LoadProject("test-proj")
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	coord := coordinator.New(store, gitOpener)
	mgr := New(coord, proj)

	return mgr, proj
}

func TestCoordinatorManager_Create_Success(t *testing.T) {
	mgr, _ := setupBridgeWithCoordinator(t)
	ctx := context.Background()

	ws, err := mgr.Create(ctx, CreateOptions{
		ID:        "ws-1",
		ProjectID: "test-proj",
		Metadata:  Metadata{"ticket": "PROJ-123"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if ws.Name != "ws-1" {
		t.Errorf("expected Name 'ws-1', got %q", ws.Name)
	}
	if ws.Path == "" {
		t.Error("expected non-empty path")
	}
	if ExtractBranchName(ws) != "co/ws-1" {
		t.Errorf("expected branch 'co/ws-1', got %q", ExtractBranchName(ws))
	}
	if ws.Metadata["ticket"] != "PROJ-123" {
		t.Errorf("expected metadata ticket 'PROJ-123', got %q", ws.Metadata["ticket"])
	}

	// Verify retrievable via Get
	got, err := mgr.Get("ws-1")
	if err != nil {
		t.Fatalf("Get after Create: %v", err)
	}
	if got.Name != "ws-1" {
		t.Errorf("Get Name: expected 'ws-1', got %q", got.Name)
	}
	if got.Metadata["ticket"] != "PROJ-123" {
		t.Errorf("Get metadata: expected 'PROJ-123', got %q", got.Metadata["ticket"])
	}
}

func TestCoordinatorManager_Create_WrongProjectID(t *testing.T) {
	mgr, _ := setupBridgeWithCoordinator(t)
	ctx := context.Background()

	_, err := mgr.Create(ctx, CreateOptions{
		ID:        "ws-1",
		ProjectID: "wrong-project",
	})
	if err == nil {
		t.Fatal("expected error for wrong project ID")
	}
	if !strings.Contains(err.Error(), "does not match") {
		t.Errorf("expected 'does not match' in error, got: %v", err)
	}
}

func TestCoordinatorManager_Create_CoordinatorError(t *testing.T) {
	mgr, _ := setupBridgeWithCoordinator(t)
	ctx := context.Background()

	// Create first workspace
	_, err := mgr.Create(ctx, CreateOptions{ID: "ws-dup", ProjectID: "test-proj"})
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}

	// Attempt duplicate
	_, err = mgr.Create(ctx, CreateOptions{ID: "ws-dup", ProjectID: "test-proj"})
	if err == nil {
		t.Fatal("expected error for duplicate workspace")
	}
}

func TestCoordinatorManager_Cleanup_Success(t *testing.T) {
	mgr, _ := setupBridgeWithCoordinator(t)
	ctx := context.Background()

	_, err := mgr.Create(ctx, CreateOptions{ID: "ws-del", ProjectID: "test-proj"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	err = mgr.Cleanup(ctx, "ws-del")
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}

	// Verify workspace is gone
	_, err = mgr.Get("ws-del")
	if err == nil {
		t.Fatal("expected error after cleanup")
	}
}

func TestCoordinatorManager_Cleanup_NotFound(t *testing.T) {
	mgr, _ := setupBridgeWithCoordinator(t)

	err := mgr.Cleanup(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent workspace")
	}
}

func TestCoordinatorManager_Cleanup_RemovesMetadata(t *testing.T) {
	mgr, _ := setupBridgeWithCoordinator(t)
	ctx := context.Background()

	// Create with metadata
	_, err := mgr.Create(ctx, CreateOptions{
		ID:        "ws-meta",
		ProjectID: "test-proj",
		Metadata:  Metadata{"old_key": "old_val"},
	})
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}

	// Cleanup
	err = mgr.Cleanup(ctx, "ws-meta")
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}

	// Re-create without metadata
	_, err = mgr.Create(ctx, CreateOptions{
		ID:        "ws-meta",
		ProjectID: "test-proj",
	})
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}

	// Verify old metadata is gone
	ws, err := mgr.Get("ws-meta")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if ws.Metadata != nil && ws.Metadata["old_key"] != "" {
		t.Errorf("expected old metadata to be gone, got %q", ws.Metadata["old_key"])
	}
}

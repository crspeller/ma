package workspace

import (
	"context"
	"testing"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
)

func TestCoordinatorManager_ImplementsManager(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{Name: "test"}

	var mgr Manager = NewCoordinatorManager(coord, proj)
	if mgr == nil {
		t.Fatal("expected non-nil Manager")
	}
}

func TestCoordinatorManager_Get_NotFound(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name:       "test",
		Workspaces: []co.Workspace{},
	}

	mgr := NewCoordinatorManager(coord, proj)

	_, err := mgr.Get("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent workspace")
	}
}

func TestCoordinatorManager_List_Empty(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name:       "test",
		Workspaces: []co.Workspace{},
	}

	mgr := NewCoordinatorManager(coord, proj)

	workspaces, err := mgr.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(workspaces) != 0 {
		t.Errorf("expected 0 workspaces, got %d", len(workspaces))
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

	mgr := NewCoordinatorManager(coord, proj)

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

	mgr := NewCoordinatorManager(coord, proj)

	ws, err := mgr.Get("ws-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if ws.ID != "ws-1" {
		t.Errorf("expected ID 'ws-1', got %q", ws.ID)
	}
	if ws.Path != "/tmp/ws/ws-1" {
		t.Errorf("expected path '/tmp/ws/ws-1', got %q", ws.Path)
	}
}

func TestCoordinatorManager_Sync(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{Name: "test"}

	mgr := NewCoordinatorManager(coord, proj)

	ctx := context.Background()
	err := mgr.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync should succeed, got: %v", err)
	}
}

func TestCoordinatorManager_Sync_Cancelled(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{Name: "test"}

	mgr := NewCoordinatorManager(coord, proj)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := mgr.Sync(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestCoordinatorManager_UpdateMetadata(t *testing.T) {
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name: "test",
		Workspaces: []co.Workspace{
			{Name: "ws-1", Path: "/tmp/ws/ws-1"},
		},
	}

	mgr := NewCoordinatorManager(coord, proj)

	err := mgr.UpdateMetadata("ws-1", Metadata{"session_id": "sess-123"})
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
	coord := coordinator.New(nil, nil)
	proj := &co.Project{
		Name:       "test",
		Workspaces: []co.Workspace{},
	}

	mgr := NewCoordinatorManager(coord, proj)

	err := mgr.UpdateMetadata("nonexistent", Metadata{"key": "value"})
	if err == nil {
		t.Fatal("expected error for nonexistent workspace")
	}
}

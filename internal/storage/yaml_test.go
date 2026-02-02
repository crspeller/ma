package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	co "github.com/christopher/co"
)

func TestStore(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	t.Run("SaveAndLoadWorkspace", func(t *testing.T) {
		ws := &co.Workspace{
			Name:        "test-workspace",
			Description: "A test workspace",
			RootPath:    "/test/root",
			Repositories: []co.Repository{
				{
					Name:          "repo1",
					Path:          "/test/root/repo1",
					DefaultBranch: "main",
				},
				{
					Name:          "repo2",
					Path:          "/test/root/repo2",
					DefaultBranch: "master",
				},
			},
			CopyPath: "shared/config.yaml",
		}

		err := store.SaveWorkspace(ws)
		if err != nil {
			t.Fatalf("save workspace: %v", err)
		}

		loaded, err := store.LoadWorkspace("test-workspace")
		if err != nil {
			t.Fatalf("load workspace: %v", err)
		}

		if loaded.Name != ws.Name {
			t.Errorf("name: expected %s, got %s", ws.Name, loaded.Name)
		}
		if loaded.Description != ws.Description {
			t.Errorf("description: expected %s, got %s", ws.Description, loaded.Description)
		}
		if loaded.RootPath != ws.RootPath {
			t.Errorf("root_path: expected %s, got %s", ws.RootPath, loaded.RootPath)
		}
		if loaded.CopyPath != ws.CopyPath {
			t.Errorf("copy_path: expected %s, got %s", ws.CopyPath, loaded.CopyPath)
		}
		if len(loaded.Repositories) != 2 {
			t.Errorf("repositories: expected 2, got %d", len(loaded.Repositories))
		}
	})

	t.Run("WorkspaceExists", func(t *testing.T) {
		if !store.WorkspaceExists("test-workspace") {
			t.Error("expected workspace to exist")
		}
		if store.WorkspaceExists("nonexistent") {
			t.Error("expected workspace to not exist")
		}
	})

	t.Run("ListWorkspaces", func(t *testing.T) {
		names, err := store.ListWorkspaces()
		if err != nil {
			t.Fatalf("list workspaces: %v", err)
		}
		if len(names) != 1 {
			t.Errorf("expected 1 workspace, got %d", len(names))
		}
		if names[0] != "test-workspace" {
			t.Errorf("expected test-workspace, got %s", names[0])
		}
	})

	t.Run("LoadNonexistent", func(t *testing.T) {
		_, err := store.LoadWorkspace("nonexistent")
		if err != co.ErrWorkspaceNotFound {
			t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
		}
	})

	t.Run("DeleteWorkspace", func(t *testing.T) {
		err := store.DeleteWorkspace("test-workspace")
		if err != nil {
			t.Fatalf("delete workspace: %v", err)
		}
		if store.WorkspaceExists("test-workspace") {
			t.Error("expected workspace to be deleted")
		}
	})
}

func TestStoreWithProjects(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	ws := &co.Workspace{
		Name:     "test-workspace",
		RootPath: "/test/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/test/root/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name:       "feature-auth",
				BaseBranch: "main",
				Path:       filepath.Join(tempDir, "projects", "test-workspace", "feature-auth"),
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/test/worktree",
						BranchName:   "co/feature-auth",
						CommitHash:   "abc123",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}

	err := store.SaveWorkspace(ws)
	if err != nil {
		t.Fatalf("save workspace: %v", err)
	}

	loaded, err := store.LoadWorkspace("test-workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}

	if len(loaded.Projects) != 1 {
		t.Errorf("expected 1 project, got %d", len(loaded.Projects))
	}

	project := loaded.Projects[0]
	if project.Name != "feature-auth" {
		t.Errorf("project name: expected feature-auth, got %s", project.Name)
	}
	if project.BaseBranch != "main" {
		t.Errorf("base branch: expected main, got %s", project.BaseBranch)
	}

	state, ok := project.RepoStates["repo1"]
	if !ok {
		t.Fatal("expected repo1 state")
	}
	if state.BranchName != "co/feature-auth" {
		t.Errorf("branch name: expected co/feature-auth, got %s", state.BranchName)
	}
	if state.Status != co.RepoStatusCreated {
		t.Errorf("status: expected created, got %s", state.Status)
	}
}

func TestFindWorkspaceByPath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	ws := &co.Workspace{
		Name:     "my-workspace",
		RootPath: "/home/user/projects/my-workspace",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/home/user/projects/my-workspace/repo1", DefaultBranch: "main"},
		},
	}

	err := store.SaveWorkspace(ws)
	if err != nil {
		t.Fatalf("save workspace: %v", err)
	}

	t.Run("ExactMatch", func(t *testing.T) {
		found, err := store.FindWorkspaceByPath("/home/user/projects/my-workspace")
		if err != nil {
			t.Fatalf("find workspace: %v", err)
		}
		if found.Name != "my-workspace" {
			t.Errorf("expected my-workspace, got %s", found.Name)
		}
	})

	t.Run("SubpathMatch", func(t *testing.T) {
		found, err := store.FindWorkspaceByPath("/home/user/projects/my-workspace/repo1")
		if err != nil {
			t.Fatalf("find workspace: %v", err)
		}
		if found.Name != "my-workspace" {
			t.Errorf("expected my-workspace, got %s", found.Name)
		}
	})

	t.Run("NoMatch", func(t *testing.T) {
		_, err := store.FindWorkspaceByPath("/home/user/other")
		if err != co.ErrWorkspaceNotFound {
			t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
		}
	})
}

func TestFindWorkspaceByPath_SingleSegmentSubpath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	rootPath := filepath.Join(tempDir, "w")
	if err := os.MkdirAll(rootPath, 0755); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}

	ws := &co.Workspace{
		Name:     "single-segment",
		RootPath: rootPath,
	}

	if err := store.SaveWorkspace(ws); err != nil {
		t.Fatalf("save workspace: %v", err)
	}

	childPath := filepath.Join(rootPath, "r")
	if err := os.MkdirAll(childPath, 0755); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}

	found, err := store.FindWorkspaceByPath(childPath)
	if err != nil {
		t.Fatalf("find workspace: %v", err)
	}
	if found.Name != ws.Name {
		t.Errorf("expected %s, got %s", ws.Name, found.Name)
	}
}

func TestWorkspacePath(t *testing.T) {
	store := NewStore("/home/user/.co")

	path := store.WorkspacePath("my-workspace")
	expected := "/home/user/.co/workspaces/my-workspace/workspace.yaml"
	if path != expected {
		t.Errorf("expected %s, got %s", expected, path)
	}
}

func TestProjectsPath(t *testing.T) {
	store := NewStore("/home/user/.co")

	path := store.ProjectsPath("my-workspace")
	expected := "/home/user/.co/projects/my-workspace"
	if path != expected {
		t.Errorf("expected %s, got %s", expected, path)
	}
}

func TestFindWorkspaceByPath_ProjectPath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	projectPath := filepath.Join(tempDir, "projects", "my-workspace", "feature-1")

	ws := &co.Workspace{
		Name:     "my-workspace",
		RootPath: "/home/user/projects/my-workspace",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/home/user/projects/my-workspace/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "feature-1",
				Path: projectPath,
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: filepath.Join(projectPath, "repo1"),
						BranchName:   "co/feature-1",
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	err := store.SaveWorkspace(ws)
	if err != nil {
		t.Fatalf("save workspace: %v", err)
	}

	t.Run("ExactProjectPath", func(t *testing.T) {
		found, err := store.FindWorkspaceByPath(projectPath)
		if err != nil {
			t.Fatalf("find workspace: %v", err)
		}
		if found.Name != "my-workspace" {
			t.Errorf("expected my-workspace, got %s", found.Name)
		}
	})

	t.Run("SubpathOfProject", func(t *testing.T) {
		subpath := filepath.Join(projectPath, "repo1", "src")
		found, err := store.FindWorkspaceByPath(subpath)
		if err != nil {
			t.Fatalf("find workspace: %v", err)
		}
		if found.Name != "my-workspace" {
			t.Errorf("expected my-workspace, got %s", found.Name)
		}
	})
}

func TestFindProjectByPath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	projectPath := filepath.Join(tempDir, "projects", "my-workspace", "feature-1")

	ws := &co.Workspace{
		Name:     "my-workspace",
		RootPath: "/home/user/projects/my-workspace",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/home/user/projects/my-workspace/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "feature-1",
				Path: projectPath,
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: filepath.Join(projectPath, "repo1"),
						BranchName:   "co/feature-1",
						Status:       co.RepoStatusCreated,
					},
				},
			},
			{
				Name: "feature-2",
				Path: filepath.Join(tempDir, "projects", "my-workspace", "feature-2"),
			},
		},
	}

	err := store.SaveWorkspace(ws)
	if err != nil {
		t.Fatalf("save workspace: %v", err)
	}

	t.Run("ExactProjectPath", func(t *testing.T) {
		foundWs, foundProject, err := store.FindProjectByPath(projectPath)
		if err != nil {
			t.Fatalf("find project: %v", err)
		}
		if foundWs.Name != "my-workspace" {
			t.Errorf("expected workspace my-workspace, got %s", foundWs.Name)
		}
		if foundProject.Name != "feature-1" {
			t.Errorf("expected project feature-1, got %s", foundProject.Name)
		}
	})

	t.Run("SubpathOfProject", func(t *testing.T) {
		subpath := filepath.Join(projectPath, "repo1", "src")
		foundWs, foundProject, err := store.FindProjectByPath(subpath)
		if err != nil {
			t.Fatalf("find project: %v", err)
		}
		if foundWs.Name != "my-workspace" {
			t.Errorf("expected workspace my-workspace, got %s", foundWs.Name)
		}
		if foundProject.Name != "feature-1" {
			t.Errorf("expected project feature-1, got %s", foundProject.Name)
		}
	})

	t.Run("NotInProject", func(t *testing.T) {
		_, _, err := store.FindProjectByPath("/some/other/path")
		if err != co.ErrProjectNotFound {
			t.Errorf("expected ErrProjectNotFound, got %v", err)
		}
	})

	t.Run("WorkspaceRootNotProject", func(t *testing.T) {
		_, _, err := store.FindProjectByPath("/home/user/projects/my-workspace")
		if err != co.ErrProjectNotFound {
			t.Errorf("expected ErrProjectNotFound, got %v", err)
		}
	})
}

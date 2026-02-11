package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	co "github.com/christopher/co"
)

func TestStore(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	t.Run("SaveAndLoadProject", func(t *testing.T) {
		proj := &co.Project{
			Name:        "test-project",
			Description: "A test project",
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
			CopyPaths: []string{"shared/config.yaml"},
		}

		err := store.SaveProject(proj)
		if err != nil {
			t.Fatalf("save project: %v", err)
		}

		loaded, err := store.LoadProject("test-project")
		if err != nil {
			t.Fatalf("load project: %v", err)
		}

		if loaded.Name != proj.Name {
			t.Errorf("name: expected %s, got %s", proj.Name, loaded.Name)
		}
		if loaded.Description != proj.Description {
			t.Errorf("description: expected %s, got %s", proj.Description, loaded.Description)
		}
		if loaded.RootPath != proj.RootPath {
			t.Errorf("root_path: expected %s, got %s", proj.RootPath, loaded.RootPath)
		}
		if len(loaded.CopyPaths) != len(proj.CopyPaths) {
			t.Errorf("copy_paths: expected %v, got %v", proj.CopyPaths, loaded.CopyPaths)
		}
		if len(loaded.Repositories) != 2 {
			t.Errorf("repositories: expected 2, got %d", len(loaded.Repositories))
		}
	})

	t.Run("ProjectExists", func(t *testing.T) {
		if !store.ProjectExists("test-project") {
			t.Error("expected project to exist")
		}
		if store.ProjectExists("nonexistent") {
			t.Error("expected project to not exist")
		}
	})

	t.Run("ListProjects", func(t *testing.T) {
		names, err := store.ListProjects()
		if err != nil {
			t.Fatalf("list projects: %v", err)
		}
		if len(names) != 1 {
			t.Errorf("expected 1 project, got %d", len(names))
		}
		if names[0] != "test-project" {
			t.Errorf("expected test-project, got %s", names[0])
		}
	})

	t.Run("LoadNonexistent", func(t *testing.T) {
		_, err := store.LoadProject("nonexistent")
		if err != co.ErrProjectNotFound {
			t.Errorf("expected ErrProjectNotFound, got %v", err)
		}
	})

	t.Run("DeleteProject", func(t *testing.T) {
		err := store.DeleteProject("test-project")
		if err != nil {
			t.Fatalf("delete project: %v", err)
		}
		if store.ProjectExists("test-project") {
			t.Error("expected project to be deleted")
		}
	})
}

func TestStoreWithWorkspaces(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	proj := &co.Project{
		Name:     "test-project",
		RootPath: "/test/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/test/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name:       "feature-auth",
				BaseBranch: "main",
				Path:       filepath.Join(tempDir, "workspaces", "test-project", "feature-auth"),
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

	err := store.SaveProject(proj)
	if err != nil {
		t.Fatalf("save project: %v", err)
	}

	loaded, err := store.LoadProject("test-project")
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	if len(loaded.Workspaces) != 1 {
		t.Errorf("expected 1 workspace, got %d", len(loaded.Workspaces))
	}

	workspace := loaded.Workspaces[0]
	if workspace.Name != "feature-auth" {
		t.Errorf("workspace name: expected feature-auth, got %s", workspace.Name)
	}
	if workspace.BaseBranch != "main" {
		t.Errorf("base branch: expected main, got %s", workspace.BaseBranch)
	}

	state, ok := workspace.RepoStates["repo1"]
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

func TestFindProjectByPath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	proj := &co.Project{
		Name:     "my-project",
		RootPath: "/home/user/projects/my-project",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/home/user/projects/my-project/repo1", DefaultBranch: "main"},
		},
	}

	err := store.SaveProject(proj)
	if err != nil {
		t.Fatalf("save project: %v", err)
	}

	t.Run("ExactMatch", func(t *testing.T) {
		found, err := store.FindProjectByPath("/home/user/projects/my-project")
		if err != nil {
			t.Fatalf("find project: %v", err)
		}
		if found.Name != "my-project" {
			t.Errorf("expected my-project, got %s", found.Name)
		}
	})

	t.Run("SubpathMatch", func(t *testing.T) {
		found, err := store.FindProjectByPath("/home/user/projects/my-project/repo1")
		if err != nil {
			t.Fatalf("find project: %v", err)
		}
		if found.Name != "my-project" {
			t.Errorf("expected my-project, got %s", found.Name)
		}
	})

	t.Run("NoMatch", func(t *testing.T) {
		_, err := store.FindProjectByPath("/home/user/other")
		if err != co.ErrProjectNotFound {
			t.Errorf("expected ErrProjectNotFound, got %v", err)
		}
	})
}

func TestFindProjectByPath_SingleSegmentSubpath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	rootPath := filepath.Join(tempDir, "p")
	if err := os.MkdirAll(rootPath, 0755); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}

	proj := &co.Project{
		Name:     "single-segment",
		RootPath: rootPath,
	}

	if err := store.SaveProject(proj); err != nil {
		t.Fatalf("save project: %v", err)
	}

	childPath := filepath.Join(rootPath, "r")
	if err := os.MkdirAll(childPath, 0755); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}

	found, err := store.FindProjectByPath(childPath)
	if err != nil {
		t.Fatalf("find project: %v", err)
	}
	if found.Name != proj.Name {
		t.Errorf("expected %s, got %s", proj.Name, found.Name)
	}
}

func TestProjectPath(t *testing.T) {
	store := NewStore("/home/user/.co")

	path := store.ProjectPath("my-project")
	expected := "/home/user/.co/projects/my-project/project.yaml"
	if path != expected {
		t.Errorf("expected %s, got %s", expected, path)
	}
}

func TestWorkspacesPath(t *testing.T) {
	store := NewStore("/home/user/.co")

	path := store.WorkspacesPath("my-project")
	expected := "/home/user/.co/workspaces/my-project"
	if path != expected {
		t.Errorf("expected %s, got %s", expected, path)
	}
}

func TestFindProjectByPath_WorkspacePath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	workspacePath := filepath.Join(tempDir, "workspaces", "my-project", "feature-1")

	proj := &co.Project{
		Name:     "my-project",
		RootPath: "/home/user/projects/my-project",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/home/user/projects/my-project/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				Path: workspacePath,
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: filepath.Join(workspacePath, "repo1"),
						BranchName:   "co/feature-1",
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	err := store.SaveProject(proj)
	if err != nil {
		t.Fatalf("save project: %v", err)
	}

	t.Run("ExactWorkspacePath", func(t *testing.T) {
		found, err := store.FindProjectByPath(workspacePath)
		if err != nil {
			t.Fatalf("find project: %v", err)
		}
		if found.Name != "my-project" {
			t.Errorf("expected my-project, got %s", found.Name)
		}
	})

	t.Run("SubpathOfWorkspace", func(t *testing.T) {
		subpath := filepath.Join(workspacePath, "repo1", "src")
		found, err := store.FindProjectByPath(subpath)
		if err != nil {
			t.Fatalf("find project: %v", err)
		}
		if found.Name != "my-project" {
			t.Errorf("expected my-project, got %s", found.Name)
		}
	})
}

func TestFindWorkspaceByPath(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	workspacePath := filepath.Join(tempDir, "workspaces", "my-project", "feature-1")

	proj := &co.Project{
		Name:     "my-project",
		RootPath: "/home/user/projects/my-project",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/home/user/projects/my-project/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				Path: workspacePath,
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: filepath.Join(workspacePath, "repo1"),
						BranchName:   "co/feature-1",
						Status:       co.RepoStatusCreated,
					},
				},
			},
			{
				Name: "feature-2",
				Path: filepath.Join(tempDir, "workspaces", "my-project", "feature-2"),
			},
		},
	}

	err := store.SaveProject(proj)
	if err != nil {
		t.Fatalf("save project: %v", err)
	}

	t.Run("ExactWorkspacePath", func(t *testing.T) {
		foundProj, foundWorkspace, err := store.FindWorkspaceByPath(workspacePath)
		if err != nil {
			t.Fatalf("find workspace: %v", err)
		}
		if foundProj.Name != "my-project" {
			t.Errorf("expected project my-project, got %s", foundProj.Name)
		}
		if foundWorkspace.Name != "feature-1" {
			t.Errorf("expected workspace feature-1, got %s", foundWorkspace.Name)
		}
	})

	t.Run("SubpathOfWorkspace", func(t *testing.T) {
		subpath := filepath.Join(workspacePath, "repo1", "src")
		foundProj, foundWorkspace, err := store.FindWorkspaceByPath(subpath)
		if err != nil {
			t.Fatalf("find workspace: %v", err)
		}
		if foundProj.Name != "my-project" {
			t.Errorf("expected project my-project, got %s", foundProj.Name)
		}
		if foundWorkspace.Name != "feature-1" {
			t.Errorf("expected workspace feature-1, got %s", foundWorkspace.Name)
		}
	})

	t.Run("NotInWorkspace", func(t *testing.T) {
		_, _, err := store.FindWorkspaceByPath("/some/other/path")
		if err != co.ErrWorkspaceNotFound {
			t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
		}
	})

	t.Run("ProjectRootNotWorkspace", func(t *testing.T) {
		_, _, err := store.FindWorkspaceByPath("/home/user/projects/my-project")
		if err != co.ErrWorkspaceNotFound {
			t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
		}
	})
}

func TestSaveProject_MkdirAllFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission tests not reliable on Windows")
	}

	tempDir := t.TempDir()
	// Place a regular file where the "projects" directory would be created
	projectsPath := filepath.Join(tempDir, "projects")
	if err := os.WriteFile(projectsPath, []byte("not a dir"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewStore(tempDir)
	err := store.SaveProject(&co.Project{Name: "test"})
	if err == nil {
		t.Fatal("expected error when MkdirAll fails")
	}
	if !strings.Contains(err.Error(), "create project directory") {
		t.Errorf("expected 'create project directory' in error, got: %v", err)
	}
}

func TestSaveProject_WriteFileFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission tests not reliable on Windows")
	}

	tempDir := t.TempDir()
	projDir := filepath.Join(tempDir, "projects", "test")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// Make directory read-only so WriteFile fails
	if err := os.Chmod(projDir, 0555); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { os.Chmod(projDir, 0755) })

	store := NewStore(tempDir)
	err := store.SaveProject(&co.Project{Name: "test"})
	if err == nil {
		t.Fatal("expected error when WriteFile fails")
	}
	if !strings.Contains(err.Error(), "write project file") {
		t.Errorf("expected 'write project file' in error, got: %v", err)
	}
}

func TestLoadProject_MalformedYAML(t *testing.T) {
	tempDir := t.TempDir()
	projDir := filepath.Join(tempDir, "projects", "bad-yaml")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// Write invalid YAML
	yamlPath := filepath.Join(projDir, "project.yaml")
	if err := os.WriteFile(yamlPath, []byte("{{invalid yaml:::"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	store := NewStore(tempDir)
	_, err := store.LoadProject("bad-yaml")
	if err == nil {
		t.Fatal("expected error for malformed YAML")
	}
	if !strings.Contains(err.Error(), "unmarshal project") {
		t.Errorf("expected 'unmarshal project' in error, got: %v", err)
	}
}

func TestListProjects_ReadDirError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission tests not reliable on Windows")
	}

	tempDir := t.TempDir()
	projDir := filepath.Join(tempDir, "projects")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Chmod(projDir, 0000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { os.Chmod(projDir, 0755) })

	store := NewStore(tempDir)
	_, err := store.ListProjects()
	if err == nil {
		t.Fatal("expected error for unreadable directory")
	}
	if !strings.Contains(err.Error(), "read projects directory") {
		t.Errorf("expected 'read projects directory' in error, got: %v", err)
	}
}

func TestSaveProject_NoLeftoverTempFiles(t *testing.T) {
	tempDir := t.TempDir()
	store := NewStore(tempDir)

	proj := &co.Project{
		Name:     "atomic-test",
		RootPath: "/test/atomic",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/test/atomic/repo1", DefaultBranch: "main"},
		},
	}

	if err := store.SaveProject(proj); err != nil {
		t.Fatalf("save project: %v", err)
	}

	// Read the project directory and check for leftover temp files
	projDir := filepath.Dir(store.ProjectPath("atomic-test"))
	entries, err := os.ReadDir(projDir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Errorf("leftover temp file found: %s", entry.Name())
		}
	}

	// Also verify the project was saved correctly
	loaded, err := store.LoadProject("atomic-test")
	if err != nil {
		t.Fatalf("load project: %v", err)
	}
	if loaded.Name != "atomic-test" {
		t.Errorf("expected atomic-test, got %s", loaded.Name)
	}
}

func TestIsSubpath_EdgeCases(t *testing.T) {
	tests := []struct {
		name   string
		parent string
		child  string
		want   bool
	}{
		{"SamePath", "/a", "/a", false},
		{"Child", "/a", "/a/b", true},
		{"DifferentTree", "/a", "/b", false},
		{"ParentNotChild", "/a/b", "/a", false},
		{"DeeperChild", "/a", "/a/b/c", true},
		{"PrefixButNotSubpath", "/a/b", "/a/bc", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSubpath(tt.parent, tt.child)
			if got != tt.want {
				t.Errorf("isSubpath(%q, %q) = %v, want %v", tt.parent, tt.child, got, tt.want)
			}
		})
	}
}

func TestLockProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("flock not available on Windows")
	}

	tempDir := t.TempDir()
	store := NewStore(tempDir)

	lock, err := store.LockProject("test-project")
	if err != nil {
		t.Fatalf("lock project: %v", err)
	}

	if err := lock.Close(); err != nil {
		t.Fatalf("unlock project: %v", err)
	}
}

func TestLockProject_BlocksConcurrentAccess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("flock not available on Windows")
	}

	tempDir := t.TempDir()
	store := NewStore(tempDir)

	// Acquire first lock
	lock1, err := store.LockProject("test-project")
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	defer lock1.Close()

	// Try non-blocking lock to verify the file is locked
	lockPath := filepath.Join(tempDir, "projects", "test-project", "project.lock")
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		t.Fatalf("open lock file: %v", err)
	}
	defer file.Close()

	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		t.Fatal("expected non-blocking lock to fail while first lock is held")
	}
}

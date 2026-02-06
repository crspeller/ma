package coordinator

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	co "github.com/christopher/co"
	"github.com/christopher/co/testutil"
)

func TestCopyWorkspaceFiles_File(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repoDir := filepath.Join(baseDir, "repo1")
	worktreeDir := filepath.Join(baseDir, "workspaces", "test-proj", "feature-1", "repo1")

	srcPath := filepath.Join(repoDir, "shared", "config.txt")
	testutil.WriteFile(t, srcPath, "config-data")

	if err := os.MkdirAll(worktreeDir, 0755); err != nil {
		t.Fatalf("create worktree dir: %v", err)
	}

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: baseDir,
		CopyPath: "shared/config.txt",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoDir, DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: worktreeDir,
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	coord := New(nil, nil)
	result, err := coord.CopyWorkspaceFiles(ctx, proj, "feature-1")
	if err != nil {
		t.Fatalf("CopyWorkspaceFiles failed: %v", err)
	}

	if result.Copied != 1 {
		t.Errorf("expected 1 repo copied, got %d", result.Copied)
	}
	if result.Skipped != 0 {
		t.Errorf("expected 0 skipped, got %d", result.Skipped)
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %v", result.Errors)
	}

	dstPath := filepath.Join(worktreeDir, "shared", "config.txt")
	testutil.AssertFileContains(t, dstPath, "config-data")
}

func TestCopyWorkspaceFiles_Directory(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repoDir := filepath.Join(baseDir, "repo1")
	worktreeDir := filepath.Join(baseDir, "workspaces", "test-proj", "feature-1", "repo1")

	testutil.WriteFile(t, filepath.Join(repoDir, "shared", "config.txt"), "config-data")
	testutil.WriteFile(t, filepath.Join(repoDir, "shared", "nested", "more.txt"), "more-data")

	if err := os.MkdirAll(worktreeDir, 0755); err != nil {
		t.Fatalf("create worktree dir: %v", err)
	}

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: baseDir,
		CopyPath: "shared",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoDir, DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: worktreeDir,
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	coord := New(nil, nil)
	result, err := coord.CopyWorkspaceFiles(ctx, proj, "feature-1")
	if err != nil {
		t.Fatalf("CopyWorkspaceFiles failed: %v", err)
	}

	if result.Copied != 1 {
		t.Errorf("expected 1 repo copied, got %d", result.Copied)
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %v", result.Errors)
	}

	testutil.AssertFileContains(t, filepath.Join(worktreeDir, "shared", "config.txt"), "config-data")
	testutil.AssertFileContains(t, filepath.Join(worktreeDir, "shared", "nested", "more.txt"), "more-data")
}

func TestCopyWorkspaceFiles_NoCopyPath(t *testing.T) {
	ctx := context.Background()
	proj := &co.Project{Name: "test-proj"}

	coord := New(nil, nil)
	_, err := coord.CopyWorkspaceFiles(ctx, proj, "feature-1")
	if err != ErrNoCopyPath {
		t.Errorf("expected ErrNoCopyPath, got %v", err)
	}
}

func TestCopyWorkspaceFiles_WorkspaceNotFound(t *testing.T) {
	ctx := context.Background()
	proj := &co.Project{
		Name:     "test-proj",
		CopyPath: "shared/config.txt",
	}

	coord := New(nil, nil)
	_, err := coord.CopyWorkspaceFiles(ctx, proj, "missing")
	if err != co.ErrWorkspaceNotFound {
		t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
	}
}

func TestCopyWorkspaceFiles_SkipsNonCreatedRepo(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repo1Dir := filepath.Join(baseDir, "repo1")
	repo2Dir := filepath.Join(baseDir, "repo2")
	worktree1Dir := filepath.Join(baseDir, "workspaces", "test-proj", "feature-1", "repo1")

	testutil.WriteFile(t, filepath.Join(repo1Dir, "shared", "config.txt"), "config-data")
	if err := os.MkdirAll(worktree1Dir, 0755); err != nil {
		t.Fatalf("create worktree dir: %v", err)
	}

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: baseDir,
		CopyPath: "shared/config.txt",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repo1Dir, DefaultBranch: "main"},
			{Name: "repo2", Path: repo2Dir, DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				RepoStates: map[string]co.RepoState{
					"repo1": {WorktreePath: worktree1Dir, Status: co.RepoStatusCreated},
					"repo2": {Status: co.RepoStatusFailed},
				},
			},
		},
	}

	coord := New(nil, nil)
	result, err := coord.CopyWorkspaceFiles(ctx, proj, "feature-1")
	if err != nil {
		t.Fatalf("CopyWorkspaceFiles failed: %v", err)
	}
	if result.Copied != 1 {
		t.Errorf("expected 1 copied, got %d", result.Copied)
	}
	if result.Skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", result.Skipped)
	}
}

func TestCopyWorkspaceFiles_SkipsMissingSource(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repoDir := filepath.Join(baseDir, "repo1")
	worktreeDir := filepath.Join(baseDir, "workspaces", "test-proj", "feature-1", "repo1")

	// Create repo dir but NOT the source file
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatalf("create repo dir: %v", err)
	}
	if err := os.MkdirAll(worktreeDir, 0755); err != nil {
		t.Fatalf("create worktree dir: %v", err)
	}

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: baseDir,
		CopyPath: "shared/config.txt",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoDir, DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				RepoStates: map[string]co.RepoState{
					"repo1": {WorktreePath: worktreeDir, Status: co.RepoStatusCreated},
				},
			},
		},
	}

	coord := New(nil, nil)
	result, err := coord.CopyWorkspaceFiles(ctx, proj, "feature-1")
	if err != nil {
		t.Fatalf("CopyWorkspaceFiles failed: %v", err)
	}
	if result.Copied != 0 {
		t.Errorf("expected 0 copied, got %d", result.Copied)
	}
	if result.Skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", result.Skipped)
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %v", result.Errors)
	}
}

func TestCopyWorkspaceFiles_RepoNotInStates(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repoDir := filepath.Join(baseDir, "repo1")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatalf("create repo dir: %v", err)
	}

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: baseDir,
		CopyPath: "shared/config.txt",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoDir, DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name:       "feature-1",
				RepoStates: map[string]co.RepoState{},
			},
		},
	}

	coord := New(nil, nil)
	result, err := coord.CopyWorkspaceFiles(ctx, proj, "feature-1")
	if err != nil {
		t.Fatalf("CopyWorkspaceFiles failed: %v", err)
	}
	if result.Skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", result.Skipped)
	}
}

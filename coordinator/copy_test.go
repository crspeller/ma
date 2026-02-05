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

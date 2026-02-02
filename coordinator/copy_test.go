package coordinator

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	co "github.com/christopher/co"
	"github.com/christopher/co/testutil"
)

func TestCopyProjectFiles_File(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repoDir := filepath.Join(baseDir, "repo1")
	worktreeDir := filepath.Join(baseDir, "projects", "test-ws", "feature-1", "repo1")

	srcPath := filepath.Join(repoDir, "shared", "config.txt")
	testutil.WriteFile(t, srcPath, "config-data")

	if err := os.MkdirAll(worktreeDir, 0755); err != nil {
		t.Fatalf("create worktree dir: %v", err)
	}

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: baseDir,
		CopyPath: "shared/config.txt",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoDir, DefaultBranch: "main"},
		},
		Projects: []co.Project{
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
	result, err := coord.CopyProjectFiles(ctx, ws, "feature-1")
	if err != nil {
		t.Fatalf("CopyProjectFiles failed: %v", err)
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

func TestCopyProjectFiles_Directory(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()

	repoDir := filepath.Join(baseDir, "repo1")
	worktreeDir := filepath.Join(baseDir, "projects", "test-ws", "feature-1", "repo1")

	testutil.WriteFile(t, filepath.Join(repoDir, "shared", "config.txt"), "config-data")
	testutil.WriteFile(t, filepath.Join(repoDir, "shared", "nested", "more.txt"), "more-data")

	if err := os.MkdirAll(worktreeDir, 0755); err != nil {
		t.Fatalf("create worktree dir: %v", err)
	}

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: baseDir,
		CopyPath: "shared",
		Repositories: []co.Repository{
			{Name: "repo1", Path: repoDir, DefaultBranch: "main"},
		},
		Projects: []co.Project{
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
	result, err := coord.CopyProjectFiles(ctx, ws, "feature-1")
	if err != nil {
		t.Fatalf("CopyProjectFiles failed: %v", err)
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

func TestCopyProjectFiles_NoCopyPath(t *testing.T) {
	ctx := context.Background()
	ws := &co.Workspace{Name: "test-ws"}

	coord := New(nil, nil)
	_, err := coord.CopyProjectFiles(ctx, ws, "feature-1")
	if err != ErrNoCopyPath {
		t.Errorf("expected ErrNoCopyPath, got %v", err)
	}
}

func TestCopyProjectFiles_ProjectNotFound(t *testing.T) {
	ctx := context.Background()
	ws := &co.Workspace{
		Name:     "test-ws",
		CopyPath: "shared/config.txt",
	}

	coord := New(nil, nil)
	_, err := coord.CopyProjectFiles(ctx, ws, "missing")
	if err != co.ErrProjectNotFound {
		t.Errorf("expected ErrProjectNotFound, got %v", err)
	}
}

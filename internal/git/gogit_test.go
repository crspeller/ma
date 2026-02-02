package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// setupTestRepo creates a temporary git repository for testing.
// Git config is set locally (not globally) to avoid affecting the user's system.
func setupTestRepo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	// Initialize git repo
	runGitCmd(t, dir, "init")
	// Set local config only (no --global flag means local to this repo)
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test User")

	// Create initial commit
	readmePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readmePath, []byte("# Test Repo\n"), 0644); err != nil {
		t.Fatalf("write readme: %v", err)
	}

	runGitCmd(t, dir, "add", ".")
	runGitCmd(t, dir, "commit", "-m", "Initial commit")

	return dir
}

func setupTestRepoAt(t *testing.T, dir string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir repo dir: %v", err)
	}

	// Initialize git repo
	runGitCmd(t, dir, "init")
	// Set local config only (no --global flag means local to this repo)
	runGitCmd(t, dir, "config", "user.email", "test@example.com")
	runGitCmd(t, dir, "config", "user.name", "Test User")

	// Create initial commit
	readmePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readmePath, []byte("# Test Repo\n"), 0644); err != nil {
		t.Fatalf("write readme: %v", err)
	}

	runGitCmd(t, dir, "add", ".")
	runGitCmd(t, dir, "commit", "-m", "Initial commit")
}

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\nOutput: %s", args, err, output)
	}
	return string(output)
}

func TestGoGitOpener_Open(t *testing.T) {
	repoPath := setupTestRepo(t)
	opener := NewGoGitOpener()
	ctx := context.Background()

	t.Run("ValidRepo", func(t *testing.T) {
		repo, err := opener.Open(ctx, repoPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.Path() != repoPath {
			t.Errorf("path: expected %s, got %s", repoPath, repo.Path())
		}
	})

	t.Run("InvalidRepo", func(t *testing.T) {
		_, err := opener.Open(ctx, t.TempDir())
		if err == nil {
			t.Error("expected error for non-git directory")
		}
	})
}

func TestGoGitOpener_Open_Worktree(t *testing.T) {
	repoPath := setupTestRepo(t)
	worktreePath := filepath.Join(t.TempDir(), "worktree")
	runGitCmd(t, repoPath, "worktree", "add", "-b", "wt-branch", worktreePath)

	opener := NewGoGitOpener()
	ctx := context.Background()

	repo, err := opener.Open(ctx, worktreePath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.Path() != worktreePath {
		t.Errorf("path: expected %s, got %s", worktreePath, repo.Path())
	}
}

func TestGoGitOpener_Discover(t *testing.T) {
	// Create a workspace with two repos
	wsDir := t.TempDir()

	// Create repo1
	repo1Dir := filepath.Join(wsDir, "repo1")
	if err := os.MkdirAll(repo1Dir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	runGitCmd(t, repo1Dir, "init")

	// Create repo2
	repo2Dir := filepath.Join(wsDir, "repo2")
	if err := os.MkdirAll(repo2Dir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	runGitCmd(t, repo2Dir, "init")

	// Create a non-repo directory
	nonRepoDir := filepath.Join(wsDir, "not-a-repo")
	if err := os.MkdirAll(nonRepoDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	opener := NewGoGitOpener()
	ctx := context.Background()

	repos, err := opener.Discover(ctx, wsDir)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}

	if len(repos) != 2 {
		t.Errorf("expected 2 repos, got %d", len(repos))
	}

	// Check that both repos are found
	found := make(map[string]bool)
	for _, r := range repos {
		found[filepath.Base(r)] = true
	}
	if !found["repo1"] {
		t.Error("repo1 not found")
	}
	if !found["repo2"] {
		t.Error("repo2 not found")
	}
}

func TestGoGitOpener_Discover_Worktrees(t *testing.T) {
	wsDir := t.TempDir()

	repoDir := filepath.Join(wsDir, "repo1")
	setupTestRepoAt(t, repoDir)

	worktreeDir := filepath.Join(wsDir, "repo1-wt")
	runGitCmd(t, repoDir, "worktree", "add", "-b", "wt-branch", worktreeDir)

	opener := NewGoGitOpener()
	ctx := context.Background()

	repos, err := opener.Discover(ctx, wsDir)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}

	found := make(map[string]bool)
	for _, r := range repos {
		found[filepath.Base(r)] = true
	}
	if !found["repo1"] {
		t.Error("repo1 not found")
	}
	if !found["repo1-wt"] {
		t.Error("repo1-wt not found")
	}
}

func TestGoGitRepository_DefaultBranch(t *testing.T) {
	repoPath := setupTestRepo(t)
	opener := NewGoGitOpener()
	ctx := context.Background()

	repo, err := opener.Open(ctx, repoPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	branch, err := repo.DefaultBranch(ctx)
	if err != nil {
		t.Fatalf("default branch: %v", err)
	}

	// Should be either "main" or "master" depending on git version
	if branch != "main" && branch != "master" {
		t.Errorf("expected main or master, got %s", branch)
	}
}

func TestGoGitRepository_Head(t *testing.T) {
	repoPath := setupTestRepo(t)
	opener := NewGoGitOpener()
	ctx := context.Background()

	repo, err := opener.Open(ctx, repoPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	head, err := repo.Head(ctx)
	if err != nil {
		t.Fatalf("head: %v", err)
	}

	// Should be a 40-character hex string
	if len(head) != 40 {
		t.Errorf("expected 40-char hash, got %s", head)
	}
}

func TestGoGitRepository_IsDirty(t *testing.T) {
	repoPath := setupTestRepo(t)
	opener := NewGoGitOpener()
	ctx := context.Background()

	repo, err := opener.Open(ctx, repoPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Run("CleanRepo", func(t *testing.T) {
		dirty, err := repo.IsDirty(ctx)
		if err != nil {
			t.Fatalf("is dirty: %v", err)
		}
		if dirty {
			t.Error("expected clean repo")
		}
	})

	t.Run("DirtyRepo", func(t *testing.T) {
		// Create untracked file
		if err := os.WriteFile(filepath.Join(repoPath, "new.txt"), []byte("new"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		dirty, err := repo.IsDirty(ctx)
		if err != nil {
			t.Fatalf("is dirty: %v", err)
		}
		if !dirty {
			t.Error("expected dirty repo")
		}
	})
}

func TestGoGitRepository_BranchOperations(t *testing.T) {
	repoPath := setupTestRepo(t)
	opener := NewGoGitOpener()
	ctx := context.Background()

	repo, err := opener.Open(ctx, repoPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Run("CreateAndDeleteBranch", func(t *testing.T) {
		// Create branch
		err := repo.CreateBranch(ctx, "feature-test", CreateBranchOptions{})
		if err != nil {
			t.Fatalf("create branch: %v", err)
		}

		// Check exists
		exists, err := repo.BranchExists(ctx, "feature-test")
		if err != nil {
			t.Fatalf("branch exists: %v", err)
		}
		if !exists {
			t.Error("expected branch to exist")
		}

		// Delete branch
		err = repo.DeleteBranch(ctx, "feature-test", false)
		if err != nil {
			t.Fatalf("delete branch: %v", err)
		}

		// Check not exists
		exists, err = repo.BranchExists(ctx, "feature-test")
		if err != nil {
			t.Fatalf("branch exists: %v", err)
		}
		if exists {
			t.Error("expected branch to not exist")
		}
	})
}

func TestGoGitRepository_WorktreeOperations(t *testing.T) {
	repoPath := setupTestRepo(t)
	opener := NewGoGitOpener()
	ctx := context.Background()

	repo, err := opener.Open(ctx, repoPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	worktreePath := filepath.Join(t.TempDir(), "worktree")

	t.Run("CreateWorktree", func(t *testing.T) {
		err := repo.CreateWorktree(ctx, worktreePath, "wt-branch", WorktreeOptions{
			CreateBranch: true,
		})
		if err != nil {
			t.Fatalf("create worktree: %v", err)
		}

		// Verify worktree exists
		if _, err := os.Stat(worktreePath); err != nil {
			t.Errorf("worktree directory should exist: %v", err)
		}

		// Verify branch was created
		exists, err := repo.BranchExists(ctx, "wt-branch")
		if err != nil {
			t.Fatalf("branch exists: %v", err)
		}
		if !exists {
			t.Error("branch should exist")
		}
	})

	t.Run("ListWorktrees", func(t *testing.T) {
		worktrees, err := repo.ListWorktrees(ctx)
		if err != nil {
			t.Fatalf("list worktrees: %v", err)
		}

		// Should have main worktree + our new one
		if len(worktrees) < 2 {
			t.Errorf("expected at least 2 worktrees, got %d", len(worktrees))
		}

		// Find our worktree
		var found bool
		for _, wt := range worktrees {
			if wt.Path == worktreePath {
				found = true
				if wt.Branch != "wt-branch" {
					t.Errorf("worktree branch: expected wt-branch, got %s", wt.Branch)
				}
			}
		}
		if !found {
			t.Error("our worktree not found in list")
		}
	})

	t.Run("RemoveWorktree", func(t *testing.T) {
		err := repo.RemoveWorktree(ctx, worktreePath)
		if err != nil {
			t.Fatalf("remove worktree: %v", err)
		}

		// Verify directory is gone
		if _, err := os.Stat(worktreePath); !os.IsNotExist(err) {
			t.Error("worktree directory should be removed")
		}
	})
}

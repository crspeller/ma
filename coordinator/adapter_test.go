package coordinator_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/testutil"
)

func openRepoViaAdapter(t *testing.T, repoPath string) coordinator.GitRepository {
	t.Helper()
	opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
	repo, err := opener.Open(context.Background(), repoPath)
	if err != nil {
		t.Fatalf("open repo via adapter: %v", err)
	}
	return repo
}

func TestGitOpenerAdapter_Open(t *testing.T) {
	ctx := context.Background()
	opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())

	t.Run("ValidRepo", func(t *testing.T) {
		repoPath := testutil.CreateTestRepo(t, "repo1")
		repo, err := opener.Open(ctx, repoPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.Path() != repoPath {
			t.Errorf("expected path %s, got %s", repoPath, repo.Path())
		}
	})

	t.Run("InvalidPath", func(t *testing.T) {
		_, err := opener.Open(ctx, "/nonexistent/path")
		if err == nil {
			t.Fatal("expected error for invalid path")
		}
	})
}

func TestGitOpenerAdapter_Discover(t *testing.T) {
	wsDir := testutil.CreateTestWorkspace(t, "repo1", "repo2")
	opener := coordinator.NewGitOpenerAdapter(git.NewGoGitOpener())
	ctx := context.Background()

	repos, err := opener.Discover(ctx, wsDir)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}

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

func TestGitRepoAdapter_BranchOperations(t *testing.T) {
	repoPath := testutil.CreateTestRepo(t, "repo1")
	repo := openRepoViaAdapter(t, repoPath)
	ctx := context.Background()

	defaultBranch, err := repo.DefaultBranch(ctx)
	if err != nil {
		t.Fatalf("default branch: %v", err)
	}

	t.Run("CreateAndDelete", func(t *testing.T) {
		err := repo.CreateBranch(ctx, "feature-test", defaultBranch, false)
		if err != nil {
			t.Fatalf("create branch: %v", err)
		}

		exists, err := repo.BranchExists(ctx, "feature-test")
		if err != nil {
			t.Fatalf("branch exists: %v", err)
		}
		if !exists {
			t.Error("expected branch to exist")
		}

		err = repo.DeleteBranch(ctx, "feature-test", false)
		if err != nil {
			t.Fatalf("delete branch: %v", err)
		}

		exists, err = repo.BranchExists(ctx, "feature-test")
		if err != nil {
			t.Fatalf("branch exists after delete: %v", err)
		}
		if exists {
			t.Error("expected branch to not exist after delete")
		}
	})

	t.Run("CreateWithBaseBranch", func(t *testing.T) {
		err := repo.CreateBranch(ctx, "base", defaultBranch, false)
		if err != nil {
			t.Fatalf("create base: %v", err)
		}

		err = repo.CreateBranch(ctx, "derived", "base", false)
		if err != nil {
			t.Fatalf("create derived: %v", err)
		}

		exists, err := repo.BranchExists(ctx, "derived")
		if err != nil {
			t.Fatalf("branch exists: %v", err)
		}
		if !exists {
			t.Error("expected derived branch to exist")
		}
	})
}

func TestGitRepoAdapter_HeadAndDefaultBranch(t *testing.T) {
	repoPath := testutil.CreateTestRepo(t, "repo1")
	repo := openRepoViaAdapter(t, repoPath)
	ctx := context.Background()

	head, err := repo.Head(ctx)
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	if len(head) != 40 {
		t.Errorf("expected 40-char hash, got %q (len %d)", head, len(head))
	}

	branch, err := repo.DefaultBranch(ctx)
	if err != nil {
		t.Fatalf("default branch: %v", err)
	}
	if branch != "main" && branch != "master" {
		t.Errorf("expected main or master, got %q", branch)
	}
}

func TestGitRepoAdapter_IsDirty(t *testing.T) {
	repoPath := testutil.CreateTestRepo(t, "repo1")
	repo := openRepoViaAdapter(t, repoPath)
	ctx := context.Background()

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

func TestGitRepoAdapter_WorktreeOperations(t *testing.T) {
	repoPath := testutil.CreateTestRepo(t, "repo1")
	repo := openRepoViaAdapter(t, repoPath)
	ctx := context.Background()
	worktreePath := filepath.Join(t.TempDir(), "worktree")

	t.Run("CreateWorktree", func(t *testing.T) {
		err := repo.CreateWorktree(ctx, worktreePath, "wt-branch", coordinator.WorktreeOptions{
			CreateBranch: true,
		})
		if err != nil {
			t.Fatalf("create worktree: %v", err)
		}
		if _, err := os.Stat(worktreePath); err != nil {
			t.Errorf("worktree directory should exist: %v", err)
		}
	})

	t.Run("RemoveWorktree", func(t *testing.T) {
		err := repo.RemoveWorktree(ctx, worktreePath, true)
		if err != nil {
			t.Fatalf("remove worktree: %v", err)
		}
		if _, err := os.Stat(worktreePath); !os.IsNotExist(err) {
			t.Error("worktree directory should be removed")
		}
	})
}

func TestGitRepoAdapter_RemoteBranchExists(t *testing.T) {
	repoPath := testutil.CreateTestRepo(t, "repo1")
	repo := openRepoViaAdapter(t, repoPath)
	ctx := context.Background()

	exists, err := repo.RemoteBranchExists(ctx, "nonexistent")
	if err != nil {
		t.Fatalf("remote branch exists: %v", err)
	}
	if exists {
		t.Error("expected false for nonexistent remote branch")
	}
}

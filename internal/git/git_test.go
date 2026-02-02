package git

import (
	"context"
	"testing"
)

func TestMockRepository(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository("/test/repo", "main", "abc123")

	t.Run("DefaultBranch", func(t *testing.T) {
		branch, err := repo.DefaultBranch(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if branch != "main" {
			t.Errorf("expected main, got %s", branch)
		}
	})

	t.Run("Head", func(t *testing.T) {
		head, err := repo.Head(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if head != "abc123" {
			t.Errorf("expected abc123, got %s", head)
		}
	})

	t.Run("Path", func(t *testing.T) {
		if repo.Path() != "/test/repo" {
			t.Errorf("expected /test/repo, got %s", repo.Path())
		}
	})

	t.Run("IsDirty", func(t *testing.T) {
		dirty, err := repo.IsDirty(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dirty {
			t.Error("expected not dirty")
		}

		repo.SetDirty(true)
		dirty, err = repo.IsDirty(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !dirty {
			t.Error("expected dirty")
		}
	})

	t.Run("BranchOperations", func(t *testing.T) {
		// Default branch should exist
		exists, err := repo.BranchExists(ctx, "main")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !exists {
			t.Error("expected main branch to exist")
		}

		// Create a new branch
		err = repo.CreateBranch(ctx, "feature", CreateBranchOptions{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		exists, err = repo.BranchExists(ctx, "feature")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !exists {
			t.Error("expected feature branch to exist")
		}

		// Delete the branch
		err = repo.DeleteBranch(ctx, "feature", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		exists, err = repo.BranchExists(ctx, "feature")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if exists {
			t.Error("expected feature branch to not exist")
		}
	})

	t.Run("WorktreeOperations", func(t *testing.T) {
		// Create worktree
		err := repo.CreateWorktree(ctx, "/test/worktree", "wt-branch", WorktreeOptions{
			CreateBranch: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// List worktrees
		worktrees, err := repo.ListWorktrees(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(worktrees) != 1 {
			t.Errorf("expected 1 worktree, got %d", len(worktrees))
		}
		if worktrees[0].Path != "/test/worktree" {
			t.Errorf("expected /test/worktree, got %s", worktrees[0].Path)
		}

		// Branch should have been created
		exists, _ := repo.BranchExists(ctx, "wt-branch")
		if !exists {
			t.Error("expected wt-branch to exist")
		}

		// Remove worktree
		err = repo.RemoveWorktree(ctx, "/test/worktree")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		worktrees, _ = repo.ListWorktrees(ctx)
		if len(worktrees) != 0 {
			t.Errorf("expected 0 worktrees, got %d", len(worktrees))
		}
	})
}

func TestMockOpener(t *testing.T) {
	ctx := context.Background()
	opener := NewMockOpener()

	repo1 := NewMockRepository("/test/repo1", "main", "abc123")
	repo2 := NewMockRepository("/test/repo2", "master", "def456")

	opener.AddRepo(repo1)
	opener.AddRepo(repo2)

	t.Run("Open", func(t *testing.T) {
		r, err := opener.Open(ctx, "/test/repo1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if r.Path() != "/test/repo1" {
			t.Errorf("expected /test/repo1, got %s", r.Path())
		}
	})

	t.Run("OpenNotFound", func(t *testing.T) {
		_, err := opener.Open(ctx, "/test/nonexistent")
		if err == nil {
			t.Error("expected error for nonexistent repo")
		}
	})

	t.Run("Discover", func(t *testing.T) {
		paths, err := opener.Discover(ctx, "/test")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(paths) != 2 {
			t.Errorf("expected 2 paths, got %d", len(paths))
		}
	})
}

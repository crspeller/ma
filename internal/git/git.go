package git

import "context"

// WorktreeOptions for creating worktrees
type WorktreeOptions struct {
	CreateBranch bool   // Create the branch if it doesn't exist
	BaseBranch   string // Branch to base new branch on (if CreateBranch is true)
}

// CreateBranchOptions for creating branches
type CreateBranchOptions struct {
	BaseBranch string // Branch to base new branch on
	Force      bool   // Force creation (overwrite if exists)
}

// Worktree represents a git worktree
type Worktree struct {
	Path   string
	Branch string
	Head   string // commit hash
}

// Repository interface for git operations on a single repo
type Repository interface {
	// Worktree operations
	CreateWorktree(ctx context.Context, path, branch string, opts WorktreeOptions) error
	RemoveWorktree(ctx context.Context, path string, force bool) error
	ListWorktrees(ctx context.Context) ([]Worktree, error)

	// Branch operations
	CreateBranch(ctx context.Context, name string, opts CreateBranchOptions) error
	DeleteBranch(ctx context.Context, name string, force bool) error
	BranchExists(ctx context.Context, name string) (bool, error)
	RemoteBranchExists(ctx context.Context, name string) (bool, error)

	// Remote
	Fetch(ctx context.Context) error

	// Info
	DefaultBranch(ctx context.Context) (string, error)
	Head(ctx context.Context) (string, error) // returns current commit hash
	IsDirty(ctx context.Context) (bool, error)
	Path() string
}

// Opener interface for opening and discovering repositories
type Opener interface {
	Open(ctx context.Context, path string) (Repository, error)
	Discover(ctx context.Context, rootPath string) ([]string, error) // Find git repos
}

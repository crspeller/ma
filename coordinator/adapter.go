package coordinator

import (
	"context"

	"github.com/christopher/co/internal/git"
)

// gitRepoAdapter adapts git.Repository to GitRepository interface.
type gitRepoAdapter struct {
	repo git.Repository
}

func (a *gitRepoAdapter) CreateWorktree(ctx context.Context, path, branch string, opts WorktreeOptions) error {
	return a.repo.CreateWorktree(ctx, path, branch, git.WorktreeOptions{
		CreateBranch: opts.CreateBranch,
		BaseBranch:   opts.BaseBranch,
	})
}

func (a *gitRepoAdapter) RemoveWorktree(ctx context.Context, path string, force bool) error {
	return a.repo.RemoveWorktree(ctx, path, force)
}

func (a *gitRepoAdapter) CreateBranch(ctx context.Context, name string, baseBranch string, force bool) error {
	return a.repo.CreateBranch(ctx, name, git.CreateBranchOptions{
		BaseBranch: baseBranch,
		Force:      force,
	})
}

func (a *gitRepoAdapter) DeleteBranch(ctx context.Context, name string, force bool) error {
	return a.repo.DeleteBranch(ctx, name, force)
}

func (a *gitRepoAdapter) BranchExists(ctx context.Context, name string) (bool, error) {
	return a.repo.BranchExists(ctx, name)
}

func (a *gitRepoAdapter) RemoteBranchExists(ctx context.Context, name string) (bool, error) {
	return a.repo.RemoteBranchExists(ctx, name)
}

func (a *gitRepoAdapter) Fetch(ctx context.Context) error {
	return a.repo.Fetch(ctx)
}

func (a *gitRepoAdapter) DefaultBranch(ctx context.Context) (string, error) {
	return a.repo.DefaultBranch(ctx)
}

func (a *gitRepoAdapter) Head(ctx context.Context) (string, error) {
	return a.repo.Head(ctx)
}

func (a *gitRepoAdapter) IsDirty(ctx context.Context) (bool, error) {
	return a.repo.IsDirty(ctx)
}

func (a *gitRepoAdapter) Path() string {
	return a.repo.Path()
}

// GitOpenerAdapter adapts git.Opener to GitOpener interface.
type GitOpenerAdapter struct {
	opener git.Opener
}

// NewGitOpenerAdapter creates an adapter that wraps a git.Opener to satisfy GitOpener.
func NewGitOpenerAdapter(opener git.Opener) *GitOpenerAdapter {
	return &GitOpenerAdapter{opener: opener}
}

func (a *GitOpenerAdapter) Open(ctx context.Context, path string) (GitRepository, error) {
	repo, err := a.opener.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return &gitRepoAdapter{repo: repo}, nil
}

func (a *GitOpenerAdapter) Discover(ctx context.Context, rootPath string) ([]string, error) {
	return a.opener.Discover(ctx, rootPath)
}

// StoreAdapter adapts storage.Store to Store interface.
// Since storage.Store already has all the required methods with matching signatures,
// we can use a type alias or simple wrapper.
type StoreAdapter struct {
	store interface {
		SaveWorkspace(ws interface{}) error
		LoadWorkspace(name string) (interface{}, error)
		FindWorkspaceByPath(path string) (interface{}, error)
		ProjectsPath(workspaceName string) string
		WorkspacePath(name string) string
	}
}

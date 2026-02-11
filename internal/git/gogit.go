package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var (
	_ Repository = (*GoGitRepository)(nil)
	_ Opener     = (*GoGitOpener)(nil)
)

// GoGitRepository implements Repository using git CLI commands
// We use the git CLI instead of go-git because go-git has limited worktree support
type GoGitRepository struct {
	repoPath string
}

// GoGitOpener implements Opener using git CLI
type GoGitOpener struct{}

// NewGoGitOpener creates a new GoGitOpener
func NewGoGitOpener() *GoGitOpener {
	return &GoGitOpener{}
}

func (o *GoGitOpener) Open(ctx context.Context, path string) (Repository, error) {
	// Verify it's a git repository
	gitDir := filepath.Join(path, ".git")
	info, err := os.Stat(gitDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("not a git repository: %s", path)
		}
		return nil, fmt.Errorf("stat .git: %w", err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a git repository: %s", path)
	}
	return &GoGitRepository{repoPath: path}, nil
}

func (o *GoGitOpener) Discover(ctx context.Context, rootPath string) ([]string, error) {
	var repos []string
	entries, err := os.ReadDir(rootPath)
	if err != nil {
		return nil, fmt.Errorf("read directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subPath := filepath.Join(rootPath, entry.Name())
		gitDir := filepath.Join(subPath, ".git")
		if info, err := os.Stat(gitDir); err == nil {
			if info.IsDir() || info.Mode().IsRegular() {
				repos = append(repos, subPath)
			}
		}
	}
	return repos, nil
}

func (r *GoGitRepository) Path() string {
	return r.repoPath
}

func (r *GoGitRepository) runGit(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, string(output))
	}
	return strings.TrimSpace(string(output)), nil
}

func (r *GoGitRepository) CreateWorktree(ctx context.Context, path, branch string, opts WorktreeOptions) error {
	args := []string{"worktree", "add"}
	if opts.CreateBranch {
		if opts.BaseBranch != "" {
			args = append(args, "-b", branch, path, opts.BaseBranch)
		} else {
			args = append(args, "-b", branch, path)
		}
	} else {
		args = append(args, path, branch)
	}
	_, err := r.runGit(ctx, args...)
	return err
}

func (r *GoGitRepository) RemoveWorktree(ctx context.Context, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	_, err := r.runGit(ctx, args...)
	return err
}

func (r *GoGitRepository) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	output, err := r.runGit(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var worktrees []Worktree
	var current Worktree
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			if current.Path != "" {
				worktrees = append(worktrees, current)
				current = Worktree{}
			}
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			current.Path = strings.TrimPrefix(line, "worktree ")
		} else if strings.HasPrefix(line, "HEAD ") {
			current.Head = strings.TrimPrefix(line, "HEAD ")
		} else if strings.HasPrefix(line, "branch ") {
			branch := strings.TrimPrefix(line, "branch ")
			branch = strings.TrimPrefix(branch, "refs/heads/")
			current.Branch = branch
		}
	}
	if current.Path != "" {
		worktrees = append(worktrees, current)
	}
	return worktrees, nil
}

func (r *GoGitRepository) CreateBranch(ctx context.Context, name, baseBranch string, force bool) error {
	args := []string{"branch"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, name)
	if baseBranch != "" {
		args = append(args, baseBranch)
	}
	_, err := r.runGit(ctx, args...)
	return err
}

func (r *GoGitRepository) DeleteBranch(ctx context.Context, name string, force bool) error {
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := r.runGit(ctx, "branch", flag, name)
	return err
}

func (r *GoGitRepository) BranchExists(ctx context.Context, name string) (bool, error) {
	_, err := r.runGit(ctx, "rev-parse", "--verify", "refs/heads/"+name)
	if err != nil {
		if strings.Contains(err.Error(), "exit status") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *GoGitRepository) RemoteBranchExists(ctx context.Context, name string) (bool, error) {
	_, err := r.runGit(ctx, "rev-parse", "--verify", "refs/remotes/origin/"+name)
	if err != nil {
		if strings.Contains(err.Error(), "exit status") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *GoGitRepository) Fetch(ctx context.Context) error {
	_, err := r.runGit(ctx, "fetch", "--quiet")
	if err != nil {
		// Non-fatal: repo may have no remote
		return nil
	}
	return nil
}

func (r *GoGitRepository) DefaultBranch(ctx context.Context) (string, error) {
	// Try to get the default branch from remote
	output, err := r.runGit(ctx, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err == nil {
		branch := strings.TrimPrefix(output, "refs/remotes/origin/")
		return branch, nil
	}
	// Fallback: check remote first (source of truth), then local
	for _, branch := range []string{"main", "master"} {
		if exists, err := r.RemoteBranchExists(ctx, branch); err == nil && exists {
			return branch, nil
		}
	}
	for _, branch := range []string{"main", "master"} {
		if exists, err := r.BranchExists(ctx, branch); err == nil && exists {
			return branch, nil
		}
	}
	// Last resort: get current branch
	return r.runGit(ctx, "rev-parse", "--abbrev-ref", "HEAD")
}

func (r *GoGitRepository) Head(ctx context.Context) (string, error) {
	return r.runGit(ctx, "rev-parse", "HEAD")
}

func (r *GoGitRepository) IsDirty(ctx context.Context) (bool, error) {
	output, err := r.runGit(ctx, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return output != "", nil
}

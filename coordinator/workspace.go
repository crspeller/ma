package coordinator

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	co "github.com/christopher/co"
	"github.com/christopher/co/internal/git"
)

// HookResult contains the result of running a post-create hook.
type HookResult struct {
	Command string
	Output  string
	Error   error
}

// CreateWorkspaceOptions contains options for creating a workspace.
type CreateWorkspaceOptions struct {
	FromWorkspace string // parent workspace name (empty = from default branch)
	BaseBranch    string // base branch for the new workspace (empty = default branch)
}

// CreateWorkspaceResult contains the result of workspace creation.
type CreateWorkspaceResult struct {
	Workspace   *co.Workspace
	FailedRepos []string
	CopyResult  *CopyResult
	HookResults []HookResult
}

// CreateWorkspace creates a new workspace by creating worktrees in all project repositories.
func (c *Coordinator) CreateWorkspace(ctx context.Context, proj *co.Project, name string, opts CreateWorkspaceOptions) (*CreateWorkspaceResult, error) {
	// Acquire project lock
	lock, err := c.Store.LockProject(proj.Name)
	if err != nil {
		return nil, fmt.Errorf("lock project: %w", err)
	}
	defer lock.Close()

	// Check if workspace already exists
	for _, w := range proj.Workspaces {
		if w.Name == name {
			return nil, co.ErrWorkspaceExists
		}
	}

	// Validate options
	if opts.FromWorkspace != "" && opts.BaseBranch != "" {
		return nil, fmt.Errorf("cannot use both --from and --base")
	}

	// Determine base branch and parent workspace
	var baseBranch string
	var parentWorkspace string
	parentBaseBranches := make(map[string]string)
	if opts.FromWorkspace != "" {
		// Find parent workspace
		var parent *co.Workspace
		for i := range proj.Workspaces {
			if proj.Workspaces[i].Name == opts.FromWorkspace {
				parent = &proj.Workspaces[i]
				break
			}
		}
		if parent == nil {
			return nil, co.ErrParentWorkspaceNotFound
		}
		parentWorkspace = opts.FromWorkspace
		// Use parent's branch as base
		for repoName, state := range parent.RepoStates {
			if state.BranchName == "" {
				continue
			}
			parentBaseBranches[repoName] = state.BranchName
			if baseBranch == "" {
				baseBranch = state.BranchName
			}
		}
	}

	// Create workspace
	branchName := "co/" + name
	if parentWorkspace != "" {
		branchName = "co/" + parentWorkspace + "--" + name
	}
	if opts.BaseBranch != "" {
		baseBranch = opts.BaseBranch
	}
	if baseBranch == "" {
		for _, repo := range proj.Repositories {
			if repo.DefaultBranch != "" {
				baseBranch = repo.DefaultBranch
				break
			}
		}
	}

	workspacePath := filepath.Join(c.Store.WorkspacesPath(proj.Name), name)

	workspace := co.Workspace{
		Name:            name,
		BaseBranch:      baseBranch,
		ParentWorkspace: parentWorkspace,
		Path:            workspacePath,
		RepoStates:      make(map[string]co.RepoState),
		CreatedAt:       time.Now(),
	}

	// Create worktrees for each repository
	var failedRepos []string
	for _, repo := range proj.Repositories {
		repoObj, err := c.Opener.Open(ctx, repo.Path)
		if err != nil {
			failedRepos = append(failedRepos, repo.Name)
			workspace.RepoStates[repo.Name] = co.RepoState{
				Status: co.RepoStatusFailed,
			}
			continue
		}

		worktreePath := filepath.Join(workspacePath, repo.Name)

		// Fetch latest remote state before branch detection
		if opts.FromWorkspace == "" && opts.BaseBranch == "" {
			repoObj.Fetch(ctx) // best-effort, errors ignored
		}

		// Determine the base for this worktree
		wtBaseBranch := ""
		if parentWorkspace != "" {
			wtBaseBranch = parentBaseBranches[repo.Name]
		} else if opts.BaseBranch != "" {
			wtBaseBranch = opts.BaseBranch
		}
		if wtBaseBranch == "" {
			wtBaseBranch = repo.DefaultBranch
			// Prefer remote tracking branch for a more up-to-date base
			if opts.FromWorkspace == "" && opts.BaseBranch == "" {
				if exists, _ := repoObj.RemoteBranchExists(ctx, repo.DefaultBranch); exists {
					wtBaseBranch = "origin/" + repo.DefaultBranch
				}
			}
		}

		// Branch detection: only when not using --from or --base
		createBranch := true
		if opts.FromWorkspace == "" && opts.BaseBranch == "" {
			if exists, err := repoObj.BranchExists(ctx, branchName); err == nil && exists {
				createBranch = false
			} else if remoteExists, err := repoObj.RemoteBranchExists(ctx, branchName); err == nil && remoteExists {
				wtBaseBranch = "origin/" + branchName
			} else if exists, err := repoObj.BranchExists(ctx, name); err == nil && exists {
				wtBaseBranch = name
			} else if remoteExists, err := repoObj.RemoteBranchExists(ctx, name); err == nil && remoteExists {
				wtBaseBranch = "origin/" + name
			}
		}

		err = repoObj.CreateWorktree(ctx, worktreePath, branchName, git.WorktreeOptions{
			CreateBranch: createBranch,
			BaseBranch:   wtBaseBranch,
		})
		if err != nil {
			failedRepos = append(failedRepos, repo.Name)
			workspace.RepoStates[repo.Name] = co.RepoState{
				Status: co.RepoStatusFailed,
			}
			continue
		}

		head, _ := repoObj.Head(ctx)
		workspace.RepoStates[repo.Name] = co.RepoState{
			WorktreePath: worktreePath,
			BranchName:   branchName,
			CommitHash:   head,
			Status:       co.RepoStatusCreated,
		}
	}

	// If all repos failed, don't save a broken workspace
	if len(failedRepos) > 0 && len(failedRepos) == len(proj.Repositories) {
		return nil, fmt.Errorf("all repositories failed to create worktrees")
	}

	// Save workspace to project
	proj.Workspaces = append(proj.Workspaces, workspace)
	if err := c.Store.SaveProject(proj); err != nil {
		return nil, fmt.Errorf("save project: %w", err)
	}

	// Auto-copy files if any copy paths are configured
	var copyResult *CopyResult
	if HasCopyPaths(proj) {
		copyResult, _ = c.CopyWorkspaceFiles(ctx, proj, name)
	}

	// Write inject files to workspace root
	for name, content := range proj.InjectFiles {
		dst := filepath.Join(workspace.Path, name)
		os.MkdirAll(filepath.Dir(dst), 0755)
		os.WriteFile(dst, []byte(content), 0644)
	}

	// Run post-create hooks
	hookEnv := append(os.Environ(),
		"CO_WORKSPACE_NAME="+name,
		"CO_WORKSPACE_PATH="+workspace.Path,
		"CO_PROJECT_NAME="+proj.Name,
		"CO_PROJECT_ROOT="+proj.RootPath,
	)
	var hookResults []HookResult
	for _, hookCmd := range proj.PostCreateHooks {
		// Auto-copy hook scripts from project root to workspace
		runCmd := hookCmd
		srcScript := filepath.Join(proj.RootPath, hookCmd)
		if info, err := os.Stat(srcScript); err == nil && !info.IsDir() {
			dstScript := filepath.Join(workspace.Path, hookCmd)
			os.MkdirAll(filepath.Dir(dstScript), 0755)
			copyFile(srcScript, dstScript)
			runCmd = "./" + hookCmd
		}

		cmd := exec.CommandContext(ctx, "sh", "-c", runCmd)
		cmd.Dir = workspace.Path
		cmd.Env = hookEnv
		output, err := cmd.CombinedOutput()
		hookResults = append(hookResults, HookResult{
			Command: hookCmd,
			Output:  string(output),
			Error:   err,
		})
	}

	return &CreateWorkspaceResult{
		Workspace:   &proj.Workspaces[len(proj.Workspaces)-1],
		FailedRepos: failedRepos,
		CopyResult:  copyResult,
		HookResults: hookResults,
	}, nil
}

// DeleteWorkspaceResult contains the result of workspace deletion.
type DeleteWorkspaceResult struct {
	FailedWorktrees  []string     // repos where worktree removal failed
	FailedBranches   []string     // repos where branch deletion failed
	FailedDirRemoval bool         // true if workspace directory removal failed
	HookResults      []HookResult // results of post-delete hooks
}

// DeleteWorkspace removes a workspace's worktrees and branches.
func (c *Coordinator) DeleteWorkspace(ctx context.Context, proj *co.Project, name string, force bool) (*DeleteWorkspaceResult, error) {
	// Acquire project lock
	lock, err := c.Store.LockProject(proj.Name)
	if err != nil {
		return nil, fmt.Errorf("lock project: %w", err)
	}
	defer lock.Close()

	// Find workspace
	var workspaceIdx int = -1
	var workspace *co.Workspace
	for i := range proj.Workspaces {
		if proj.Workspaces[i].Name == name {
			workspaceIdx = i
			workspace = &proj.Workspaces[i]
			break
		}
	}
	if workspace == nil {
		return nil, co.ErrWorkspaceNotFound
	}

	// Check for sub-workspaces
	for _, w := range proj.Workspaces {
		if w.ParentWorkspace == name {
			return nil, fmt.Errorf("workspace '%s' has sub-workspace '%s'; delete it first", name, w.Name)
		}
	}

	// Check for uncommitted changes unless force is set
	if !force {
		for repoName, state := range workspace.RepoStates {
			if state.Status != co.RepoStatusCreated {
				continue
			}
			// Open the worktree repo to check if dirty
			repoObj, err := c.Opener.Open(ctx, state.WorktreePath)
			if err != nil {
				// Can't open - skip dirty check for this repo
				continue
			}
			dirty, err := repoObj.IsDirty(ctx)
			if err != nil {
				return nil, fmt.Errorf("check dirty state of %s: %w (use --force to skip)", repoName, err)
			}
			if dirty {
				return nil, fmt.Errorf("%w: %s has uncommitted changes (use --force to override)", co.ErrWorkspaceDirty, repoName)
			}
		}
	}

	result := &DeleteWorkspaceResult{}

	// Run post-delete hooks (before cleanup, while workspace still exists)
	hookEnv := append(os.Environ(),
		"CO_WORKSPACE_NAME="+name,
		"CO_WORKSPACE_PATH="+workspace.Path,
		"CO_PROJECT_NAME="+proj.Name,
		"CO_PROJECT_ROOT="+proj.RootPath,
	)
	for _, hookCmd := range proj.PostDeleteHooks {
		cmd := exec.CommandContext(ctx, "sh", "-c", hookCmd)
		cmd.Dir = workspace.Path
		cmd.Env = hookEnv
		output, err := cmd.CombinedOutput()
		result.HookResults = append(result.HookResults, HookResult{
			Command: hookCmd,
			Output:  string(output),
			Error:   err,
		})
	}

	// Remove worktrees and branches
	for repoName, state := range workspace.RepoStates {
		if state.Status != co.RepoStatusCreated {
			continue
		}

		// Find the repo
		var repo co.Repository
		for _, r := range proj.Repositories {
			if r.Name == repoName {
				repo = r
				break
			}
		}

		repoObj, err := c.Opener.Open(ctx, repo.Path)
		if err != nil {
			result.FailedWorktrees = append(result.FailedWorktrees, repoName)
			continue
		}

		// Remove worktree
		if err := repoObj.RemoveWorktree(ctx, state.WorktreePath, force); err != nil {
			result.FailedWorktrees = append(result.FailedWorktrees, repoName)
		}

		// Delete branch
		if err := repoObj.DeleteBranch(ctx, state.BranchName, force); err != nil {
			result.FailedBranches = append(result.FailedBranches, repoName)
		}
	}

	// Remove workspace directory (verify path is under expected base first)
	expectedBase := c.Store.WorkspacesPath(proj.Name)
	rel, err := filepath.Rel(expectedBase, workspace.Path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		result.FailedDirRemoval = true
	} else if err := os.RemoveAll(workspace.Path); err != nil {
		result.FailedDirRemoval = true
	}

	// Only remove metadata if all cleanup succeeded
	hasFailures := len(result.FailedWorktrees) > 0 ||
		len(result.FailedBranches) > 0 ||
		result.FailedDirRemoval

	if hasFailures {
		return result, fmt.Errorf("workspace cleanup incomplete; not removing from project (retry with delete)")
	}

	// All cleanup succeeded — safe to remove metadata
	proj.Workspaces = append(proj.Workspaces[:workspaceIdx], proj.Workspaces[workspaceIdx+1:]...)
	if err := c.Store.SaveProject(proj); err != nil {
		return nil, fmt.Errorf("save project: %w", err)
	}

	return result, nil
}

// ListWorkspaces returns all workspaces in a project.
// This is a pure data operation with no I/O.
func (c *Coordinator) ListWorkspaces(proj *co.Project) []co.Workspace {
	return proj.Workspaces
}

// GetWorkspace returns a workspace by name.
func (c *Coordinator) GetWorkspace(proj *co.Project, name string) (*co.Workspace, error) {
	for i := range proj.Workspaces {
		if proj.Workspaces[i].Name == name {
			return &proj.Workspaces[i], nil
		}
	}
	return nil, co.ErrWorkspaceNotFound
}

package coordinator

import (
	"context"

	co "github.com/christopher/co"
)

// RepoStatus contains the status of a single repository.
type RepoStatus struct {
	Name   string
	Branch string
	Dirty  bool
	Error  string
}

// ProjectStatus contains the status of a project and its repositories.
type ProjectStatus struct {
	Project      *co.Project
	RepoStatuses []RepoStatus
}

// WorkspaceRepoStatus contains the status of a repository within a workspace.
type WorkspaceRepoStatus struct {
	Name         string
	Branch       string
	WorktreePath string
	Status       string // "ok", "failed", "branch missing"
}

// WorkspaceStatus contains the status of a workspace.
type WorkspaceStatus struct {
	Workspace    *co.Workspace
	RepoStatuses []WorkspaceRepoStatus
}

// GetProjectStatus returns the status of a project and all its repositories.
func (c *Coordinator) GetProjectStatus(ctx context.Context, proj *co.Project) (*ProjectStatus, error) {
	status := &ProjectStatus{
		Project:      proj,
		RepoStatuses: make([]RepoStatus, 0, len(proj.Repositories)),
	}

	for _, repo := range proj.Repositories {
		rs := RepoStatus{
			Name:   repo.Name,
			Branch: repo.DefaultBranch,
		}

		repoObj, err := c.Opener.Open(ctx, repo.Path)
		if err != nil {
			rs.Error = err.Error()
		} else {
			dirty, err := repoObj.IsDirty(ctx)
			if err != nil {
				rs.Error = err.Error()
			} else if dirty {
				rs.Dirty = true
			}
		}

		status.RepoStatuses = append(status.RepoStatuses, rs)
	}

	return status, nil
}

// GetWorkspaceStatus returns the status of a workspace.
func (c *Coordinator) GetWorkspaceStatus(ctx context.Context, proj *co.Project, workspaceName string) (*WorkspaceStatus, error) {
	// Find workspace
	var workspace *co.Workspace
	for i := range proj.Workspaces {
		if proj.Workspaces[i].Name == workspaceName {
			workspace = &proj.Workspaces[i]
			break
		}
	}
	if workspace == nil {
		return nil, co.ErrWorkspaceNotFound
	}

	status := &WorkspaceStatus{
		Workspace:    workspace,
		RepoStatuses: make([]WorkspaceRepoStatus, 0, len(workspace.RepoStates)),
	}

	for repoName, state := range workspace.RepoStates {
		rs := WorkspaceRepoStatus{
			Name:         repoName,
			Branch:       state.BranchName,
			WorktreePath: state.WorktreePath,
		}

		if state.Status != co.RepoStatusCreated {
			rs.Status = "failed"
			status.RepoStatuses = append(status.RepoStatuses, rs)
			continue
		}

		// Find the repo path
		var repoPath string
		for _, r := range proj.Repositories {
			if r.Name == repoName {
				repoPath = r.Path
				break
			}
		}

		rs.Status = "ok"
		if repoPath != "" {
			if repoObj, err := c.Opener.Open(ctx, repoPath); err == nil {
				// Check if worktree's branch still exists
				exists, err := repoObj.BranchExists(ctx, state.BranchName)
				if err == nil && !exists {
					rs.Status = "branch missing"
				}
			}
		}

		status.RepoStatuses = append(status.RepoStatuses, rs)
	}

	return status, nil
}

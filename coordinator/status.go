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

// WorkspaceStatus contains the status of a workspace and its repositories.
type WorkspaceStatus struct {
	Workspace    *co.Workspace
	RepoStatuses []RepoStatus
}

// ProjectRepoStatus contains the status of a repository within a project.
type ProjectRepoStatus struct {
	Name         string
	Branch       string
	WorktreePath string
	Status       string // "ok", "failed", "branch missing"
}

// ProjectStatus contains the status of a project.
type ProjectStatus struct {
	Project      *co.Project
	RepoStatuses []ProjectRepoStatus
}

// GetWorkspaceStatus returns the status of a workspace and all its repositories.
func (c *Coordinator) GetWorkspaceStatus(ctx context.Context, ws *co.Workspace) (*WorkspaceStatus, error) {
	status := &WorkspaceStatus{
		Workspace:    ws,
		RepoStatuses: make([]RepoStatus, 0, len(ws.Repositories)),
	}

	for _, repo := range ws.Repositories {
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

// GetProjectStatus returns the status of a project.
func (c *Coordinator) GetProjectStatus(ctx context.Context, ws *co.Workspace, projectName string) (*ProjectStatus, error) {
	// Find project
	var project *co.Project
	for i := range ws.Projects {
		if ws.Projects[i].Name == projectName {
			project = &ws.Projects[i]
			break
		}
	}
	if project == nil {
		return nil, co.ErrProjectNotFound
	}

	status := &ProjectStatus{
		Project:      project,
		RepoStatuses: make([]ProjectRepoStatus, 0, len(project.RepoStates)),
	}

	for repoName, state := range project.RepoStates {
		rs := ProjectRepoStatus{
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
		for _, r := range ws.Repositories {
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

package coordinator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	co "github.com/christopher/co"
)

// CreateProjectOptions contains options for creating a project.
type CreateProjectOptions struct {
	FromProject string // parent project name (empty = from default branch)
}

// CreateProjectResult contains the result of project creation.
type CreateProjectResult struct {
	Project     *co.Project
	FailedRepos []string
}

// CreateProject creates a new project by creating worktrees in all workspace repositories.
func (c *Coordinator) CreateProject(ctx context.Context, ws *co.Workspace, name string, opts CreateProjectOptions) (*CreateProjectResult, error) {
	// Check if project already exists
	for _, p := range ws.Projects {
		if p.Name == name {
			return nil, co.ErrProjectExists
		}
	}

	// Determine base branch and parent project
	var baseBranch string
	var parentProject string
	parentBaseBranches := make(map[string]string)
	if opts.FromProject != "" {
		// Find parent project
		var parent *co.Project
		for i := range ws.Projects {
			if ws.Projects[i].Name == opts.FromProject {
				parent = &ws.Projects[i]
				break
			}
		}
		if parent == nil {
			return nil, co.ErrParentProjectNotFound
		}
		parentProject = opts.FromProject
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

	// Create project
	branchName := "co/" + name
	if parentProject != "" {
		branchName = "co/" + parentProject + "--" + name
	}
	if baseBranch == "" {
		for _, repo := range ws.Repositories {
			if repo.DefaultBranch != "" {
				baseBranch = repo.DefaultBranch
				break
			}
		}
	}

	projectPath := filepath.Join(c.Store.ProjectsPath(ws.Name), name)

	project := co.Project{
		Name:          name,
		BaseBranch:    baseBranch,
		ParentProject: parentProject,
		Path:          projectPath,
		RepoStates:    make(map[string]co.RepoState),
		CreatedAt:     time.Now(),
	}

	// Create worktrees for each repository
	var failedRepos []string
	for _, repo := range ws.Repositories {
		repoObj, err := c.Opener.Open(ctx, repo.Path)
		if err != nil {
			failedRepos = append(failedRepos, repo.Name)
			project.RepoStates[repo.Name] = co.RepoState{
				Status: co.RepoStatusFailed,
			}
			continue
		}

		worktreePath := filepath.Join(projectPath, repo.Name)

		// Determine the base for this worktree
		wtBaseBranch := ""
		if parentProject != "" {
			wtBaseBranch = parentBaseBranches[repo.Name]
		}
		if wtBaseBranch == "" {
			wtBaseBranch = repo.DefaultBranch
		}

		err = repoObj.CreateWorktree(ctx, worktreePath, branchName, WorktreeOptions{
			CreateBranch: true,
			BaseBranch:   wtBaseBranch,
		})
		if err != nil {
			failedRepos = append(failedRepos, repo.Name)
			project.RepoStates[repo.Name] = co.RepoState{
				Status: co.RepoStatusFailed,
			}
			continue
		}

		head, _ := repoObj.Head(ctx)
		project.RepoStates[repo.Name] = co.RepoState{
			WorktreePath: worktreePath,
			BranchName:   branchName,
			CommitHash:   head,
			Status:       co.RepoStatusCreated,
		}
	}

	// Save project to workspace
	ws.Projects = append(ws.Projects, project)
	if err := c.Store.SaveWorkspace(ws); err != nil {
		return nil, fmt.Errorf("save workspace: %w", err)
	}

	return &CreateProjectResult{
		Project:     &ws.Projects[len(ws.Projects)-1],
		FailedRepos: failedRepos,
	}, nil
}

// DeleteProjectResult contains the result of project deletion.
type DeleteProjectResult struct {
	FailedWorktrees []string // repos where worktree removal failed
	FailedBranches  []string // repos where branch deletion failed
}

// DeleteProject removes a project's worktrees and branches.
func (c *Coordinator) DeleteProject(ctx context.Context, ws *co.Workspace, name string, force bool) (*DeleteProjectResult, error) {
	// Find project
	var projectIdx int = -1
	var project *co.Project
	for i := range ws.Projects {
		if ws.Projects[i].Name == name {
			projectIdx = i
			project = &ws.Projects[i]
			break
		}
	}
	if project == nil {
		return nil, co.ErrProjectNotFound
	}

	// Check for sub-projects
	for _, p := range ws.Projects {
		if p.ParentProject == name {
			return nil, fmt.Errorf("project '%s' has sub-project '%s'; delete it first", name, p.Name)
		}
	}

	// Check for uncommitted changes unless force is set
	if !force {
		for repoName, state := range project.RepoStates {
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
				continue
			}
			if dirty {
				return nil, fmt.Errorf("%w: %s has uncommitted changes (use --force to override)", co.ErrProjectDirty, repoName)
			}
		}
	}

	result := &DeleteProjectResult{}

	// Remove worktrees and branches
	for repoName, state := range project.RepoStates {
		if state.Status != co.RepoStatusCreated {
			continue
		}

		// Find the repo
		var repo co.Repository
		for _, r := range ws.Repositories {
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
		if err := repoObj.RemoveWorktree(ctx, state.WorktreePath); err != nil {
			result.FailedWorktrees = append(result.FailedWorktrees, repoName)
		}

		// Delete branch
		if err := repoObj.DeleteBranch(ctx, state.BranchName, force); err != nil {
			result.FailedBranches = append(result.FailedBranches, repoName)
		}
	}

	// Remove project directory
	_ = os.RemoveAll(project.Path)

	// Remove project from workspace
	ws.Projects = append(ws.Projects[:projectIdx], ws.Projects[projectIdx+1:]...)
	if err := c.Store.SaveWorkspace(ws); err != nil {
		return nil, fmt.Errorf("save workspace: %w", err)
	}

	return result, nil
}

// ListProjects returns all projects in a workspace.
// This is a pure data operation with no I/O.
func (c *Coordinator) ListProjects(ws *co.Workspace) []co.Project {
	return ws.Projects
}

// GetProject returns a project by name.
func (c *Coordinator) GetProject(ws *co.Workspace, name string) (*co.Project, error) {
	for i := range ws.Projects {
		if ws.Projects[i].Name == name {
			return &ws.Projects[i], nil
		}
	}
	return nil, co.ErrProjectNotFound
}

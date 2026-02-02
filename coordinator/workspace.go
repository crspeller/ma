package coordinator

import (
	"context"
	"fmt"
	"path/filepath"

	co "github.com/christopher/co"
)

// InitWorkspaceResult contains the result of workspace initialization.
type InitWorkspaceResult struct {
	Workspace *co.Workspace
	IsUpdate  bool // true if workspace was updated, false if created
}

// InitWorkspace initializes or updates a workspace by discovering git repositories
// in the given root path.
func (c *Coordinator) InitWorkspace(ctx context.Context, name, rootPath string) (*InitWorkspaceResult, error) {
	// Check if workspace already exists
	existing, err := c.Store.LoadWorkspace(name)
	if err != nil && err != co.ErrWorkspaceNotFound {
		return nil, fmt.Errorf("check existing workspace: %w", err)
	}

	// Discover git repositories
	repoPaths, err := c.Opener.Discover(ctx, rootPath)
	if err != nil {
		return nil, fmt.Errorf("discover repositories: %w", err)
	}

	if len(repoPaths) == 0 {
		return nil, co.ErrNoRepositories
	}

	// Build repository list
	var repos []co.Repository
	var warnings []string
	for _, repoPath := range repoPaths {
		repo, err := c.Opener.Open(ctx, repoPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("could not open %s: %v", repoPath, err))
			continue
		}

		defaultBranch, err := repo.DefaultBranch(ctx)
		if err != nil {
			defaultBranch = "main" // fallback
		}

		repos = append(repos, co.Repository{
			Name:          filepath.Base(repoPath),
			Path:          repoPath,
			DefaultBranch: defaultBranch,
		})
	}

	if len(repos) == 0 {
		return nil, co.ErrNoRepositories
	}

	// Create or update workspace
	ws := &co.Workspace{
		Name:         name,
		RootPath:     rootPath,
		Repositories: repos,
	}

	// Preserve existing projects and copy_path if updating
	isUpdate := existing != nil
	if isUpdate {
		ws.Projects = existing.Projects
		ws.CopyPath = existing.CopyPath
		ws.Description = existing.Description
	}

	// Save workspace
	if err := c.Store.SaveWorkspace(ws); err != nil {
		return nil, fmt.Errorf("save workspace: %w", err)
	}

	return &InitWorkspaceResult{
		Workspace: ws,
		IsUpdate:  isUpdate,
	}, nil
}

// GetWorkspace finds the workspace that contains the given path.
func (c *Coordinator) GetWorkspace(ctx context.Context, path string) (*co.Workspace, error) {
	ws, err := c.Store.FindWorkspaceByPath(path)
	if err != nil {
		return nil, err
	}
	return ws, nil
}

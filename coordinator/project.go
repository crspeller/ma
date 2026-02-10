package coordinator

import (
	"context"
	"fmt"
	"path/filepath"

	co "github.com/christopher/co"
)

// InitProjectResult contains the result of project initialization.
type InitProjectResult struct {
	Project  *co.Project
	IsUpdate bool // true if project was updated, false if created
}

// InitProject initializes or updates a project by discovering git repositories
// in the given root path.
func (c *Coordinator) InitProject(ctx context.Context, name, rootPath string) (*InitProjectResult, error) {
	// Acquire project lock
	lock, err := c.Store.LockProject(name)
	if err != nil {
		return nil, fmt.Errorf("lock project: %w", err)
	}
	defer lock.Close()

	// Check if project already exists
	existing, err := c.Store.LoadProject(name)
	if err != nil && err != co.ErrProjectNotFound {
		return nil, fmt.Errorf("check existing project: %w", err)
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

	// Create or update project
	proj := &co.Project{
		Name:         name,
		RootPath:     rootPath,
		Repositories: repos,
	}

	// Preserve existing workspaces and copy_path if updating
	isUpdate := existing != nil
	if isUpdate {
		proj.Workspaces = existing.Workspaces
		proj.CopyPath = existing.CopyPath
		proj.CopyPaths = existing.CopyPaths
		proj.InjectFiles = existing.InjectFiles
		proj.Description = existing.Description
		proj.PostCreateHooks = existing.PostCreateHooks
		proj.PostDeleteHooks = existing.PostDeleteHooks
	}

	// Save project
	if err := c.Store.SaveProject(proj); err != nil {
		return nil, fmt.Errorf("save project: %w", err)
	}

	return &InitProjectResult{
		Project:  proj,
		IsUpdate: isUpdate,
	}, nil
}

// GetProject finds the project that contains the given path.
func (c *Coordinator) GetProject(ctx context.Context, path string) (*co.Project, error) {
	proj, err := c.Store.FindProjectByPath(path)
	if err != nil {
		return nil, err
	}
	return proj, nil
}

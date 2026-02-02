// Package coordinator provides the library API for managing workspaces and projects.
// The CLI and TUI are thin wrappers that call these functions.
package coordinator

import (
	"context"

	co "github.com/christopher/co"
)

// WorktreeOptions for creating worktrees
type WorktreeOptions struct {
	CreateBranch bool   // Create the branch if it doesn't exist
	BaseBranch   string // Branch to base new branch on (if CreateBranch is true)
}

// GitRepository represents operations on a single git repository.
// This interface is owned by the coordinator package (consumer-owned interface pattern).
type GitRepository interface {
	CreateWorktree(ctx context.Context, path, branch string, opts WorktreeOptions) error
	RemoveWorktree(ctx context.Context, path string) error
	CreateBranch(ctx context.Context, name string, baseBranch string, force bool) error
	DeleteBranch(ctx context.Context, name string, force bool) error
	BranchExists(ctx context.Context, name string) (bool, error)
	DefaultBranch(ctx context.Context) (string, error)
	Head(ctx context.Context) (string, error)
	IsDirty(ctx context.Context) (bool, error)
	Path() string
}

// GitOpener opens and discovers git repositories.
type GitOpener interface {
	Open(ctx context.Context, path string) (GitRepository, error)
	Discover(ctx context.Context, rootPath string) ([]string, error)
}

// Store handles workspace persistence.
type Store interface {
	SaveWorkspace(ws *co.Workspace) error
	LoadWorkspace(name string) (*co.Workspace, error)
	FindWorkspaceByPath(path string) (*co.Workspace, error)
	FindProjectByPath(path string) (*co.Workspace, *co.Project, error)
	ListWorkspaces() ([]string, error)
	ProjectsPath(workspaceName string) string
	WorkspacePath(name string) string
}

// Coordinator is the main entry point for library operations.
type Coordinator struct {
	Store  Store
	Opener GitOpener
}

// New creates a new Coordinator with the given dependencies.
func New(store Store, opener GitOpener) *Coordinator {
	return &Coordinator{
		Store:  store,
		Opener: opener,
	}
}

// GetCurrentProject finds the project that contains the given path.
// Returns the workspace, project name, and any error.
// If the path is not inside a project, returns ("", nil) with no error.
func (c *Coordinator) GetCurrentProject(ctx context.Context, path string) (*co.Workspace, string, error) {
	ws, project, err := c.Store.FindProjectByPath(path)
	if err != nil {
		if err == co.ErrProjectNotFound {
			return nil, "", nil
		}
		return nil, "", err
	}
	return ws, project.Name, nil
}

// Package coordinator provides the library API for managing projects and workspaces.
// The CLI and TUI are thin wrappers that call these functions.
package coordinator

import (
	"context"
	"io"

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
	RemoveWorktree(ctx context.Context, path string, force bool) error
	CreateBranch(ctx context.Context, name string, baseBranch string, force bool) error
	DeleteBranch(ctx context.Context, name string, force bool) error
	BranchExists(ctx context.Context, name string) (bool, error)
	RemoteBranchExists(ctx context.Context, name string) (bool, error)
	Fetch(ctx context.Context) error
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

// Store handles project persistence.
type Store interface {
	SaveProject(proj *co.Project) error
	LoadProject(name string) (*co.Project, error)
	ProjectExists(name string) bool
	FindProjectByPath(path string) (*co.Project, error)
	FindWorkspaceByPath(path string) (*co.Project, *co.Workspace, error)
	ListProjects() ([]string, error)
	WorkspacesPath(projectName string) string
	ProjectPath(name string) string
	LockProject(name string) (io.Closer, error)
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

// GetCurrentWorkspace finds the workspace that contains the given path.
// Returns the project, workspace name, and any error.
// If the path is not inside a workspace, returns ("", nil) with no error.
func (c *Coordinator) GetCurrentWorkspace(ctx context.Context, path string) (*co.Project, string, error) {
	proj, workspace, err := c.Store.FindWorkspaceByPath(path)
	if err != nil {
		if err == co.ErrWorkspaceNotFound {
			return nil, "", nil
		}
		return nil, "", err
	}
	return proj, workspace.Name, nil
}

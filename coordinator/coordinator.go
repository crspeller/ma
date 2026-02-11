// Package coordinator provides the library API for managing projects and workspaces.
// The CLI and TUI are thin wrappers that call these functions.
package coordinator

import (
	"context"
	"io"

	co "github.com/christopher/co"
	"github.com/christopher/co/internal/git"
)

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
	Opener git.Opener
}

// New creates a new Coordinator with the given dependencies.
func New(store Store, opener git.Opener) *Coordinator {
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

package workspace

import (
	"context"
	"fmt"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
)

var _ Manager = (*CoordinatorManager)(nil)

// CoordinatorManager implements Manager by delegating to coordinator.Coordinator.
type CoordinatorManager struct {
	coord *coordinator.Coordinator
	proj  *co.Project
}

// New creates a Manager backed by a coordinator and project.
func New(coord *coordinator.Coordinator, proj *co.Project) Manager {
	return &CoordinatorManager{
		coord: coord,
		proj:  proj,
	}
}

func (m *CoordinatorManager) Create(ctx context.Context, opts CreateOptions) (*co.Workspace, error) {
	if opts.ProjectID != "" && opts.ProjectID != m.proj.Name {
		return nil, fmt.Errorf("project %q does not match manager's project %q", opts.ProjectID, m.proj.Name)
	}

	result, err := m.coord.CreateWorkspace(ctx, m.proj, opts.ID, coordinator.CreateWorkspaceOptions{})
	if err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}

	ws := result.Workspace
	if opts.Metadata != nil {
		ws.Metadata = make(map[string]string)
		for k, v := range opts.Metadata {
			ws.Metadata[k] = v
		}
		// Persist metadata
		m.coord.Store.SaveProject(m.proj)
	}

	return ws, nil
}

func (m *CoordinatorManager) Get(id string) (*co.Workspace, error) {
	ws, err := m.coord.GetWorkspace(m.proj, id)
	if err != nil {
		return nil, err
	}
	return ws, nil
}

func (m *CoordinatorManager) List() ([]*co.Workspace, error) {
	coWorkspaces := m.coord.ListWorkspaces(m.proj)
	result := make([]*co.Workspace, 0, len(coWorkspaces))
	for i := range coWorkspaces {
		result = append(result, &coWorkspaces[i])
	}
	return result, nil
}

func (m *CoordinatorManager) Cleanup(ctx context.Context, id string) error {
	_, err := m.coord.DeleteWorkspace(ctx, m.proj, id, true)
	return err
}

func (m *CoordinatorManager) Sync(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (m *CoordinatorManager) UpdateMetadata(id string, metadata Metadata) error {
	ws, err := m.coord.GetWorkspace(m.proj, id)
	if err != nil {
		return err
	}
	if ws.Metadata == nil {
		ws.Metadata = make(map[string]string)
	}
	for k, v := range metadata {
		ws.Metadata[k] = v
	}
	return m.coord.Store.SaveProject(m.proj)
}

// ExtractBranchName returns the branch name from the first RepoState that has one.
func ExtractBranchName(ws *co.Workspace) string {
	for _, state := range ws.RepoStates {
		if state.BranchName != "" {
			return state.BranchName
		}
	}
	return ""
}

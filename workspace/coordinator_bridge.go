package workspace

import (
	"context"
	"fmt"

	co "github.com/christopher/co"
	"github.com/christopher/co/coordinator"
)

// CoordinatorManager implements Manager by delegating to coordinator.Coordinator.
type CoordinatorManager struct {
	coord    *coordinator.Coordinator
	proj     *co.Project
	metadata map[string]Metadata
}

// NewCoordinatorManager creates a Manager backed by a coordinator and project.
func NewCoordinatorManager(coord *coordinator.Coordinator, proj *co.Project) Manager {
	return &CoordinatorManager{
		coord:    coord,
		proj:     proj,
		metadata: make(map[string]Metadata),
	}
}

func (m *CoordinatorManager) Create(ctx context.Context, opts CreateOptions) (*Workspace, error) {
	if opts.ProjectID != "" && opts.ProjectID != m.proj.Name {
		return nil, fmt.Errorf("project %q does not match manager's project %q", opts.ProjectID, m.proj.Name)
	}

	result, err := m.coord.CreateWorkspace(ctx, m.proj, opts.ID, coordinator.CreateWorkspaceOptions{})
	if err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}

	ws := &Workspace{
		ID:         opts.ID,
		Path:       result.Workspace.Path,
		BranchName: extractBranchName(result.Workspace),
		Metadata:   opts.Metadata,
	}

	if opts.Metadata != nil {
		md := make(Metadata)
		for k, v := range opts.Metadata {
			md[k] = v
		}
		m.metadata[opts.ID] = md
	}

	return ws, nil
}

func (m *CoordinatorManager) Get(id string) (*Workspace, error) {
	coWs, err := m.coord.GetWorkspace(m.proj, id)
	if err != nil {
		return nil, err
	}

	ws := &Workspace{
		ID:         coWs.Name,
		Path:       coWs.Path,
		BranchName: extractBranchName(coWs),
	}

	if md, ok := m.metadata[id]; ok {
		ws.Metadata = make(Metadata)
		for k, v := range md {
			ws.Metadata[k] = v
		}
	}

	return ws, nil
}

func (m *CoordinatorManager) List() ([]*Workspace, error) {
	coWorkspaces := m.coord.ListWorkspaces(m.proj)
	result := make([]*Workspace, 0, len(coWorkspaces))
	for _, coWs := range coWorkspaces {
		ws := &Workspace{
			ID:         coWs.Name,
			Path:       coWs.Path,
			BranchName: extractBranchName(&coWs),
		}
		if md, ok := m.metadata[coWs.Name]; ok {
			ws.Metadata = make(Metadata)
			for k, v := range md {
				ws.Metadata[k] = v
			}
		}
		result = append(result, ws)
	}
	return result, nil
}

func (m *CoordinatorManager) Cleanup(id string) error {
	_, err := m.coord.DeleteWorkspace(context.Background(), m.proj, id, true)
	if err != nil {
		return err
	}
	delete(m.metadata, id)
	return nil
}

func (m *CoordinatorManager) Sync(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (m *CoordinatorManager) UpdateMetadata(id string, metadata Metadata) error {
	_, err := m.coord.GetWorkspace(m.proj, id)
	if err != nil {
		return err
	}

	existing, ok := m.metadata[id]
	if !ok {
		existing = make(Metadata)
		m.metadata[id] = existing
	}
	for k, v := range metadata {
		existing[k] = v
	}
	return nil
}

// extractBranchName returns the branch name from the first RepoState that has one.
func extractBranchName(ws *co.Workspace) string {
	for _, state := range ws.RepoStates {
		if state.BranchName != "" {
			return state.BranchName
		}
	}
	return ""
}

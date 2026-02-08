package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

type Manager interface {
	Create(ctx context.Context, opts CreateOptions) (*Workspace, error)
	Get(id string) (*Workspace, error)
	List() ([]*Workspace, error)
	Cleanup(id string) error
	UpdateMetadata(id string, metadata Metadata) error
	Sync(ctx context.Context) error
}

type CreateOptions struct {
	ID         string
	ProjectID  string
	BranchName string
	Metadata   Metadata
}

type Metadata map[string]string

type Workspace struct {
	ID         string
	Path       string
	BranchName string
	Metadata   Metadata
}

var projects = map[string]bool{
	"default": true,
}

type DefaultManager struct {
	baseDir    string
	workspaces map[string]*Workspace
}

func NewManager(baseDir string) Manager {
	return &DefaultManager{
		baseDir:    baseDir,
		workspaces: make(map[string]*Workspace),
	}
}

func (m *DefaultManager) Create(ctx context.Context, opts CreateOptions) (*Workspace, error) {
	if opts.ID == "" {
		return nil, fmt.Errorf("workspace ID is required")
	}
	if opts.BranchName == "" {
		return nil, fmt.Errorf("branch name is required")
	}
	if !projects[opts.ProjectID] {
		return nil, fmt.Errorf("unknown project %q", opts.ProjectID)
	}
	if _, exists := m.workspaces[opts.ID]; exists {
		return nil, fmt.Errorf("workspace %q already exists", opts.ID)
	}

	wsPath := filepath.Join(m.baseDir, "workspaces", opts.ID)
	if err := os.MkdirAll(wsPath, 0755); err != nil {
		return nil, fmt.Errorf("create workspace directory: %w", err)
	}

	md := make(Metadata)
	for k, v := range opts.Metadata {
		md[k] = v
	}

	ws := &Workspace{
		ID:         opts.ID,
		Path:       wsPath,
		BranchName: opts.BranchName,
		Metadata:   md,
	}
	m.workspaces[opts.ID] = ws

	return ws, nil
}

func (m *DefaultManager) Get(id string) (*Workspace, error) {
	ws, ok := m.workspaces[id]
	if !ok {
		return nil, fmt.Errorf("workspace %q not found", id)
	}
	return ws, nil
}

func (m *DefaultManager) List() ([]*Workspace, error) {
	result := make([]*Workspace, 0, len(m.workspaces))
	for _, ws := range m.workspaces {
		result = append(result, ws)
	}
	return result, nil
}

func (m *DefaultManager) Cleanup(id string) error {
	ws, ok := m.workspaces[id]
	if !ok {
		return fmt.Errorf("workspace %q not found", id)
	}

	os.RemoveAll(ws.Path)
	delete(m.workspaces, id)
	return nil
}

func (m *DefaultManager) Sync(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (m *DefaultManager) UpdateMetadata(id string, metadata Metadata) error {
	ws, ok := m.workspaces[id]
	if !ok {
		return fmt.Errorf("workspace %q not found", id)
	}

	for k, v := range metadata {
		ws.Metadata[k] = v
	}
	return nil
}

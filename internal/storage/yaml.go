package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	co "github.com/christopher/co"
	"gopkg.in/yaml.v3"
)

// StorageVersion is the current config file version
const StorageVersion = "1"

// WorkspaceFile represents the on-disk format
type WorkspaceFile struct {
	Version   string       `yaml:"version"`
	Workspace co.Workspace `yaml:",inline"`
}

// Store handles persistence of workspace configurations
type Store struct {
	basePath string // ~/.co/
}

// NewStore creates a new store with the given base path
func NewStore(basePath string) *Store {
	return &Store{basePath: basePath}
}

// DefaultStore returns a store using the default path (~/.co/)
func DefaultStore() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("get home directory: %w", err)
	}
	return NewStore(filepath.Join(home, ".co")), nil
}

// WorkspacePath returns the path to a workspace's config file
func (s *Store) WorkspacePath(name string) string {
	return filepath.Join(s.basePath, "workspaces", name, "workspace.yaml")
}

// ProjectsPath returns the base path for a workspace's projects
func (s *Store) ProjectsPath(workspaceName string) string {
	return filepath.Join(s.basePath, "projects", workspaceName)
}

// SaveWorkspace saves a workspace configuration to disk
func (s *Store) SaveWorkspace(ws *co.Workspace) error {
	path := s.WorkspacePath(ws.Name)

	// Create directory if needed
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create workspace directory: %w", err)
	}

	file := WorkspaceFile{
		Version:   StorageVersion,
		Workspace: *ws,
	}

	data, err := yaml.Marshal(file)
	if err != nil {
		return fmt.Errorf("marshal workspace: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write workspace file: %w", err)
	}

	return nil
}

// LoadWorkspace loads a workspace configuration from disk
func (s *Store) LoadWorkspace(name string) (*co.Workspace, error) {
	path := s.WorkspacePath(name)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, co.ErrWorkspaceNotFound
		}
		return nil, fmt.Errorf("read workspace file: %w", err)
	}

	var file WorkspaceFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("unmarshal workspace: %w", err)
	}

	return &file.Workspace, nil
}

// WorkspaceExists checks if a workspace exists
func (s *Store) WorkspaceExists(name string) bool {
	_, err := os.Stat(s.WorkspacePath(name))
	return err == nil
}

// ListWorkspaces returns all workspace names
func (s *Store) ListWorkspaces() ([]string, error) {
	wsDir := filepath.Join(s.basePath, "workspaces")

	entries, err := os.ReadDir(wsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read workspaces directory: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	return names, nil
}

// DeleteWorkspace removes a workspace configuration (does not remove projects)
func (s *Store) DeleteWorkspace(name string) error {
	wsDir := filepath.Join(s.basePath, "workspaces", name)
	if err := os.RemoveAll(wsDir); err != nil {
		return fmt.Errorf("remove workspace directory: %w", err)
	}
	return nil
}

// FindWorkspaceByPath finds a workspace that contains the given path.
// It checks both the workspace root path and all project paths.
func (s *Store) FindWorkspaceByPath(path string) (*co.Workspace, error) {
	names, err := s.ListWorkspaces()
	if err != nil {
		return nil, err
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("get absolute path: %w", err)
	}

	for _, name := range names {
		ws, err := s.LoadWorkspace(name)
		if err != nil {
			continue
		}
		// Check if path is within the workspace's root path
		if absPath == ws.RootPath || isSubpath(ws.RootPath, absPath) {
			return ws, nil
		}
		// Check if path is within any project's path
		for _, p := range ws.Projects {
			if absPath == p.Path || isSubpath(p.Path, absPath) {
				return ws, nil
			}
		}
	}

	return nil, co.ErrWorkspaceNotFound
}

// FindProjectByPath finds the project that contains the given path.
// Returns the workspace, project, and any error.
func (s *Store) FindProjectByPath(path string) (*co.Workspace, *co.Project, error) {
	names, err := s.ListWorkspaces()
	if err != nil {
		return nil, nil, err
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, fmt.Errorf("get absolute path: %w", err)
	}

	for _, name := range names {
		ws, err := s.LoadWorkspace(name)
		if err != nil {
			continue
		}
		// Check if path is within any project's path
		for i := range ws.Projects {
			p := &ws.Projects[i]
			if absPath == p.Path || isSubpath(p.Path, absPath) {
				return ws, p, nil
			}
		}
	}

	return nil, nil, co.ErrProjectNotFound
}

// isSubpath checks if child is a subpath of parent
func isSubpath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == "." || rel == "" {
		return false
	}
	if rel == ".." {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// BasePath returns the store's base path
func (s *Store) BasePath() string {
	return s.basePath
}

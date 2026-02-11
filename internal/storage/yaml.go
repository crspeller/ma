package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	co "github.com/christopher/co"
	"gopkg.in/yaml.v3"
)

// StorageVersion is the current config file version
const StorageVersion = "1"

// ProjectFile represents the on-disk format
type ProjectFile struct {
	Version string     `yaml:"version"`
	Project co.Project `yaml:",inline"`
}

// Store handles persistence of project configurations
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

// ProjectPath returns the path to a project's config file
func (s *Store) ProjectPath(name string) string {
	return filepath.Join(s.basePath, "projects", name, "project.yaml")
}

// WorkspacesPath returns the base path for a project's workspaces
func (s *Store) WorkspacesPath(projectName string) string {
	return filepath.Join(s.basePath, "workspaces", projectName)
}

// SaveProject saves a project configuration to disk
func (s *Store) SaveProject(proj *co.Project) error {
	path := s.ProjectPath(proj.Name)

	// Create directory if needed
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create project directory: %w", err)
	}

	file := ProjectFile{
		Version: StorageVersion,
		Project: *proj,
	}

	data, err := yaml.Marshal(file)
	if err != nil {
		return fmt.Errorf("marshal project: %w", err)
	}

	if err := atomicWriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write project file: %w", err)
	}

	return nil
}

// atomicWriteFile writes data to a file atomically by writing to a temp file
// in the same directory, fsyncing, then renaming over the target. This ensures
// the file is never left in a partially-written state on crash.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)

	tmp, err := os.CreateTemp(dir, ".tmp-project-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	// Clean up the temp file on any error
	success := false
	defer func() {
		if !success {
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Chmod(tmpPath, perm); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}

	success = true
	return nil
}

// legacyProjectFile is used to read the deprecated copy_path field during migration.
type legacyProjectFile struct {
	CopyPath string `yaml:"copy_path"`
}

// LoadProject loads a project configuration from disk
func (s *Store) LoadProject(name string) (*co.Project, error) {
	path := s.ProjectPath(name)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, co.ErrProjectNotFound
		}
		return nil, fmt.Errorf("read project file: %w", err)
	}

	var file ProjectFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("unmarshal project: %w", err)
	}

	// Backward compat: migrate deprecated copy_path to copy_paths
	var legacy legacyProjectFile
	_ = yaml.Unmarshal(data, &legacy)
	if legacy.CopyPath != "" {
		found := false
		for _, p := range file.Project.CopyPaths {
			if p == legacy.CopyPath {
				found = true
				break
			}
		}
		if !found {
			file.Project.CopyPaths = append([]string{legacy.CopyPath}, file.Project.CopyPaths...)
		}
	}

	return &file.Project, nil
}

// ProjectExists checks if a project exists
func (s *Store) ProjectExists(name string) bool {
	_, err := os.Stat(s.ProjectPath(name))
	return err == nil
}

// ListProjects returns all project names
func (s *Store) ListProjects() ([]string, error) {
	projDir := filepath.Join(s.basePath, "projects")

	entries, err := os.ReadDir(projDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read projects directory: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	return names, nil
}

// DeleteProject removes a project configuration (does not remove workspaces)
func (s *Store) DeleteProject(name string) error {
	projDir := filepath.Join(s.basePath, "projects", name)
	if err := os.RemoveAll(projDir); err != nil {
		return fmt.Errorf("remove project directory: %w", err)
	}
	return nil
}

// FindProjectByPath finds a project that contains the given path.
// It checks both the project root path and all workspace paths.
func (s *Store) FindProjectByPath(path string) (*co.Project, error) {
	names, err := s.ListProjects()
	if err != nil {
		return nil, err
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("get absolute path: %w", err)
	}

	for _, name := range names {
		proj, err := s.LoadProject(name)
		if err != nil {
			continue
		}
		// Check if path is within the project's root path
		if absPath == proj.RootPath || isSubpath(proj.RootPath, absPath) {
			return proj, nil
		}
		// Check if path is within any workspace's path
		for _, w := range proj.Workspaces {
			if absPath == w.Path || isSubpath(w.Path, absPath) {
				return proj, nil
			}
		}
	}

	return nil, co.ErrProjectNotFound
}

// FindWorkspaceByPath finds the workspace that contains the given path.
// Returns the project, workspace, and any error.
func (s *Store) FindWorkspaceByPath(path string) (*co.Project, *co.Workspace, error) {
	names, err := s.ListProjects()
	if err != nil {
		return nil, nil, err
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, fmt.Errorf("get absolute path: %w", err)
	}

	for _, name := range names {
		proj, err := s.LoadProject(name)
		if err != nil {
			continue
		}
		// Check if path is within any workspace's path
		for i := range proj.Workspaces {
			w := &proj.Workspaces[i]
			if absPath == w.Path || isSubpath(w.Path, absPath) {
				return proj, w, nil
			}
		}
	}

	return nil, nil, co.ErrWorkspaceNotFound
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

// projectLock represents an acquired file lock.
type projectLock struct {
	file *os.File
}

// Close releases the file lock and closes the lock file.
func (l *projectLock) Close() error {
	defer l.file.Close()
	return syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
}

// LockProject acquires an exclusive file lock for the named project.
// The caller must close the returned io.Closer to release the lock.
func (s *Store) LockProject(name string) (io.Closer, error) {
	lockPath := filepath.Join(s.basePath, "projects", name, "project.lock")

	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}

	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, fmt.Errorf("acquire lock: %w", err)
	}

	return &projectLock{file: file}, nil
}

// BasePath returns the store's base path
func (s *Store) BasePath() string {
	return s.basePath
}

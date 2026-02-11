package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	co "github.com/christopher/co"
	"github.com/christopher/co/config"
	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
)

func TestTicketPrefix(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"MM-1234", "MM"},
		{"mm-123", "MM"},
		{"PLG-42", "PLG"},
		{"invalid", ""},
		{"", ""},
		{"-1234", ""},
		{"MM-", ""},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ticketPrefix(tt.input)
			if got != tt.want {
				t.Errorf("ticketPrefix(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// setupMockStore implements coordinator.Store for setup tests.
type setupMockStore struct {
	projects map[string]*co.Project
}

func newSetupMockStore() *setupMockStore {
	return &setupMockStore{projects: make(map[string]*co.Project)}
}

func (m *setupMockStore) SaveProject(proj *co.Project) error {
	m.projects[proj.Name] = proj
	return nil
}

func (m *setupMockStore) LoadProject(name string) (*co.Project, error) {
	proj, ok := m.projects[name]
	if !ok {
		return nil, co.ErrProjectNotFound
	}
	return proj, nil
}

func (m *setupMockStore) ProjectExists(name string) bool {
	_, ok := m.projects[name]
	return ok
}

func (m *setupMockStore) FindProjectByPath(path string) (*co.Project, error) {
	return nil, co.ErrProjectNotFound
}

func (m *setupMockStore) FindWorkspaceByPath(path string) (*co.Project, *co.Workspace, error) {
	return nil, nil, co.ErrWorkspaceNotFound
}

func (m *setupMockStore) ListProjects() ([]string, error) {
	var names []string
	for name := range m.projects {
		names = append(names, name)
	}
	return names, nil
}

func (m *setupMockStore) WorkspacesPath(projectName string) string {
	return "/tmp/workspaces/" + projectName
}

func (m *setupMockStore) ProjectPath(name string) string {
	return "/tmp/projects/" + name + "/project.yaml"
}

func (m *setupMockStore) LockProject(name string) (io.Closer, error) {
	return &mockCloser{}, nil
}

type mockCloser struct{}

func (m *mockCloser) Close() error { return nil }

// setupMockOpener implements git.Opener for setup tests.
type setupMockOpener struct {
	repos map[string]*setupMockRepo
}

func newSetupMockOpener() *setupMockOpener {
	return &setupMockOpener{repos: make(map[string]*setupMockRepo)}
}

func (m *setupMockOpener) Open(ctx context.Context, path string) (git.Repository, error) {
	repo, ok := m.repos[path]
	if !ok {
		return nil, errors.New("repo not found: " + path)
	}
	return repo, nil
}

func (m *setupMockOpener) Discover(ctx context.Context, rootPath string) ([]string, error) {
	var paths []string
	for p := range m.repos {
		if len(p) > len(rootPath) && p[:len(rootPath)] == rootPath {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return nil, co.ErrNoRepositories
	}
	return paths, nil
}

// setupMockRepo implements git.Repository.
type setupMockRepo struct {
	path          string
	defaultBranch string
}

func (r *setupMockRepo) CreateWorktree(ctx context.Context, path, branch string, opts git.WorktreeOptions) error {
	return nil
}
func (r *setupMockRepo) RemoveWorktree(ctx context.Context, path string, force bool) error {
	return nil
}
func (r *setupMockRepo) ListWorktrees(ctx context.Context) ([]git.Worktree, error) {
	return nil, nil
}
func (r *setupMockRepo) CreateBranch(ctx context.Context, name, baseBranch string, force bool) error {
	return nil
}
func (r *setupMockRepo) DeleteBranch(ctx context.Context, name string, force bool) error {
	return nil
}
func (r *setupMockRepo) BranchExists(ctx context.Context, name string) (bool, error) {
	return false, nil
}
func (r *setupMockRepo) RemoteBranchExists(ctx context.Context, name string) (bool, error) {
	return false, nil
}
func (r *setupMockRepo) Fetch(ctx context.Context) error { return nil }
func (r *setupMockRepo) DefaultBranch(ctx context.Context) (string, error) {
	return r.defaultBranch, nil
}
func (r *setupMockRepo) Head(ctx context.Context) (string, error)  { return "abc123", nil }
func (r *setupMockRepo) IsDirty(ctx context.Context) (bool, error) { return false, nil }
func (r *setupMockRepo) Path() string                              { return r.path }

func TestEnsureDefaultProject_AlreadyExists(t *testing.T) {
	store := newSetupMockStore()
	store.projects["mattermost"] = &co.Project{Name: "mattermost", RootPath: "/some/path"}
	opener := newSetupMockOpener()
	coord := coordinator.New(store, opener)
	cfg := &config.Config{}

	cloneCalled := false
	clone := func(ctx context.Context, url, dest string) error {
		cloneCalled = true
		return nil
	}

	name, err := ensureDefaultProject(context.Background(), cfg, "MM-1234", coord, clone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "mattermost" {
		t.Errorf("expected project name 'mattermost', got %q", name)
	}
	if cloneCalled {
		t.Error("clone should not be called when project already exists")
	}
}

func TestEnsureDefaultProject_UnknownPrefix(t *testing.T) {
	store := newSetupMockStore()
	opener := newSetupMockOpener()
	coord := coordinator.New(store, opener)
	cfg := &config.Config{}

	name, err := ensureDefaultProject(context.Background(), cfg, "XYZ-1234", coord, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "" {
		t.Errorf("expected empty name for unknown prefix, got %q", name)
	}
}

func TestEnsureDefaultProject_FreshSetup(t *testing.T) {
	tmpDir := t.TempDir()

	store := newSetupMockStore()
	opener := newSetupMockOpener()

	cfg := &config.Config{MattermostRoot: tmpDir}

	var clonedURLs []string
	clone := func(ctx context.Context, url, dest string) error {
		clonedURLs = append(clonedURLs, url)
		// Create the directory to simulate cloning
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		// Create a .git dir so the opener can discover it
		return os.MkdirAll(filepath.Join(dest, ".git"), 0755)
	}

	// Register repos in the opener so InitProject can discover them
	mmPath := filepath.Join(tmpDir, "mattermost")
	pluginPath := filepath.Join(tmpDir, "mattermost-plugin-agents")
	entPath := filepath.Join(tmpDir, "enterprise")
	opener.repos[mmPath] = &setupMockRepo{path: mmPath, defaultBranch: "master"}
	opener.repos[pluginPath] = &setupMockRepo{path: pluginPath, defaultBranch: "main"}
	opener.repos[entPath] = &setupMockRepo{path: entPath, defaultBranch: "master"}

	coord := coordinator.New(store, opener)

	name, err := ensureDefaultProject(context.Background(), cfg, "MM-1234", coord, clone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "mattermost" {
		t.Errorf("expected project name 'mattermost', got %q", name)
	}

	// Verify cloning happened
	if len(clonedURLs) != 3 {
		t.Fatalf("expected 3 clone calls, got %d", len(clonedURLs))
	}

	// Verify project was saved with correct configuration
	proj, err := store.LoadProject("mattermost")
	if err != nil {
		t.Fatalf("project not saved: %v", err)
	}
	if proj.Description != "Mattermost server and plugin development" {
		t.Errorf("unexpected description: %q", proj.Description)
	}
	if len(proj.CopyPaths) != 1 || proj.CopyPaths[0] != "server/config/config.json" {
		t.Errorf("unexpected copy_paths: %v", proj.CopyPaths)
	}
	if len(proj.PostCreateHooks) != 1 || proj.PostCreateHooks[0] != "mm-ws-setup" {
		t.Errorf("unexpected post_create_hooks: %v", proj.PostCreateHooks)
	}
	if len(proj.PostDeleteHooks) != 1 || proj.PostDeleteHooks[0] != "mm-ws-setup --cleanup" {
		t.Errorf("unexpected post_delete_hooks: %v", proj.PostDeleteHooks)
	}
	if _, ok := proj.InjectFiles["CLAUDE.md"]; !ok {
		t.Error("expected CLAUDE.md in inject_files")
	}
}

func TestEnsureDefaultProject_ReposAlreadyCloned(t *testing.T) {
	tmpDir := t.TempDir()

	// Pre-create repo directories
	mmPath := filepath.Join(tmpDir, "mattermost")
	pluginPath := filepath.Join(tmpDir, "mattermost-plugin-agents")
	entPath := filepath.Join(tmpDir, "enterprise")
	os.MkdirAll(mmPath, 0755)
	os.MkdirAll(pluginPath, 0755)
	os.MkdirAll(entPath, 0755)

	store := newSetupMockStore()
	opener := newSetupMockOpener()
	opener.repos[mmPath] = &setupMockRepo{path: mmPath, defaultBranch: "master"}
	opener.repos[pluginPath] = &setupMockRepo{path: pluginPath, defaultBranch: "main"}
	opener.repos[entPath] = &setupMockRepo{path: entPath, defaultBranch: "master"}
	coord := coordinator.New(store, opener)

	cfg := &config.Config{MattermostRoot: tmpDir}

	cloneCalled := false
	clone := func(ctx context.Context, url, dest string) error {
		cloneCalled = true
		return nil
	}

	name, err := ensureDefaultProject(context.Background(), cfg, "MM-1234", coord, clone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "mattermost" {
		t.Errorf("expected project name 'mattermost', got %q", name)
	}
	if cloneCalled {
		t.Error("clone should not be called when repos already exist")
	}

	// Project should still be initialized
	proj, err := store.LoadProject("mattermost")
	if err != nil {
		t.Fatalf("project not saved: %v", err)
	}
	if len(proj.PostCreateHooks) != 1 {
		t.Errorf("expected hooks to be set, got %v", proj.PostCreateHooks)
	}
}

func TestEnsureDefaultProject_CloneFails(t *testing.T) {
	tmpDir := t.TempDir()

	store := newSetupMockStore()
	opener := newSetupMockOpener()
	coord := coordinator.New(store, opener)

	cfg := &config.Config{MattermostRoot: tmpDir}

	clone := func(ctx context.Context, url, dest string) error {
		return errors.New("network error")
	}

	_, err := ensureDefaultProject(context.Background(), cfg, "MM-1234", coord, clone)
	if err == nil {
		t.Fatal("expected error when clone fails")
	}
	if !errors.Is(err, errors.New("network error")) {
		// Check the error message contains our context
		if got := err.Error(); got != "clone mattermost: network error" {
			t.Errorf("unexpected error: %v", err)
		}
	}
}

func TestEnsureDefaultProject_DefaultRootDir(t *testing.T) {
	// When MattermostRoot is empty, it should use ~/ma-mattermost
	store := newSetupMockStore()
	store.projects["mattermost"] = &co.Project{Name: "mattermost"}
	opener := newSetupMockOpener()
	coord := coordinator.New(store, opener)
	cfg := &config.Config{} // No MattermostRoot set

	name, err := ensureDefaultProject(context.Background(), cfg, "MM-1234", coord, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should still find existing project (idempotent check happens before root path is used)
	if name != "mattermost" {
		t.Errorf("expected 'mattermost', got %q", name)
	}
}

func TestEnsureDefaultProject_InvalidTicket(t *testing.T) {
	store := newSetupMockStore()
	opener := newSetupMockOpener()
	coord := coordinator.New(store, opener)
	cfg := &config.Config{}

	name, err := ensureDefaultProject(context.Background(), cfg, "invalid", coord, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "" {
		t.Errorf("expected empty name for invalid ticket, got %q", name)
	}
}

func TestEnsureDefaultProject_PLGPrefix(t *testing.T) {
	tmpDir := t.TempDir()

	store := newSetupMockStore()
	opener := newSetupMockOpener()

	cfg := &config.Config{
		ProjectRoots: map[string]string{"plugins": tmpDir},
	}

	var clonedURLs []string
	clone := func(ctx context.Context, url, dest string) error {
		clonedURLs = append(clonedURLs, url)
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		return os.MkdirAll(filepath.Join(dest, ".git"), 0755)
	}

	mmPath := filepath.Join(tmpDir, "mattermost")
	opener.repos[mmPath] = &setupMockRepo{path: mmPath, defaultBranch: "master"}

	coord := coordinator.New(store, opener)

	name, err := ensureDefaultProject(context.Background(), cfg, "PLG-42", coord, clone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "plugins" {
		t.Errorf("expected project name 'plugins', got %q", name)
	}
	if len(clonedURLs) != 1 {
		t.Fatalf("expected 1 clone call (mattermost only), got %d", len(clonedURLs))
	}

	proj, err := store.LoadProject("plugins")
	if err != nil {
		t.Fatalf("project not saved: %v", err)
	}
	if proj.Description != "Mattermost plugin development" {
		t.Errorf("unexpected description: %q", proj.Description)
	}
	if _, ok := proj.InjectFiles["CLAUDE.md"]; !ok {
		t.Error("expected CLAUDE.md in inject_files")
	}
}

func TestEnsureDefaultProject_CustomProject(t *testing.T) {
	tmpDir := t.TempDir()

	store := newSetupMockStore()
	opener := newSetupMockOpener()

	cfg := &config.Config{
		ProjectRoots: map[string]string{"custom-proj": tmpDir},
		Projects: map[string]*config.ProjectTemplate{
			"CUSTOM": {
				Name:       "custom-proj",
				DefaultDir: "custom-proj",
				Repos:      []config.TemplateRepo{{CloneURL: "git@example.com:repo.git", Name: "repo"}},
				ClaudeMD:   "# Custom",
			},
		},
	}

	var clonedURLs []string
	clone := func(ctx context.Context, url, dest string) error {
		clonedURLs = append(clonedURLs, url)
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		return os.MkdirAll(filepath.Join(dest, ".git"), 0755)
	}

	repoPath := filepath.Join(tmpDir, "repo")
	opener.repos[repoPath] = &setupMockRepo{path: repoPath, defaultBranch: "main"}

	coord := coordinator.New(store, opener)

	name, err := ensureDefaultProject(context.Background(), cfg, "CUSTOM-123", coord, clone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "custom-proj" {
		t.Errorf("expected project name 'custom-proj', got %q", name)
	}
	if len(clonedURLs) != 1 {
		t.Fatalf("expected 1 clone call, got %d", len(clonedURLs))
	}

	proj, err := store.LoadProject("custom-proj")
	if err != nil {
		t.Fatalf("project not saved: %v", err)
	}
	if proj.InjectFiles["CLAUDE.md"] != "# Custom" {
		t.Errorf("expected CLAUDE.md from claude_md shorthand, got %q", proj.InjectFiles["CLAUDE.md"])
	}
}

func TestResolveRootPath_ProjectRootsOverride(t *testing.T) {
	cfg := &config.Config{
		ProjectRoots: map[string]string{"plugins": "/custom/plugins"},
	}
	dp := config.DefaultProjectForPrefix("PLG")
	root, err := resolveRootPath(cfg, dp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root != "/custom/plugins" {
		t.Errorf("expected '/custom/plugins', got %q", root)
	}
}

func TestResolveRootPath_MattermostRootBackwardCompat(t *testing.T) {
	cfg := &config.Config{MattermostRoot: "/old/mm/path"}
	dp := config.DefaultProjectForPrefix("MM")
	root, err := resolveRootPath(cfg, dp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root != "/old/mm/path" {
		t.Errorf("expected '/old/mm/path', got %q", root)
	}
}

func TestResolveRootPath_ProjectRootsOverridesMattermostRoot(t *testing.T) {
	cfg := &config.Config{
		MattermostRoot: "/old/mm/path",
		ProjectRoots:   map[string]string{"mattermost": "/new/mm/path"},
	}
	dp := config.DefaultProjectForPrefix("MM")
	root, err := resolveRootPath(cfg, dp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root != "/new/mm/path" {
		t.Errorf("expected ProjectRoots to take priority, got %q", root)
	}
}

func TestResolveRootPath_DefaultFallback(t *testing.T) {
	cfg := &config.Config{}
	dp := config.DefaultProjectForPrefix("PLG")
	root, err := resolveRootPath(cfg, dp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	home, _ := os.UserHomeDir()
	expected := filepath.Join(home, "ma-plugins")
	if root != expected {
		t.Errorf("expected default '%s', got %q", expected, root)
	}
}

package coordinator

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	co "github.com/christopher/co"
	"github.com/christopher/co/internal/git"
)

// mockRepository implements git.Repository for testing.
type mockRepository struct {
	mu sync.Mutex

	path          string
	defaultBranch string
	head          string
	dirty         bool
	isDirtyErr    error

	worktrees      map[string]struct{}
	branches       map[string]struct{}
	remoteBranches map[string]struct{}

	createWorktreeOpts map[string]git.WorktreeOptions

	createWorktreeErr error
	removeWorktreeErr error
	deleteBranchErr   error
	defaultBranchErr  error
}

func newMockRepository(path, defaultBranch, head string) *mockRepository {
	return &mockRepository{
		path:               path,
		defaultBranch:      defaultBranch,
		head:               head,
		worktrees:          make(map[string]struct{}),
		branches:           map[string]struct{}{defaultBranch: {}},
		remoteBranches:     make(map[string]struct{}),
		createWorktreeOpts: make(map[string]git.WorktreeOptions),
	}
}

func (m *mockRepository) CreateWorktree(ctx context.Context, path, branch string, opts git.WorktreeOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createWorktreeErr != nil {
		return m.createWorktreeErr
	}
	m.worktrees[path] = struct{}{}
	m.createWorktreeOpts[path] = opts
	if opts.CreateBranch {
		m.branches[branch] = struct{}{}
	}
	return nil
}

func (m *mockRepository) ListWorktrees(ctx context.Context) ([]git.Worktree, error) {
	return nil, nil
}

func (m *mockRepository) RemoveWorktree(ctx context.Context, path string, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.removeWorktreeErr != nil {
		return m.removeWorktreeErr
	}
	delete(m.worktrees, path)
	return nil
}

func (m *mockRepository) CreateBranch(ctx context.Context, name string, baseBranch string, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.branches[name] = struct{}{}
	return nil
}

func (m *mockRepository) DeleteBranch(ctx context.Context, name string, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.deleteBranchErr != nil {
		return m.deleteBranchErr
	}
	delete(m.branches, name)
	return nil
}

func (m *mockRepository) BranchExists(ctx context.Context, name string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, exists := m.branches[name]
	return exists, nil
}

func (m *mockRepository) RemoteBranchExists(ctx context.Context, name string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, exists := m.remoteBranches[name]
	return exists, nil
}

func (m *mockRepository) Fetch(ctx context.Context) error {
	return nil
}

func (m *mockRepository) DefaultBranch(ctx context.Context) (string, error) {
	if m.defaultBranchErr != nil {
		return "", m.defaultBranchErr
	}
	return m.defaultBranch, nil
}

func (m *mockRepository) Head(ctx context.Context) (string, error) {
	return m.head, nil
}

func (m *mockRepository) IsDirty(ctx context.Context) (bool, error) {
	if m.isDirtyErr != nil {
		return false, m.isDirtyErr
	}
	return m.dirty, nil
}

func (m *mockRepository) Path() string {
	return m.path
}

// mockOpener implements git.Opener for testing.
type mockOpener struct {
	repos        map[string]*mockRepository
	discoverErr  error
	openErr      error
	discoverResp []string
}

func newMockOpener() *mockOpener {
	return &mockOpener{
		repos: make(map[string]*mockRepository),
	}
}

func (m *mockOpener) addRepo(repo *mockRepository) {
	m.repos[repo.path] = repo
	m.discoverResp = append(m.discoverResp, repo.path)
}

func (m *mockOpener) Open(ctx context.Context, path string) (git.Repository, error) {
	if m.openErr != nil {
		return nil, m.openErr
	}
	repo, ok := m.repos[path]
	if !ok {
		return nil, errors.New("repository not found")
	}
	return repo, nil
}

func (m *mockOpener) Discover(ctx context.Context, rootPath string) ([]string, error) {
	if m.discoverErr != nil {
		return nil, m.discoverErr
	}
	return m.discoverResp, nil
}

// mockLock implements io.Closer for testing.
type mockLock struct{}

func (l *mockLock) Close() error { return nil }

// mockStore implements Store for testing.
type mockStore struct {
	projects       map[string]*co.Project
	workspacesPath string
	loadProjectErr error
}

func newMockStore() *mockStore {
	return &mockStore{
		projects:       make(map[string]*co.Project),
		workspacesPath: "/tmp/workspaces",
	}
}

func (m *mockStore) SaveProject(proj *co.Project) error {
	m.projects[proj.Name] = proj
	return nil
}

func (m *mockStore) LoadProject(name string) (*co.Project, error) {
	if m.loadProjectErr != nil {
		return nil, m.loadProjectErr
	}
	proj, ok := m.projects[name]
	if !ok {
		return nil, co.ErrProjectNotFound
	}
	return proj, nil
}

func (m *mockStore) ProjectExists(name string) bool {
	_, ok := m.projects[name]
	return ok
}

func (m *mockStore) FindProjectByPath(path string) (*co.Project, error) {
	for _, proj := range m.projects {
		if proj.RootPath == path {
			return proj, nil
		}
		// Check workspace paths
		for _, w := range proj.Workspaces {
			if w.Path == path || (len(path) > len(w.Path) && path[:len(w.Path)+1] == w.Path+"/") {
				return proj, nil
			}
		}
	}
	return nil, co.ErrProjectNotFound
}

func (m *mockStore) FindWorkspaceByPath(path string) (*co.Project, *co.Workspace, error) {
	for _, proj := range m.projects {
		for i := range proj.Workspaces {
			w := &proj.Workspaces[i]
			if w.Path == path || (len(path) > len(w.Path) && path[:len(w.Path)+1] == w.Path+"/") {
				return proj, w, nil
			}
		}
	}
	return nil, nil, co.ErrWorkspaceNotFound
}

func (m *mockStore) ListProjects() ([]string, error) {
	var names []string
	for name := range m.projects {
		names = append(names, name)
	}
	return names, nil
}

func (m *mockStore) WorkspacesPath(projectName string) string {
	return m.workspacesPath + "/" + projectName
}

func (m *mockStore) ProjectPath(name string) string {
	return "/tmp/projects/" + name + "/project.yaml"
}

func (m *mockStore) LockProject(name string) (io.Closer, error) {
	return &mockLock{}, nil
}

func TestInitProject(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "master", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	coord := New(store, opener)

	result, err := coord.InitProject(ctx, "test-proj", "/root")
	if err != nil {
		t.Fatalf("InitProject failed: %v", err)
	}

	if result.IsUpdate {
		t.Error("expected IsUpdate to be false for new project")
	}

	proj := result.Project
	if proj.Name != "test-proj" {
		t.Errorf("expected project name 'test-proj', got %q", proj.Name)
	}
	if proj.RootPath != "/root" {
		t.Errorf("expected root path '/root', got %q", proj.RootPath)
	}
	if len(proj.Repositories) != 2 {
		t.Errorf("expected 2 repositories, got %d", len(proj.Repositories))
	}

	// Verify project was saved
	saved, err := store.LoadProject("test-proj")
	if err != nil {
		t.Fatalf("LoadProject failed: %v", err)
	}
	if saved.Name != proj.Name {
		t.Error("saved project doesn't match")
	}
}

func TestInitProject_Update(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	// Pre-populate with existing project
	store.projects["test-proj"] = &co.Project{
		Name:        "test-proj",
		RootPath:    "/root",
		Description: "existing description",
		CopyPaths:   []string{"shared/config"},
		Workspaces: []co.Workspace{
			{Name: "existing-workspace"},
		},
	}

	coord := New(store, opener)

	result, err := coord.InitProject(ctx, "test-proj", "/root")
	if err != nil {
		t.Fatalf("InitProject failed: %v", err)
	}

	if !result.IsUpdate {
		t.Error("expected IsUpdate to be true for existing project")
	}

	// Verify existing data preserved
	proj := result.Project
	if proj.Description != "existing description" {
		t.Errorf("expected description preserved, got %q", proj.Description)
	}
	if len(proj.CopyPaths) != 1 || proj.CopyPaths[0] != "shared/config" {
		t.Errorf("expected copy_paths preserved, got %v", proj.CopyPaths)
	}
	if len(proj.Workspaces) != 1 {
		t.Errorf("expected 1 workspace preserved, got %d", len(proj.Workspaces))
	}
}

func TestInitProject_NoRepositories(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	coord := New(store, opener)

	_, err := coord.InitProject(ctx, "test-proj", "/empty")
	if !errors.Is(err, co.ErrNoRepositories) {
		t.Errorf("expected ErrNoRepositories, got %v", err)
	}
}

func TestCreateWorkspace(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	result, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	if result.Workspace.Name != "feature-1" {
		t.Errorf("expected workspace name 'feature-1', got %q", result.Workspace.Name)
	}
	if result.Workspace.BaseBranch != "main" {
		t.Errorf("expected base branch 'main', got %q", result.Workspace.BaseBranch)
	}
	if len(result.FailedRepos) != 0 {
		t.Errorf("expected no failed repos, got %v", result.FailedRepos)
	}
	if len(result.Workspace.RepoStates) != 2 {
		t.Errorf("expected 2 repo states, got %d", len(result.Workspace.RepoStates))
	}

	// Verify branches created
	for _, state := range result.Workspace.RepoStates {
		if state.Status != co.RepoStatusCreated {
			t.Errorf("expected status 'created', got %q", state.Status)
		}
		if state.BranchName != "co/feature-1" {
			t.Errorf("expected branch 'co/feature-1', got %q", state.BranchName)
		}
	}

	// Verify workspace saved to project
	if len(proj.Workspaces) != 1 {
		t.Errorf("expected 1 workspace in project, got %d", len(proj.Workspaces))
	}
}

func TestCreateWorkspace_FromParent(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "parent",
				RepoStates: map[string]co.RepoState{
					"repo1": {BranchName: "co/parent", Status: co.RepoStatusCreated},
				},
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	result, err := coord.CreateWorkspace(ctx, proj, "child", CreateWorkspaceOptions{
		FromWorkspace: "parent",
	})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	if result.Workspace.ParentWorkspace != "parent" {
		t.Errorf("expected parent 'parent', got %q", result.Workspace.ParentWorkspace)
	}
	if result.Workspace.RepoStates["repo1"].BranchName != "co/parent--child" {
		t.Errorf("expected branch 'co/parent--child', got %q", result.Workspace.RepoStates["repo1"].BranchName)
	}
}

func TestCreateWorkspace_FromParent_UsesRepoBaseBranches(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "parent",
				RepoStates: map[string]co.RepoState{
					"repo1": {BranchName: "co/parent", Status: co.RepoStatusCreated},
					"repo2": {BranchName: "co/parent-alt", Status: co.RepoStatusCreated},
				},
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "child", CreateWorkspaceOptions{FromWorkspace: "parent"})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "child", "repo1")
	repo2Path := filepath.Join(workspacePath, "child", "repo2")

	repo1Opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if repo1Opts.BaseBranch != "co/parent" {
		t.Errorf("expected repo1 base branch co/parent, got %q", repo1Opts.BaseBranch)
	}

	repo2Opts, ok := repo2.createWorktreeOpts[repo2Path]
	if !ok {
		t.Fatalf("expected worktree options for repo2 path %s", repo2Path)
	}
	if repo2Opts.BaseBranch != "co/parent-alt" {
		t.Errorf("expected repo2 base branch co/parent-alt, got %q", repo2Opts.BaseBranch)
	}
}

func TestCreateWorkspace_AlreadyExists(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Workspaces: []co.Workspace{
			{Name: "existing"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "existing", CreateWorkspaceOptions{})
	if !errors.Is(err, co.ErrWorkspaceExists) {
		t.Errorf("expected ErrWorkspaceExists, got %v", err)
	}
}

func TestCreateWorkspace_ParentNotFound(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "child", CreateWorkspaceOptions{
		FromWorkspace: "nonexistent",
	})
	if !errors.Is(err, co.ErrParentWorkspaceNotFound) {
		t.Errorf("expected ErrParentWorkspaceNotFound, got %v", err)
	}
}

func TestCreateWorkspace_PartialFailure(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	repo2.createWorktreeErr = errors.New("worktree creation failed")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	result, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	if len(result.FailedRepos) != 1 {
		t.Errorf("expected 1 failed repo, got %d", len(result.FailedRepos))
	}
	if result.FailedRepos[0] != "repo2" {
		t.Errorf("expected failed repo 'repo2', got %q", result.FailedRepos[0])
	}

	// repo1 should still be created
	if result.Workspace.RepoStates["repo1"].Status != co.RepoStatusCreated {
		t.Error("expected repo1 to be created")
	}
	// repo2 should be marked as failed
	if result.Workspace.RepoStates["repo2"].Status != co.RepoStatusFailed {
		t.Error("expected repo2 to be failed")
	}
}

func TestDeleteWorkspace(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	result, err := coord.DeleteWorkspace(ctx, proj, "to-delete", false)
	if err != nil {
		t.Fatalf("DeleteWorkspace failed: %v", err)
	}

	if len(result.FailedWorktrees) != 0 {
		t.Errorf("expected no failed worktrees, got %v", result.FailedWorktrees)
	}
	if len(result.FailedBranches) != 0 {
		t.Errorf("expected no failed branches, got %v", result.FailedBranches)
	}

	// Verify workspace removed from project
	if len(proj.Workspaces) != 0 {
		t.Errorf("expected 0 workspaces in project, got %d", len(proj.Workspaces))
	}
}

func TestDeleteWorkspace_NotFound(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.DeleteWorkspace(ctx, proj, "nonexistent", false)
	if !errors.Is(err, co.ErrWorkspaceNotFound) {
		t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
	}
}

func TestDeleteWorkspace_HasSubWorkspace(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Workspaces: []co.Workspace{
			{Name: "parent"},
			{Name: "child", ParentWorkspace: "parent"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.DeleteWorkspace(ctx, proj, "parent", false)
	if err == nil {
		t.Error("expected error when deleting workspace with sub-workspaces")
	}
}

func TestGetProjectStatus(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	repo2.dirty = true
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}

	coord := New(store, opener)

	status, err := coord.GetProjectStatus(ctx, proj)
	if err != nil {
		t.Fatalf("GetProjectStatus failed: %v", err)
	}

	if status.Project != proj {
		t.Error("expected status to reference same project")
	}
	if len(status.RepoStatuses) != 2 {
		t.Errorf("expected 2 repo statuses, got %d", len(status.RepoStatuses))
	}

	// Find repo2 status
	var repo2Status *RepoStatus
	for i := range status.RepoStatuses {
		if status.RepoStatuses[i].Name == "repo2" {
			repo2Status = &status.RepoStatuses[i]
			break
		}
	}
	if repo2Status == nil {
		t.Fatal("repo2 status not found")
	}
	if !repo2Status.Dirty {
		t.Error("expected repo2 to be dirty")
	}
}

func TestGetProjectStatus_IsDirtyError(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo1.isDirtyErr = errors.New("status check failed")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}

	coord := New(store, opener)

	status, err := coord.GetProjectStatus(ctx, proj)
	if err != nil {
		t.Fatalf("GetProjectStatus failed: %v", err)
	}

	if len(status.RepoStatuses) != 1 {
		t.Fatalf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
	if status.RepoStatuses[0].Error != "status check failed" {
		t.Errorf("expected status error to be set, got %q", status.RepoStatuses[0].Error)
	}
}

func TestGetWorkspaceStatus(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "test-workspace",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/test-workspace/repo1",
						BranchName:   "co/test-workspace",
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	coord := New(store, opener)

	status, err := coord.GetWorkspaceStatus(ctx, proj, "test-workspace")
	if err != nil {
		t.Fatalf("GetWorkspaceStatus failed: %v", err)
	}

	if status.Workspace.Name != "test-workspace" {
		t.Errorf("expected workspace name 'test-workspace', got %q", status.Workspace.Name)
	}
	if len(status.RepoStatuses) != 1 {
		t.Errorf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
}

func TestGetWorkspaceStatus_NotFound(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
	}

	coord := New(store, opener)

	_, err := coord.GetWorkspaceStatus(ctx, proj, "nonexistent")
	if !errors.Is(err, co.ErrWorkspaceNotFound) {
		t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
	}
}

func TestGetWorkspace(t *testing.T) {
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name: "test-proj",
		Workspaces: []co.Workspace{
			{Name: "workspace-1"},
			{Name: "workspace-2"},
		},
	}

	coord := New(store, opener)

	workspace, err := coord.GetWorkspace(proj, "workspace-1")
	if err != nil {
		t.Fatalf("GetWorkspace failed: %v", err)
	}
	if workspace.Name != "workspace-1" {
		t.Errorf("expected workspace name 'workspace-1', got %q", workspace.Name)
	}

	_, err = coord.GetWorkspace(proj, "nonexistent")
	if !errors.Is(err, co.ErrWorkspaceNotFound) {
		t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
	}
}

func TestGetProject(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	store.projects["test-proj"] = &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
	}

	coord := New(store, opener)

	proj, err := coord.GetProject(ctx, "/root")
	if err != nil {
		t.Fatalf("GetProject failed: %v", err)
	}
	if proj.Name != "test-proj" {
		t.Errorf("expected project name 'test-proj', got %q", proj.Name)
	}

	_, err = coord.GetProject(ctx, "/nonexistent")
	if !errors.Is(err, co.ErrProjectNotFound) {
		t.Errorf("expected ErrProjectNotFound, got %v", err)
	}
}

func TestDeleteWorkspace_DirtyRepo(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	// Create a mock repo for the worktree path (dirty)
	worktreeRepo := newMockRepository("/tmp/workspaces/test-proj/to-delete/repo1", "co/to-delete", "abc123")
	worktreeRepo.dirty = true
	opener.repos["/tmp/workspaces/test-proj/to-delete/repo1"] = worktreeRepo

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	// Should fail without force
	_, err := coord.DeleteWorkspace(ctx, proj, "to-delete", false)
	if !errors.Is(err, co.ErrWorkspaceDirty) {
		t.Errorf("expected ErrWorkspaceDirty, got %v", err)
	}

	// Workspace should still exist
	if len(proj.Workspaces) != 1 {
		t.Error("workspace should not have been deleted")
	}
}

func TestDeleteWorkspace_DirtyRepoWithForce(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	// Create mock repos
	rootRepo := newMockRepository("/root/repo1", "main", "abc123")
	worktreeRepo := newMockRepository("/tmp/workspaces/test-proj/to-delete/repo1", "co/to-delete", "abc123")
	worktreeRepo.dirty = true
	opener.repos["/root/repo1"] = rootRepo
	opener.repos["/tmp/workspaces/test-proj/to-delete/repo1"] = worktreeRepo

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	// Should succeed with force
	_, err := coord.DeleteWorkspace(ctx, proj, "to-delete", true)
	if err != nil {
		t.Fatalf("DeleteWorkspace with force failed: %v", err)
	}

	// Workspace should be deleted
	if len(proj.Workspaces) != 0 {
		t.Error("workspace should have been deleted")
	}
}

func TestCreateWorkspace_WithBaseBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	result, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{
		BaseBranch: "develop",
	})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	if result.Workspace.BaseBranch != "develop" {
		t.Errorf("expected base branch 'develop', got %q", result.Workspace.BaseBranch)
	}

	// Verify worktree options used the base branch
	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")
	repo2Path := filepath.Join(workspacePath, "feature-1", "repo2")

	repo1Opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if repo1Opts.BaseBranch != "develop" {
		t.Errorf("expected repo1 base branch 'develop', got %q", repo1Opts.BaseBranch)
	}

	repo2Opts, ok := repo2.createWorktreeOpts[repo2Path]
	if !ok {
		t.Fatalf("expected worktree options for repo2 path %s", repo2Path)
	}
	if repo2Opts.BaseBranch != "develop" {
		t.Errorf("expected repo2 base branch 'develop', got %q", repo2Opts.BaseBranch)
	}
}

func TestCreateWorkspace_BaseBranchAndFromConflict(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Workspaces: []co.Workspace{
			{
				Name: "parent",
				RepoStates: map[string]co.RepoState{
					"repo1": {BranchName: "co/parent", Status: co.RepoStatusCreated},
				},
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "child", CreateWorkspaceOptions{
		FromWorkspace: "parent",
		BaseBranch:    "develop",
	})
	if err == nil {
		t.Fatal("expected error when using both --from and --base")
	}
	if err.Error() != "cannot use both --from and --base" {
		t.Errorf("expected 'cannot use both --from and --base', got %q", err.Error())
	}
}

func TestGetCurrentWorkspace(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	store.projects["test-proj"] = &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Workspaces: []co.Workspace{
			{
				Name: "feature-1",
				Path: "/tmp/workspaces/test-proj/feature-1",
			},
		},
	}

	coord := New(store, opener)

	t.Run("InWorkspace", func(t *testing.T) {
		proj, name, err := coord.GetCurrentWorkspace(ctx, "/tmp/workspaces/test-proj/feature-1/repo1")
		if err != nil {
			t.Fatalf("GetCurrentWorkspace failed: %v", err)
		}
		if proj == nil {
			t.Fatal("expected project to be returned")
		}
		if name != "feature-1" {
			t.Errorf("expected workspace name 'feature-1', got %q", name)
		}
	})

	t.Run("NotInWorkspace", func(t *testing.T) {
		proj, name, err := coord.GetCurrentWorkspace(ctx, "/some/other/path")
		if err != nil {
			t.Fatalf("GetCurrentWorkspace failed: %v", err)
		}
		if proj != nil {
			t.Error("expected nil project")
		}
		if name != "" {
			t.Errorf("expected empty workspace name, got %q", name)
		}
	})
}

func TestCreateWorkspace_ExistingLocalBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Pre-populate local branch co/feature-1
	repo1.branches["co/feature-1"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if opts.CreateBranch {
		t.Error("expected CreateBranch to be false when local branch exists")
	}
}

func TestCreateWorkspace_ExistingRemoteBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Set remote branch co/feature-1
	repo1.remoteBranches["co/feature-1"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if !opts.CreateBranch {
		t.Error("expected CreateBranch to be true when creating from remote branch")
	}
	if opts.BaseBranch != "origin/co/feature-1" {
		t.Errorf("expected base branch 'origin/co/feature-1', got %q", opts.BaseBranch)
	}
}

func TestCreateWorkspace_FromSkipsBranchDetection(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Pre-populate local branch that would match
	repo1.branches["co/parent--child"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "parent",
				RepoStates: map[string]co.RepoState{
					"repo1": {BranchName: "co/parent", Status: co.RepoStatusCreated},
				},
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "child", CreateWorkspaceOptions{
		FromWorkspace: "parent",
	})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "child", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if !opts.CreateBranch {
		t.Error("expected CreateBranch to remain true when using --from (branch detection should be skipped)")
	}
}

func TestDeleteWorkspace_RemoveWorktreeFails(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo1.removeWorktreeErr = errors.New("remove failed")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)
	result, err := coord.DeleteWorkspace(ctx, proj, "to-delete", true)
	if err == nil {
		t.Fatal("expected error due to failed worktree removal")
	}
	if len(result.FailedWorktrees) != 1 || result.FailedWorktrees[0] != "repo1" {
		t.Errorf("expected FailedWorktrees=[repo1], got %v", result.FailedWorktrees)
	}
	if len(proj.Workspaces) != 1 {
		t.Error("expected workspace metadata to be preserved on failure")
	}
}

func TestDeleteWorkspace_DeleteBranchFails(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo1.deleteBranchErr = errors.New("branch locked")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)
	result, err := coord.DeleteWorkspace(ctx, proj, "to-delete", true)
	if err == nil {
		t.Fatal("expected error due to failed branch deletion")
	}
	if len(result.FailedWorktrees) != 0 {
		t.Errorf("expected no FailedWorktrees, got %v", result.FailedWorktrees)
	}
	if len(result.FailedBranches) != 1 || result.FailedBranches[0] != "repo1" {
		t.Errorf("expected FailedBranches=[repo1], got %v", result.FailedBranches)
	}
	if len(proj.Workspaces) != 1 {
		t.Error("expected workspace metadata to be preserved on failure")
	}
}

func TestDeleteWorkspace_OpenFailsDuringDelete(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()
	// Do NOT add repo1 to opener — Open will fail

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)
	result, err := coord.DeleteWorkspace(ctx, proj, "to-delete", true)
	if err == nil {
		t.Fatal("expected error due to failed repo open")
	}
	if len(result.FailedWorktrees) != 1 {
		t.Errorf("expected 1 FailedWorktree, got %v", result.FailedWorktrees)
	}
	if len(proj.Workspaces) != 1 {
		t.Error("expected workspace metadata to be preserved on failure")
	}
}

func TestDeleteWorkspace_PartialFailurePreservesMetadata(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	repo2.removeWorktreeErr = errors.New("remove failed")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
					"repo2": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo2",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)
	result, err := coord.DeleteWorkspace(ctx, proj, "to-delete", true)
	if err == nil {
		t.Fatal("expected error due to partial failure")
	}
	if len(result.FailedWorktrees) != 1 || result.FailedWorktrees[0] != "repo2" {
		t.Errorf("expected FailedWorktrees=[repo2], got %v", result.FailedWorktrees)
	}
	// Metadata should be preserved so user can retry
	if len(proj.Workspaces) != 1 {
		t.Error("expected workspace metadata to be preserved on partial failure")
	}
	if proj.Workspaces[0].Name != "to-delete" {
		t.Errorf("expected preserved workspace name 'to-delete', got %q", proj.Workspaces[0].Name)
	}
}

func TestDeleteWorkspace_SkipsFailedRepoStatus(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "to-delete",
				Path: "/tmp/workspaces/test-proj/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
					"repo2": {
						Status: co.RepoStatusFailed,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)
	result, err := coord.DeleteWorkspace(ctx, proj, "to-delete", true)
	if err != nil {
		t.Fatalf("DeleteWorkspace failed: %v", err)
	}
	if len(result.FailedWorktrees) != 0 {
		t.Errorf("expected no FailedWorktrees, got %v", result.FailedWorktrees)
	}
	if len(result.FailedBranches) != 0 {
		t.Errorf("expected no FailedBranches, got %v", result.FailedBranches)
	}
}

func TestInitProject_DiscoverError(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()
	opener.discoverErr = errors.New("fs error")

	coord := New(store, opener)
	_, err := coord.InitProject(ctx, "test-proj", "/root")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "discover repositories") {
		t.Errorf("expected error about discover repositories, got: %v", err)
	}
}

func TestInitProject_PartialOpenFailure(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	// Add only repo1, not repo2
	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)
	// Manually add repo2 to discoverResp without adding to repos map
	opener.discoverResp = append(opener.discoverResp, "/root/repo2")

	coord := New(store, opener)
	result, err := coord.InitProject(ctx, "test-proj", "/root")
	if err != nil {
		t.Fatalf("InitProject failed: %v", err)
	}
	if len(result.Project.Repositories) != 1 {
		t.Errorf("expected 1 repository, got %d", len(result.Project.Repositories))
	}
	if result.Project.Repositories[0].Name != "repo1" {
		t.Errorf("expected repo1, got %s", result.Project.Repositories[0].Name)
	}
}

func TestInitProject_AllReposFailToOpen(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()
	opener.discoverResp = []string{"/root/repo1", "/root/repo2"}

	coord := New(store, opener)
	_, err := coord.InitProject(ctx, "test-proj", "/root")
	if !errors.Is(err, co.ErrNoRepositories) {
		t.Errorf("expected ErrNoRepositories, got %v", err)
	}
}

func TestInitProject_LoadProjectError(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	store.loadProjectErr = errors.New("storage corrupted")
	opener := newMockOpener()

	coord := New(store, opener)
	_, err := coord.InitProject(ctx, "test-proj", "/root")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "check existing project") {
		t.Errorf("expected error about check existing project, got: %v", err)
	}
}

func TestInitProject_DefaultBranchFallback(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo1.defaultBranchErr = errors.New("no remote")
	opener.addRepo(repo1)

	coord := New(store, opener)
	result, err := coord.InitProject(ctx, "test-proj", "/root")
	if err != nil {
		t.Fatalf("InitProject failed: %v", err)
	}
	if result.Project.Repositories[0].DefaultBranch != "main" {
		t.Errorf("expected fallback to 'main', got %q", result.Project.Repositories[0].DefaultBranch)
	}
}

func TestGetWorkspaceStatus_FailedRepoStatus(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "test-ws",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						Status: co.RepoStatusFailed,
					},
				},
			},
		},
	}

	coord := New(store, opener)
	status, err := coord.GetWorkspaceStatus(ctx, proj, "test-ws")
	if err != nil {
		t.Fatalf("GetWorkspaceStatus failed: %v", err)
	}
	if len(status.RepoStatuses) != 1 {
		t.Fatalf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
	if status.RepoStatuses[0].Status != "failed" {
		t.Errorf("expected status 'failed', got %q", status.RepoStatuses[0].Status)
	}
}

func TestGetWorkspaceStatus_BranchMissing(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Do NOT add "co/test-ws" to branches — BranchExists will return false
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Workspaces: []co.Workspace{
			{
				Name: "test-ws",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/workspaces/test-proj/test-ws/repo1",
						BranchName:   "co/test-ws",
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	coord := New(store, opener)
	status, err := coord.GetWorkspaceStatus(ctx, proj, "test-ws")
	if err != nil {
		t.Fatalf("GetWorkspaceStatus failed: %v", err)
	}
	if len(status.RepoStatuses) != 1 {
		t.Fatalf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
	if status.RepoStatuses[0].Status != "branch missing" {
		t.Errorf("expected status 'branch missing', got %q", status.RepoStatuses[0].Status)
	}
}

func TestCreateWorkspace_ExistingLocalUnprefixedBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Local unprefixed branch "feature-1" exists (no co/ prefix)
	repo1.branches["feature-1"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if !opts.CreateBranch {
		t.Error("expected CreateBranch to be true (creating co/feature-1 based on feature-1)")
	}
	if opts.BaseBranch != "feature-1" {
		t.Errorf("expected base branch 'feature-1', got %q", opts.BaseBranch)
	}
}

func TestCreateWorkspace_ExistingRemoteUnprefixedBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Remote unprefixed branch "feature-1" exists
	repo1.remoteBranches["feature-1"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if !opts.CreateBranch {
		t.Error("expected CreateBranch to be true (creating co/feature-1 based on origin/feature-1)")
	}
	if opts.BaseBranch != "origin/feature-1" {
		t.Errorf("expected base branch 'origin/feature-1', got %q", opts.BaseBranch)
	}
}

func TestCreateWorkspace_PrefixedTakesPriorityOverUnprefixed(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Both co/feature-1 (local) and feature-1 (local) exist
	repo1.branches["co/feature-1"] = struct{}{}
	repo1.branches["feature-1"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if opts.CreateBranch {
		t.Error("expected CreateBranch to be false when local co/feature-1 exists (prefixed takes priority)")
	}
}

func TestCreateWorkspace_PrefersRemoteDefaultBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// Remote has the default branch
	repo1.remoteBranches["main"] = struct{}{}
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if opts.BaseBranch != "origin/main" {
		t.Errorf("expected base branch 'origin/main', got %q", opts.BaseBranch)
	}
}

func TestCreateWorkspace_FallsBackToLocalDefaultBranch(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	// No remote branches — local only
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)

	_, err := coord.CreateWorkspace(ctx, proj, "feature-1", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	workspacePath := store.WorkspacesPath(proj.Name)
	repo1Path := filepath.Join(workspacePath, "feature-1", "repo1")

	opts, ok := repo1.createWorktreeOpts[repo1Path]
	if !ok {
		t.Fatalf("expected worktree options for repo1 path %s", repo1Path)
	}
	if opts.BaseBranch != "main" {
		t.Errorf("expected base branch 'main' (local fallback), got %q", opts.BaseBranch)
	}
}

func TestCreateWorkspace_InjectFiles(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()

	store := newMockStore()
	store.workspacesPath = tmpDir
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		InjectFiles: map[string]string{
			"CLAUDE.md":        "# Test CLAUDE.md\nHello world\n",
			"nested/README.md": "# Nested file\n",
		},
	}
	store.projects["test-proj"] = proj

	coord := New(store, opener)
	result, err := coord.CreateWorkspace(ctx, proj, "inject-test", CreateWorkspaceOptions{})
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	wsPath := result.Workspace.Path

	// Verify CLAUDE.md was written
	data, err := os.ReadFile(filepath.Join(wsPath, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("failed to read CLAUDE.md: %v", err)
	}
	if string(data) != "# Test CLAUDE.md\nHello world\n" {
		t.Errorf("unexpected CLAUDE.md content: %q", string(data))
	}

	// Verify nested file was written
	data, err = os.ReadFile(filepath.Join(wsPath, "nested", "README.md"))
	if err != nil {
		t.Fatalf("failed to read nested/README.md: %v", err)
	}
	if string(data) != "# Nested file\n" {
		t.Errorf("unexpected nested/README.md content: %q", string(data))
	}
}

func TestGetProjectStatus_OpenFailure(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()
	// Do NOT add repo1 to opener

	proj := &co.Project{
		Name:     "test-proj",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}

	coord := New(store, opener)
	status, err := coord.GetProjectStatus(ctx, proj)
	if err != nil {
		t.Fatalf("GetProjectStatus failed: %v", err)
	}
	if len(status.RepoStatuses) != 1 {
		t.Fatalf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
	if status.RepoStatuses[0].Error == "" {
		t.Error("expected error string to be set for repo1")
	}
}

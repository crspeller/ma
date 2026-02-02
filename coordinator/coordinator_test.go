package coordinator

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	co "github.com/christopher/co"
)

// mockRepository implements GitRepository for testing.
type mockRepository struct {
	mu sync.Mutex

	path          string
	defaultBranch string
	head          string
	dirty         bool
	isDirtyErr    error

	worktrees map[string]struct{}
	branches  map[string]struct{}

	createWorktreeOpts map[string]WorktreeOptions

	createWorktreeErr error
	removeWorktreeErr error
	deleteBranchErr   error
}

func newMockRepository(path, defaultBranch, head string) *mockRepository {
	return &mockRepository{
		path:               path,
		defaultBranch:      defaultBranch,
		head:               head,
		worktrees:          make(map[string]struct{}),
		branches:           map[string]struct{}{defaultBranch: {}},
		createWorktreeOpts: make(map[string]WorktreeOptions),
	}
}

func (m *mockRepository) CreateWorktree(ctx context.Context, path, branch string, opts WorktreeOptions) error {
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

func (m *mockRepository) RemoveWorktree(ctx context.Context, path string) error {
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

func (m *mockRepository) DefaultBranch(ctx context.Context) (string, error) {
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

// mockOpener implements GitOpener for testing.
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

func (m *mockOpener) Open(ctx context.Context, path string) (GitRepository, error) {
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

// mockStore implements Store for testing.
type mockStore struct {
	workspaces   map[string]*co.Workspace
	projectsPath string
}

func newMockStore() *mockStore {
	return &mockStore{
		workspaces:   make(map[string]*co.Workspace),
		projectsPath: "/tmp/projects",
	}
}

func (m *mockStore) SaveWorkspace(ws *co.Workspace) error {
	m.workspaces[ws.Name] = ws
	return nil
}

func (m *mockStore) LoadWorkspace(name string) (*co.Workspace, error) {
	ws, ok := m.workspaces[name]
	if !ok {
		return nil, co.ErrWorkspaceNotFound
	}
	return ws, nil
}

func (m *mockStore) FindWorkspaceByPath(path string) (*co.Workspace, error) {
	for _, ws := range m.workspaces {
		if ws.RootPath == path {
			return ws, nil
		}
		// Check project paths
		for _, p := range ws.Projects {
			if p.Path == path || (len(path) > len(p.Path) && path[:len(p.Path)+1] == p.Path+"/") {
				return ws, nil
			}
		}
	}
	return nil, co.ErrWorkspaceNotFound
}

func (m *mockStore) FindProjectByPath(path string) (*co.Workspace, *co.Project, error) {
	for _, ws := range m.workspaces {
		for i := range ws.Projects {
			p := &ws.Projects[i]
			if p.Path == path || (len(path) > len(p.Path) && path[:len(p.Path)+1] == p.Path+"/") {
				return ws, p, nil
			}
		}
	}
	return nil, nil, co.ErrProjectNotFound
}

func (m *mockStore) ListWorkspaces() ([]string, error) {
	var names []string
	for name := range m.workspaces {
		names = append(names, name)
	}
	return names, nil
}

func (m *mockStore) ProjectsPath(workspaceName string) string {
	return m.projectsPath + "/" + workspaceName
}

func (m *mockStore) WorkspacePath(name string) string {
	return "/tmp/workspaces/" + name + "/workspace.yaml"
}

func TestInitWorkspace(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "master", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	coord := New(store, opener)

	result, err := coord.InitWorkspace(ctx, "test-ws", "/root")
	if err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	if result.IsUpdate {
		t.Error("expected IsUpdate to be false for new workspace")
	}

	ws := result.Workspace
	if ws.Name != "test-ws" {
		t.Errorf("expected workspace name 'test-ws', got %q", ws.Name)
	}
	if ws.RootPath != "/root" {
		t.Errorf("expected root path '/root', got %q", ws.RootPath)
	}
	if len(ws.Repositories) != 2 {
		t.Errorf("expected 2 repositories, got %d", len(ws.Repositories))
	}

	// Verify workspace was saved
	saved, err := store.LoadWorkspace("test-ws")
	if err != nil {
		t.Fatalf("LoadWorkspace failed: %v", err)
	}
	if saved.Name != ws.Name {
		t.Error("saved workspace doesn't match")
	}
}

func TestInitWorkspace_Update(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	// Pre-populate with existing workspace
	store.workspaces["test-ws"] = &co.Workspace{
		Name:        "test-ws",
		RootPath:    "/root",
		Description: "existing description",
		CopyPath:    "shared/config",
		Projects: []co.Project{
			{Name: "existing-project"},
		},
	}

	coord := New(store, opener)

	result, err := coord.InitWorkspace(ctx, "test-ws", "/root")
	if err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	if !result.IsUpdate {
		t.Error("expected IsUpdate to be true for existing workspace")
	}

	// Verify existing data preserved
	ws := result.Workspace
	if ws.Description != "existing description" {
		t.Errorf("expected description preserved, got %q", ws.Description)
	}
	if ws.CopyPath != "shared/config" {
		t.Errorf("expected copy_path preserved, got %q", ws.CopyPath)
	}
	if len(ws.Projects) != 1 {
		t.Errorf("expected 1 project preserved, got %d", len(ws.Projects))
	}
}

func TestInitWorkspace_NoRepositories(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	coord := New(store, opener)

	_, err := coord.InitWorkspace(ctx, "test-ws", "/empty")
	if !errors.Is(err, co.ErrNoRepositories) {
		t.Errorf("expected ErrNoRepositories, got %v", err)
	}
}

func TestCreateProject(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	result, err := coord.CreateProject(ctx, ws, "feature-1", CreateProjectOptions{})
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	if result.Project.Name != "feature-1" {
		t.Errorf("expected project name 'feature-1', got %q", result.Project.Name)
	}
	if result.Project.BaseBranch != "main" {
		t.Errorf("expected base branch 'main', got %q", result.Project.BaseBranch)
	}
	if len(result.FailedRepos) != 0 {
		t.Errorf("expected no failed repos, got %v", result.FailedRepos)
	}
	if len(result.Project.RepoStates) != 2 {
		t.Errorf("expected 2 repo states, got %d", len(result.Project.RepoStates))
	}

	// Verify branches created
	for _, state := range result.Project.RepoStates {
		if state.Status != co.RepoStatusCreated {
			t.Errorf("expected status 'created', got %q", state.Status)
		}
		if state.BranchName != "co/feature-1" {
			t.Errorf("expected branch 'co/feature-1', got %q", state.BranchName)
		}
	}

	// Verify project saved to workspace
	if len(ws.Projects) != 1 {
		t.Errorf("expected 1 project in workspace, got %d", len(ws.Projects))
	}
}

func TestCreateProject_FromParent(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "parent",
				RepoStates: map[string]co.RepoState{
					"repo1": {BranchName: "co/parent", Status: co.RepoStatusCreated},
				},
			},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	result, err := coord.CreateProject(ctx, ws, "child", CreateProjectOptions{
		FromProject: "parent",
	})
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	if result.Project.ParentProject != "parent" {
		t.Errorf("expected parent 'parent', got %q", result.Project.ParentProject)
	}
	if result.Project.RepoStates["repo1"].BranchName != "co/parent--child" {
		t.Errorf("expected branch 'co/parent--child', got %q", result.Project.RepoStates["repo1"].BranchName)
	}
}

func TestCreateProject_FromParent_UsesRepoBaseBranches(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "parent",
				RepoStates: map[string]co.RepoState{
					"repo1": {BranchName: "co/parent", Status: co.RepoStatusCreated},
					"repo2": {BranchName: "co/parent-alt", Status: co.RepoStatusCreated},
				},
			},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	_, err := coord.CreateProject(ctx, ws, "child", CreateProjectOptions{FromProject: "parent"})
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	projectPath := store.ProjectsPath(ws.Name)
	repo1Path := filepath.Join(projectPath, "child", "repo1")
	repo2Path := filepath.Join(projectPath, "child", "repo2")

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

func TestCreateProject_AlreadyExists(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Projects: []co.Project{
			{Name: "existing"},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	_, err := coord.CreateProject(ctx, ws, "existing", CreateProjectOptions{})
	if !errors.Is(err, co.ErrProjectExists) {
		t.Errorf("expected ErrProjectExists, got %v", err)
	}
}

func TestCreateProject_ParentNotFound(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	_, err := coord.CreateProject(ctx, ws, "child", CreateProjectOptions{
		FromProject: "nonexistent",
	})
	if !errors.Is(err, co.ErrParentProjectNotFound) {
		t.Errorf("expected ErrParentProjectNotFound, got %v", err)
	}
}

func TestCreateProject_PartialFailure(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	repo2.createWorktreeErr = errors.New("worktree creation failed")
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	result, err := coord.CreateProject(ctx, ws, "feature-1", CreateProjectOptions{})
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	if len(result.FailedRepos) != 1 {
		t.Errorf("expected 1 failed repo, got %d", len(result.FailedRepos))
	}
	if result.FailedRepos[0] != "repo2" {
		t.Errorf("expected failed repo 'repo2', got %q", result.FailedRepos[0])
	}

	// repo1 should still be created
	if result.Project.RepoStates["repo1"].Status != co.RepoStatusCreated {
		t.Error("expected repo1 to be created")
	}
	// repo2 should be marked as failed
	if result.Project.RepoStates["repo2"].Status != co.RepoStatusFailed {
		t.Error("expected repo2 to be failed")
	}
}

func TestDeleteProject(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "to-delete",
				Path: "/tmp/projects/test-ws/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/projects/test-ws/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	result, err := coord.DeleteProject(ctx, ws, "to-delete", false)
	if err != nil {
		t.Fatalf("DeleteProject failed: %v", err)
	}

	if len(result.FailedWorktrees) != 0 {
		t.Errorf("expected no failed worktrees, got %v", result.FailedWorktrees)
	}
	if len(result.FailedBranches) != 0 {
		t.Errorf("expected no failed branches, got %v", result.FailedBranches)
	}

	// Verify project removed from workspace
	if len(ws.Projects) != 0 {
		t.Errorf("expected 0 projects in workspace, got %d", len(ws.Projects))
	}
}

func TestDeleteProject_NotFound(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	_, err := coord.DeleteProject(ctx, ws, "nonexistent", false)
	if !errors.Is(err, co.ErrProjectNotFound) {
		t.Errorf("expected ErrProjectNotFound, got %v", err)
	}
}

func TestDeleteProject_HasSubProject(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Projects: []co.Project{
			{Name: "parent"},
			{Name: "child", ParentProject: "parent"},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	_, err := coord.DeleteProject(ctx, ws, "parent", false)
	if err == nil {
		t.Error("expected error when deleting project with sub-projects")
	}
}

func TestGetWorkspaceStatus(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo2 := newMockRepository("/root/repo2", "main", "def456")
	repo2.dirty = true
	opener.addRepo(repo1)
	opener.addRepo(repo2)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
			{Name: "repo2", Path: "/root/repo2", DefaultBranch: "main"},
		},
	}

	coord := New(store, opener)

	status, err := coord.GetWorkspaceStatus(ctx, ws)
	if err != nil {
		t.Fatalf("GetWorkspaceStatus failed: %v", err)
	}

	if status.Workspace != ws {
		t.Error("expected status to reference same workspace")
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

func TestGetWorkspaceStatus_IsDirtyError(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	repo1.isDirtyErr = errors.New("status check failed")
	opener.addRepo(repo1)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
	}

	coord := New(store, opener)

	status, err := coord.GetWorkspaceStatus(ctx, ws)
	if err != nil {
		t.Fatalf("GetWorkspaceStatus failed: %v", err)
	}

	if len(status.RepoStatuses) != 1 {
		t.Fatalf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
	if status.RepoStatuses[0].Error != "status check failed" {
		t.Errorf("expected status error to be set, got %q", status.RepoStatuses[0].Error)
	}
}

func TestGetProjectStatus(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	repo1 := newMockRepository("/root/repo1", "main", "abc123")
	opener.addRepo(repo1)

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "test-project",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/projects/test-ws/test-project/repo1",
						BranchName:   "co/test-project",
						Status:       co.RepoStatusCreated,
					},
				},
			},
		},
	}

	coord := New(store, opener)

	status, err := coord.GetProjectStatus(ctx, ws, "test-project")
	if err != nil {
		t.Fatalf("GetProjectStatus failed: %v", err)
	}

	if status.Project.Name != "test-project" {
		t.Errorf("expected project name 'test-project', got %q", status.Project.Name)
	}
	if len(status.RepoStatuses) != 1 {
		t.Errorf("expected 1 repo status, got %d", len(status.RepoStatuses))
	}
}

func TestGetProjectStatus_NotFound(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
	}

	coord := New(store, opener)

	_, err := coord.GetProjectStatus(ctx, ws, "nonexistent")
	if !errors.Is(err, co.ErrProjectNotFound) {
		t.Errorf("expected ErrProjectNotFound, got %v", err)
	}
}

func TestListProjects(t *testing.T) {
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name: "test-ws",
		Projects: []co.Project{
			{Name: "project-1"},
			{Name: "project-2"},
		},
	}

	coord := New(store, opener)

	projects := coord.ListProjects(ws)
	if len(projects) != 2 {
		t.Errorf("expected 2 projects, got %d", len(projects))
	}
}

func TestGetProject(t *testing.T) {
	store := newMockStore()
	opener := newMockOpener()

	ws := &co.Workspace{
		Name: "test-ws",
		Projects: []co.Project{
			{Name: "project-1"},
			{Name: "project-2"},
		},
	}

	coord := New(store, opener)

	project, err := coord.GetProject(ws, "project-1")
	if err != nil {
		t.Fatalf("GetProject failed: %v", err)
	}
	if project.Name != "project-1" {
		t.Errorf("expected project name 'project-1', got %q", project.Name)
	}

	_, err = coord.GetProject(ws, "nonexistent")
	if !errors.Is(err, co.ErrProjectNotFound) {
		t.Errorf("expected ErrProjectNotFound, got %v", err)
	}
}

func TestGetWorkspace(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	store.workspaces["test-ws"] = &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
	}

	coord := New(store, opener)

	ws, err := coord.GetWorkspace(ctx, "/root")
	if err != nil {
		t.Fatalf("GetWorkspace failed: %v", err)
	}
	if ws.Name != "test-ws" {
		t.Errorf("expected workspace name 'test-ws', got %q", ws.Name)
	}

	_, err = coord.GetWorkspace(ctx, "/nonexistent")
	if !errors.Is(err, co.ErrWorkspaceNotFound) {
		t.Errorf("expected ErrWorkspaceNotFound, got %v", err)
	}
}

func TestDeleteProject_DirtyRepo(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	// Create a mock repo for the worktree path (dirty)
	worktreeRepo := newMockRepository("/tmp/projects/test-ws/to-delete/repo1", "co/to-delete", "abc123")
	worktreeRepo.dirty = true
	opener.repos["/tmp/projects/test-ws/to-delete/repo1"] = worktreeRepo

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "to-delete",
				Path: "/tmp/projects/test-ws/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/projects/test-ws/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	// Should fail without force
	_, err := coord.DeleteProject(ctx, ws, "to-delete", false)
	if !errors.Is(err, co.ErrProjectDirty) {
		t.Errorf("expected ErrProjectDirty, got %v", err)
	}

	// Project should still exist
	if len(ws.Projects) != 1 {
		t.Error("project should not have been deleted")
	}
}

func TestDeleteProject_DirtyRepoWithForce(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	// Create mock repos
	rootRepo := newMockRepository("/root/repo1", "main", "abc123")
	worktreeRepo := newMockRepository("/tmp/projects/test-ws/to-delete/repo1", "co/to-delete", "abc123")
	worktreeRepo.dirty = true
	opener.repos["/root/repo1"] = rootRepo
	opener.repos["/tmp/projects/test-ws/to-delete/repo1"] = worktreeRepo

	ws := &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Repositories: []co.Repository{
			{Name: "repo1", Path: "/root/repo1", DefaultBranch: "main"},
		},
		Projects: []co.Project{
			{
				Name: "to-delete",
				Path: "/tmp/projects/test-ws/to-delete",
				RepoStates: map[string]co.RepoState{
					"repo1": {
						WorktreePath: "/tmp/projects/test-ws/to-delete/repo1",
						BranchName:   "co/to-delete",
						Status:       co.RepoStatusCreated,
					},
				},
				CreatedAt: time.Now(),
			},
		},
	}
	store.workspaces["test-ws"] = ws

	coord := New(store, opener)

	// Should succeed with force
	_, err := coord.DeleteProject(ctx, ws, "to-delete", true)
	if err != nil {
		t.Fatalf("DeleteProject with force failed: %v", err)
	}

	// Project should be deleted
	if len(ws.Projects) != 0 {
		t.Error("project should have been deleted")
	}
}

func TestGetCurrentProject(t *testing.T) {
	ctx := context.Background()
	store := newMockStore()
	opener := newMockOpener()

	store.workspaces["test-ws"] = &co.Workspace{
		Name:     "test-ws",
		RootPath: "/root",
		Projects: []co.Project{
			{
				Name: "feature-1",
				Path: "/tmp/projects/test-ws/feature-1",
			},
		},
	}

	coord := New(store, opener)

	t.Run("InProject", func(t *testing.T) {
		ws, name, err := coord.GetCurrentProject(ctx, "/tmp/projects/test-ws/feature-1/repo1")
		if err != nil {
			t.Fatalf("GetCurrentProject failed: %v", err)
		}
		if ws == nil {
			t.Fatal("expected workspace to be returned")
		}
		if name != "feature-1" {
			t.Errorf("expected project name 'feature-1', got %q", name)
		}
	})

	t.Run("NotInProject", func(t *testing.T) {
		ws, name, err := coord.GetCurrentProject(ctx, "/some/other/path")
		if err != nil {
			t.Fatalf("GetCurrentProject failed: %v", err)
		}
		if ws != nil {
			t.Error("expected nil workspace")
		}
		if name != "" {
			t.Errorf("expected empty project name, got %q", name)
		}
	})
}

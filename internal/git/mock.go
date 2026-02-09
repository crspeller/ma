package git

import (
	"context"
	"sync"
)

// MockRepository is a mock implementation of Repository for testing
type MockRepository struct {
	mu sync.Mutex

	path          string
	defaultBranch string
	head          string
	dirty         bool

	worktrees      map[string]Worktree // path -> worktree
	branches       map[string]string   // branch name -> commit hash
	remoteBranches map[string]string   // remote branch name -> commit hash

	// For error injection
	CreateWorktreeErr error
	RemoveWorktreeErr error
	CreateBranchErr   error
	DeleteBranchErr   error
}

// NewMockRepository creates a new mock repository
func NewMockRepository(path, defaultBranch, head string) *MockRepository {
	return &MockRepository{
		path:           path,
		defaultBranch:  defaultBranch,
		head:           head,
		worktrees:      make(map[string]Worktree),
		branches:       map[string]string{defaultBranch: head},
		remoteBranches: make(map[string]string),
	}
}

func (m *MockRepository) CreateWorktree(ctx context.Context, path, branch string, opts WorktreeOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.CreateWorktreeErr != nil {
		return m.CreateWorktreeErr
	}
	m.worktrees[path] = Worktree{Path: path, Branch: branch, Head: m.head}
	if opts.CreateBranch {
		m.branches[branch] = m.head
	}
	return nil
}

func (m *MockRepository) RemoveWorktree(ctx context.Context, path string, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.RemoveWorktreeErr != nil {
		return m.RemoveWorktreeErr
	}
	delete(m.worktrees, path)
	return nil
}

func (m *MockRepository) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []Worktree
	for _, w := range m.worktrees {
		result = append(result, w)
	}
	return result, nil
}

func (m *MockRepository) CreateBranch(ctx context.Context, name string, opts CreateBranchOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.CreateBranchErr != nil {
		return m.CreateBranchErr
	}
	m.branches[name] = m.head
	return nil
}

func (m *MockRepository) DeleteBranch(ctx context.Context, name string, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.DeleteBranchErr != nil {
		return m.DeleteBranchErr
	}
	delete(m.branches, name)
	return nil
}

func (m *MockRepository) BranchExists(ctx context.Context, name string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, exists := m.branches[name]
	return exists, nil
}

func (m *MockRepository) RemoteBranchExists(ctx context.Context, name string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, exists := m.remoteBranches[name]
	return exists, nil
}

func (m *MockRepository) AddRemoteBranch(name, hash string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.remoteBranches[name] = hash
}

func (m *MockRepository) Fetch(ctx context.Context) error {
	return nil
}

func (m *MockRepository) DefaultBranch(ctx context.Context) (string, error) {
	return m.defaultBranch, nil
}

func (m *MockRepository) Head(ctx context.Context) (string, error) {
	return m.head, nil
}

func (m *MockRepository) IsDirty(ctx context.Context) (bool, error) {
	return m.dirty, nil
}

func (m *MockRepository) Path() string {
	return m.path
}

func (m *MockRepository) SetDirty(dirty bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dirty = dirty
}

// MockOpener is a mock implementation of Opener for testing
type MockOpener struct {
	repos map[string]*MockRepository
	paths []string // discovered repo paths

	OpenErr     error
	DiscoverErr error
}

// NewMockOpener creates a new mock opener
func NewMockOpener() *MockOpener {
	return &MockOpener{
		repos: make(map[string]*MockRepository),
	}
}

func (m *MockOpener) AddRepo(repo *MockRepository) {
	m.repos[repo.path] = repo
	m.paths = append(m.paths, repo.path)
}

func (m *MockOpener) Open(ctx context.Context, path string) (Repository, error) {
	if m.OpenErr != nil {
		return nil, m.OpenErr
	}
	repo, ok := m.repos[path]
	if !ok {
		return nil, context.Canceled // use a sentinel error
	}
	return repo, nil
}

func (m *MockOpener) Discover(ctx context.Context, rootPath string) ([]string, error) {
	if m.DiscoverErr != nil {
		return nil, m.DiscoverErr
	}
	return m.paths, nil
}

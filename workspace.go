package co

import "time"

// Workspace - a worktree-based branch of the project
type Workspace struct {
	Name            string               `yaml:"name"`
	BaseBranch      string               `yaml:"base_branch"`      // "main" or parent workspace branch
	ParentWorkspace string               `yaml:"parent,omitempty"` // for sub-workspaces
	Path            string               `yaml:"path"`             // ~/.co/workspaces/proj/workspace/
	RepoStates      map[string]RepoState `yaml:"repo_states"`
	CreatedAt       time.Time            `yaml:"created_at"`
	Metadata        map[string]string    `yaml:"metadata,omitempty"`
}

// RepoState tracks worktree state for a single repo in a workspace
type RepoState struct {
	WorktreePath string `yaml:"worktree_path"`
	BranchName   string `yaml:"branch_name"` // co/<workspace-name>
	CommitHash   string `yaml:"commit_hash"`
	Status       string `yaml:"status"` // created, failed
}

// RepoStatus constants
const (
	RepoStatusCreated = "created"
	RepoStatusFailed  = "failed"
)

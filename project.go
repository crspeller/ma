package co

import "time"

// Project - a worktree-based branch of the workspace
type Project struct {
	Name          string               `yaml:"name"`
	BaseBranch    string               `yaml:"base_branch"`      // "main" or parent project branch
	ParentProject string               `yaml:"parent,omitempty"` // for sub-projects
	Path          string               `yaml:"path"`             // ~/.co/projects/ws/project/
	RepoStates    map[string]RepoState `yaml:"repo_states"`
	CreatedAt     time.Time            `yaml:"created_at"`
}

// RepoState tracks worktree state for a single repo in a project
type RepoState struct {
	WorktreePath string `yaml:"worktree_path"`
	BranchName   string `yaml:"branch_name"` // co/<project-name>
	CommitHash   string `yaml:"commit_hash"`
	Status       string `yaml:"status"` // created, failed
}

// RepoStatus constants
const (
	RepoStatusCreated = "created"
	RepoStatusFailed  = "failed"
)

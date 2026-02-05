package co

import "errors"

var (
	ErrProjectNotFound         = errors.New("project not found")
	ErrProjectExists           = errors.New("project already exists")
	ErrWorkspaceNotFound       = errors.New("workspace not found")
	ErrWorkspaceExists         = errors.New("workspace already exists")
	ErrRepositoryNotFound      = errors.New("repository not found")
	ErrNoRepositories          = errors.New("no git repositories found")
	ErrWorktreeExists          = errors.New("worktree already exists")
	ErrBranchExists            = errors.New("branch already exists")
	ErrParentWorkspaceNotFound = errors.New("parent workspace not found")
	ErrWorkspaceDirty          = errors.New("workspace has uncommitted changes")
)

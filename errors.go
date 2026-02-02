package co

import "errors"

var (
	ErrWorkspaceNotFound     = errors.New("workspace not found")
	ErrWorkspaceExists       = errors.New("workspace already exists")
	ErrProjectNotFound       = errors.New("project not found")
	ErrProjectExists         = errors.New("project already exists")
	ErrRepositoryNotFound    = errors.New("repository not found")
	ErrNoRepositories        = errors.New("no git repositories found")
	ErrWorktreeExists        = errors.New("worktree already exists")
	ErrBranchExists          = errors.New("branch already exists")
	ErrParentProjectNotFound = errors.New("parent project not found")
	ErrProjectDirty          = errors.New("project has uncommitted changes")
)

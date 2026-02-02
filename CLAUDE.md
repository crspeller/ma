# Coordinator (co)

Git workspace and project management tool. Creates isolated worktree-based projects across multiple repositories.

## Build & Test
- `go build ./cmd/co` - Build CLI
- `go test ./...` - Run all tests
- `go test -v ./coordinator/...` - Test library API
- `go test -v ./internal/git/...` - Test git layer

## Architecture
- Root package exports types (Workspace, Project, errors)
- `coordinator/` - Library API (business logic, testable without CLI)
- `internal/git/` - Git abstraction (use mock.go for tests)
- `internal/storage/` - YAML persistence (~/.co/)
- `internal/cli/` - Thin CLI layer (arg parsing + output formatting)
- `cmd/co/` - CLI entry point

## Key Concepts
- Workspace = collection of root repos on filesystem
- Project = worktrees branched from workspace (in ~/.co/projects/)
- Root repos stay on main/master, work happens in projects

## Testing Guidelines
- Use `git.MockOpener` for git layer unit tests
- Use mock implementations in `coordinator_test.go` for library tests
- Use `testutil.CreateTestRepo()` for integration tests
- Always test partial failure scenarios
- Test worktree cleanup on project deletion

## Library API (coordinator package)
The `coordinator.Coordinator` struct provides all business operations:
- `InitWorkspace()`, `GetWorkspace()` - Workspace management
- `CreateProject()`, `DeleteProject()`, `ListProjects()`, `GetProject()` - Project management
- `GetWorkspaceStatus()`, `GetProjectStatus()` - Status queries
- `CopyProjectFiles()` - Copy workspace files to project

Coordinator uses consumer-owned interfaces (`GitRepository`, `GitOpener`, `Store`) for dependency injection and testability.

# Coordinator (co)

Git project and workspace management tool. Creates isolated worktree-based workspaces across multiple repositories.

## Build & Test
- `go build ./cmd/co` - Build CLI
- `go test ./...` - Run all tests
- `go test -v ./coordinator/...` - Test library API
- `go test -v ./internal/git/...` - Test git layer

## Architecture
- Root package exports types (Project, Workspace, errors)
- `coordinator/` - Library API (business logic, testable without CLI)
- `internal/git/` - Git abstraction (use mock.go for tests)
- `internal/storage/` - YAML persistence (~/.co/)
- `internal/cli/` - Thin CLI layer (arg parsing + output formatting)
- `cmd/co/` - CLI entry point

## Key Concepts
- Project = collection of root repos on filesystem (the template)
- Workspace = worktrees branched from project (in ~/.co/workspaces/)
- Root repos stay on main/master, work happens in workspaces

## Testing Guidelines
- Use `git.MockOpener` for git layer unit tests
- Use mock implementations in `coordinator_test.go` for library tests
- Use `testutil.CreateTestRepo()` for integration tests
- Always test partial failure scenarios
- Test worktree cleanup on workspace deletion

## Library API (coordinator package)
The `coordinator.Coordinator` struct provides all business operations:
- `InitProject()`, `GetProject()` - Project management
- `CreateWorkspace()`, `DeleteWorkspace()`, `ListWorkspaces()`, `GetWorkspace()` - Workspace management
- `GetProjectStatus()`, `GetWorkspaceStatus()` - Status queries
- `CopyWorkspaceFiles()` - Copy project files to workspace

Coordinator uses consumer-owned interfaces (`GitRepository`, `GitOpener`, `Store`) for dependency injection and testability.

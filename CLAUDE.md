# ma / co

Two CLIs in one module: `ma` orchestrates JIRA tickets through coding agents, `co` manages git worktree workspaces. `ma` uses `co`'s workspace engine under the hood.

## Build & Test
- `go build ./cmd/ma` - Build ma
- `go build ./cmd/co` - Build co
- `go test ./...` - Run all tests

## Architecture

```
cmd/ma/          ma CLI entry point + App orchestrator
cmd/co/          co CLI entry point
cmd/mm-ws-setup/ Mattermost workspace setup hook (ports, config, docker/DB)
agent/           Runner interface, ClaudeCodeRunner (wraps claude CLI)
ticket/          Fetcher interface, JIRAFetcher (REST API v3, ADF parsing)
prompt/          Build() — markdown prompt from ticket context
config/          Config loading (~/.config/ma/config.yaml), env overrides
workspace/       Manager interface, DefaultManager, CoordinatorManager (bridges to coordinator)
coordinator/     Library API for worktree-based workspace management
internal/git/    Git abstraction (go-git)
internal/storage/ YAML persistence (~/.co/)
internal/cli/    co CLI commands (arg parsing + output)
testutil/        Shared test helpers (temp repos, filesystem assertions)
```

Root package exports shared types: Project, Workspace, errors.

## ma flow
`Fetch JIRA ticket → Build prompt → Create workspace (via coordinator) → Run agent → Save session metadata`

The `App` struct in `cmd/ma/app.go` wires config, fetcher, runner, and workspace manager. `workspace.CoordinatorManager` adapts the `workspace.Manager` interface to `coordinator.Coordinator`.

## Key interfaces
- `agent.Runner` — `Run()`, `Continue()`, `Interactive()` (impl: ClaudeCodeRunner)
- `ticket.Fetcher` — `Fetch()`, `PostComment()` (impl: JIRAFetcher)
- `workspace.Manager` — `Create()`, `Get()`, `List()`, `Cleanup()`, `UpdateMetadata()`, `Sync()` (impls: DefaultManager, CoordinatorManager)
- `coordinator.Coordinator` uses consumer-owned interfaces (`GitRepository`, `GitOpener`, `Store`) for DI

## Workspace features
- **copy_paths**: Projects support `copy_path` (single) and `copy_paths` (list) for files to copy from root repos to workspaces. Both can be set and are merged. Files are auto-copied during workspace creation and can be re-copied with `co copy`.
- **Post-create hooks**: Commands in `post_create_hooks` run after workspace creation with env vars: `CO_WORKSPACE_NAME`, `CO_WORKSPACE_PATH`, `CO_PROJECT_NAME`, `CO_PROJECT_ROOT`. Hook scripts found at the project root are auto-copied to the workspace before execution.
- **Post-delete hooks**: Commands in `post_delete_hooks` run before workspace cleanup (while the workspace still exists) with the same env vars as create hooks.
- **mm-ws-setup**: Go binary (`cmd/mm-ws-setup/`) used as a `co` post-create hook for Mattermost workspaces. Allocates unique ports (file-locked), patches `config.json` before docker, ensures docker containers, and clones the template DB. With `--cleanup`, drops the workspace database (used as a post-delete hook). Safety checks prevent dropping protected or non-workspace databases.

## Testing
- `git.MockOpener` for git layer unit tests
- Mock implementations in `coordinator_test.go` for library tests
- `testutil.CreateTestRepo()` / `CreateTestRepoWithBranch()` for integration tests
- `agent_test.go` uses mock shell scripts to simulate the claude binary
- `ticket_test.go` uses `httptest` server for JIRA API mocking
- Always test partial failure scenarios and worktree cleanup on deletion

## Docs
- Keep `CLAUDE.md` and `README.md` up to date when adding features or making changes that affect their content

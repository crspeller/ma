# ma / co

Two CLIs in one module: `ma` orchestrates JIRA tickets through coding agents, `co` manages git worktree workspaces. `ma` uses `co`'s workspace engine under the hood.

## Build & Test
- `go build ./cmd/ma` - Build ma
- `go build ./cmd/co` - Build co
- `go test ./...` - Run all tests
- `./build-sandbox.sh` - Build sandbox Docker image locally and set `sandbox.image` in config

## Architecture

```
cmd/ma/          ma CLI entry point + App orchestrator
cmd/co/          co CLI entry point + App orchestrator
cmd/mm-ws-setup/ Mattermost workspace setup hook (ports, config, docker/DB)
agent/           Runner interface, ClaudeCodeRunner, DockerRunner (wraps claude CLI)
ticket/          Fetcher interface, JIRAFetcher (REST API v3, ADF parsing)
prompt/          Render() — Go text/template prompt rendering from ticket context
config/          Config loading (~/.config/ma/config.yaml), env overrides, project templates
config/templates/ Embedded project templates (MM); loaded via go:embed
sandbox/         Docker container lifecycle (image pull, run command building)
docker/          Dockerfiles for sandbox images (base + mobile variant)
workspace/       Manager interface, CoordinatorManager (bridges to coordinator)
coordinator/     Library API for worktree-based workspace management
exitcode/        Shared exit code types for both CLIs
internal/git/    Git abstraction (go-git); coordinator uses git.Repository/Opener directly
internal/storage/ YAML persistence (~/.co/)
testutil/        Shared test helpers (temp repos, filesystem assertions)
```

Root package exports shared types: Project, Workspace, errors.

## ma commands

Modes are top-level commands grouped by function:

**Agent Commands:** `run`, `interactive`, `continue`, `review`
**Workspace Commands:** `diff`, `rm` (aliases: `cleanup`, `delete`), `sync`
**Infrastructure Commands:** `batch`, `serve`
**Setup Commands:** `init`, `version`

Bare `ma` shows a dashboard; `ma <ticket-id>` is shorthand for `ma run <ticket-id>`. The `run` command reuses existing workspaces (warns + continues) instead of erroring. The `continue` command disambiguates its single argument: ticket IDs (matching `PREFIX-NUMBER`) are treated as workspace identifiers, anything else is treated as a message with cwd inference.

## ma flow
`Fetch JIRA ticket → Build prompt → Create workspace (via coordinator, reuse if exists) → Run agent → Save session metadata`

The `App` struct in `cmd/ma/app.go` wires config, fetcher, runner, and workspace manager. Both CLIs use the same DI pattern: an `App` struct holds dependencies, `NewRootCmd(app)` constructs the command tree, and subcommands are created via constructor functions (not `init()`). Both CLIs support `--output json` (`-o`), `--quiet` (`-q`), `SilenceUsage/SilenceErrors`, and shared `exitcode` package for structured exit codes.

### Auto-setup from ticket prefix
When no `--project` flag is given and cwd is not in a project, `resolveWorkspace` extracts the ticket prefix (e.g. "MM" from "MM-1234") and looks up a project template via `config.ProjectForPrefix(prefix)`. This checks user disk templates first (`~/.config/ma/templates/{PREFIX}/`), then built-in embedded defaults. If found, it clones repos, initializes the project via the coordinator, and configures hooks/copy_paths/inject_files.

**Built-in template:** MM (mattermost) — embedded via `go:embed` from `config/templates/MM/`. Includes `template.yaml`, `CLAUDE.md`, and `prompt.md.tmpl`.

**Root directory resolution** (`resolveRootPath`): `config.ProjectRoots[name]` > `config.MattermostRoot` (backward compat for "mattermost") > `~/dp.DefaultDir`.

**User templates** can be created at `~/.config/ma/templates/{PREFIX}/` with the same directory structure as built-in templates (template.yaml + optional files). Disk templates override embedded defaults for the same prefix. In template.yaml, `inject_files` values prefixed with `@` reference sibling files (e.g. `"@CLAUDE.md"`).

**Prompt templates:** Each project template can include a `prompt.md.tmpl` — a Go `text/template` rendered with ticket data (`.Ticket`, `.AutoPR`, `.Repos`, `.TicketURL`). Project-specific instructions (contrib guidelines, pre-commit checks, PR format) live directly in the template. If no prompt template exists, a generic default is used.

Command aliases: `ls`/`list`, `rm`/`cleanup`/`delete` work in both CLIs.

## Key interfaces
- `agent.Runner` — `Run()`, `Continue()`, `Interactive()` (impl: ClaudeCodeRunner)
- `ticket.Fetcher` — `Fetch()`, `PostComment()` (impl: JIRAFetcher)
- `workspace.Manager` — `Create()`, `Get()`, `List()`, `Cleanup(ctx)`, `UpdateMetadata()`, `Sync()` (impl: CoordinatorManager). Returns `*co.Workspace` directly.
- `coordinator.Coordinator` uses `git.Opener`, `git.Repository`, and `coordinator.Store` interfaces for DI

## Workspace features
- **copy_paths**: Projects support `copy_paths` (list) for files to copy from root repos to workspaces. Legacy `copy_path` (singular) is migrated to `copy_paths` at load time. Files are auto-copied during workspace creation and can be re-copied with `co copy`.
- **inject_files**: Projects support `inject_files` (map of path → content) for static files written to the workspace root during creation. Used for files like `CLAUDE.md` that don't exist in any repo. Written after copy_paths and before post-create hooks.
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

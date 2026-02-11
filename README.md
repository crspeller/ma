# ma

JIRA-driven coding agent orchestrator. Fetches a ticket, creates an isolated worktree workspace, runs a coding agent inside a Docker sandbox, and optionally creates a PR — all in one command.

```bash
ma MM-12345                     # fetch ticket → workspace → sandbox → agent
ma run MM-12345 --auto-pr       # same, plus auto-create a draft PR
ma run MM-12345 --headless      # CI mode: JSON output, auto-PR, structured exit codes
ma interactive MM-12345         # drop into interactive agent session
ma continue MM-12345 "msg"      # resume previous session with new instructions
```

**Requires:** Go 1.21+, [Claude Code](https://docs.anthropic.com/en/docs/claude-code), Docker, JIRA API token ([generate one](https://id.atlassian.com/manage-profile/security/api-tokens))

## Quick Start

```bash
go install github.com/christopher/co/cmd/ma@latest
ma init                     # interactive setup wizard (JIRA creds, Docker, gh auth)
ma MM-12345                 # that's it — repos are cloned and workspace is created automatically
```

Or configure manually (`~/.config/ma/config.yaml`):

```yaml
jira_email: you@company.com       # or set JIRA_USERNAME env var
jira_api_token: your-token        # or set JIRA_API_TOKEN env var
jira_base_url: https://...        # or set JIRA_URL env var
```

## How It Works

```
JIRA ticket
    → Fetch ticket (summary, description, comments)
    → Create worktree workspace (via co engine)
    → Run post-create hooks (DB setup, config patching)
    → Launch coding agent in Docker sandbox
    → Agent implements ticket, runs tests, commits
    → Parse results (PR URLs, exit code)
    → Post JIRA comment with PR link, transition ticket status
```

The workspace is a set of git worktrees on a branch named `<TICKET-ID>-<slug>`. Each agent run happens inside an ephemeral Docker container with full network access but no host filesystem access beyond the bind-mounted workspace.

## Commands

Bare `ma` shows a dashboard overview. `ma <ticket-id>` is shorthand for `ma run`.

**Agent Commands:**

| Command | Description |
|---------|-------------|
| `ma run <ticket-id>` | Run agent on a JIRA ticket (reuses existing workspace) |
| `ma interactive <ticket-id>` | Drop into interactive agent session |
| `ma continue <ticket-id> [msg]` | Resume previous session, optionally with new instructions |
| `ma review <ticket-id>` | Interactive review session on agent's changes |

**Workspace Commands:**

| Command | Description |
|---------|-------------|
| `ma diff <ticket-id>` | Show agent's changes (`--stat` for summary) |
| `ma rm <ticket-id>` | Remove a workspace (aliases: `cleanup`, `delete`) |
| `ma sync` | Sync workspaces with upstream |

**Infrastructure Commands:**

| Command | Description |
|---------|-------------|
| `ma batch <id> [id...]` | Process multiple tickets (`--parallel N`) |
| `ma serve` | Webhook server for JIRA-triggered automation |

**Setup Commands:**

| Command | Description |
|---------|-------------|
| `ma init` | Interactive setup wizard |
| `ma version` | Print version info |

## Key Flags

| Flag | Scope | Description |
|------|-------|-------------|
| `--auto-pr` | `run` | Agent creates a PR when done |
| `--headless` | `run` | CI mode: auto-PR + JSON output + structured exit codes |
| `--dry-run` | `run` | Preview without running anything |
| `-o`, `--output json` | global | Machine-readable JSON output |
| `-p`, `--project` | global | Force a specific project (default: auto-detect) |
| `-q`, `--quiet` | global | Suppress progress output |

## Sandbox

All agent execution happens inside Docker containers. The container provides filesystem isolation — the agent can only access the bind-mounted workspace and project root. No `--dangerously-skip-permissions` escape hatch on the host.

Key properties:
- `--network=host` for full network access (open-source code, no exfiltration concern)
- `--user UID:GID` matching the host user for correct file ownership
- Persistent Go build/module caches across runs
- SSH agent forwarding and `gh` CLI auth mounted read-only
- Prompts delivered via file (`.ma-prompt.md`) to avoid shell escaping issues

Default image: `ghcr.io/mattermost/ma-sandbox:latest`. To build locally instead: `./build-sandbox.sh` (builds from `docker/Dockerfile` and sets `sandbox.image` in config).

## Project Templates

Ticket prefixes auto-select a project template. On first run, `ma` clones repos and initializes the workspace automatically.

| Prefix | Project | Repos | Container |
|--------|---------|-------|-----------|
| `MM` | mattermost | mattermost, enterprise, plugin-agents | default |

The MM template is built-in (embedded via `go:embed`). Each template is a directory containing:

- `template.yaml` — project metadata (repos, hooks, copy_paths, inject_files)
- `CLAUDE.md` — workspace instructions injected into each workspace
- `prompt.md.tmpl` — Go `text/template` for the agent prompt (contribution guidelines, pre-commit checks, PR instructions all live here)

### Custom Templates

Create templates at `~/.config/ma/templates/{PREFIX}/` with the same structure. Disk templates override built-in defaults. In `template.yaml`, `inject_files` values prefixed with `@` reference sibling files (e.g. `CLAUDE.md: "@CLAUDE.md"`).

## Configuration

Config file: `~/.config/ma/config.yaml`

```yaml
jira_email: you@company.com
jira_api_token: your-token
jira_base_url: https://mattermost.atlassian.net  # default

# Override where project repos live
project_roots:
  mattermost: /home/you/custom-mm-path

# Sandbox settings
sandbox:
  image: ghcr.io/mattermost/ma-sandbox:latest
  extra_mounts: []
  extra_env: {}

# Completion notifications (Mattermost/Slack-compatible webhook)
notify_webhook: https://hooks.example.com/...

# Webhook server (for ma serve)
webhook:
  trigger_label: ma-automate
  trigger_status: Open
  allowed_prefixes: [MM, PLG]
  secret: ""                  # HMAC webhook secret

```

## Development

```bash
go build ./cmd/ma           # build ma
go build ./cmd/co           # build co (workspace engine)
go test ./...               # run all tests
./build-sandbox.sh          # build sandbox image locally + update config
```

Set version at build time:

```bash
go build -ldflags "-X main.version=0.1.0 -X main.commit=$(git rev-parse --short HEAD)" ./cmd/ma
```

## `co` — Workspace Engine

`ma` uses `co` under the hood for git worktree management. `co` can also be used standalone:

```bash
go install github.com/christopher/co/cmd/co@latest
co init                          # register current directory as a project
co workspace create my-feature   # create worktrees across all project repos
co cd my-feature                 # navigate to workspace
co workspace delete my-feature   # clean up
```

See `co --help` for full documentation.

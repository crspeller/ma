# ma

JIRA-driven coding agent orchestrator. Fetches a ticket, creates an isolated worktree workspace, runs a coding agent inside a Docker sandbox, and optionally creates a PR — all in one command.

```bash
ma MM-12345                # fetch ticket → workspace → sandbox → agent
ma MM-12345 --auto-pr      # same, plus auto-create a draft PR
ma MM-12345 --headless      # CI mode: JSON output, auto-PR, structured exit codes
```

**Requires:** Go 1.22+, [Claude Code](https://docs.anthropic.com/en/docs/claude-code), Docker, JIRA API token ([generate one](https://id.atlassian.com/manage-profile/security/api-tokens))

## Quick Start

```bash
go install github.com/christopher/co/cmd/ma@latest
ma init                     # interactive setup wizard (JIRA creds, Docker, gh auth)
ma MM-12345                 # that's it — repos are cloned and workspace is created automatically
```

Or configure manually (`~/.config/ma/config.yaml`):

```yaml
jira_email: you@company.com
jira_api_token: your-token   # or set JIRA_API_TOKEN env var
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

| Command | Description |
|---------|-------------|
| `ma <ticket-id>` | Run agent on a JIRA ticket |
| `ma status <ticket-id>` | Show workspace state, branch, session, PR status |
| `ma diff <ticket-id>` | Show agent's changes (`--stat` for summary) |
| `ma review <ticket-id>` | Interactive review session on agent's changes |
| `ma retry <ticket-id>` | Re-run agent on existing workspace with fresh prompt |
| `ma batch <id> [id...]` | Process multiple tickets (`--parallel N`) |
| `ma serve` | Webhook server for JIRA-triggered automation |
| `ma init` | Interactive setup wizard |
| `ma list` | List active workspaces |
| `ma cleanup <id>` | Remove a workspace |
| `ma sync` | Sync workspaces with upstream |
| `ma version` | Print version info |

## Key Flags

| Flag | Description |
|------|-------------|
| `--auto-pr` | Agent creates a PR when done |
| `--headless` | CI mode: auto-PR + JSON output + structured exit codes |
| `--continue [msg]` | Resume previous session, optionally with new instructions |
| `--interactive` | Drop into interactive agent session |
| `--output json` | Machine-readable JSON output |
| `--sandbox-image` | Override Docker sandbox image |
| `--project` | Force a specific project (default: auto-detect) |
| `--quiet` | Suppress progress output |
| `--dry-run` | Preview without running anything |

## Sandbox

All agent execution happens inside Docker containers. The container provides filesystem isolation — the agent can only access the bind-mounted workspace and project root. No `--dangerously-skip-permissions` escape hatch on the host.

Key properties:
- `--network=host` for full network access (open-source code, no exfiltration concern)
- `--user UID:GID` matching the host user for correct file ownership
- Persistent Go build/module caches across runs
- SSH agent forwarding and `gh` CLI auth mounted read-only
- Prompts delivered via file (`.ma-prompt.md`) to avoid shell escaping issues

Default image: `ghcr.io/mattermost/ma-sandbox:latest`

## Project Templates

Ticket prefixes auto-select a project template. On first run, `ma` clones repos and initializes the workspace automatically.

| Prefix | Project | Repos | Container |
|--------|---------|-------|-----------|
| `MM` | mattermost | mattermost, enterprise, plugin-agents | default |
| `PLG` | plugins | mattermost | default |
| `MOB` | mobile | mattermost-mobile | `ma-sandbox:mobile` |
| `WEB` | webapp | mattermost | default |
| `DOC` | docs | mattermost-developer-documentation | default |

Each template includes a tailored `CLAUDE.md` with workspace layout, build commands, and project-specific guidance injected into the workspace.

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
  trigger_label: ma-autofix
  trigger_status: Open
  allowed_prefixes: [MM, PLG]

# Custom project templates
projects:
  MYAPP:
    name: my-app
    root_dir: my-app-dev
    repos:
      - url: git@github.com:org/my-app.git
        name: my-app
    claude_md: |
      # My App Workspace
      Build: make build
      Test: make test
    container_image: ghcr.io/org/my-sandbox:latest
    post_create_hooks:
      - ./setup-dev.sh
```

Custom projects are checked before built-in templates, so you can override any prefix.

## Development

```bash
go build ./cmd/ma           # build ma
go build ./cmd/co           # build co (workspace engine)
go test ./...               # run all tests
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

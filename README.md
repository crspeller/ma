# ma

JIRA-driven coding agent orchestrator for Mattermost development. Fetches a JIRA ticket, sets up a worktree workspace, and runs a coding agent on it.

Built for Mattermost developers who want to automate JIRA ticket implementation using AI coding agents. Under the hood, `ma` uses the [`co`](#co) workspace engine to manage git worktrees.

```bash
ma MM-12345              # fetch ticket, create workspace, run agent
ma MM-12345 --auto-pr    # same, but agent also creates the PR
```

**Requires:** Go 1.21+, [Claude Code](https://docs.anthropic.com/en/docs/claude-code) (or another supported agent), JIRA API token ([generate one here](https://id.atlassian.com/manage-profile/security/api-tokens))

## Quick Start

1. Install:

```bash
go install github.com/christopher/co/cmd/ma@latest
```

2. Configure (`~/.config/ma/config.yaml`):

```yaml
jira_email: you@mattermost.com
jira_api_token: your-token   # or set JIRA_API_TOKEN env var
agent: claude-code            # default
```

3. Run:

```bash
ma MM-12345
```

For Mattermost tickets (`MM-*`), `ma` automatically clones the required repos (`mattermost`, `mattermost-plugin-agents`, `enterprise`) to `~/ma-mattermost/`, initializes a `co` project with hooks and copy paths, and proceeds to create a workspace and run the agent. No manual `co init` or project configuration needed.

To use an existing checkout instead of `~/ma-mattermost/`, set `mattermost_root` in your config:

```yaml
mattermost_root: /home/you/mattermost-dev
```

This fetches the ticket from JIRA, creates a worktree workspace on a branch named `MM-12345-<slug>`, builds a prompt from the ticket context (summary, description, comments), and runs the agent. A `CLAUDE.md` with workspace-specific instructions is injected into each workspace automatically.

When the agent finishes, review the committed changes in the workspace directory. Push and create a PR manually, or use `--auto-pr` to have the agent do it. The session ID is saved so you can `--continue` or go `--interactive` later.

## Usage

```
ma <ticket-id> [flags]    Run an agent on a JIRA ticket
ma list                   List active workspaces
ma cleanup <id>           Remove a workspace
ma sync                   Sync workspaces
```

### Flags

| Flag | Description |
|------|-------------|
| `--auto-pr` | Agent creates a PR when done |
| `--continue` | Resume previous session; pass new instructions as a second argument (e.g. `ma MM-12345 --continue "Use OAuth2"`) |
| `--interactive` | Open an interactive Claude Code session in the workspace for real-time collaboration |
| `--agent <name>` | Override default agent (e.g. `claude-code`, `cursor`) |
| `--project <name>` | Project name (default: auto-detect from cwd, then from ticket prefix) |
| `--dry-run` | Fetch ticket and build prompt without running anything |

## Configuration

Config file: `~/.config/ma/config.yaml` (see Quick Start for format). `JIRA_API_TOKEN` env var overrides the config file value.

Storage directory is determined by the workspace manager configuration.

---

# co

Git workspace manager for multi-repo projects. Creates isolated worktree-based workspaces so your root repos stay clean while you work on feature branches.

## Quick Start

```bash
go install github.com/christopher/co/cmd/co@latest
co install   # shell integration (enables auto-cd)

cd ~/projects/my-platform
co init
co workspace create my-feature
co cd my-feature
# ... work ...
co workspace delete my-feature
```

## Concepts

**Project** -- A directory with one or more git repos. `co init` scans for repos and registers the project. Config stored at `~/.co/projects/<name>/project.yaml`.

**Workspace** -- A set of git worktrees (one per repo) on a matching branch (`co/<workspace>`). Stored at `~/.co/workspaces/<project>/<workspace>/`.

## Commands

| Command | Description |
|---------|-------------|
| `co init [name]` | Initialize a project from the current directory |
| `co workspace create <name>` | Create worktrees in all project repos (`--from <workspace>` to branch from another workspace, `--base <branch>` for a specific base) |
| `co workspace delete [name]` | Delete workspace and its worktrees (`--force` for uncommitted changes) |
| `co workspace list` | List all workspaces |
| `co status [workspace]` | Show project or workspace status |
| `co cd [workspace]` | Navigate to a workspace directory |
| `co root` | Navigate to the project root |
| `co copy [workspace]` | Copy `copy_path` files from root repos to workspace |
| `co install` | Install shell integration (bash, zsh, fish) |
| `co completion <shell>` | Generate shell completion scripts |

## Project Configuration

`~/.co/projects/<name>/project.yaml`:

```yaml
version: "1"
name: my-platform
root_path: /home/user/projects/my-platform
copy_path: shared/config.yaml              # optional: single file to copy to workspaces
copy_paths:                                # optional: multiple files to copy to workspaces
  - server/config/config.json
  - server/config.override.mk
inject_files:                              # optional: static files written to workspace root
  CLAUDE.md: |
    # Instructions for the coding agent
    ...
post_create_hooks:                          # optional: run after workspace creation
  - make setup
  - mm-ws-setup                             # Go binary hook (install via go install ./cmd/mm-ws-setup)
post_delete_hooks:                          # optional: run before workspace cleanup
  - mm-ws-setup --cleanup
repositories:
  - name: api
    path: /home/user/projects/my-platform/api
    default_branch: main
```

Files listed in `copy_path`/`copy_paths` are automatically copied during workspace creation and can be re-copied with `co copy`. Both fields can be set and are merged.

Files in `inject_files` are written to the workspace root during creation. Use this for static files like `CLAUDE.md` that don't exist in any repo. Written after copy_paths and before post-create hooks.

Post-create hooks run with environment variables: `CO_WORKSPACE_NAME`, `CO_WORKSPACE_PATH`, `CO_PROJECT_NAME`, `CO_PROJECT_ROOT`. If a hook command matches a file at the project root, it is auto-copied to the workspace before execution.

Post-delete hooks run before workspace cleanup (while the workspace still exists) with the same environment variables.

Set `CO_HOME` to override the default config directory (`~/.co/`).

## Building

```bash
go build ./cmd/ma           # build ma
go build ./cmd/co           # build co
go build ./cmd/mm-ws-setup  # build mm-ws-setup (Mattermost workspace hook)
go test ./...               # run all tests
```

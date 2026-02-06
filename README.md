# co

Git workspace manager for multi-repo projects. Creates isolated worktrees so your root repos stay clean on main/master while you work on feature branches. Built for developers whose features span multiple repositories.

## Quick Start

```bash
# Install
go install github.com/christopher/co/cmd/co@latest
co install  # set up shell integration (enables auto-cd)
# restart your shell, or: source ~/.co/co.bash (or co.zsh)

# Initialize a project from a directory containing multiple repos
cd ~/projects/my-platform
co init

# Create a workspace (creates worktrees in all repos)
co workspace create my-feature

# Navigate between workspaces
co cd my-feature
co root          # back to project root

# Check status
co status

# Clean up when done
co workspace delete my-feature
```

## Concepts

**Project** -- A directory containing one or more Git repositories. `co init` scans for repos and registers the project.

**Workspace** -- A set of Git worktrees, one per repo in the project, all on a matching feature branch (`co/<workspace>`). Lets you have multiple features active without switching branches in your root repos.

## Commands

### `co init [name]`

Initialize a project from the current directory. Defaults to directory name. Re-running updates the repo list.

### `co workspace create <name>`

Create a new workspace with worktrees in all project repos. With shell integration, automatically cd's into the workspace.

If a branch named `co/<name>` already exists locally or on the remote, it is checked out instead of creating a new one.

| Flag | Description |
|------|-------------|
| `--from <workspace>` | Branch from an existing workspace instead of the default branch |
| `--base <branch>` | Use a specific branch as the base |

The workspace is created even if some repos fail (partial failure is reported as a warning).

### `co workspace delete [name]`

Delete a workspace and its worktrees/branches. Refuses to delete workspaces with uncommitted changes unless `--force` is used. Defaults to current workspace. Aliases: `rm`, `remove`.

| Flag | Description |
|------|-------------|
| `--force` | Delete even if repos have uncommitted changes |

Workspaces with sub-workspaces must have their children deleted first.

### `co workspace list`

List all workspaces.

### `co status [workspace]`

Show project or workspace status. Pass a workspace name for detailed per-repo info.

### `co cd [workspace]`

Navigate to a workspace directory. Without arguments, goes to the current workspace root. Requires shell integration.

### `co root`

Navigate to the project root directory. Requires shell integration.

### `co copy [workspace]`

Copy files specified by `copy_path` from root repos to workspace worktrees. Defaults to current workspace.

### `co install`

Install shell integration (bash, zsh, fish). Enables directory-changing commands like `co cd` and `co root`.

### `co completion [bash|zsh|fish|powershell]`

Generate shell completion scripts.

## Project Configuration

Project configuration (`~/.co/projects/{name}/project.yaml`):

```yaml
name: my-platform
description: Platform services          # optional
root_path: /home/user/projects/my-platform
copy_path: shared/config.yaml           # optional: path to copy to workspaces
post_create_hooks:                       # optional: run after workspace creation
  - make setup
  - npm install
repositories:
  - name: api
    path: /home/user/projects/my-platform/api
    default_branch: main
  - name: web
    path: /home/user/projects/my-platform/web
    default_branch: main
```

## Common Workflows

### Sub-workspaces (branching from a branch)

```bash
co workspace create auth-redesign
co workspace create auth-tests --from auth-redesign
# auth-tests branches from auth-redesign's branch, not main
```

## Environment Variables

Set `CO_HOME` to override the default config directory (`~/.co/`).

## Building from Source

```bash
go build ./cmd/co
```

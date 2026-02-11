# Mattermost Dev Sandbox Image

Docker image extending the [Claude Code devcontainer](https://github.com/anthropics/claude-code/blob/main/.devcontainer/Dockerfile) with Mattermost Go/web development tools. Used by `ma` to sandbox `claude` CLI invocations with `--dangerously-skip-permissions`.

## What's Included

### From upstream (Claude Code devcontainer)
- **Node.js 20** + npm/npx
- **git**, **gh** (GitHub CLI)
- **jq**, **curl**
- **zsh**, **fzf**, **vim**, **nano**
- **git-delta**
- **claude** CLI (`@anthropic-ai/claude-code`)

### Added for Mattermost development
- **Go 1.24.x** toolchain (`/usr/local/go/bin/`)
- **make**, **gcc**, **g++** (cgo support)
- **PostgreSQL client** (`psql`, `createdb`, `dropdb`)
- **golangci-lint v2** (`/usr/local/bin/golangci-lint`)
- **mattermost-govet v2** (`/usr/local/bin/mattermost-govet`)

### Not included (by design)
- No Docker CLI (no Docker socket access)
- No firewall packages (uses `--network=host`)

## Build Locally

From the repo root, the convenience script builds and updates your config in one step:

```bash
./build-sandbox.sh    # builds ma-sandbox:local + sets sandbox.image in ~/.config/ma/config.yaml
```

Or build manually:

```bash
cd docker/
docker build \
  --build-arg GO_VERSION=1.24.13 \
  --build-arg CLAUDE_CODE_VERSION=latest \
  --build-arg GOLANGCI_LINT_VERSION=v2.8.0 \
  -t ma-sandbox:local .
```

## Build Args

| Arg | Default | Description |
|-----|---------|-------------|
| `GO_VERSION` | `1.24.13` | Go toolchain version |
| `CLAUDE_CODE_VERSION` | `latest` | `@anthropic-ai/claude-code` npm version |
| `GOLANGCI_LINT_VERSION` | `v2.8.0` | golangci-lint release tag |
| `GIT_DELTA_VERSION` | `0.18.2` | git-delta release version |
| `ZSH_IN_DOCKER_VERSION` | `1.2.0` | zsh-in-docker script version |

## Verify Tools

```bash
docker run --rm ma-sandbox:local sh -c '
  go version &&
  node --version &&
  claude --version &&
  golangci-lint version &&
  make --version | head -1 &&
  gcc --version | head -1 &&
  psql --version &&
  git --version &&
  echo "All tools OK"
'
```

## UID Compatibility

The image supports running with `--user $(id -u):$(id -g)` for host filesystem permission compatibility. All tools are installed to shared paths (`/usr/local/bin`, `/usr/local/go/bin`, `/usr/local/share/npm-global/bin`) and PATH is set via global ENV directives.

```bash
docker run --rm --user 1234:1234 -e HOME=/tmp ma-sandbox:local sh -c '
  go version && golangci-lint version && claude --version
'
```

## CI/CD

The image is built and pushed by `.github/workflows/docker-build.yml`:

- **Trigger**: Pushes to `main` touching `docker/` or the workflow, PRs (build-only), or manual dispatch
- **Registry**: `ghcr.io/<owner>/ma-sandbox`
- **Architectures**: `linux/amd64`, `linux/arm64`
- **Tags**: `latest`, semver (`v1.0.0`, `v1.0`), Go version (`go1.24`), commit SHA

## Image Size

Estimated ~1.3 GB. The `node:20-bookworm` base accounts for ~350 MB; Go toolchain adds ~550 MB; system packages, Claude Code, and Go tools make up the remainder.

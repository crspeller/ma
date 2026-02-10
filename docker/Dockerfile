# =============================================================================
# Mattermost dev sandbox — extends Claude Code devcontainer
# https://github.com/anthropics/claude-code/blob/main/.devcontainer/Dockerfile
# =============================================================================
FROM node:20-bookworm

# ---- Build args ----
ARG CLAUDE_CODE_VERSION=latest
ARG GO_VERSION=1.24.13
ARG GOLANGCI_LINT_VERSION=v2.8.0
ARG HUGO_VERSION=0.142.0
ARG GIT_DELTA_VERSION=0.18.2
ARG ZSH_IN_DOCKER_VERSION=1.2.0

# ---- System packages ----
# Combined into one layer for cache efficiency. Includes:
# - Dev tools: less, git, procps, sudo, fzf, zsh, man-db, unzip, gnupg2, gh, jq, nano, vim
# - Build tools: make, gcc, g++ (cgo support)
# - PostgreSQL client: psql, createdb, dropdb (DB verification inside container)
# - curl, ca-certificates (already in node:20 but explicit for clarity)
RUN apt-get update && apt-get install -y --no-install-recommends \
    less \
    git \
    procps \
    sudo \
    fzf \
    zsh \
    man-db \
    unzip \
    gnupg2 \
    gh \
    jq \
    nano \
    vim \
    make \
    gcc \
    g++ \
    postgresql-client \
    curl \
    ca-certificates \
    && apt-get clean && rm -rf /var/lib/apt/lists/*

# ---- Go toolchain ----
# Install to /usr/local/go so it's on shared PATH for any UID
RUN ARCH=$(dpkg --print-architecture) && \
    curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" | tar -C /usr/local -xz
ENV PATH="/usr/local/go/bin:${PATH}"
# GOPATH defaults to ~/go but we set a shared fallback for rootless operation
ENV GOPATH="/home/node/go"
ENV PATH="${GOPATH}/bin:${PATH}"

# ---- git-delta (from upstream) ----
RUN ARCH=$(dpkg --print-architecture) && \
    wget -q "https://github.com/dandavison/delta/releases/download/${GIT_DELTA_VERSION}/git-delta_${GIT_DELTA_VERSION}_${ARCH}.deb" && \
    dpkg -i "git-delta_${GIT_DELTA_VERSION}_${ARCH}.deb" && \
    rm "git-delta_${GIT_DELTA_VERSION}_${ARCH}.deb"

# ---- Ensure node user dirs ----
RUN mkdir -p /usr/local/share/npm-global && \
    chown -R node:node /usr/local/share/npm-global && \
    mkdir -p /home/node/go/bin /home/node/.cache/go-build && \
    chown -R node:node /home/node/go /home/node/.cache

# ---- Persist bash history (from upstream) ----
RUN SNIPPET="export PROMPT_COMMAND='history -a' && export HISTFILE=/commandhistory/.bash_history" \
    && mkdir /commandhistory \
    && touch /commandhistory/.bash_history \
    && chown -R node /commandhistory

# ---- Env flags ----
ENV DEVCONTAINER=true
ENV NPM_CONFIG_PREFIX=/usr/local/share/npm-global
ENV PATH="${PATH}:/usr/local/share/npm-global/bin"
ENV SHELL=/bin/zsh
ENV EDITOR=nano
ENV VISUAL=nano

# ---- Switch to node user for npm + go installs ----
USER node

# ---- zsh setup (from upstream) ----
RUN sh -c "$(wget -O- https://github.com/deluan/zsh-in-docker/releases/download/v${ZSH_IN_DOCKER_VERSION}/zsh-in-docker.sh)" -- \
    -p git \
    -p fzf \
    -a "source /usr/share/doc/fzf/examples/key-bindings.zsh" \
    -a "source /usr/share/doc/fzf/examples/completion.zsh" \
    -a "export PROMPT_COMMAND='history -a' && export HISTFILE=/commandhistory/.bash_history" \
    -x

# ---- Claude Code ----
RUN npm install -g @anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}

# ---- Go tools (as node user so binaries land in /home/node/go/bin) ----
RUN go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}

# mattermost-govet — install latest; version pinned via Go module proxy
RUN go install github.com/mattermost/mattermost-govet/v2@latest

# ---- Clean up Go build cache from tool installs (saves ~200MB) ----
RUN go clean -cache

# ---- Make Go tool binaries accessible to any UID ----
# When running with --user $(id -u):$(id -g), the user won't be "node" so
# ~/go/bin won't resolve. Copy binaries to /usr/local/bin as root.
USER root

# ---- Hugo (for docs builds, needs root for /usr/local/bin) ----
RUN ARCH=$(dpkg --print-architecture) && \
    curl -fsSL "https://github.com/gohugoio/hugo/releases/download/v${HUGO_VERSION}/hugo_extended_${HUGO_VERSION}_linux-${ARCH}.tar.gz" \
    | tar -xzC /usr/local/bin hugo
RUN cp /home/node/go/bin/* /usr/local/bin/ 2>/dev/null || true

# ---- Create workspace dir ----
RUN mkdir -p /workspace /home/node/.claude && \
    chown -R node:node /workspace /home/node/.claude

# ---- Default user ----
USER node
WORKDIR /workspace

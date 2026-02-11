# CLAUDE.md — Mattermost Multi-Repo Workspace

## Workspace Layout

This workspace contains multiple repos checked out as sibling directories:

| Directory | Repo | Notes |
|-----------|------|-------|
| `mattermost/` | mattermost/mattermost | Server, webapp, public API, model types |
| `mattermost-plugin-agents/` | mattermost/mattermost-plugin-agents | Agents plugin (plugin ID: `mattermost-ai`) |
| `enterprise/` | mattermost/enterprise | Enterprise features |

**Important:** The Agents plugin directory is `mattermost-plugin-agents` but its plugin ID is `mattermost-ai`. The Go module path is `github.com/mattermost/mattermost-plugin-ai`. Keep this mapping in mind when searching for config, logs, or API references.

## Running the Server with Plugins

### Start the server
```bash
cd mattermost/server
make run-server          # starts docker deps (postgres, redis, inbucket) + builds and runs the server
```

### Build and deploy a plugin to the running server
```bash
cd mattermost-plugin-agents
make deploy              # builds dist bundle and deploys via pluginctl over unix socket
```

### Useful plugin management
```bash
# All from mattermost/server/
bin/mmctl --local plugin list
bin/mmctl --local config get PluginSettings.Plugins.mattermost-ai
```

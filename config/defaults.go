package config

// DefaultProject defines a built-in project template that can be auto-bootstrapped
// from a ticket prefix.
type DefaultProject struct {
	Name            string
	Description     string
	RootDir         string // default dir name under ~/ (e.g. "ma-mattermost")
	Repos           []DefaultRepo
	CopyPaths       []string
	InjectFiles     map[string]string // static files to write to workspace root (path → content)
	PostCreateHooks []string
	PostDeleteHooks []string
}

// DefaultRepo defines a repository to clone for a default project.
type DefaultRepo struct {
	CloneURL string
	Name     string
}

var defaultProjects = map[string]*DefaultProject{
	"MM": {
		Name:        "mattermost",
		Description: "Mattermost server and plugin development",
		RootDir:     "ma-mattermost",
		Repos: []DefaultRepo{
			{CloneURL: "git@github.com:mattermost/mattermost.git", Name: "mattermost"},
			{CloneURL: "git@github.com:mattermost/mattermost-plugin-agents.git", Name: "mattermost-plugin-agents"},
			{CloneURL: "git@github.com:mattermost/enterprise.git", Name: "enterprise"},
		},
		CopyPaths:       []string{"server/config/config.json"},
		InjectFiles:     map[string]string{"CLAUDE.md": mattermostCLAUDEMD},
		PostCreateHooks: []string{"mm-ws-setup"},
		PostDeleteHooks: []string{"mm-ws-setup --cleanup"},
	},
}

const mattermostCLAUDEMD = `# CLAUDE.md — Mattermost Multi-Repo Workspace

## Workspace Layout

This workspace contains multiple repos checked out as sibling directories:

| Directory | Repo | Notes |
|-----------|------|-------|
| ` + "`mattermost/`" + ` | mattermost/mattermost | Server, webapp, public API, model types |
| ` + "`mattermost-plugin-agents/`" + ` | mattermost/mattermost-plugin-agents | Agents plugin (plugin ID: ` + "`mattermost-ai`" + `) |
| ` + "`enterprise/`" + ` | mattermost/enterprise | Enterprise features |

**Important:** The Agents plugin directory is ` + "`mattermost-plugin-agents`" + ` but its plugin ID is ` + "`mattermost-ai`" + `. The Go module path is ` + "`github.com/mattermost/mattermost-plugin-ai`" + `. Keep this mapping in mind when searching for config, logs, or API references.

## Running the Server with Plugins

### Start the server
` + "```bash" + `
cd mattermost/server
make run-server          # starts docker deps (postgres, redis, inbucket) + builds and runs the server
` + "```" + `

### Build and deploy a plugin to the running server
` + "```bash" + `
cd mattermost-plugin-agents
make deploy              # builds dist bundle and deploys via pluginctl over unix socket
` + "```" + `

### Useful plugin management
` + "```bash" + `
# All from mattermost/server/
bin/mmctl --local plugin list
bin/mmctl --local config get PluginSettings.Plugins.mattermost-ai
` + "```" + `
`

// DefaultProjectForPrefix returns the default project template for the given
// ticket prefix (e.g. "MM"), or nil if no default exists.
func DefaultProjectForPrefix(prefix string) *DefaultProject {
	return defaultProjects[prefix]
}

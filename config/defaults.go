package config

// DefaultProject defines a built-in project template that can be auto-bootstrapped
// from a ticket prefix.
type DefaultProject struct {
	Name              string
	Description       string
	RootDir           string // default dir name under ~/ (e.g. "ma-mattermost")
	Repos             []DefaultRepo
	CopyPaths         []string
	InjectFiles       map[string]string // static files to write to workspace root (path → content)
	PostCreateHooks   []string
	PostDeleteHooks   []string
	ContainerImage    string   // sandbox image override (empty = default)
	ContribGuidelines string   // markdown injected into agent prompt
	PreCommitChecks   []string // commands agent must run before commit
	PRTemplatePath    string   // relative path to PR template in first repo
	DraftPR           bool     // default to --draft PRs
	PostRunTransition string   // JIRA transition name after successful PR (e.g. "In Review")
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
		CopyPaths:         []string{"server/config/config.json"},
		InjectFiles:       map[string]string{"CLAUDE.md": mattermostCLAUDEMD},
		PostCreateHooks:   []string{"mm-ws-setup"},
		PostDeleteHooks:   []string{"mm-ws-setup --cleanup"},
		ContribGuidelines: mattermostContribGuidelines,
		PreCommitChecks:   []string{"cd mattermost/server && make check-style", "cd mattermost/server && make test-unit-quick"},
		PRTemplatePath:    ".github/PULL_REQUEST_TEMPLATE.md",
		DraftPR:           true,
	},
	"PLG": {
		Name:        "plugins",
		Description: "Mattermost plugin development",
		RootDir:     "ma-plugins",
		Repos: []DefaultRepo{
			{CloneURL: "git@github.com:mattermost/mattermost.git", Name: "mattermost"},
		},
		InjectFiles: map[string]string{"CLAUDE.md": pluginsCLAUDEMD},
	},
	"MOB": {
		Name:           "mobile",
		Description:    "Mattermost mobile app development",
		RootDir:        "ma-mobile",
		Repos:          []DefaultRepo{{CloneURL: "git@github.com:mattermost/mattermost-mobile.git", Name: "mattermost-mobile"}},
		InjectFiles:    map[string]string{"CLAUDE.md": mobileCLAUDEMD},
		ContainerImage: "ghcr.io/mattermost/ma-sandbox:mobile",
	},
	"WEB": {
		Name:        "webapp",
		Description: "Mattermost webapp development",
		RootDir:     "ma-webapp",
		Repos: []DefaultRepo{
			{CloneURL: "git@github.com:mattermost/mattermost.git", Name: "mattermost"},
		},
		InjectFiles: map[string]string{"CLAUDE.md": webappCLAUDEMD},
	},
	"DOC": {
		Name:        "docs",
		Description: "Mattermost developer documentation",
		RootDir:     "ma-docs",
		Repos: []DefaultRepo{
			{CloneURL: "git@github.com:mattermost/mattermost-developer-documentation.git", Name: "mattermost-developer-documentation"},
		},
		InjectFiles: map[string]string{"CLAUDE.md": docsCLAUDEMD},
	},
}

const mattermostContribGuidelines = `Follow Mattermost development practices:

- **Commit messages**: Use conventional format: ` + "`[MM-XXXX] Brief summary`" + `
- **Go code**: Follow Mattermost coding style. Run ` + "`make check-style`" + ` from server/.
- **Tests**: Add or update unit tests for any changed behavior.
- **One logical change per commit**: Keep commits focused and atomic.
- **No unrelated changes**: Don't modify files outside the scope of the ticket.`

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

const pluginsCLAUDEMD = `# CLAUDE.md — Mattermost Plugin Workspace

## Workspace Layout

| Directory | Repo | Notes |
|-----------|------|-------|
| ` + "`mattermost/`" + ` | mattermost/mattermost | Server for API types, plugin framework |

## Plugin Development

This workspace is set up for Mattermost plugin development. The server repo provides
the plugin API types and server framework.

### Building a plugin
` + "```bash" + `
cd <plugin-dir>
make                  # builds the plugin bundle
make deploy           # deploys to running server via pluginctl
` + "```" + `

### Running the server for testing
` + "```bash" + `
cd mattermost/server
make run-server
` + "```" + `

### Plugin API reference
The plugin API is defined in ` + "`mattermost/server/public/plugin/`" + `.
Model types are in ` + "`mattermost/server/public/model/`" + `.
`

const mobileCLAUDEMD = `# CLAUDE.md — Mattermost Mobile Workspace

## Workspace Layout

| Directory | Repo | Notes |
|-----------|------|-------|
| ` + "`mattermost-mobile/`" + ` | mattermost/mattermost-mobile | React Native mobile app |

## Development

### Install dependencies
` + "```bash" + `
cd mattermost-mobile
npm install
` + "```" + `

### Run tests
` + "```bash" + `
cd mattermost-mobile
npm test
` + "```" + `

### Build (Android only in container)
` + "```bash" + `
cd mattermost-mobile
npx react-native build-android
` + "```" + `

**Note:** iOS builds require macOS with Xcode. This container supports Android builds
and JavaScript-level development only.
`

const webappCLAUDEMD = `# CLAUDE.md — Mattermost Webapp Workspace

## Workspace Layout

| Directory | Repo | Notes |
|-----------|------|-------|
| ` + "`mattermost/`" + ` | mattermost/mattermost | Monorepo — webapp is under ` + "`webapp/`" + ` |

## Webapp Development

The Mattermost webapp is a React application located at ` + "`mattermost/webapp/`" + `.

### Install dependencies
` + "```bash" + `
cd mattermost/webapp
npm install
` + "```" + `

### Run development server
` + "```bash" + `
cd mattermost/webapp
npm run dev
` + "```" + `

### Run tests
` + "```bash" + `
cd mattermost/webapp
npm test
` + "```" + `

### Lint
` + "```bash" + `
cd mattermost/webapp
npm run lint
npm run lint:fix
` + "```" + `

## Key directories
- ` + "`webapp/channels/`" + ` — main channels app
- ` + "`webapp/platform/`" + ` — shared platform packages
- ` + "`webapp/playbooks/`" + ` — playbooks app
- ` + "`webapp/boards/`" + ` — boards app
`

const docsCLAUDEMD = `# CLAUDE.md — Mattermost Docs Workspace

## Workspace Layout

| Directory | Repo | Notes |
|-----------|------|-------|
| ` + "`mattermost-developer-documentation/`" + ` | mattermost/mattermost-developer-documentation | Hugo-based dev docs site |

## Documentation Development

### Run local preview server
` + "```bash" + `
cd mattermost-developer-documentation
make run        # or: hugo server -D
` + "```" + `

### Build the site
` + "```bash" + `
cd mattermost-developer-documentation
hugo
` + "```" + `

### Content structure
- ` + "`site/content/`" + ` — documentation pages (Markdown)
- ` + "`site/layouts/`" + ` — Hugo templates
- ` + "`site/static/`" + ` — static assets (images, etc.)
- ` + "`site/config.toml`" + ` — Hugo configuration

### Writing guidelines
- Use standard Markdown with Hugo shortcodes where needed
- Keep pages focused on a single topic
- Include code examples where appropriate
- Link to related pages using Hugo ` + "`ref`" + ` shortcode
`

// DefaultProjectForPrefix returns the built-in default project template for the
// given ticket prefix (e.g. "MM"), or nil if no default exists.
// For config-aware lookup that includes custom projects, use ProjectForPrefix.
func DefaultProjectForPrefix(prefix string) *DefaultProject {
	return defaultProjects[prefix]
}

// ProjectForPrefix returns the project template for the given ticket prefix.
// It checks custom user-defined projects first, then built-in defaults.
// Returns nil if no template matches.
func ProjectForPrefix(cfg *Config, prefix string) *DefaultProject {
	if cfg != nil && cfg.Projects != nil {
		if cp, ok := cfg.Projects[prefix]; ok {
			return customToDefault(cp)
		}
	}
	return defaultProjects[prefix]
}

// customToDefault converts a CustomProject to a DefaultProject.
func customToDefault(cp *CustomProject) *DefaultProject {
	dp := &DefaultProject{
		Name:              cp.Name,
		Description:       cp.Description,
		RootDir:           cp.RootDir,
		CopyPaths:         cp.CopyPaths,
		InjectFiles:       cp.InjectFiles,
		PostCreateHooks:   cp.PostCreateHooks,
		PostDeleteHooks:   cp.PostDeleteHooks,
		ContainerImage:    cp.ContainerImage,
		ContribGuidelines: cp.ContribGuidelines,
		PreCommitChecks:   cp.PreCommitChecks,
		PRTemplatePath:    cp.PRTemplatePath,
		DraftPR:           cp.DraftPR,
		PostRunTransition: cp.PostRunTransition,
	}
	for _, r := range cp.Repos {
		dp.Repos = append(dp.Repos, DefaultRepo{CloneURL: r.URL, Name: r.Name})
	}
	if cp.ClaudeMD != "" {
		if dp.InjectFiles == nil {
			dp.InjectFiles = make(map[string]string)
		}
		if _, ok := dp.InjectFiles["CLAUDE.md"]; !ok {
			dp.InjectFiles["CLAUDE.md"] = cp.ClaudeMD
		}
	}
	return dp
}

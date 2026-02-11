package config

// ProjectTemplate defines a project template that can be auto-bootstrapped
// from a ticket prefix. Used for both built-in defaults and user-configured
// custom projects in config.yaml.
type ProjectTemplate struct {
	Name              string            `yaml:"name"`
	Description       string            `yaml:"description,omitempty"`
	DefaultDir        string            `yaml:"root_dir"` // default dir name under ~/ (e.g. "ma-mattermost")
	Repos             []TemplateRepo    `yaml:"repos"`
	CopyPaths         []string          `yaml:"copy_paths,omitempty"`
	InjectFiles       map[string]string `yaml:"inject_files,omitempty"` // static files to write to workspace root (path → content)
	PostCreateHooks   []string          `yaml:"post_create_hooks,omitempty"`
	PostDeleteHooks   []string          `yaml:"post_delete_hooks,omitempty"`
	ContainerImage    string            `yaml:"container_image,omitempty"`     // sandbox image override (empty = default)
	ClaudeMD          string            `yaml:"claude_md,omitempty"`           // shorthand for inject_files["CLAUDE.md"]
	ContribGuidelines string            `yaml:"contrib_guidelines,omitempty"`  // markdown injected into agent prompt
	PreCommitChecks   []string          `yaml:"pre_commit_checks,omitempty"`   // commands agent must run before commit
	PRTemplatePath    string            `yaml:"pr_template_path,omitempty"`    // relative path to PR template in first repo
	DraftPR           bool              `yaml:"draft_pr,omitempty"`            // default to --draft PRs
	PostRunTransition string            `yaml:"post_run_transition,omitempty"` // JIRA transition name after successful PR (e.g. "In Review")
}

// TemplateRepo defines a repository to clone for a project template.
type TemplateRepo struct {
	CloneURL string `yaml:"url"`
	Name     string `yaml:"name"`
}

var defaultProjects = map[string]*ProjectTemplate{
	"MM": {
		Name:        "mattermost",
		Description: "Mattermost server and plugin development",
		DefaultDir:  "ma-mattermost",
		Repos: []TemplateRepo{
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
		DefaultDir:  "ma-plugins",
		Repos: []TemplateRepo{
			{CloneURL: "git@github.com:mattermost/mattermost.git", Name: "mattermost"},
		},
		InjectFiles: map[string]string{"CLAUDE.md": pluginsCLAUDEMD},
	},
	"MOB": {
		Name:           "mobile",
		Description:    "Mattermost mobile app development",
		DefaultDir:     "ma-mobile",
		Repos:          []TemplateRepo{{CloneURL: "git@github.com:mattermost/mattermost-mobile.git", Name: "mattermost-mobile"}},
		InjectFiles:    map[string]string{"CLAUDE.md": mobileCLAUDEMD},
		ContainerImage: "ghcr.io/mattermost/ma-sandbox:mobile",
	},
	"WEB": {
		Name:        "webapp",
		Description: "Mattermost webapp development",
		DefaultDir:  "ma-webapp",
		Repos: []TemplateRepo{
			{CloneURL: "git@github.com:mattermost/mattermost.git", Name: "mattermost"},
		},
		InjectFiles: map[string]string{"CLAUDE.md": webappCLAUDEMD},
	},
	"DOC": {
		Name:        "docs",
		Description: "Mattermost developer documentation",
		DefaultDir:  "ma-docs",
		Repos: []TemplateRepo{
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
func DefaultProjectForPrefix(prefix string) *ProjectTemplate {
	return defaultProjects[prefix]
}

// ProjectForPrefix returns the project template for the given ticket prefix.
// It checks custom user-defined projects first, then built-in defaults.
// Returns nil if no template matches.
func ProjectForPrefix(cfg *Config, prefix string) *ProjectTemplate {
	if cfg != nil && cfg.Projects != nil {
		if pt, ok := cfg.Projects[prefix]; ok {
			// Expand ClaudeMD shorthand into InjectFiles if not already set.
			if pt.ClaudeMD != "" {
				if pt.InjectFiles == nil {
					pt.InjectFiles = make(map[string]string)
				}
				if _, exists := pt.InjectFiles["CLAUDE.md"]; !exists {
					pt.InjectFiles["CLAUDE.md"] = pt.ClaudeMD
				}
			}
			return pt
		}
	}
	return defaultProjects[prefix]
}

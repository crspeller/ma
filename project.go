package co

// Project defines a collection of repositories
type Project struct {
	Name            string            `yaml:"name"`
	Description     string            `yaml:"description,omitempty"`
	RootPath        string            `yaml:"root_path"`                   // Where root repos live
	Repositories    []Repository      `yaml:"repositories"`                // Auto-discovered repos
	CopyPath        string            `yaml:"copy_path,omitempty"`         // Path to copy to all workspaces
	CopyPaths       []string          `yaml:"copy_paths,omitempty"`        // Multiple paths to copy to all workspaces
	InjectFiles     map[string]string `yaml:"inject_files,omitempty"`      // Static files to write to workspace root
	PostCreateHooks []string          `yaml:"post_create_hooks,omitempty"` // Commands to run after workspace creation
	PostDeleteHooks []string          `yaml:"post_delete_hooks,omitempty"` // Commands to run before workspace deletion
	Workspaces      []Workspace       `yaml:"workspaces,omitempty"`
}

// Repository - a single git repo in the project
type Repository struct {
	Name          string `yaml:"name"`           // directory name
	Path          string `yaml:"path"`           // absolute path in root
	DefaultBranch string `yaml:"default_branch"` // e.g., "main"
}

package co

// Workspace defines a collection of repositories
type Workspace struct {
	Name         string       `yaml:"name"`
	Description  string       `yaml:"description,omitempty"`
	RootPath     string       `yaml:"root_path"`           // Where root repos live
	Repositories []Repository `yaml:"repositories"`        // Auto-discovered repos
	CopyPath     string       `yaml:"copy_path,omitempty"` // Path to copy to all projects
	Projects     []Project    `yaml:"projects,omitempty"`
}

// Repository - a single git repo in the workspace
type Repository struct {
	Name          string `yaml:"name"`           // directory name
	Path          string `yaml:"path"`           // absolute path in root
	DefaultBranch string `yaml:"default_branch"` // e.g., "main"
}

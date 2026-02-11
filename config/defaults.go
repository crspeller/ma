package config

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProjectTemplate defines a project template that can be auto-bootstrapped
// from a ticket prefix. Used for both built-in defaults and user-configured
// custom projects in ~/.config/ma/templates/.
type ProjectTemplate struct {
	Name              string            `yaml:"name"`
	Description       string            `yaml:"description,omitempty"`
	DefaultDir        string            `yaml:"root_dir"` // default dir name under ~/ (e.g. "ma-mattermost")
	Repos             []TemplateRepo    `yaml:"repos"`
	CopyPaths         []string          `yaml:"copy_paths,omitempty"`
	InjectFiles       map[string]string `yaml:"inject_files,omitempty"` // static files to write to workspace root (path -> content or @file ref)
	PostCreateHooks   []string          `yaml:"post_create_hooks,omitempty"`
	PostDeleteHooks   []string          `yaml:"post_delete_hooks,omitempty"`
	ContainerImage    string            `yaml:"container_image,omitempty"`     // sandbox image override (empty = default)
	PostRunTransition string            `yaml:"post_run_transition,omitempty"` // JIRA transition name after successful PR (e.g. "In Review")
	PromptTemplate    string            `yaml:"-"`                             // loaded from prompt.md.tmpl, not serialized
}

// TemplateRepo defines a repository to clone for a project template.
type TemplateRepo struct {
	CloneURL string `yaml:"url"`
	Name     string `yaml:"name"`
}

//go:embed all:templates
var embeddedTemplates embed.FS

// TemplatesDir is the path to user-defined disk templates.
// Tests can override this to inject custom template directories.
var TemplatesDir = ""

func templatesDir() string {
	if TemplatesDir != "" {
		return TemplatesDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "ma", "templates")
}

// loadTemplate loads a ProjectTemplate from a directory within the given filesystem.
// dir is the path within fsys to the template directory (e.g. "templates/MM" or ".").
// It reads template.yaml, resolves @file references in inject_files, and loads
// prompt.md.tmpl if present.
func loadTemplate(fsys fs.FS, dir string) (*ProjectTemplate, error) {
	// Use path.Join (not filepath.Join) because fs.FS uses forward-slash paths.
	yamlPath := path.Join(dir, "template.yaml")
	data, err := fs.ReadFile(fsys, yamlPath)
	if err != nil {
		return nil, fmt.Errorf("read template.yaml: %w", err)
	}

	var pt ProjectTemplate
	if err := yaml.Unmarshal(data, &pt); err != nil {
		return nil, fmt.Errorf("parse template.yaml: %w", err)
	}

	// Resolve @filename references in inject_files.
	for key, val := range pt.InjectFiles {
		if strings.HasPrefix(val, "@") {
			refName := val[1:]
			refPath := path.Join(dir, refName)
			content, err := fs.ReadFile(fsys, refPath)
			if err != nil {
				return nil, fmt.Errorf("resolve inject_files %q -> %q: %w", key, refName, err)
			}
			pt.InjectFiles[key] = string(content)
		}
	}

	// Load prompt template if it exists.
	promptPath := path.Join(dir, "prompt.md.tmpl")
	if promptData, err := fs.ReadFile(fsys, promptPath); err == nil {
		pt.PromptTemplate = string(promptData)
	}

	return &pt, nil
}

// loadDiskTemplates scans the user's template directory for project templates.
// Each subdirectory name is treated as a ticket prefix.
func loadDiskTemplates() map[string]*ProjectTemplate {
	dir := templatesDir()
	if dir == "" {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	result := make(map[string]*ProjectTemplate)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		prefix := entry.Name()
		pt, err := loadTemplate(os.DirFS(dir), prefix)
		if err != nil {
			continue
		}
		result[prefix] = pt
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

// DefaultProjectForPrefix returns the built-in default project template for the
// given ticket prefix (e.g. "MM"), or nil if no default exists.
// For lookup that includes user disk templates, use ProjectForPrefix.
func DefaultProjectForPrefix(prefix string) *ProjectTemplate {
	pt, err := loadTemplate(embeddedTemplates, path.Join("templates", prefix))
	if err != nil {
		return nil
	}
	return pt
}

// ProjectForPrefix returns the project template for the given ticket prefix.
// It checks user-defined disk templates first, then built-in embedded defaults.
// Returns nil if no template matches.
func ProjectForPrefix(prefix string) *ProjectTemplate {
	if disk := loadDiskTemplates(); disk != nil {
		if pt, ok := disk[prefix]; ok {
			return pt
		}
	}
	return DefaultProjectForPrefix(prefix)
}

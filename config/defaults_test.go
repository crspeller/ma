package config

import (
	"strings"
	"testing"
)

func TestDefaultProjectForPrefix_MM(t *testing.T) {
	dp := DefaultProjectForPrefix("MM")
	if dp == nil {
		t.Fatal("expected default project for MM prefix")
	}
	if dp.Name != "mattermost" {
		t.Errorf("expected name 'mattermost', got %q", dp.Name)
	}
	if dp.DefaultDir != "ma-mattermost" {
		t.Errorf("expected default dir 'ma-mattermost', got %q", dp.DefaultDir)
	}
	if len(dp.Repos) != 3 {
		t.Fatalf("expected 3 repos, got %d", len(dp.Repos))
	}
	if dp.Repos[0].Name != "mattermost" {
		t.Errorf("expected first repo 'mattermost', got %q", dp.Repos[0].Name)
	}
	if dp.Repos[1].Name != "mattermost-plugin-agents" {
		t.Errorf("expected second repo 'mattermost-plugin-agents', got %q", dp.Repos[1].Name)
	}
	if dp.Repos[2].Name != "enterprise" {
		t.Errorf("expected third repo 'enterprise', got %q", dp.Repos[2].Name)
	}
	if len(dp.CopyPaths) != 1 || dp.CopyPaths[0] != "server/config/config.json" {
		t.Errorf("unexpected copy_paths: %v", dp.CopyPaths)
	}
	if len(dp.PostCreateHooks) != 1 || dp.PostCreateHooks[0] != "mm-ws-setup" {
		t.Errorf("unexpected post_create_hooks: %v", dp.PostCreateHooks)
	}
	if len(dp.PostDeleteHooks) != 1 || dp.PostDeleteHooks[0] != "mm-ws-setup --cleanup" {
		t.Errorf("unexpected post_delete_hooks: %v", dp.PostDeleteHooks)
	}
	if dp.ContainerImage != "" {
		t.Errorf("expected empty container image for MM, got %q", dp.ContainerImage)
	}

	// Verify inject_files
	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if !strings.Contains(claudeMD, "Mattermost Multi-Repo Workspace") {
		t.Error("CLAUDE.md missing workspace layout header")
	}
	if !strings.Contains(claudeMD, "mattermost-plugin-agents") {
		t.Error("CLAUDE.md missing plugin agents reference")
	}
	if !strings.Contains(claudeMD, "mattermost-ai") {
		t.Error("CLAUDE.md missing plugin ID reference")
	}
}

func TestDefaultProjectForPrefix_PLG(t *testing.T) {
	dp := DefaultProjectForPrefix("PLG")
	if dp == nil {
		t.Fatal("expected default project for PLG prefix")
	}
	if dp.Name != "plugins" {
		t.Errorf("expected name 'plugins', got %q", dp.Name)
	}
	if dp.DefaultDir != "ma-plugins" {
		t.Errorf("expected default dir 'ma-plugins', got %q", dp.DefaultDir)
	}
	if len(dp.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(dp.Repos))
	}
	if dp.Repos[0].Name != "mattermost" {
		t.Errorf("expected repo 'mattermost', got %q", dp.Repos[0].Name)
	}
	if dp.ContainerImage != "" {
		t.Errorf("expected empty container image for PLG, got %q", dp.ContainerImage)
	}

	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if !strings.Contains(claudeMD, "Plugin") {
		t.Error("CLAUDE.md missing Plugin reference")
	}
}

func TestDefaultProjectForPrefix_MOB(t *testing.T) {
	dp := DefaultProjectForPrefix("MOB")
	if dp == nil {
		t.Fatal("expected default project for MOB prefix")
	}
	if dp.Name != "mobile" {
		t.Errorf("expected name 'mobile', got %q", dp.Name)
	}
	if dp.DefaultDir != "ma-mobile" {
		t.Errorf("expected default dir 'ma-mobile', got %q", dp.DefaultDir)
	}
	if len(dp.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(dp.Repos))
	}
	if dp.Repos[0].Name != "mattermost-mobile" {
		t.Errorf("expected repo 'mattermost-mobile', got %q", dp.Repos[0].Name)
	}
	if dp.ContainerImage != "ghcr.io/mattermost/ma-sandbox:mobile" {
		t.Errorf("expected mobile container image, got %q", dp.ContainerImage)
	}

	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if !strings.Contains(claudeMD, "Mobile") {
		t.Error("CLAUDE.md missing Mobile reference")
	}
}

func TestDefaultProjectForPrefix_WEB(t *testing.T) {
	dp := DefaultProjectForPrefix("WEB")
	if dp == nil {
		t.Fatal("expected default project for WEB prefix")
	}
	if dp.Name != "webapp" {
		t.Errorf("expected name 'webapp', got %q", dp.Name)
	}
	if dp.DefaultDir != "ma-webapp" {
		t.Errorf("expected default dir 'ma-webapp', got %q", dp.DefaultDir)
	}
	if len(dp.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(dp.Repos))
	}
	if dp.Repos[0].Name != "mattermost" {
		t.Errorf("expected repo 'mattermost', got %q", dp.Repos[0].Name)
	}
	if dp.ContainerImage != "" {
		t.Errorf("expected empty container image for WEB, got %q", dp.ContainerImage)
	}

	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if !strings.Contains(claudeMD, "Webapp") {
		t.Error("CLAUDE.md missing Webapp reference")
	}
}

func TestDefaultProjectForPrefix_DOC(t *testing.T) {
	dp := DefaultProjectForPrefix("DOC")
	if dp == nil {
		t.Fatal("expected default project for DOC prefix")
	}
	if dp.Name != "docs" {
		t.Errorf("expected name 'docs', got %q", dp.Name)
	}
	if dp.DefaultDir != "ma-docs" {
		t.Errorf("expected default dir 'ma-docs', got %q", dp.DefaultDir)
	}
	if len(dp.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(dp.Repos))
	}
	if dp.Repos[0].Name != "mattermost-developer-documentation" {
		t.Errorf("expected repo 'mattermost-developer-documentation', got %q", dp.Repos[0].Name)
	}
	if dp.ContainerImage != "" {
		t.Errorf("expected empty container image for DOC, got %q", dp.ContainerImage)
	}

	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if !strings.Contains(claudeMD, "Docs") {
		t.Error("CLAUDE.md missing Docs reference")
	}
	if !strings.Contains(claudeMD, "hugo") {
		t.Error("CLAUDE.md missing hugo reference")
	}
}

func TestDefaultProjectForPrefix_Unknown(t *testing.T) {
	dp := DefaultProjectForPrefix("XYZ")
	if dp != nil {
		t.Errorf("expected nil for unknown prefix, got %+v", dp)
	}
}

func TestDefaultProjectForPrefix_Empty(t *testing.T) {
	dp := DefaultProjectForPrefix("")
	if dp != nil {
		t.Errorf("expected nil for empty prefix, got %+v", dp)
	}
}

func TestDefaultProjectForPrefix_Lowercase(t *testing.T) {
	dp := DefaultProjectForPrefix("mm")
	if dp != nil {
		t.Errorf("expected nil for lowercase 'mm' (case-sensitive), got %+v", dp)
	}
}

func TestProjectForPrefix_CustomOverridesBuiltin(t *testing.T) {
	cfg := &Config{
		Projects: map[string]*ProjectTemplate{
			"MM": {
				Name:       "custom-mm",
				DefaultDir: "my-custom-mm",
				Repos:      []TemplateRepo{{CloneURL: "git@example.com:mm.git", Name: "mm"}},
			},
		},
	}
	dp := ProjectForPrefix(cfg, "MM")
	if dp == nil {
		t.Fatal("expected project for MM prefix")
	}
	if dp.Name != "custom-mm" {
		t.Errorf("expected custom override name 'custom-mm', got %q", dp.Name)
	}
	if len(dp.Repos) != 1 || dp.Repos[0].Name != "mm" {
		t.Errorf("unexpected repos: %v", dp.Repos)
	}
}

func TestProjectForPrefix_FallsBackToBuiltin(t *testing.T) {
	cfg := &Config{}
	dp := ProjectForPrefix(cfg, "MM")
	if dp == nil {
		t.Fatal("expected built-in project for MM prefix")
	}
	if dp.Name != "mattermost" {
		t.Errorf("expected built-in name 'mattermost', got %q", dp.Name)
	}
}

func TestProjectForPrefix_NilConfig(t *testing.T) {
	dp := ProjectForPrefix(nil, "MM")
	if dp == nil {
		t.Fatal("expected built-in project for MM prefix with nil config")
	}
	if dp.Name != "mattermost" {
		t.Errorf("expected 'mattermost', got %q", dp.Name)
	}
}

func TestProjectForPrefix_CustomWithClaudeMD(t *testing.T) {
	cfg := &Config{
		Projects: map[string]*ProjectTemplate{
			"MYAPP": {
				Name:       "my-app",
				DefaultDir: "my-app",
				Repos:      []TemplateRepo{{CloneURL: "git@example.com:app.git", Name: "app"}},
				ClaudeMD:   "# My App\nCustom instructions.",
			},
		},
	}
	dp := ProjectForPrefix(cfg, "MYAPP")
	if dp == nil {
		t.Fatal("expected project for MYAPP prefix")
	}
	if dp.Name != "my-app" {
		t.Errorf("expected name 'my-app', got %q", dp.Name)
	}
	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files from claude_md shorthand")
	}
	if claudeMD != "# My App\nCustom instructions." {
		t.Errorf("unexpected CLAUDE.md content: %q", claudeMD)
	}
}

func TestProjectForPrefix_ClaudeMDDoesNotOverrideInjectFiles(t *testing.T) {
	cfg := &Config{
		Projects: map[string]*ProjectTemplate{
			"TEST": {
				Name:        "test-proj",
				DefaultDir:  "test-proj",
				Repos:       []TemplateRepo{{CloneURL: "git@example.com:test.git", Name: "test"}},
				InjectFiles: map[string]string{"CLAUDE.md": "explicit content"},
				ClaudeMD:    "shorthand content",
			},
		},
	}
	dp := ProjectForPrefix(cfg, "TEST")
	if dp == nil {
		t.Fatal("expected project for TEST prefix")
	}
	if dp.InjectFiles["CLAUDE.md"] != "explicit content" {
		t.Errorf("inject_files CLAUDE.md should take priority, got %q", dp.InjectFiles["CLAUDE.md"])
	}
}

func TestProjectForPrefix_CustomWithContainerImage(t *testing.T) {
	cfg := &Config{
		Projects: map[string]*ProjectTemplate{
			"MYAPP": {
				Name:           "my-app",
				DefaultDir:     "my-app",
				Repos:          []TemplateRepo{{CloneURL: "git@example.com:app.git", Name: "app"}},
				ContainerImage: "ghcr.io/myorg/my-sandbox:latest",
			},
		},
	}
	dp := ProjectForPrefix(cfg, "MYAPP")
	if dp == nil {
		t.Fatal("expected project for MYAPP prefix")
	}
	if dp.ContainerImage != "ghcr.io/myorg/my-sandbox:latest" {
		t.Errorf("expected container image 'ghcr.io/myorg/my-sandbox:latest', got %q", dp.ContainerImage)
	}
}

func TestProjectForPrefix_UnknownPrefix(t *testing.T) {
	cfg := &Config{
		Projects: map[string]*ProjectTemplate{
			"MYAPP": {Name: "my-app", DefaultDir: "my-app"},
		},
	}
	dp := ProjectForPrefix(cfg, "NOPE")
	if dp != nil {
		t.Errorf("expected nil for unknown prefix, got %+v", dp)
	}
}

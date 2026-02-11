package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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
	if dp.PostRunTransition != "In Review" {
		t.Errorf("expected post_run_transition 'In Review', got %q", dp.PostRunTransition)
	}

	// Verify inject_files with resolved @CLAUDE.md content
	claudeMD, ok := dp.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if strings.Contains(claudeMD, "@") && len(claudeMD) < 10 {
		t.Error("CLAUDE.md should be resolved, not a @file reference")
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

	// Verify PromptTemplate is loaded
	if dp.PromptTemplate == "" {
		t.Error("expected non-empty PromptTemplate")
	}
	if !strings.Contains(dp.PromptTemplate, "Contribution Guidelines") {
		t.Error("PromptTemplate missing Contribution Guidelines section")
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

func TestLoadTemplate_FileRef(t *testing.T) {
	fsys := fstest.MapFS{
		"myproj/template.yaml": &fstest.MapFile{
			Data: []byte(`name: test-project
root_dir: test-dir
repos:
  - url: git@example.com:test.git
    name: test
inject_files:
  CLAUDE.md: "@CLAUDE.md"
`),
		},
		"myproj/CLAUDE.md": &fstest.MapFile{
			Data: []byte("# Test Project\nThis is the resolved content."),
		},
	}

	pt, err := loadTemplate(fsys, "myproj")
	if err != nil {
		t.Fatalf("loadTemplate failed: %v", err)
	}

	if pt.Name != "test-project" {
		t.Errorf("expected name 'test-project', got %q", pt.Name)
	}

	claudeMD, ok := pt.InjectFiles["CLAUDE.md"]
	if !ok {
		t.Fatal("expected CLAUDE.md in inject_files")
	}
	if claudeMD != "# Test Project\nThis is the resolved content." {
		t.Errorf("expected resolved content, got %q", claudeMD)
	}
}

func TestLoadTemplate_PromptTemplate(t *testing.T) {
	fsys := fstest.MapFS{
		"myproj/template.yaml": &fstest.MapFile{
			Data: []byte(`name: test-project
root_dir: test-dir
repos:
  - url: git@example.com:test.git
    name: test
`),
		},
		"myproj/prompt.md.tmpl": &fstest.MapFile{
			Data: []byte("## Task: {{.Ticket.ID}}\nDo the work."),
		},
	}

	pt, err := loadTemplate(fsys, "myproj")
	if err != nil {
		t.Fatalf("loadTemplate failed: %v", err)
	}

	if pt.PromptTemplate == "" {
		t.Fatal("expected non-empty PromptTemplate")
	}
	if pt.PromptTemplate != "## Task: {{.Ticket.ID}}\nDo the work." {
		t.Errorf("unexpected PromptTemplate content: %q", pt.PromptTemplate)
	}
}

func TestLoadTemplate_NoPromptTemplate(t *testing.T) {
	fsys := fstest.MapFS{
		"myproj/template.yaml": &fstest.MapFile{
			Data: []byte(`name: test-project
root_dir: test-dir
repos:
  - url: git@example.com:test.git
    name: test
`),
		},
	}

	pt, err := loadTemplate(fsys, "myproj")
	if err != nil {
		t.Fatalf("loadTemplate failed: %v", err)
	}

	if pt.PromptTemplate != "" {
		t.Errorf("expected empty PromptTemplate when no file exists, got %q", pt.PromptTemplate)
	}
}

func TestProjectForPrefix_DiskOverridesEmbedded(t *testing.T) {
	// Create a temporary disk template that overrides the embedded MM template.
	dir := t.TempDir()
	mmDir := filepath.Join(dir, "MM")
	if err := os.MkdirAll(mmDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	templateYAML := `name: custom-mattermost
root_dir: custom-mm
repos:
  - url: git@example.com:custom.git
    name: custom
`
	if err := os.WriteFile(filepath.Join(mmDir, "template.yaml"), []byte(templateYAML), 0644); err != nil {
		t.Fatalf("write template.yaml: %v", err)
	}

	// Override the templates dir for this test.
	old := TemplatesDir
	TemplatesDir = dir
	defer func() { TemplatesDir = old }()

	pt := ProjectForPrefix("MM")
	if pt == nil {
		t.Fatal("expected project for MM prefix")
	}
	if pt.Name != "custom-mattermost" {
		t.Errorf("expected disk override name 'custom-mattermost', got %q", pt.Name)
	}
}

func TestProjectForPrefix_FallsBackToEmbedded(t *testing.T) {
	// Point to an empty disk templates dir — should fall back to embedded.
	dir := t.TempDir()

	old := TemplatesDir
	TemplatesDir = dir
	defer func() { TemplatesDir = old }()

	pt := ProjectForPrefix("MM")
	if pt == nil {
		t.Fatal("expected embedded project for MM prefix")
	}
	if pt.Name != "mattermost" {
		t.Errorf("expected embedded name 'mattermost', got %q", pt.Name)
	}
}

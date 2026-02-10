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
	if dp.RootDir != "ma-mattermost" {
		t.Errorf("expected root dir 'ma-mattermost', got %q", dp.RootDir)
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

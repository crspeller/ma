package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFrom_FullConfig(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
jira_api_token: secret-token
agent: cursor
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRAEmail != "dev@example.com" {
		t.Errorf("expected jira_email 'dev@example.com', got %q", cfg.JIRAEmail)
	}
	if cfg.JIRAAPIToken != "secret-token" {
		t.Errorf("expected jira_api_token 'secret-token', got %q", cfg.JIRAAPIToken)
	}
	if cfg.Agent != "cursor" {
		t.Errorf("expected agent 'cursor', got %q", cfg.Agent)
	}
}

func TestLoadFrom_DefaultAgent(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.Agent != "claude-code" {
		t.Errorf("expected default agent 'claude-code', got %q", cfg.Agent)
	}
}

func TestLoadFrom_EmptyFile(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte(""), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.Agent != "claude-code" {
		t.Errorf("expected default agent 'claude-code', got %q", cfg.Agent)
	}
	if cfg.JIRAEmail != "" {
		t.Errorf("expected empty jira_email, got %q", cfg.JIRAEmail)
	}
	if cfg.JIRAAPIToken != "" {
		t.Errorf("expected empty jira_api_token, got %q", cfg.JIRAAPIToken)
	}
}

func TestLoadFrom_FileNotFound(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	cfg, err := LoadFrom("/nonexistent/path/config.yaml")
	if err != nil {
		t.Fatalf("expected defaults for nonexistent file, got error: %v", err)
	}
	if cfg.Agent != "claude-code" {
		t.Errorf("expected default agent 'claude-code', got %q", cfg.Agent)
	}
	if cfg.JIRABaseURL != "https://mattermost.atlassian.net" {
		t.Errorf("expected default jira_base_url, got %q", cfg.JIRABaseURL)
	}
}

func TestLoadFrom_InvalidYAML(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte(":\n  :\n  invalid: [yaml\n"), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := LoadFrom(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestLoadFrom_EnvOverride_JIRAAPIToken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
jira_api_token: file-token
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("JIRA_API_TOKEN", "env-token")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRAAPIToken != "env-token" {
		t.Errorf("expected env override 'env-token', got %q", cfg.JIRAAPIToken)
	}
}

func TestLoadFrom_EnvOverride_EmptyFileToken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("JIRA_API_TOKEN", "env-token")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRAAPIToken != "env-token" {
		t.Errorf("expected env override 'env-token', got %q", cfg.JIRAAPIToken)
	}
}

func TestLoadFrom_NoEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_api_token: file-token
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	// Ensure env var is not set
	t.Setenv("JIRA_API_TOKEN", "")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRAAPIToken != "file-token" {
		t.Errorf("expected file token 'file-token', got %q", cfg.JIRAAPIToken)
	}
}

func TestLoad_DefaultPath(t *testing.T) {
	// Create a fake home directory with config
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	configDir := filepath.Join(fakeHome, ".config", "ma")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}

	content := `jira_email: dev@example.com
agent: cursor
`
	configPath := filepath.Join(configDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.JIRAEmail != "dev@example.com" {
		t.Errorf("expected jira_email 'dev@example.com', got %q", cfg.JIRAEmail)
	}
	if cfg.Agent != "cursor" {
		t.Errorf("expected agent 'cursor', got %q", cfg.Agent)
	}
}

func TestLoad_NoConfigFile(t *testing.T) {
	// Point HOME to an empty directory
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("JIRA_API_TOKEN", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected defaults when config file does not exist, got error: %v", err)
	}
	if cfg.Agent != "claude-code" {
		t.Errorf("expected default agent 'claude-code', got %q", cfg.Agent)
	}
}

func TestLoadFrom_AgentExplicitlyEmpty(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	// Agent set to empty string explicitly — should still get default
	content := `jira_email: dev@example.com
agent: ""
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.Agent != "claude-code" {
		t.Errorf("expected default agent 'claude-code' for empty string, got %q", cfg.Agent)
	}
}

func TestLoadFrom_ExtraFields(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	// Config file with unknown fields should not cause an error
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
unknown_field: some_value
another_field: 42
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom should tolerate unknown fields: %v", err)
	}

	if cfg.JIRAEmail != "dev@example.com" {
		t.Errorf("expected jira_email 'dev@example.com', got %q", cfg.JIRAEmail)
	}
}

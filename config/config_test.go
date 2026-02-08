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
	_, err := LoadFrom("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("expected error for nonexistent file")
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

	_, err := Load()
	if err == nil {
		t.Fatal("expected error when config file does not exist")
	}
}

func TestConfig_YAMLTags(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	// Verify the Config struct has correct yaml tags by round-tripping
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	// Write using yaml field names directly
	content := `jira_email: test@test.com
jira_api_token: tok123
agent: my-agent
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRAEmail != "test@test.com" {
		t.Errorf("yaml tag jira_email not working, got %q", cfg.JIRAEmail)
	}
	if cfg.JIRAAPIToken != "tok123" {
		t.Errorf("yaml tag jira_api_token not working, got %q", cfg.JIRAAPIToken)
	}
	if cfg.Agent != "my-agent" {
		t.Errorf("yaml tag agent not working, got %q", cfg.Agent)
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

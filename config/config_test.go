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
	t.Setenv("JIRA_USERNAME", "")
	t.Setenv("JIRA_URL", "")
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

func TestLoadFrom_EnvOverride_JIRAUsername(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_api_token: tok
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("JIRA_USERNAME", "env@example.com")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRAEmail != "env@example.com" {
		t.Errorf("expected env override 'env@example.com', got %q", cfg.JIRAEmail)
	}
}

func TestLoadFrom_EnvOverride_JIRAUsername_NoOverrideFile(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: file@example.com
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("JIRA_USERNAME", "env@example.com")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	// File value should be preserved when present
	if cfg.JIRAEmail != "file@example.com" {
		t.Errorf("expected file value 'file@example.com', got %q", cfg.JIRAEmail)
	}
}

func TestLoadFrom_EnvOverride_JIRAURL(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("JIRA_URL", "https://custom.atlassian.net")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.JIRABaseURL != "https://custom.atlassian.net" {
		t.Errorf("expected env override 'https://custom.atlassian.net', got %q", cfg.JIRABaseURL)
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

func TestLoadFrom_SandboxConfig(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
sandbox:
  image: custom-image:v1
  extra_mounts:
    - /host/npm:/home/node/.npm
    - /host/cache:/cache:ro
  extra_env:
    NODE_OPTIONS: "--max-old-space-size=4096"
    CUSTOM_VAR: "custom_value"
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.Sandbox.Image != "custom-image:v1" {
		t.Errorf("expected sandbox image 'custom-image:v1', got %q", cfg.Sandbox.Image)
	}
	if len(cfg.Sandbox.ExtraMounts) != 2 {
		t.Fatalf("expected 2 extra mounts, got %d", len(cfg.Sandbox.ExtraMounts))
	}
	if cfg.Sandbox.ExtraMounts[0] != "/host/npm:/home/node/.npm" {
		t.Errorf("expected first mount '/host/npm:/home/node/.npm', got %q", cfg.Sandbox.ExtraMounts[0])
	}
	if cfg.Sandbox.ExtraEnv["NODE_OPTIONS"] != "--max-old-space-size=4096" {
		t.Errorf("expected NODE_OPTIONS env, got %q", cfg.Sandbox.ExtraEnv["NODE_OPTIONS"])
	}
	if cfg.Sandbox.ExtraEnv["CUSTOM_VAR"] != "custom_value" {
		t.Errorf("expected CUSTOM_VAR env, got %q", cfg.Sandbox.ExtraEnv["CUSTOM_VAR"])
	}
}

func TestLoadFrom_SandboxConfig_Empty(t *testing.T) {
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

	// Sandbox config should be zero-valued when not in config
	if cfg.Sandbox.Image != "" {
		t.Errorf("expected empty sandbox image, got %q", cfg.Sandbox.Image)
	}
	if len(cfg.Sandbox.ExtraMounts) != 0 {
		t.Errorf("expected no extra mounts, got %d", len(cfg.Sandbox.ExtraMounts))
	}
	if len(cfg.Sandbox.ExtraEnv) != 0 {
		t.Errorf("expected no extra env, got %d", len(cfg.Sandbox.ExtraEnv))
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

func TestLoadFrom_WithProjectRoots(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: test@example.com
project_roots:
  mattermost: /custom/path
  plugins: /my/plugins
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if cfg.ProjectRoots == nil {
		t.Fatal("expected project_roots map to be populated")
	}
	if cfg.ProjectRoots["mattermost"] != "/custom/path" {
		t.Errorf("expected mattermost root '/custom/path', got %q", cfg.ProjectRoots["mattermost"])
	}
	if cfg.ProjectRoots["plugins"] != "/my/plugins" {
		t.Errorf("expected plugins root '/my/plugins', got %q", cfg.ProjectRoots["plugins"])
	}
}

func TestLoadFrom_Phase5Config(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	content := `jira_email: dev@example.com
log_json: true
notify_webhook: https://hooks.example.com/ingest
webhook:
  trigger_label: auto-deploy
  trigger_status: Ready
  allowed_prefixes: [MM, PLG]
  secret: my-secret
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if !cfg.LogJSON {
		t.Error("expected log_json=true")
	}
	if cfg.NotifyWebhook != "https://hooks.example.com/ingest" {
		t.Errorf("expected notify_webhook, got %q", cfg.NotifyWebhook)
	}
	if cfg.Webhook.TriggerLabel != "auto-deploy" {
		t.Errorf("expected trigger_label 'auto-deploy', got %q", cfg.Webhook.TriggerLabel)
	}
	if cfg.Webhook.TriggerStatus != "Ready" {
		t.Errorf("expected trigger_status 'Ready', got %q", cfg.Webhook.TriggerStatus)
	}
	if len(cfg.Webhook.AllowedPrefixes) != 2 {
		t.Fatalf("expected 2 allowed_prefixes, got %d", len(cfg.Webhook.AllowedPrefixes))
	}
	if cfg.Webhook.AllowedPrefixes[0] != "MM" {
		t.Errorf("expected first prefix 'MM', got %q", cfg.Webhook.AllowedPrefixes[0])
	}
	if cfg.Webhook.Secret != "my-secret" {
		t.Errorf("expected secret 'my-secret', got %q", cfg.Webhook.Secret)
	}
}

func TestLoadFrom_Phase5Defaults(t *testing.T) {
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

	if cfg.LogJSON {
		t.Error("expected log_json=false by default")
	}
	if cfg.NotifyWebhook != "" {
		t.Errorf("expected empty notify_webhook, got %q", cfg.NotifyWebhook)
	}
	if cfg.Webhook.TriggerLabel != "" {
		t.Errorf("expected empty trigger_label, got %q", cfg.Webhook.TriggerLabel)
	}
}

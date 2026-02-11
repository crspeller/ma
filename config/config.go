package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	JIRAEmail      string            `yaml:"jira_email"`
	JIRAAPIToken   string            `yaml:"jira_api_token"`
	JIRABaseURL    string            `yaml:"jira_base_url"`
	Agent          string            `yaml:"agent"`
	MattermostRoot string            `yaml:"mattermost_root,omitempty"` // backward compat; use project_roots instead
	Sandbox        SandboxConfig     `yaml:"sandbox,omitempty"`
	ProjectRoots   map[string]string `yaml:"project_roots,omitempty"`  // project name → root dir override
	LogJSON        bool              `yaml:"log_json,omitempty"`       // force JSON log output
	NotifyWebhook  string            `yaml:"notify_webhook,omitempty"` // URL for completion notifications
	Webhook        WebhookConfig     `yaml:"webhook,omitempty"`
}

// WebhookConfig holds settings for the JIRA webhook receiver (ma serve).
type WebhookConfig struct {
	TriggerLabel    string   `yaml:"trigger_label,omitempty"`    // default: "ma-automate"
	TriggerStatus   string   `yaml:"trigger_status,omitempty"`   // JIRA status name
	AllowedPrefixes []string `yaml:"allowed_prefixes,omitempty"` // e.g. ["MM", "PLG"]
	Secret          string   `yaml:"secret,omitempty"`           // webhook secret for HMAC validation
}

// SandboxConfig holds Docker sandbox settings for containerized agent execution.
type SandboxConfig struct {
	Image       string            `yaml:"image,omitempty"`        // override container image
	ExtraMounts []string          `yaml:"extra_mounts,omitempty"` // additional bind mounts
	ExtraEnv    map[string]string `yaml:"extra_env,omitempty"`    // additional env vars
}

func Load() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	return LoadFrom(filepath.Join(home, ".config", "ma", "config.yaml"))
}

func LoadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaults(), nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if cfg.Agent == "" {
		cfg.Agent = "claude-code"
	}

	if cfg.JIRABaseURL == "" {
		cfg.JIRABaseURL = "https://mattermost.atlassian.net"
	}

	if v := os.Getenv("JIRA_USERNAME"); v != "" && cfg.JIRAEmail == "" {
		cfg.JIRAEmail = v
	}
	if v := os.Getenv("JIRA_API_TOKEN"); v != "" {
		cfg.JIRAAPIToken = v
	}
	if v := os.Getenv("JIRA_URL"); v != "" {
		cfg.JIRABaseURL = v
	}

	return &cfg, nil
}

func defaults() *Config {
	cfg := &Config{
		Agent:       "claude-code",
		JIRABaseURL: "https://mattermost.atlassian.net",
	}
	if v := os.Getenv("JIRA_USERNAME"); v != "" {
		cfg.JIRAEmail = v
	}
	if v := os.Getenv("JIRA_API_TOKEN"); v != "" {
		cfg.JIRAAPIToken = v
	}
	if v := os.Getenv("JIRA_URL"); v != "" {
		cfg.JIRABaseURL = v
	}
	return cfg
}

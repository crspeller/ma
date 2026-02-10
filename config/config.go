package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	JIRAEmail      string `yaml:"jira_email"`
	JIRAAPIToken   string `yaml:"jira_api_token"`
	JIRABaseURL    string `yaml:"jira_base_url"`
	Agent          string `yaml:"agent"`
	MattermostRoot string `yaml:"mattermost_root,omitempty"`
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

	if v := os.Getenv("JIRA_API_TOKEN"); v != "" {
		cfg.JIRAAPIToken = v
	}

	return &cfg, nil
}

func defaults() *Config {
	cfg := &Config{
		Agent:       "claude-code",
		JIRABaseURL: "https://mattermost.atlassian.net",
	}
	if v := os.Getenv("JIRA_API_TOKEN"); v != "" {
		cfg.JIRAAPIToken = v
	}
	return cfg
}

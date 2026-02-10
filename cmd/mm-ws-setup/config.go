package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func patchConfig(configPath string, ports *portAllocation, dbName string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}

	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}

	setNestedString(cfg, "ServiceSettings", "ListenAddress", fmt.Sprintf(":%d", ports.HTTP))
	setNestedString(cfg, "MetricsSettings", "ListenAddress", fmt.Sprintf(":%d", ports.Metrics))
	setNestedNumber(cfg, "ClusterSettings", "GossipPort", float64(ports.Gossip))
	dsn := fmt.Sprintf("postgres://mmuser:mostest@localhost:5432/%s?sslmode=disable&connect_timeout=10&binary_parameters=yes", dbName)
	setNestedString(cfg, "SqlSettings", "DataSource", dsn)

	out, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(configPath, append(out, '\n'), 0644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	fmt.Println("Updated config.json with unique settings")
	return nil
}

func getOrCreateSection(cfg map[string]any, section string) map[string]any {
	if v, ok := cfg[section]; ok {
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	m := make(map[string]any)
	cfg[section] = m
	return m
}

func setNestedString(cfg map[string]any, section, key, value string) {
	s := getOrCreateSection(cfg, section)
	s[key] = value
}

func setNestedNumber(cfg map[string]any, section, key string, value float64) {
	s := getOrCreateSection(cfg, section)
	s[key] = value
}

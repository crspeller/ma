package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const testConfig = `{
    "ServiceSettings": {
        "SiteURL": "http://localhost:8065",
        "ListenAddress": ":8065",
        "ConnectionSecurity": ""
    },
    "SqlSettings": {
        "DriverName": "postgres",
        "DataSource": "postgres://mmuser:mostest@localhost:5432/mattermost_test?sslmode=disable\u0026connect_timeout=10\u0026binary_parameters=yes",
        "MaxOpenConns": 300
    },
    "ClusterSettings": {
        "Enable": false,
        "GossipPort": 8074,
        "ReadOnlyConfig": true
    },
    "MetricsSettings": {
        "Enable": false,
        "ListenAddress": ":8067"
    }
}`

func TestPatchConfig_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(testConfig), 0644); err != nil {
		t.Fatal(err)
	}

	ports := &portAllocation{Offset: 1, HTTP: 8165, Metrics: 8167, Gossip: 8174}
	if err := patchConfig(configPath, ports, "mm_ws_test"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}

	svc := cfg["ServiceSettings"].(map[string]any)
	if got := svc["ListenAddress"]; got != ":8165" {
		t.Errorf("ListenAddress = %v, want :8165", got)
	}
	if got := svc["SiteURL"]; got != "http://localhost:8065" {
		t.Errorf("SiteURL changed to %v, should be preserved", got)
	}

	sql := cfg["SqlSettings"].(map[string]any)
	want := "postgres://mmuser:mostest@localhost:5432/mm_ws_test?sslmode=disable\u0026connect_timeout=10\u0026binary_parameters=yes"
	if got := sql["DataSource"]; got != want {
		t.Errorf("DataSource = %v, want %v", got, want)
	}
	if got := sql["MaxOpenConns"]; got != float64(300) {
		t.Errorf("MaxOpenConns changed to %v, should be preserved", got)
	}

	cluster := cfg["ClusterSettings"].(map[string]any)
	if got := cluster["GossipPort"]; got != float64(8174) {
		t.Errorf("GossipPort = %v (type %T), want float64(8174)", got, got)
	}

	metrics := cfg["MetricsSettings"].(map[string]any)
	if got := metrics["ListenAddress"]; got != ":8167" {
		t.Errorf("MetricsSettings.ListenAddress = %v, want :8167", got)
	}
}

func TestPatchConfig_MissingSection(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	// Config with no ClusterSettings or MetricsSettings sections.
	minimal := `{"ServiceSettings": {"ListenAddress": ":8065"}, "SqlSettings": {"DataSource": "old"}}`
	if err := os.WriteFile(configPath, []byte(minimal), 0644); err != nil {
		t.Fatal(err)
	}

	ports := &portAllocation{Offset: 2, HTTP: 8265, Metrics: 8267, Gossip: 8274}
	if err := patchConfig(configPath, ports, "mm_ws_new"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}

	cluster := cfg["ClusterSettings"].(map[string]any)
	if got := cluster["GossipPort"]; got != float64(8274) {
		t.Errorf("GossipPort = %v, want float64(8274)", got)
	}

	metrics := cfg["MetricsSettings"].(map[string]any)
	if got := metrics["ListenAddress"]; got != ":8267" {
		t.Errorf("MetricsSettings.ListenAddress = %v, want :8267", got)
	}
}

func TestPatchConfig_Repatch(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(testConfig), 0644); err != nil {
		t.Fatal(err)
	}

	ports1 := &portAllocation{Offset: 1, HTTP: 8165, Metrics: 8167, Gossip: 8174}
	if err := patchConfig(configPath, ports1, "mm_ws_first"); err != nil {
		t.Fatal(err)
	}

	ports2 := &portAllocation{Offset: 2, HTTP: 8265, Metrics: 8267, Gossip: 8274}
	if err := patchConfig(configPath, ports2, "mm_ws_second"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}

	svc := cfg["ServiceSettings"].(map[string]any)
	if got := svc["ListenAddress"]; got != ":8265" {
		t.Errorf("ListenAddress = %v, want :8265 (second patch)", got)
	}
}

func TestPatchConfig_MalformedJSON(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte("{bad json"), 0644); err != nil {
		t.Fatal(err)
	}

	ports := &portAllocation{Offset: 1, HTTP: 8165, Metrics: 8167, Gossip: 8174}
	if err := patchConfig(configPath, ports, "mm_ws_test"); err == nil {
		t.Error("expected error for malformed JSON")
	}
}

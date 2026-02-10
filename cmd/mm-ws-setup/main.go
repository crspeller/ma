package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	cleanup := len(os.Args) > 1 && os.Args[1] == "--cleanup"
	var err error
	if cleanup {
		err = runCleanup()
	} else {
		err = run()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

type envVars struct {
	WorkspaceName string
	WorkspacePath string
	ProjectName   string
	ProjectRoot   string
}

func readEnv() (*envVars, error) {
	vars := []struct {
		key string
		dst *string
	}{
		{"CO_WORKSPACE_NAME", nil},
		{"CO_WORKSPACE_PATH", nil},
		{"CO_PROJECT_NAME", nil},
		{"CO_PROJECT_ROOT", nil},
	}

	env := &envVars{}
	vars[0].dst = &env.WorkspaceName
	vars[1].dst = &env.WorkspacePath
	vars[2].dst = &env.ProjectName
	vars[3].dst = &env.ProjectRoot

	for _, v := range vars {
		val := os.Getenv(v.key)
		if val == "" {
			return nil, fmt.Errorf("required environment variable %s is not set", v.key)
		}
		*v.dst = val
	}
	return env, nil
}

func run() error {
	env, err := readEnv()
	if err != nil {
		return err
	}

	stateDir := filepath.Join(os.Getenv("HOME"), ".co", "projects", env.ProjectName)
	ports, err := allocatePorts(stateDir)
	if err != nil {
		return fmt.Errorf("allocate ports: %w", err)
	}

	dbName := "mm_ws_" + env.WorkspaceName
	configPath := filepath.Join(env.WorkspacePath, "mattermost", "server", "config", "config.json")
	if err := patchConfig(configPath, ports, dbName); err != nil {
		return fmt.Errorf("patch config: %w", err)
	}

	serverDir := filepath.Join(env.ProjectRoot, "mattermost", "server")
	if err := ensureDocker(serverDir); err != nil {
		return fmt.Errorf("ensure docker: %w", err)
	}

	if err := createDatabase(dbName); err != nil {
		return fmt.Errorf("create database: %w", err)
	}

	printSummary(env, ports, dbName, configPath)
	return nil
}

func runCleanup() error {
	env, err := readEnv()
	if err != nil {
		return err
	}

	dbName := "mm_ws_" + env.WorkspaceName
	if err := dropDatabase(dbName); err != nil {
		return fmt.Errorf("drop database: %w", err)
	}

	return nil
}

func printSummary(env *envVars, ports *portAllocation, dbName, configPath string) {
	fmt.Println()
	fmt.Printf("=== Workspace %s ===\n", env.WorkspaceName)
	fmt.Printf("  HTTP port:    %d\n", ports.HTTP)
	fmt.Printf("  Metrics port: %d\n", ports.Metrics)
	fmt.Printf("  Gossip port:  %d\n", ports.Gossip)
	fmt.Printf("  Database:     %s\n", dbName)
	fmt.Printf("  Config:       %s\n", configPath)
	fmt.Println()
	fmt.Printf("Start server: cd %s/mattermost/server && make run-server\n", env.WorkspacePath)
}

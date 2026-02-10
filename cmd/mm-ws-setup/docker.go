package main

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func ensureDocker(serverDir string) error {
	if pgIsReady() {
		return nil
	}

	fmt.Println("Docker containers not running, starting via make start-docker...")
	cmd := exec.Command("make", "-C", serverDir, "start-docker")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("make start-docker: %w", err)
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if pgIsReady() {
			return nil
		}
		time.Sleep(time.Second)
	}

	return fmt.Errorf("postgres not ready after 30s")
}

func pgIsReady() bool {
	cmd := exec.Command("docker", "exec", "mattermost-postgres", "pg_isready", "-U", "mmuser")
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run() == nil
}

func createDatabase(dbName string) error {
	exists, err := dbExists(dbName)
	if err != nil {
		return err
	}
	if exists {
		fmt.Printf("Database %s already exists, skipping creation\n", dbName)
		return nil
	}

	if err := tryCreateDB(dbName); err != nil {
		// Template may have active connections — terminate and create atomically
		// in a single psql session to eliminate the race window.
		fmt.Println("Template has active connections, terminating and retrying...")
		if err := terminateAndCreate(dbName); err != nil {
			return fmt.Errorf("createdb (after retry): %w", err)
		}
	}

	fmt.Printf("Created database %s (cloned from mattermost_test)\n", dbName)
	return nil
}

func tryCreateDB(dbName string) error {
	cmd := exec.Command("docker", "exec", "mattermost-postgres",
		"createdb", "-U", "mmuser", "-T", "mattermost_test", dbName)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func terminateAndCreate(dbName string) error {
	terminate := "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'mattermost_test' AND pid <> pg_backend_pid()"
	create := fmt.Sprintf(`CREATE DATABASE "%s" TEMPLATE mattermost_test`, dbName)
	cmd := exec.Command("docker", "exec", "mattermost-postgres",
		"psql", "-U", "mmuser", "-d", "postgres",
		"-c", terminate,
		"-c", create)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// protectedDBs are databases that must never be dropped.
var protectedDBs = map[string]bool{
	"postgres":        true,
	"template0":       true,
	"template1":       true,
	"mattermost_test": true,
}

func dropDatabase(dbName string) error {
	if protectedDBs[dbName] {
		return fmt.Errorf("refusing to drop protected database %q", dbName)
	}
	if !strings.HasPrefix(dbName, "mm_ws_") {
		return fmt.Errorf("refusing to drop database %q: not a workspace database", dbName)
	}

	if !pgIsReady() {
		fmt.Println("Postgres not running, skipping database cleanup")
		return nil
	}

	exists, err := dbExists(dbName)
	if err != nil {
		return err
	}
	if !exists {
		fmt.Printf("Database %s does not exist, skipping\n", dbName)
		return nil
	}

	cmd := exec.Command("docker", "exec", "mattermost-postgres",
		"dropdb", "-U", "mmuser", dbName)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("dropdb: %s: %s", err, strings.TrimSpace(string(out)))
	}

	fmt.Printf("Dropped database %s\n", dbName)
	return nil
}

func dbExists(name string) (bool, error) {
	cmd := exec.Command("docker", "exec", "mattermost-postgres",
		"psql", "-U", "mmuser", "-lqt")
	out, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("list databases: %w", err)
	}
	return parseDBList(string(out), name), nil
}

func parseDBList(output, name string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(line, "|", 2)
		if len(fields) < 1 {
			continue
		}
		if strings.TrimSpace(fields[0]) == name {
			return true
		}
	}
	return false
}

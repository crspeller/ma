package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/christopher/co/config"
	"github.com/christopher/co/coordinator"
)

// cloneFunc is the signature for git clone operations, injectable for testing.
type cloneFunc func(ctx context.Context, url, dest string) error

// gitClone clones a git repository to the given destination.
func gitClone(ctx context.Context, url, dest string) error {
	cmd := exec.CommandContext(ctx, "git", "clone", url, dest)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// ticketPrefix extracts the project prefix from a ticket ID (e.g. "MM" from "MM-1234").
// Returns empty string if the ticket ID has no valid prefix.
func ticketPrefix(ticketID string) string {
	parts := strings.SplitN(ticketID, "-", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return strings.ToUpper(parts[0])
}

// resolveRootPath determines the root directory for a project template.
// Priority: ProjectRoots map > MattermostRoot (backward compat for "mattermost") > ~/dp.DefaultDir.
func resolveRootPath(cfg *config.Config, dp *config.ProjectTemplate) (string, error) {
	if root, ok := cfg.ProjectRoots[dp.Name]; ok && root != "" {
		return root, nil
	}
	if dp.Name == "mattermost" && cfg.MattermostRoot != "" {
		return cfg.MattermostRoot, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, dp.DefaultDir), nil
}

// ensureDefaultProject checks if the ticket matches a project template (custom or built-in)
// and bootstraps it if needed (clone repos, init project, configure hooks/copy_paths).
// Returns the project name if setup succeeded (or already existed), or empty string if
// no template matches the ticket prefix.
func ensureDefaultProject(ctx context.Context, cfg *config.Config, ticketID string, coord *coordinator.Coordinator, clone cloneFunc) (string, error) {
	prefix := ticketPrefix(ticketID)
	if prefix == "" {
		return "", nil
	}

	dp := config.ProjectForPrefix(cfg, prefix)
	if dp == nil {
		return "", nil
	}

	// Determine root path
	rootPath, err := resolveRootPath(cfg, dp)
	if err != nil {
		return "", err
	}

	// If project already exists, return immediately (idempotent)
	if coord.Store.ProjectExists(dp.Name) {
		return dp.Name, nil
	}

	// Create root dir if needed
	if err := os.MkdirAll(rootPath, 0755); err != nil {
		return "", fmt.Errorf("create root directory %s: %w", rootPath, err)
	}

	// Clone repos that don't exist yet
	for _, repo := range dp.Repos {
		dest := filepath.Join(rootPath, repo.Name)
		if _, err := os.Stat(dest); err == nil {
			slog.Info("repo already exists, skipping clone", "repo", repo.Name, "path", dest)
			continue
		}
		slog.Info("cloning repo", "url", repo.CloneURL, "dest", dest)
		if err := clone(ctx, repo.CloneURL, dest); err != nil {
			return "", fmt.Errorf("clone %s: %w", repo.Name, err)
		}
	}

	// Init project (discovers repos)
	result, err := coord.InitProject(ctx, dp.Name, rootPath)
	if err != nil {
		return "", fmt.Errorf("init project %s: %w", dp.Name, err)
	}

	// Set template configuration on the project
	proj := result.Project
	proj.Description = dp.Description
	proj.CopyPaths = dp.CopyPaths
	proj.InjectFiles = dp.InjectFiles
	proj.PostCreateHooks = dp.PostCreateHooks
	proj.PostDeleteHooks = dp.PostDeleteHooks

	if err := coord.Store.SaveProject(proj); err != nil {
		return "", fmt.Errorf("save project %s: %w", dp.Name, err)
	}

	// Warn about missing hook binaries
	for _, hook := range dp.PostCreateHooks {
		binary := strings.Fields(hook)[0]
		if strings.HasPrefix(binary, "./") || filepath.IsAbs(binary) {
			continue
		}
		if _, err := exec.LookPath(binary); err != nil {
			slog.Warn("hook binary not found on PATH", "binary", binary, "type", "post_create")
		}
	}
	for _, hook := range dp.PostDeleteHooks {
		binary := strings.Fields(hook)[0]
		if strings.HasPrefix(binary, "./") || filepath.IsAbs(binary) {
			continue
		}
		if _, err := exec.LookPath(binary); err != nil {
			slog.Warn("hook binary not found on PATH", "binary", binary, "type", "post_delete")
		}
	}

	slog.Info("project initialized", "project", dp.Name, "path", rootPath)
	return dp.Name, nil
}

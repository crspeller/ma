package main

import (
	"context"
	"fmt"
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

// ensureDefaultProject checks if the ticket matches a built-in default project template
// and bootstraps it if needed (clone repos, init project, configure hooks/copy_paths).
// Returns the project name if setup succeeded (or already existed), or empty string if
// no default matches the ticket prefix.
func ensureDefaultProject(ctx context.Context, cfg *config.Config, ticketID string, coord *coordinator.Coordinator, clone cloneFunc) (string, error) {
	prefix := ticketPrefix(ticketID)
	if prefix == "" {
		return "", nil
	}

	dp := config.DefaultProjectForPrefix(prefix)
	if dp == nil {
		return "", nil
	}

	// Determine root path
	rootPath := cfg.MattermostRoot
	if rootPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		rootPath = filepath.Join(home, dp.RootDir)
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
			fmt.Fprintf(os.Stderr, "Repo %s already exists at %s, skipping clone\n", repo.Name, dest)
			continue
		}
		fmt.Fprintf(os.Stderr, "Cloning %s into %s...\n", repo.CloneURL, dest)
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

	// Warn if mm-ws-setup is not on PATH
	if _, err := exec.LookPath("mm-ws-setup"); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: mm-ws-setup not found on PATH; post-create/delete hooks will fail\n")
	}

	fmt.Fprintf(os.Stderr, "Project %q initialized at %s\n", dp.Name, rootPath)
	return dp.Name, nil
}

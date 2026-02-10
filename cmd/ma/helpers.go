package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// queryPRStatus runs `gh pr view <url> --json state` and returns the state.
// Returns empty string on failure (gh not installed, not a PR URL, etc).
func queryPRStatus(ctx context.Context, prURL string) string {
	cmd := exec.CommandContext(ctx, "gh", "pr", "view", prURL, "--json", "state", "--jq", ".state")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// gitDiffStat runs `git diff --stat` in the given directory and returns the output.
func gitDiffStat(ctx context.Context, dir string) string {
	cmd := exec.CommandContext(ctx, "git", "diff", "--stat")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// isGitDir checks if the given path contains a .git directory.
func isGitDir(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return err == nil
}

// runGitDiff runs git diff in the given directory, optionally with --stat.
func runGitDiff(ctx context.Context, dir string, statOnly bool) error {
	args := []string{"diff"}
	if statOnly {
		args = append(args, "--stat")
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
)

const (
	DefaultImage   = "ghcr.io/mattermost/ma-sandbox:latest"
	PromptFileName = ".ma-prompt.md"
)

// Container describes a Docker container for running claude inside.
type Container struct {
	Image         string            // Docker image (e.g. "ghcr.io/mattermost/ma-sandbox:latest")
	WorkspacePath string            // Absolute path to workspace dir on host
	ProjectRoot   string            // Absolute path to project root on host (for git worktree refs)
	SessionDir    string            // Host path for persistent claude session storage
	ExtraMounts   []string          // Additional bind mounts from config ("src:dst[:opts]")
	EnvVars       map[string]string // Extra environment variables to forward
}

// Ensure pulls the container image if it's not already present locally.
func (c *Container) Ensure(ctx context.Context) error {
	check := exec.CommandContext(ctx, "docker", "image", "inspect", c.Image)
	if check.Run() == nil {
		return nil
	}

	pull := exec.CommandContext(ctx, "docker", "pull", c.Image)
	pull.Stdout = os.Stderr
	pull.Stderr = os.Stderr
	if err := pull.Run(); err != nil {
		return fmt.Errorf("pull sandbox image %s: %w", c.Image, err)
	}
	return nil
}

// Command builds the docker run exec.Cmd for the given claude arguments.
// The caller is responsible for setting Stdin/Stdout/Stderr on the returned Cmd.
func (c *Container) Command(ctx context.Context, args []string, interactive bool) (*exec.Cmd, error) {
	dockerArgs, err := c.buildArgs(args, interactive)
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, "docker", dockerArgs...), nil
}

func (c *Container) buildArgs(claudeArgs []string, interactive bool) ([]string, error) {
	uid, gid, err := currentUID()
	if err != nil {
		return nil, fmt.Errorf("resolve user ID: %w", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}

	args := []string{"run", "--rm", "--network=host"}
	args = append(args, "--user", fmt.Sprintf("%d:%d", uid, gid))

	if interactive {
		args = append(args, "-it")
	}

	// -- Bind mounts --

	// Workspace at its real absolute host path (rw)
	args = append(args, "-v", c.WorkspacePath+":"+c.WorkspacePath)

	// Project root at its real absolute host path (rw — git objects live here)
	if c.ProjectRoot != "" && c.ProjectRoot != c.WorkspacePath {
		args = append(args, "-v", c.ProjectRoot+":"+c.ProjectRoot)
	}

	// Persistent claude sessions
	if c.SessionDir != "" {
		os.MkdirAll(c.SessionDir, 0755)
		args = append(args, "-v", c.SessionDir+":/home/node/.claude")
	}

	// Go caches (persistent across runs)
	goBuildCache := filepath.Join(home, ".cache", "go-build")
	goModCache := filepath.Join(home, "go", "pkg", "mod")
	os.MkdirAll(goBuildCache, 0755)
	os.MkdirAll(goModCache, 0755)
	args = append(args, "-v", goBuildCache+":"+goBuildCache)
	args = append(args, "-v", goModCache+":"+goModCache)

	// Git config (ro)
	gitconfig := filepath.Join(home, ".gitconfig")
	if _, err := os.Stat(gitconfig); err == nil {
		args = append(args, "-v", gitconfig+":/home/node/.gitconfig:ro")
	}

	// GitHub CLI auth (ro)
	ghConfigDir := filepath.Join(home, ".config", "gh")
	if _, err := os.Stat(ghConfigDir); err == nil {
		args = append(args, "-v", ghConfigDir+":/home/node/.config/gh:ro")
	}

	// SSH agent socket forwarding
	sshSock := os.Getenv("SSH_AUTH_SOCK")
	if sshSock != "" {
		args = append(args, "-v", sshSock+":/tmp/ssh-agent.sock:ro")
		args = append(args, "-e", "SSH_AUTH_SOCK=/tmp/ssh-agent.sock")
	}

	// Extra mounts from config
	for _, mount := range c.ExtraMounts {
		args = append(args, "-v", mount)
	}

	// -- Environment variables --
	args = append(args, "-e", "ANTHROPIC_API_KEY")

	// Go cache env vars so Go toolchain finds the mounted caches
	args = append(args, "-e", "GOCACHE="+goBuildCache)
	args = append(args, "-e", "GOMODCACHE="+goModCache)

	for k, v := range c.EnvVars {
		args = append(args, "-e", k+"="+v)
	}

	// Working directory inside container
	args = append(args, "-w", c.WorkspacePath)

	// Image
	args = append(args, c.Image)

	// Claude command + args
	args = append(args, claudeArgs...)

	return args, nil
}

// SessionDir returns the host path for storing claude session data for a workspace.
func SessionDir(workspaceName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "ma", "sessions", workspaceName), nil
}

func currentUID() (int, int, error) {
	u, err := user.Current()
	if err != nil {
		return 0, 0, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, fmt.Errorf("parse uid %q: %w", u.Uid, err)
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return 0, 0, fmt.Errorf("parse gid %q: %w", u.Gid, err)
	}
	return uid, gid, nil
}

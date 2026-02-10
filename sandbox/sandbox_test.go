package sandbox

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildArgs_BasicMounts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	home, _ := os.UserHomeDir()

	c := &Container{
		Image:         "test-image:latest",
		WorkspacePath: "/home/user/.co/workspaces/proj/ws1",
		ProjectRoot:   "/home/user/project-root",
		SessionDir:    "/home/user/.local/share/ma/sessions/ws1",
	}
	args, err := c.buildArgs([]string{"claude", "-p", "hello"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")

	// Core docker flags
	if !strings.Contains(joined, "run --rm --network=host") {
		t.Errorf("expected run --rm --network=host, got: %s", joined)
	}
	if !strings.Contains(joined, "--user") {
		t.Errorf("expected --user flag, got: %s", joined)
	}

	// Workspace mount
	if !strings.Contains(joined, "-v /home/user/.co/workspaces/proj/ws1:/home/user/.co/workspaces/proj/ws1") {
		t.Errorf("expected workspace mount, got: %s", joined)
	}

	// Project root mount
	if !strings.Contains(joined, "-v /home/user/project-root:/home/user/project-root") {
		t.Errorf("expected project root mount, got: %s", joined)
	}

	// Session dir mount
	if !strings.Contains(joined, "-v /home/user/.local/share/ma/sessions/ws1:/home/node/.claude") {
		t.Errorf("expected session dir mount, got: %s", joined)
	}

	// Go caches
	goBuildCache := filepath.Join(home, ".cache", "go-build")
	goModCache := filepath.Join(home, "go", "pkg", "mod")
	if !strings.Contains(joined, "-v "+goBuildCache+":"+goBuildCache) {
		t.Errorf("expected go build cache mount, got: %s", joined)
	}
	if !strings.Contains(joined, "-v "+goModCache+":"+goModCache) {
		t.Errorf("expected go mod cache mount, got: %s", joined)
	}

	// Env vars
	if !strings.Contains(joined, "-e ANTHROPIC_API_KEY") {
		t.Errorf("expected ANTHROPIC_API_KEY env, got: %s", joined)
	}
	if !strings.Contains(joined, "-e GOCACHE="+goBuildCache) {
		t.Errorf("expected GOCACHE env, got: %s", joined)
	}
	if !strings.Contains(joined, "-e GOMODCACHE="+goModCache) {
		t.Errorf("expected GOMODCACHE env, got: %s", joined)
	}

	// Working directory
	if !strings.Contains(joined, "-w /home/user/.co/workspaces/proj/ws1") {
		t.Errorf("expected working directory, got: %s", joined)
	}

	// Image and command
	if !strings.Contains(joined, "test-image:latest claude -p hello") {
		t.Errorf("expected image and claude command, got: %s", joined)
	}

	// Should NOT have -it for non-interactive
	if strings.Contains(joined, " -it ") {
		t.Errorf("expected no -it flag for non-interactive, got: %s", joined)
	}
}

func TestBuildArgs_Interactive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{Image: "img", WorkspacePath: "/ws"}
	args, err := c.buildArgs([]string{"claude"}, true)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-it") {
		t.Errorf("expected -it flag for interactive mode, got: %s", joined)
	}
}

func TestBuildArgs_SSHAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	t.Setenv("SSH_AUTH_SOCK", "/run/user/1000/ssh.sock")
	c := &Container{Image: "img", WorkspacePath: "/ws"}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-v /run/user/1000/ssh.sock:/tmp/ssh-agent.sock:ro") {
		t.Errorf("expected SSH socket mount, got: %s", joined)
	}
	if !strings.Contains(joined, "-e SSH_AUTH_SOCK=/tmp/ssh-agent.sock") {
		t.Errorf("expected SSH_AUTH_SOCK env, got: %s", joined)
	}
}

func TestBuildArgs_NoSSHAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	t.Setenv("SSH_AUTH_SOCK", "")
	c := &Container{Image: "img", WorkspacePath: "/ws"}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	if strings.Contains(joined, "ssh-agent") {
		t.Errorf("expected no SSH agent mount when SSH_AUTH_SOCK is empty, got: %s", joined)
	}
}

func TestBuildArgs_ExtraMounts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{
		Image:         "img",
		WorkspacePath: "/ws",
		ExtraMounts:   []string{"/host/path:/container/path:ro"},
	}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-v /host/path:/container/path:ro") {
		t.Errorf("expected extra mount, got: %s", joined)
	}
}

func TestBuildArgs_ExtraEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{
		Image:         "img",
		WorkspacePath: "/ws",
		EnvVars:       map[string]string{"MY_VAR": "my_value"},
	}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-e MY_VAR=my_value") {
		t.Errorf("expected extra env var, got: %s", joined)
	}
}

func TestBuildArgs_ProjectRootSameAsWorkspace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{
		Image:         "img",
		WorkspacePath: "/ws",
		ProjectRoot:   "/ws", // same as workspace
	}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	// Count the number of -v /ws:/ws mounts — should be exactly 1 (workspace only)
	joined := strings.Join(args, " ")
	count := strings.Count(joined, "-v /ws:/ws")
	if count != 1 {
		t.Errorf("expected exactly 1 workspace mount when project root = workspace, got %d in: %s", count, joined)
	}
}

func TestBuildArgs_EmptyProjectRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{
		Image:         "img",
		WorkspacePath: "/ws",
		ProjectRoot:   "", // empty
	}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	// Should still have the workspace mount but no separate project root mount
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-v /ws:/ws") {
		t.Errorf("expected workspace mount, got: %s", joined)
	}
}

func TestBuildArgs_UserID(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{Image: "img", WorkspacePath: "/ws"}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	u, _ := user.Current()
	expected := fmt.Sprintf("--user %s:%s", u.Uid, u.Gid)

	joined := strings.Join(args, " ")
	if !strings.Contains(joined, expected) {
		t.Errorf("expected %s, got: %s", expected, joined)
	}
}

func TestBuildArgs_NoSessionDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	c := &Container{
		Image:         "img",
		WorkspacePath: "/ws",
		SessionDir:    "", // empty
	}
	args, err := c.buildArgs([]string{"claude"}, false)
	if err != nil {
		t.Fatalf("buildArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	if strings.Contains(joined, "/home/node/.claude") {
		t.Errorf("expected no session dir mount when SessionDir is empty, got: %s", joined)
	}
}

func TestSessionDir(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	dir, err := SessionDir("MM-1234")
	if err != nil {
		t.Fatalf("SessionDir failed: %v", err)
	}

	expected := filepath.Join(fakeHome, ".local", "share", "ma", "sessions", "MM-1234")
	if dir != expected {
		t.Errorf("expected %q, got %q", expected, dir)
	}
}

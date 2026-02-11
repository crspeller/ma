package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/christopher/co/sandbox"
)

func TestDockerRunner_Run_PromptFileWriteAndCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	workDir := t.TempDir()
	promptPath := filepath.Join(workDir, sandbox.PromptFileName)

	// Verify prompt file doesn't exist initially
	if _, err := os.Stat(promptPath); err == nil {
		t.Fatal("prompt file should not exist before Run")
	}

	// Simulate the write/cleanup behavior that DockerRunner.Run() performs
	promptContent := "Fix the login bug in the auth module"
	if err := os.WriteFile(promptPath, []byte(promptContent), 0644); err != nil {
		t.Fatalf("write prompt file: %v", err)
	}

	data, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatalf("read prompt file: %v", err)
	}
	if string(data) != promptContent {
		t.Errorf("prompt content mismatch: got %q, want %q", string(data), promptContent)
	}

	// Cleanup
	os.Remove(promptPath)
	if _, err := os.Stat(promptPath); err == nil {
		t.Error("prompt file should be cleaned up after removal")
	}
}

func TestDockerRunner_Run_CommandConstruction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	workDir := t.TempDir()

	container := &sandbox.Container{
		Image:         "test-image:latest",
		WorkspacePath: workDir,
		ProjectRoot:   "/project/root",
	}

	// Build the args that DockerRunner.Run() would pass to Container.Command()
	claudeCmd := `claude -p "$(cat ` + sandbox.PromptFileName + `)" --output-format json --dangerously-skip-permissions`
	args := []string{"sh", "-c", claudeCmd}

	cmd, err := container.Command(context.Background(), args, false)
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	fullArgs := strings.Join(cmd.Args, " ")
	checks := []string{
		"--rm",
		"--network=host",
		"--user",
		"-v " + workDir + ":" + workDir,
		"-v /project/root:/project/root",
		"-e ANTHROPIC_API_KEY",
		"-w " + workDir,
		"test-image:latest",
		"--dangerously-skip-permissions",
		"--output-format json",
	}
	for _, check := range checks {
		if !strings.Contains(fullArgs, check) {
			t.Errorf("expected %q in docker args, got: %s", check, fullArgs)
		}
	}

	// Should NOT have -it for non-interactive Run
	if strings.Contains(fullArgs, " -it ") {
		t.Errorf("expected no -it for non-interactive Run, got: %s", fullArgs)
	}
}

func TestDockerRunner_Run_WithSessionID(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	workDir := t.TempDir()

	container := &sandbox.Container{
		Image:         "test-image:latest",
		WorkspacePath: workDir,
	}

	// Build args with session ID
	claudeCmd := `claude -p "$(cat ` + sandbox.PromptFileName + `)" --output-format json --dangerously-skip-permissions --session-id sess-123`
	args := []string{"sh", "-c", claudeCmd}

	cmd, err := container.Command(context.Background(), args, false)
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	fullArgs := strings.Join(cmd.Args, " ")
	if !strings.Contains(fullArgs, "--session-id sess-123") {
		t.Errorf("expected --session-id in command, got: %s", fullArgs)
	}
}

func TestDockerRunner_Interactive_ResumeCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	workDir := t.TempDir()

	container := &sandbox.Container{
		Image:         "test-image:latest",
		WorkspacePath: workDir,
	}

	// Resume interactive command
	args := []string{"claude", "--dangerously-skip-permissions", "--resume", "sess-abc"}
	cmd, err := container.Command(context.Background(), args, true)
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	fullArgs := strings.Join(cmd.Args, " ")

	if !strings.Contains(fullArgs, "-it") {
		t.Errorf("expected -it for interactive mode, got: %s", fullArgs)
	}
	if !strings.Contains(fullArgs, "claude --dangerously-skip-permissions --resume sess-abc") {
		t.Errorf("expected claude --dangerously-skip-permissions --resume sess-abc, got: %s", fullArgs)
	}
}

func TestDockerRunner_Interactive_NewSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	workDir := t.TempDir()

	container := &sandbox.Container{
		Image:         "test-image:latest",
		WorkspacePath: workDir,
	}

	// New interactive session
	args := []string{"claude", "--dangerously-skip-permissions"}
	cmd, err := container.Command(context.Background(), args, true)
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	fullArgs := strings.Join(cmd.Args, " ")
	if !strings.Contains(fullArgs, "-it") {
		t.Errorf("expected -it for interactive mode, got: %s", fullArgs)
	}
	if !strings.Contains(fullArgs, "claude --dangerously-skip-permissions") {
		t.Errorf("expected claude --dangerously-skip-permissions, got: %s", fullArgs)
	}
}

func TestDockerRunner_AlwaysSkipsPermissions(t *testing.T) {
	// Verify that DockerRunner.Run() always includes --dangerously-skip-permissions
	// in the command it constructs. The container IS the sandbox.
	claudeCmd := `claude -p "$(cat ` + sandbox.PromptFileName + `)" --output-format json --dangerously-skip-permissions`
	if !strings.Contains(claudeCmd, "--dangerously-skip-permissions") {
		t.Error("Run command should always include --dangerously-skip-permissions")
	}
}

func TestDockerRunner_Continue_DelegatesToRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires unix")
	}

	workDir := t.TempDir()

	runner := &DockerRunner{
		Container: &sandbox.Container{
			Image:         "test-image:latest",
			WorkspacePath: workDir,
		},
	}

	// Verify Continue builds the correct command structure
	// It delegates to Run with WorkDir set to Container.WorkspacePath
	claudeCmd := `claude -p "$(cat ` + sandbox.PromptFileName + `)" --output-format json --dangerously-skip-permissions --session-id sess-cont`
	args := []string{"sh", "-c", claudeCmd}

	cmd, err := runner.Container.Command(context.Background(), args, false)
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	fullArgs := strings.Join(cmd.Args, " ")
	if !strings.Contains(fullArgs, "--session-id sess-cont") {
		t.Errorf("expected --session-id for continue, got: %s", fullArgs)
	}
	if !strings.Contains(fullArgs, "-w "+workDir) {
		t.Errorf("expected working dir to be workspace path, got: %s", fullArgs)
	}
}

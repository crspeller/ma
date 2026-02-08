package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeMockScript creates a temporary shell script that acts as a mock claude binary.
// It returns the path to the script.
func writeMockScript(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("mock script tests require unix shell")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "mock-claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0755); err != nil {
		t.Fatalf("write mock script: %v", err)
	}
	return path
}

// writeMockArgCapture creates a mock script that writes all arguments to a file
// and outputs the given JSON response.
func writeMockArgCapture(t *testing.T, argsFile string, jsonOutput string) string {
	t.Helper()
	// Script: save all args to argsFile, then print JSON
	script := `printf '%s\n' "$@" > "` + argsFile + `"
echo '` + jsonOutput + `'`
	return writeMockScript(t, script)
}

func TestClaudeCodeRunner_Run_Success(t *testing.T) {
	script := writeMockScript(t, `echo '{"result":"implementation complete","session_id":"sess-abc123"}'`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	result, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "Fix the login bug",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if !result.Completed {
		t.Error("expected Completed to be true")
	}
	if !strings.Contains(result.Output, "implementation complete") {
		t.Errorf("expected output to contain 'implementation complete', got %q", result.Output)
	}
	if result.SessionID != "sess-abc123" {
		t.Errorf("expected session ID 'sess-abc123', got %q", result.SessionID)
	}
}

func TestClaudeCodeRunner_Run_WithSessionID(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"done","session_id":"sess-1"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir:   t.TempDir(),
		Prompt:    "Continue work",
		SessionID: "existing-session-42",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if !strings.Contains(args, "--session-id") {
		t.Errorf("expected --session-id in args, got: %s", args)
	}
	if !strings.Contains(args, "existing-session-42") {
		t.Errorf("expected session ID value in args, got: %s", args)
	}
}

func TestClaudeCodeRunner_Run_WithSkipPermissions(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"done","session_id":"s1"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath:      script,
		SkipPermissions: true,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "Do the thing",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if !strings.Contains(args, "--dangerously-skip-permissions") {
		t.Errorf("expected --dangerously-skip-permissions in args, got: %s", args)
	}
}

func TestClaudeCodeRunner_Run_WithAllowedTools(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"done","session_id":"s1"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath:   script,
		AllowedTools: []string{"Read", "Write", "Bash"},
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "Do the thing",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if !strings.Contains(args, "--allowedTools") {
		t.Errorf("expected --allowedTools in args, got: %s", args)
	}
	// Verify tool names are present (may be comma-separated or space-separated)
	if !strings.Contains(args, "Read") || !strings.Contains(args, "Write") || !strings.Contains(args, "Bash") {
		t.Errorf("expected allowed tool names in args, got: %s", args)
	}
}

func TestClaudeCodeRunner_Run_CommandFailure(t *testing.T) {
	script := writeMockScript(t, `echo "error: something went wrong" >&2; exit 1`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "This will fail",
	})
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
}

func TestClaudeCodeRunner_Run_InvalidJSON(t *testing.T) {
	script := writeMockScript(t, `echo "This is not JSON, just plain text output"`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	result, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "Do something",
	})
	if err != nil {
		t.Fatalf("Run should handle non-JSON gracefully, got error: %v", err)
	}

	// Should return raw output when JSON parsing fails
	if !strings.Contains(result.Output, "This is not JSON") {
		t.Errorf("expected raw output to be preserved, got %q", result.Output)
	}
}

func TestClaudeCodeRunner_Continue_CallsRunWithSession(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"continued","session_id":"sess-continued"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	result, err := runner.Continue(ctx, "original-session-id", "Please also fix the tests")
	if err != nil {
		t.Fatalf("Continue failed: %v", err)
	}

	if result.SessionID != "sess-continued" {
		t.Errorf("expected session ID 'sess-continued', got %q", result.SessionID)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if !strings.Contains(args, "--session-id") {
		t.Errorf("expected --session-id in args, got: %s", args)
	}
	if !strings.Contains(args, "original-session-id") {
		t.Errorf("expected original session ID in args, got: %s", args)
	}
	if !strings.Contains(args, "Please also fix the tests") {
		t.Errorf("expected prompt in args, got: %s", args)
	}
}

func TestClaudeCodeRunner_Run_SetsWorkDir(t *testing.T) {
	workDir := t.TempDir()
	// Script writes its current working directory to a file
	cwdFile := filepath.Join(t.TempDir(), "cwd.txt")
	script := writeMockScript(t, `pwd > "`+cwdFile+`"
echo '{"result":"done","session_id":"s1"}'`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: workDir,
		Prompt:  "Check workdir",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	cwdData, err := os.ReadFile(cwdFile)
	if err != nil {
		t.Fatalf("read cwd file: %v", err)
	}
	cwd := strings.TrimSpace(string(cwdData))

	if cwd != workDir {
		t.Errorf("expected working directory %q, got %q", workDir, cwd)
	}
}

func TestClaudeCodeRunner_Run_BaseArgs(t *testing.T) {
	// Verify that -p and --output-format json are always passed
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"done","session_id":"s1"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "test prompt",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if !strings.Contains(args, "-p") {
		t.Errorf("expected -p flag in args, got: %s", args)
	}
	if !strings.Contains(args, "--output-format") {
		t.Errorf("expected --output-format in args, got: %s", args)
	}
	if !strings.Contains(args, "json") {
		t.Errorf("expected 'json' output format in args, got: %s", args)
	}
	if !strings.Contains(args, "test prompt") {
		t.Errorf("expected prompt in args, got: %s", args)
	}
}

func TestClaudeCodeRunner_Run_NoSessionID(t *testing.T) {
	// When no SessionID is provided, --session-id should not appear in args
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"done","session_id":"new-sess"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "Fresh start",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if strings.Contains(args, "--session-id") {
		t.Errorf("expected no --session-id when SessionID is empty, got: %s", args)
	}
}

func TestClaudeCodeRunner_Run_ContextCancelled(t *testing.T) {
	// Script sleeps for a long time
	script := writeMockScript(t, `sleep 60; echo '{"result":"done","session_id":"s1"}'`)

	runner := &ClaudeCodeRunner{
		BinaryPath: script,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "This should be cancelled",
	})
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestClaudeCodeRunner_Run_NoSkipPermissions(t *testing.T) {
	// When SkipPermissions is false, --dangerously-skip-permissions should NOT appear
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	script := writeMockArgCapture(t, argsFile, `{"result":"done","session_id":"s1"}`)

	runner := &ClaudeCodeRunner{
		BinaryPath:      script,
		SkipPermissions: false,
	}

	ctx := context.Background()
	_, err := runner.Run(ctx, RunOptions{
		WorkDir: t.TempDir(),
		Prompt:  "Safe mode",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args file: %v", err)
	}
	args := string(argsData)

	if strings.Contains(args, "--dangerously-skip-permissions") {
		t.Errorf("expected no --dangerously-skip-permissions when disabled, got: %s", args)
	}
}

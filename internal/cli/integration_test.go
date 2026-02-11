package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
)

// runCoInProcess executes a co command in-process via cobra, capturing stdout/stderr.
// This provides real coverage of the CLI code unlike out-of-process binary execution.
func runCoInProcess(t *testing.T, dir, coHome string, args ...string) (string, string, error) {
	t.Helper()

	// Save and restore working directory
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir to %s: %v", dir, err)
	}
	defer os.Chdir(origDir)

	// Build a fresh App and command tree for each invocation
	store := storage.NewStore(coHome)
	opener := git.NewGoGitOpener()
	coord := coordinator.New(store, opener)
	app := &App{Coord: coord}
	rootCmd := NewRootCmd(app)

	// Capture stdout via pipe
	origStdout := os.Stdout
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	os.Stdout = stdoutW

	// Capture stderr via pipe
	origStderr := os.Stderr
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	os.Stderr = stderrW

	// Collect output in background to avoid pipe deadlocks
	var stdoutBuf, stderrBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		io.Copy(&stdoutBuf, stdoutR)
	}()
	go func() {
		defer wg.Done()
		io.Copy(&stderrBuf, stderrR)
	}()

	// Execute the cobra command tree
	rootCmd.SetArgs(args)
	cmdErr := rootCmd.Execute()

	// Close write ends and restore real stdout/stderr
	stdoutW.Close()
	stderrW.Close()
	os.Stdout = origStdout
	os.Stderr = origStderr

	// Wait for reader goroutines
	wg.Wait()
	stdoutR.Close()
	stderrR.Close()

	return stdoutBuf.String(), stderrBuf.String(), cmdErr
}

// runGit executes a git command in the given directory.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\nOutput: %s", args, err, output)
	}
	return string(output)
}

// setupTestEnv creates a temp project with git repos and an empty CO_HOME.
// Returns the project directory and CO_HOME path.
func setupTestEnv(t *testing.T, repoNames ...string) (projectDir, coHome string) {
	t.Helper()

	projectDir = t.TempDir()
	coHome = t.TempDir()

	for _, name := range repoNames {
		repoPath := filepath.Join(projectDir, name)
		if err := os.MkdirAll(repoPath, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", repoPath, err)
		}

		runGit(t, repoPath, "init")
		runGit(t, repoPath, "config", "user.email", "test@example.com")
		runGit(t, repoPath, "config", "user.name", "Test User")
		runGit(t, repoPath, "config", "commit.gpgsign", "false")

		// Create initial commit
		readmePath := filepath.Join(repoPath, "README.md")
		if err := os.WriteFile(readmePath, []byte("# "+name+"\n"), 0644); err != nil {
			t.Fatalf("write readme: %v", err)
		}
		runGit(t, repoPath, "add", ".")
		runGit(t, repoPath, "commit", "-m", "Initial commit")
	}

	return projectDir, coHome
}

func TestIntegration_Init(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1", "repo2")

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	if err != nil {
		t.Fatalf("co init failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Check output mentions both repos
	if !strings.Contains(stdout, "repo1") {
		t.Errorf("expected output to mention repo1, got: %s", stdout)
	}
	if !strings.Contains(stdout, "repo2") {
		t.Errorf("expected output to mention repo2, got: %s", stdout)
	}
	if !strings.Contains(stdout, "2 repositories") {
		t.Errorf("expected output to mention 2 repositories, got: %s", stdout)
	}

	// Verify project.yaml created
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	if _, err := os.Stat(projFile); os.IsNotExist(err) {
		t.Errorf("expected project file at %s", projFile)
	}
}

func TestIntegration_CreateWorkspace(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize project first
	_, _, err := runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	if err != nil {
		t.Fatalf("co init failed: %v", err)
	}

	// Create workspace
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("co feature-1 failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Check output
	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected output to mention feature-1, got: %s", stdout)
	}
	if !strings.Contains(stdout, "created") || !strings.Contains(stdout, "Created") {
		t.Errorf("expected output to indicate creation, got: %s", stdout)
	}

	// Verify worktrees created in CO_HOME/workspaces/
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	if _, err := os.Stat(workspaceDir); os.IsNotExist(err) {
		t.Errorf("expected workspace directory at %s", workspaceDir)
	}

	// Verify both repo worktrees exist
	repo1Wt := filepath.Join(workspaceDir, "repo1")
	repo2Wt := filepath.Join(workspaceDir, "repo2")
	if _, err := os.Stat(repo1Wt); os.IsNotExist(err) {
		t.Errorf("expected worktree at %s", repo1Wt)
	}
	if _, err := os.Stat(repo2Wt); os.IsNotExist(err) {
		t.Errorf("expected worktree at %s", repo2Wt)
	}

	// Verify branches created in git repos
	repo1Path := filepath.Join(projectDir, "repo1")
	branches := runGit(t, repo1Path, "branch")
	if !strings.Contains(branches, "co/feature-1") {
		t.Errorf("expected branch co/feature-1 in repo1, got: %s", branches)
	}
}

func TestIntegration_CreateOrSwitch(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// First call creates
	stdout, _, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if !strings.Contains(stdout, "created") && !strings.Contains(stdout, "Created") {
		t.Errorf("expected creation output, got: %s", stdout)
	}

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	expectedMarker := "__CO_CD__:" + workspaceDir

	// Second call switches (no "Created" output, just auto-cd marker)
	stdout, _, err = runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("switch failed: %v", err)
	}
	if strings.Contains(stdout, "Created") {
		t.Errorf("expected switch (no creation output), got: %s", stdout)
	}
	if !strings.Contains(stdout, expectedMarker) {
		t.Errorf("expected auto-cd marker %q, got: %s", expectedMarker, stdout)
	}
}

func TestIntegration_BareCommand(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// Bare 'co' should list workspaces
	stdout, _, err := runCoInProcess(t, projectDir, coHome)
	if err != nil {
		t.Fatalf("bare co failed: %v", err)
	}
	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected workspace listing to include feature-1, got: %s", stdout)
	}
}

func TestIntegration_Ls(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// List workspaces
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "ls")
	if err != nil {
		t.Fatalf("co ls failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected output to list feature-1, got: %s", stdout)
	}
}

func TestIntegration_Rm(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// Verify workspace exists before deletion
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	if _, err := os.Stat(workspaceDir); os.IsNotExist(err) {
		t.Fatalf("workspace directory should exist before deletion")
	}

	// Delete workspace
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "rm", "feature-1")
	if err != nil {
		t.Fatalf("co rm failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted") {
		t.Errorf("expected output to confirm deletion, got: %s", stdout)
	}

	// Verify worktree directory removed
	if _, err := os.Stat(workspaceDir); !os.IsNotExist(err) {
		t.Errorf("expected workspace directory to be removed")
	}

	// Verify branch deleted
	repo1Path := filepath.Join(projectDir, "repo1")
	branches := runGit(t, repo1Path, "branch")
	if strings.Contains(branches, "co/feature-1") {
		t.Errorf("expected branch co/feature-1 to be deleted, got: %s", branches)
	}
}

func TestIntegration_Status(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize project
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Get status
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Check project info displayed
	if !strings.Contains(stdout, "test-proj") {
		t.Errorf("expected status to show project name, got: %s", stdout)
	}
	if !strings.Contains(stdout, "repo1") {
		t.Errorf("expected status to show repo1, got: %s", stdout)
	}
	if !strings.Contains(stdout, "repo2") {
		t.Errorf("expected status to show repo2, got: %s", stdout)
	}
}

func TestIntegration_WorkspaceFromParent(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create parent workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "parent")

	// Create child workspace from parent
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "child", "--from", "parent")
	if err != nil {
		t.Fatalf("co child --from parent failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify child workspace created
	if !strings.Contains(stdout, "child") {
		t.Errorf("expected output to mention child workspace, got: %s", stdout)
	}

	// Verify branch naming (co/parent--child)
	repo1Path := filepath.Join(projectDir, "repo1")
	branches := runGit(t, repo1Path, "branch")
	if !strings.Contains(branches, "co/parent--child") {
		t.Errorf("expected branch co/parent--child, got: %s", branches)
	}

	// Verify workspace list shows parent relationship
	stdout, _, _ = runCoInProcess(t, projectDir, coHome, "ls")
	if !strings.Contains(stdout, "from parent") {
		t.Errorf("expected workspace list to show parent relationship, got: %s", stdout)
	}
}

func TestIntegration_CreateWithBase(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Create a develop branch in repo1
	repo1Path := filepath.Join(projectDir, "repo1")
	runGit(t, repo1Path, "branch", "develop")

	// Initialize project
	_, _, err := runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	if err != nil {
		t.Fatalf("co init failed: %v", err)
	}

	// Create workspace with --base develop
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feat", "--base", "develop")
	if err != nil {
		t.Fatalf("co feat --base develop failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify workspace was created
	if !strings.Contains(stdout, "feat") {
		t.Errorf("expected output to mention feat, got: %s", stdout)
	}
	if !strings.Contains(stdout, "created") || !strings.Contains(stdout, "Created") {
		t.Errorf("expected output to indicate creation, got: %s", stdout)
	}
}

func TestIntegration_PartialFailure(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize project
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Make repo2 inaccessible by removing .git directory
	repo2GitDir := filepath.Join(projectDir, "repo2", ".git")
	if err := os.RemoveAll(repo2GitDir); err != nil {
		t.Fatalf("failed to remove .git: %v", err)
	}

	// Create workspace - should partially succeed
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")

	// The command might succeed (partial success) or fail entirely
	// depending on how the coordinator handles errors
	output := stdout + stderr

	// repo1 should still succeed
	repo1Wt := filepath.Join(coHome, "workspaces", "test-proj", "feature-1", "repo1")
	if _, statErr := os.Stat(repo1Wt); os.IsNotExist(statErr) {
		// If repo1 worktree doesn't exist, check if we got an error
		if err == nil {
			t.Errorf("expected either worktree or error, got neither")
		}
	}

	// Check for warning about partial failure or error message
	if err != nil {
		// Command failed - acceptable for partial failure scenario
		t.Logf("Command failed as expected with partial failure: %v\nOutput: %s", err, output)
	} else if strings.Contains(output, "Warning") || strings.Contains(output, "failed") {
		// Partial success with warning - also acceptable
		t.Logf("Got expected warning about partial failure: %s", output)
	}
}

func TestIntegration_AutoCD(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("co feature-1 failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	expectedMarker := "__CO_CD__:" + workspaceDir
	if !strings.Contains(stdout, expectedMarker) {
		t.Errorf("expected auto-cd marker %q in output, got: %s", expectedMarker, stdout)
	}
}

func TestIntegration_StatusFromWorkspaceDir(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	// Run status from workspace directory (should show workspace status automatically)
	stdout, stderr, err := runCoInProcess(t, workspaceDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should show workspace status, not project status
	if !strings.Contains(stdout, "Workspace: feature-1") {
		t.Errorf("expected workspace status output, got: %s", stdout)
	}
}

func TestIntegration_RmFromWorkspaceDir(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	// Run delete from workspace directory without specifying name
	stdout, stderr, err := runCoInProcess(t, workspaceDir, coHome, "rm")
	if err != nil {
		t.Fatalf("co rm failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted workspace 'feature-1'") {
		t.Errorf("expected deletion confirmation, got: %s", stdout)
	}

	// Verify workspace directory removed
	if _, err := os.Stat(workspaceDir); !os.IsNotExist(err) {
		t.Error("expected workspace directory to be removed")
	}
}

func TestIntegration_RmDirtyWorkspace(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	worktreeDir := filepath.Join(workspaceDir, "repo1")

	// Make the worktree dirty by creating an untracked file
	dirtyFile := filepath.Join(worktreeDir, "dirty.txt")
	if err := os.WriteFile(dirtyFile, []byte("dirty"), 0644); err != nil {
		t.Fatalf("failed to create dirty file: %v", err)
	}

	// Try to delete without force - should fail
	_, stderr, err := runCoInProcess(t, projectDir, coHome, "rm", "feature-1")
	if err == nil {
		t.Fatal("expected delete to fail for dirty workspace")
	}
	errOutput := stderr + err.Error()
	if !strings.Contains(errOutput, "uncommitted changes") && !strings.Contains(errOutput, "dirty") {
		t.Errorf("expected error about uncommitted changes, got stderr: %s, err: %v", stderr, err)
	}

	// Workspace should still exist
	if _, statErr := os.Stat(workspaceDir); os.IsNotExist(statErr) {
		t.Error("workspace directory should still exist")
	}

	// Delete with force - should succeed
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "rm", "feature-1", "--force")
	if err != nil {
		t.Fatalf("co rm --force failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify workspace directory removed
	if _, statErr := os.Stat(workspaceDir); !os.IsNotExist(statErr) {
		t.Error("expected workspace directory to be removed")
	}
}

func TestIntegration_RootCommand(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	t.Run("FromProjectDir", func(t *testing.T) {
		stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "root")
		if err != nil {
			t.Fatalf("co root failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		expected := "__CO_CD__:" + projectDir
		if strings.TrimSpace(stdout) != expected {
			t.Errorf("expected %q, got %q", expected, strings.TrimSpace(stdout))
		}
	})

	t.Run("FromWorkspaceDir", func(t *testing.T) {
		_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")
		workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

		stdout, stderr, err := runCoInProcess(t, workspaceDir, coHome, "root")
		if err != nil {
			t.Fatalf("co root failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		expected := "__CO_CD__:" + projectDir
		if strings.TrimSpace(stdout) != expected {
			t.Errorf("expected %q, got %q", expected, strings.TrimSpace(stdout))
		}
	})
}

func TestIntegration_Completion(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Test that completion command works
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "completion", "bash")
	if err != nil {
		t.Fatalf("co completion bash failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should output bash completion script
	if !strings.Contains(stdout, "bash") && !strings.Contains(stdout, "complete") {
		t.Errorf("expected bash completion script, got: %s", stdout[:min(len(stdout), 200)])
	}
}

func TestIntegration_InstallCommand(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Create a fake home directory
	fakeHome := t.TempDir()

	t.Run("BashInstall", func(t *testing.T) {
		home := filepath.Join(fakeHome, "bash-test")
		os.MkdirAll(home, 0755)
		t.Setenv("HOME", home)
		t.Setenv("SHELL", "/bin/bash")

		stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "install")
		if err != nil {
			t.Fatalf("co install failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}

		// Verify init file created
		initFile := filepath.Join(home, ".co", "co.bash")
		if _, err := os.Stat(initFile); os.IsNotExist(err) {
			t.Errorf("expected init file at %s", initFile)
		}

		// Verify rc file updated
		rcFile := filepath.Join(home, ".bashrc")
		rcContent, err := os.ReadFile(rcFile)
		if err != nil {
			t.Fatalf("read rc file: %v", err)
		}
		if !strings.Contains(string(rcContent), "source "+initFile) {
			t.Errorf("expected source line in .bashrc, got: %s", string(rcContent))
		}
	})

	t.Run("Idempotent", func(t *testing.T) {
		home := filepath.Join(fakeHome, "idem-test")
		os.MkdirAll(home, 0755)
		t.Setenv("HOME", home)
		t.Setenv("SHELL", "/bin/bash")

		// Run install twice
		for i := 0; i < 2; i++ {
			_, _, err := runCoInProcess(t, projectDir, coHome, "install")
			if err != nil {
				t.Fatalf("co install run %d failed: %v", i+1, err)
			}
		}

		// Verify source line appears only once
		rcFile := filepath.Join(home, ".bashrc")
		rcContent, err := os.ReadFile(rcFile)
		if err != nil {
			t.Fatalf("read rc file: %v", err)
		}
		initFile := filepath.Join(home, ".co", "co.bash")
		count := strings.Count(string(rcContent), "source "+initFile)
		if count != 1 {
			t.Errorf("expected source line to appear once, appeared %d times", count)
		}
	})
}

func TestIntegration_PostCreateHooks(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Manually edit project.yaml to add hooks
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\npost_create_hooks:\n  - echo hookran\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "hookran") {
		t.Errorf("expected hook output 'hookran' in stdout, got: %s", stdout)
	}
}

func TestIntegration_PostCreateHooks_Failure(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add a failing hook
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\npost_create_hooks:\n  - exit 1\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	// Workspace creation should still succeed
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("create should succeed even with failing hook: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should show hook failure warning
	if !strings.Contains(stderr, "Hook failed") {
		t.Errorf("expected hook failure warning in stderr, got: %s", stderr)
	}
}

func TestIntegration_Copy(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add copy_path to project config
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\ncopy_path: shared/config.txt\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	// Create the source file in repo1
	srcFile := filepath.Join(projectDir, "repo1", "shared", "config.txt")
	if err := os.MkdirAll(filepath.Dir(srcFile), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(srcFile, []byte("test-config"), 0644); err != nil {
		t.Fatalf("write source file: %v", err)
	}

	// Create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// Run copy
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "copy", "feature-1")
	if err != nil {
		t.Fatalf("co copy failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "Copied to 1 repositories") {
		t.Errorf("expected 'Copied to 1 repositories', got: %s", stdout)
	}

	// Verify destination file exists
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	dstFile := filepath.Join(workspaceDir, "repo1", "shared", "config.txt")
	if _, err := os.Stat(dstFile); os.IsNotExist(err) {
		t.Errorf("expected destination file at %s", dstFile)
	}
}

func TestIntegration_CopyNoCopyPath(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	_, stderr, err := runCoInProcess(t, projectDir, coHome, "copy", "feature-1")
	if err == nil {
		t.Fatal("expected error for missing copy_path")
	}
	errOutput := stderr + err.Error()
	if !strings.Contains(errOutput, "no copy_path") {
		t.Errorf("expected 'no copy_path' in output, got stderr: %s, err: %v", stderr, err)
	}
}

func TestIntegration_CopyFromWorkspaceDir(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add copy_path
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\ncopy_path: shared/config.txt\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	// Create source file and workspace
	srcFile := filepath.Join(projectDir, "repo1", "shared", "config.txt")
	if err := os.MkdirAll(filepath.Dir(srcFile), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(srcFile, []byte("test-config"), 0644); err != nil {
		t.Fatalf("write source file: %v", err)
	}
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	// Run copy from workspace directory (auto-detect workspace name)
	stdout, stderr, err := runCoInProcess(t, workspaceDir, coHome, "copy")
	if err != nil {
		t.Fatalf("co copy failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "Copied to 1 repositories") {
		t.Errorf("expected 'Copied to 1 repositories', got: %s", stdout)
	}
}

func TestIntegration_StatusWithDescription(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add description and copy_path to project config
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\ndescription: My test project\ncopy_path: shared/config.txt\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "Description: My test project") {
		t.Errorf("expected description in output, got: %s", stdout)
	}
	if !strings.Contains(stdout, "Copy paths: shared/config.txt") {
		t.Errorf("expected copy paths in output, got: %s", stdout)
	}
}

func TestIntegration_StatusNoWorkspaces(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "(none)") {
		t.Errorf("expected '(none)' for empty workspaces, got: %s", stdout)
	}
}

func TestIntegration_LsEmpty(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "ls")
	if err != nil {
		t.Fatalf("co ls failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "No workspaces in project") {
		t.Errorf("expected 'No workspaces in project', got: %s", stdout)
	}
}

func TestIntegration_ProjectFlag(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// Run from a completely different directory using -p flag
	otherDir := t.TempDir()
	stdout, stderr, err := runCoInProcess(t, otherDir, coHome, "-p", "test-proj", "ls")
	if err != nil {
		t.Fatalf("co -p test-proj ls failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected feature-1 in listing, got: %s", stdout)
	}
}

func TestIntegration_CopyPaths(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add copy_paths to project config
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\ncopy_paths:\n  - shared/config.txt\n  - server/override.mk\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	// Create source files in repo1
	srcFile1 := filepath.Join(projectDir, "repo1", "shared", "config.txt")
	srcFile2 := filepath.Join(projectDir, "repo1", "server", "override.mk")
	os.MkdirAll(filepath.Dir(srcFile1), 0755)
	os.MkdirAll(filepath.Dir(srcFile2), 0755)
	os.WriteFile(srcFile1, []byte("config-data"), 0644)
	os.WriteFile(srcFile2, []byte("OVERRIDE=1"), 0644)

	// Create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// Run copy
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "copy", "feature-1")
	if err != nil {
		t.Fatalf("co copy failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "Copied to 1 repositories") {
		t.Errorf("expected 'Copied to 1 repositories', got: %s", stdout)
	}

	// Verify both files copied
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	dstFile1 := filepath.Join(workspaceDir, "repo1", "shared", "config.txt")
	dstFile2 := filepath.Join(workspaceDir, "repo1", "server", "override.mk")
	if _, err := os.Stat(dstFile1); os.IsNotExist(err) {
		t.Errorf("expected destination file at %s", dstFile1)
	}
	if _, err := os.Stat(dstFile2); os.IsNotExist(err) {
		t.Errorf("expected destination file at %s", dstFile2)
	}
}

func TestIntegration_PostCreateHooksEnvVars(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add hooks that print env vars
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\npost_create_hooks:\n  - echo name=$CO_WORKSPACE_NAME path=$CO_WORKSPACE_PATH proj=$CO_PROJECT_NAME root=$CO_PROJECT_ROOT\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "name=feature-1") {
		t.Errorf("expected CO_WORKSPACE_NAME in output, got: %s", stdout)
	}
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	if !strings.Contains(stdout, "path="+workspaceDir) {
		t.Errorf("expected CO_WORKSPACE_PATH in output, got: %s", stdout)
	}
	if !strings.Contains(stdout, "proj=test-proj") {
		t.Errorf("expected CO_PROJECT_NAME in output, got: %s", stdout)
	}
	if !strings.Contains(stdout, "root="+projectDir) {
		t.Errorf("expected CO_PROJECT_ROOT in output, got: %s", stdout)
	}
}

func TestIntegration_AutoCopyDuringCreate(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Add copy_path and create source file
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\ncopy_path: shared/config.txt\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	srcFile := filepath.Join(projectDir, "repo1", "shared", "config.txt")
	os.MkdirAll(filepath.Dir(srcFile), 0755)
	os.WriteFile(srcFile, []byte("auto-copied"), 0644)

	// Create workspace — files should be auto-copied
	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify file was auto-copied
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	dstFile := filepath.Join(workspaceDir, "repo1", "shared", "config.txt")
	data, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatalf("expected auto-copied file at %s: %v", dstFile, err)
	}
	if string(data) != "auto-copied" {
		t.Errorf("expected 'auto-copied', got: %s", string(data))
	}

	// Verify copy results shown in output
	if !strings.Contains(stdout, "Copied files to 1 repositories") {
		t.Errorf("expected copy results in output, got: %s", stdout)
	}
}

func TestIntegration_HookScriptAutoCopy(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")

	// Create a hook script in the project root
	scriptPath := filepath.Join(projectDir, "workspace-setup.sh")
	os.WriteFile(scriptPath, []byte("#!/bin/sh\necho hook-from-script\n"), 0755)

	// Add hook referencing the script by name
	projFile := filepath.Join(coHome, "projects", "test-proj", "project.yaml")
	content, err := os.ReadFile(projFile)
	if err != nil {
		t.Fatalf("read project file: %v", err)
	}
	content = append(content, []byte("\npost_create_hooks:\n  - workspace-setup.sh\n")...)
	if err := os.WriteFile(projFile, content, 0644); err != nil {
		t.Fatalf("write project file: %v", err)
	}

	stdout, stderr, err := runCoInProcess(t, projectDir, coHome, "feature-1")
	if err != nil {
		t.Fatalf("create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "hook-from-script") {
		t.Errorf("expected hook output 'hook-from-script' in stdout, got: %s\nstderr: %s", stdout, stderr)
	}

	// Verify script was copied to workspace
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	dstScript := filepath.Join(workspaceDir, "workspace-setup.sh")
	if _, err := os.Stat(dstScript); os.IsNotExist(err) {
		t.Errorf("expected hook script copied to workspace at %s", dstScript)
	}
}

func TestIntegration_LsOutsideProject(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCoInProcess(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCoInProcess(t, projectDir, coHome, "feature-1")

	// Run ls from a directory that is NOT a project
	otherDir := t.TempDir()
	stdout, stderr, err := runCoInProcess(t, otherDir, coHome, "ls")
	if err != nil {
		t.Fatalf("co ls from outside project failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should list all projects and their workspaces
	if !strings.Contains(stdout, "test-proj") {
		t.Errorf("expected project name in output, got: %s", stdout)
	}
	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected workspace in output, got: %s", stdout)
	}
}

func TestIntegration_LsOutsideProjectNoProjects(t *testing.T) {
	otherDir := t.TempDir()
	coHome := t.TempDir()

	stdout, stderr, err := runCoInProcess(t, otherDir, coHome, "ls")
	if err != nil {
		t.Fatalf("co ls with no projects failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "No projects found") {
		t.Errorf("expected 'No projects found', got: %s", stdout)
	}
}

// TestIntegration_BinarySmoke builds and runs the compiled binary to verify
// end-to-end execution. All other tests run in-process for real coverage.
func TestIntegration_BinarySmoke(t *testing.T) {
	// Build binary
	binDir := t.TempDir()
	binary := filepath.Join(binDir, "co")
	buildCmd := exec.Command("go", "build", "-o", binary, "../../cmd/co")
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build co: %v\nOutput: %s", err, output)
	}

	projectDir, coHome := setupTestEnv(t, "repo1", "repo2")

	runBinary := func(dir string, args ...string) (string, string, error) {
		cmd := exec.Command(binary, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CO_HOME="+coHome)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	// Init
	stdout, stderr, err := runBinary(projectDir, "init", "test-proj")
	if err != nil {
		t.Fatalf("init failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "2 repositories") {
		t.Errorf("expected 2 repositories in output, got: %s", stdout)
	}

	// Create workspace
	stdout, stderr, err = runBinary(projectDir, "feature-1")
	if err != nil {
		t.Fatalf("create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// List
	stdout, _, err = runBinary(projectDir, "ls")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected feature-1 in list, got: %s", stdout)
	}

	// Switch (re-run same name)
	stdout, _, err = runBinary(projectDir, "feature-1")
	if err != nil {
		t.Fatalf("switch failed: %v", err)
	}
	if strings.Contains(stdout, "Created") {
		t.Errorf("expected switch not create, got: %s", stdout)
	}

	// Delete
	stdout, _, err = runBinary(projectDir, "rm", "feature-1")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if !strings.Contains(stdout, "Deleted") {
		t.Errorf("expected deletion confirmation, got: %s", stdout)
	}
}

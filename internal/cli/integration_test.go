package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var coBinary string

func TestMain(m *testing.M) {
	// Build binary to temp location
	tmpDir, err := os.MkdirTemp("", "co-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create temp dir: %v\n", err)
		os.Exit(1)
	}
	coBinary = filepath.Join(tmpDir, "co")

	cmd := exec.Command("go", "build", "-o", coBinary, "../../cmd/co")
	if output, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to build co: %v\nOutput: %s\n", err, output)
		os.RemoveAll(tmpDir)
		os.Exit(1)
	}

	code := m.Run()
	os.RemoveAll(tmpDir)
	os.Exit(code)
}

// runCo executes the co CLI binary with the given arguments.
// Returns stdout, stderr, and any error.
func runCo(t *testing.T, dir, coHome string, args ...string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(coBinary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CO_HOME="+coHome)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	return stdout.String(), stderr.String(), err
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

// setupTestEnv creates a temp workspace with git repos and an empty CO_HOME.
// Returns the workspace directory and CO_HOME path.
func setupTestEnv(t *testing.T, repoNames ...string) (workspaceDir, coHome string) {
	t.Helper()

	workspaceDir = t.TempDir()
	coHome = t.TempDir()

	for _, name := range repoNames {
		repoPath := filepath.Join(workspaceDir, name)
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

	return workspaceDir, coHome
}

func TestIntegration_Init(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1", "repo2")

	stdout, stderr, err := runCo(t, workspaceDir, coHome, "init", "test-ws")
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

	// Verify workspace.yaml created
	wsFile := filepath.Join(coHome, "workspaces", "test-ws", "workspace.yaml")
	if _, err := os.Stat(wsFile); os.IsNotExist(err) {
		t.Errorf("expected workspace file at %s", wsFile)
	}
}

func TestIntegration_ProjectCreate(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize workspace first
	_, _, err := runCo(t, workspaceDir, coHome, "init", "test-ws")
	if err != nil {
		t.Fatalf("co init failed: %v", err)
	}

	// Create project
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "create", "feature-1")
	if err != nil {
		t.Fatalf("co project create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Check output
	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected output to mention feature-1, got: %s", stdout)
	}
	if !strings.Contains(stdout, "created") || !strings.Contains(stdout, "Created") {
		t.Errorf("expected output to indicate creation, got: %s", stdout)
	}

	// Verify worktrees created in CO_HOME/projects/
	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")
	if _, err := os.Stat(projectDir); os.IsNotExist(err) {
		t.Errorf("expected project directory at %s", projectDir)
	}

	// Verify both repo worktrees exist
	repo1Wt := filepath.Join(projectDir, "repo1")
	repo2Wt := filepath.Join(projectDir, "repo2")
	if _, err := os.Stat(repo1Wt); os.IsNotExist(err) {
		t.Errorf("expected worktree at %s", repo1Wt)
	}
	if _, err := os.Stat(repo2Wt); os.IsNotExist(err) {
		t.Errorf("expected worktree at %s", repo2Wt)
	}

	// Verify branches created in git repos
	repo1Path := filepath.Join(workspaceDir, "repo1")
	branches := runGit(t, repo1Path, "branch")
	if !strings.Contains(branches, "co/feature-1") {
		t.Errorf("expected branch co/feature-1 in repo1, got: %s", branches)
	}
}

func TestIntegration_ProjectList(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	// List projects
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "list")
	if err != nil {
		t.Fatalf("co project list failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected output to list feature-1, got: %s", stdout)
	}
}

func TestIntegration_ProjectDelete(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	// Verify project exists before deletion
	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")
	if _, err := os.Stat(projectDir); os.IsNotExist(err) {
		t.Fatalf("project directory should exist before deletion")
	}

	// Delete project
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "delete", "feature-1")
	if err != nil {
		t.Fatalf("co project delete failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted") {
		t.Errorf("expected output to confirm deletion, got: %s", stdout)
	}

	// Verify worktree directory removed
	if _, err := os.Stat(projectDir); !os.IsNotExist(err) {
		t.Errorf("expected project directory to be removed")
	}

	// Verify branch deleted
	repo1Path := filepath.Join(workspaceDir, "repo1")
	branches := runGit(t, repo1Path, "branch")
	if strings.Contains(branches, "co/feature-1") {
		t.Errorf("expected branch co/feature-1 to be deleted, got: %s", branches)
	}
}

func TestIntegration_Status(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize workspace
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")

	// Get status
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Check workspace info displayed
	if !strings.Contains(stdout, "test-ws") {
		t.Errorf("expected status to show workspace name, got: %s", stdout)
	}
	if !strings.Contains(stdout, "repo1") {
		t.Errorf("expected status to show repo1, got: %s", stdout)
	}
	if !strings.Contains(stdout, "repo2") {
		t.Errorf("expected status to show repo2, got: %s", stdout)
	}
}

func TestIntegration_ProjectFromParent(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create parent project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "parent")

	// Create child project from parent
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "create", "child", "--from", "parent")
	if err != nil {
		t.Fatalf("co project create --from failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify child project created
	if !strings.Contains(stdout, "child") {
		t.Errorf("expected output to mention child project, got: %s", stdout)
	}

	// Verify branch naming (co/parent--child)
	repo1Path := filepath.Join(workspaceDir, "repo1")
	branches := runGit(t, repo1Path, "branch")
	if !strings.Contains(branches, "co/parent--child") {
		t.Errorf("expected branch co/parent--child, got: %s", branches)
	}

	// Verify project list shows parent relationship
	stdout, _, _ = runCo(t, workspaceDir, coHome, "project", "list")
	if !strings.Contains(stdout, "from parent") {
		t.Errorf("expected project list to show parent relationship, got: %s", stdout)
	}
}

func TestIntegration_PartialFailure(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize workspace
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")

	// Make repo2 inaccessible by removing .git directory
	repo2GitDir := filepath.Join(workspaceDir, "repo2", ".git")
	if err := os.RemoveAll(repo2GitDir); err != nil {
		t.Fatalf("failed to remove .git: %v", err)
	}

	// Create project - should partially succeed
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	// The command might succeed (partial success) or fail entirely
	// depending on how the coordinator handles errors
	output := stdout + stderr

	// repo1 should still succeed
	repo1Wt := filepath.Join(coHome, "projects", "test-ws", "feature-1", "repo1")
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

func TestIntegration_CdCommand(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")

	t.Run("WithProjectName", func(t *testing.T) {
		stdout, stderr, err := runCo(t, workspaceDir, coHome, "cd", "feature-1")
		if err != nil {
			t.Fatalf("co cd failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		if strings.TrimSpace(stdout) != projectDir {
			t.Errorf("expected path %s, got %s", projectDir, strings.TrimSpace(stdout))
		}
	})

	t.Run("FromProjectDir", func(t *testing.T) {
		// Run from inside project directory
		stdout, stderr, err := runCo(t, projectDir, coHome, "cd")
		if err != nil {
			t.Fatalf("co cd failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		if strings.TrimSpace(stdout) != projectDir {
			t.Errorf("expected path %s, got %s", projectDir, strings.TrimSpace(stdout))
		}
	})
}

func TestIntegration_StatusFromProjectDir(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")

	// Run status from project directory (should show project status automatically)
	stdout, stderr, err := runCo(t, projectDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should show project status, not workspace status
	if !strings.Contains(stdout, "Project: feature-1") {
		t.Errorf("expected project status output, got: %s", stdout)
	}
}

func TestIntegration_DeleteFromProjectDir(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")

	// Run delete from project directory without specifying name
	stdout, stderr, err := runCo(t, projectDir, coHome, "project", "delete")
	if err != nil {
		t.Fatalf("co project delete failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted project 'feature-1'") {
		t.Errorf("expected deletion confirmation, got: %s", stdout)
	}

	// Verify project directory removed
	if _, err := os.Stat(projectDir); !os.IsNotExist(err) {
		t.Error("expected project directory to be removed")
	}
}

func TestIntegration_DeleteDirtyProject(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")
	worktreeDir := filepath.Join(projectDir, "repo1")

	// Make the worktree dirty by creating an untracked file
	dirtyFile := filepath.Join(worktreeDir, "dirty.txt")
	if err := os.WriteFile(dirtyFile, []byte("dirty"), 0644); err != nil {
		t.Fatalf("failed to create dirty file: %v", err)
	}

	// Try to delete without force - should fail
	_, stderr, err := runCo(t, workspaceDir, coHome, "project", "delete", "feature-1")
	if err == nil {
		t.Fatal("expected delete to fail for dirty project")
	}
	if !strings.Contains(stderr, "uncommitted changes") && !strings.Contains(stderr, "dirty") {
		t.Errorf("expected error about uncommitted changes, got: %s", stderr)
	}

	// Project should still exist
	if _, statErr := os.Stat(projectDir); os.IsNotExist(statErr) {
		t.Error("project directory should still exist")
	}

	// Delete with force - should succeed
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "delete", "feature-1", "--force")
	if err != nil {
		t.Fatalf("co project delete --force failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify project directory removed
	if _, statErr := os.Stat(projectDir); !os.IsNotExist(statErr) {
		t.Error("expected project directory to be removed")
	}
}

func TestIntegration_ProjectRemoveAlias(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Initialize workspace and create project
	_, _, _ = runCo(t, workspaceDir, coHome, "init", "test-ws")
	_, _, _ = runCo(t, workspaceDir, coHome, "project", "create", "feature-1")

	projectDir := filepath.Join(coHome, "projects", "test-ws", "feature-1")

	// Use 'remove' alias instead of 'delete'
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "project", "remove", "feature-1")
	if err != nil {
		t.Fatalf("co project remove failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted") {
		t.Errorf("expected deletion confirmation, got: %s", stdout)
	}

	// Verify project directory removed
	if _, err := os.Stat(projectDir); !os.IsNotExist(err) {
		t.Error("expected project directory to be removed")
	}
}

func TestIntegration_Completion(t *testing.T) {
	workspaceDir, coHome := setupTestEnv(t, "repo1")

	// Test that completion command works
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "completion", "bash")
	if err != nil {
		t.Fatalf("co completion bash failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should output bash completion script
	if !strings.Contains(stdout, "bash") && !strings.Contains(stdout, "complete") {
		t.Errorf("expected bash completion script, got: %s", stdout[:min(len(stdout), 200)])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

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

	stdout, stderr, err := runCo(t, projectDir, coHome, "init", "test-proj")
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

func TestIntegration_WorkspaceCreate(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1", "repo2")

	// Initialize project first
	_, _, err := runCo(t, projectDir, coHome, "init", "test-proj")
	if err != nil {
		t.Fatalf("co init failed: %v", err)
	}

	// Create workspace
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "feature-1")
	if err != nil {
		t.Fatalf("co workspace create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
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

func TestIntegration_WorkspaceList(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	// List workspaces
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "list")
	if err != nil {
		t.Fatalf("co workspace list failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "feature-1") {
		t.Errorf("expected output to list feature-1, got: %s", stdout)
	}
}

func TestIntegration_WorkspaceDelete(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	// Verify workspace exists before deletion
	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	if _, err := os.Stat(workspaceDir); os.IsNotExist(err) {
		t.Fatalf("workspace directory should exist before deletion")
	}

	// Delete workspace
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "delete", "feature-1")
	if err != nil {
		t.Fatalf("co workspace delete failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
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
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")

	// Get status
	stdout, stderr, err := runCo(t, projectDir, coHome, "status")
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
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "parent")

	// Create child workspace from parent
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "child", "--from", "parent")
	if err != nil {
		t.Fatalf("co workspace create --from failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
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
	stdout, _, _ = runCo(t, projectDir, coHome, "workspace", "list")
	if !strings.Contains(stdout, "from parent") {
		t.Errorf("expected workspace list to show parent relationship, got: %s", stdout)
	}
}

func TestIntegration_WorkspaceCreateWithBase(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Create a develop branch in repo1
	repo1Path := filepath.Join(projectDir, "repo1")
	runGit(t, repo1Path, "branch", "develop")

	// Initialize project
	_, _, err := runCo(t, projectDir, coHome, "init", "test-proj")
	if err != nil {
		t.Fatalf("co init failed: %v", err)
	}

	// Create workspace with --base develop
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "feat", "--base", "develop")
	if err != nil {
		t.Fatalf("co workspace create --base failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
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
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")

	// Make repo2 inaccessible by removing .git directory
	repo2GitDir := filepath.Join(projectDir, "repo2", ".git")
	if err := os.RemoveAll(repo2GitDir); err != nil {
		t.Fatalf("failed to remove .git: %v", err)
	}

	// Create workspace - should partially succeed
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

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

func TestIntegration_CdCommand(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	t.Run("WithWorkspaceName", func(t *testing.T) {
		stdout, stderr, err := runCo(t, projectDir, coHome, "cd", "feature-1")
		if err != nil {
			t.Fatalf("co cd failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		expected := "__CO_CD__:" + workspaceDir
		if strings.TrimSpace(stdout) != expected {
			t.Errorf("expected %s, got %s", expected, strings.TrimSpace(stdout))
		}
	})

	t.Run("FromWorkspaceDir", func(t *testing.T) {
		// Run from inside workspace directory
		stdout, stderr, err := runCo(t, workspaceDir, coHome, "cd")
		if err != nil {
			t.Fatalf("co cd failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		expected := "__CO_CD__:" + workspaceDir
		if strings.TrimSpace(stdout) != expected {
			t.Errorf("expected %s, got %s", expected, strings.TrimSpace(stdout))
		}
	})
}

func TestIntegration_WorkspaceCreateAutoCD(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")

	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "feature-1")
	if err != nil {
		t.Fatalf("co workspace create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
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
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	// Run status from workspace directory (should show workspace status automatically)
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "status")
	if err != nil {
		t.Fatalf("co status failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should show workspace status, not project status
	if !strings.Contains(stdout, "Workspace: feature-1") {
		t.Errorf("expected workspace status output, got: %s", stdout)
	}
}

func TestIntegration_DeleteFromWorkspaceDir(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	// Run delete from workspace directory without specifying name
	stdout, stderr, err := runCo(t, workspaceDir, coHome, "workspace", "delete")
	if err != nil {
		t.Fatalf("co workspace delete failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted workspace 'feature-1'") {
		t.Errorf("expected deletion confirmation, got: %s", stdout)
	}

	// Verify workspace directory removed
	if _, err := os.Stat(workspaceDir); !os.IsNotExist(err) {
		t.Error("expected workspace directory to be removed")
	}
}

func TestIntegration_DeleteDirtyWorkspace(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")
	worktreeDir := filepath.Join(workspaceDir, "repo1")

	// Make the worktree dirty by creating an untracked file
	dirtyFile := filepath.Join(worktreeDir, "dirty.txt")
	if err := os.WriteFile(dirtyFile, []byte("dirty"), 0644); err != nil {
		t.Fatalf("failed to create dirty file: %v", err)
	}

	// Try to delete without force - should fail
	_, stderr, err := runCo(t, projectDir, coHome, "workspace", "delete", "feature-1")
	if err == nil {
		t.Fatal("expected delete to fail for dirty workspace")
	}
	if !strings.Contains(stderr, "uncommitted changes") && !strings.Contains(stderr, "dirty") {
		t.Errorf("expected error about uncommitted changes, got: %s", stderr)
	}

	// Workspace should still exist
	if _, statErr := os.Stat(workspaceDir); os.IsNotExist(statErr) {
		t.Error("workspace directory should still exist")
	}

	// Delete with force - should succeed
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "delete", "feature-1", "--force")
	if err != nil {
		t.Fatalf("co workspace delete --force failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Verify workspace directory removed
	if _, statErr := os.Stat(workspaceDir); !os.IsNotExist(statErr) {
		t.Error("expected workspace directory to be removed")
	}
}

func TestIntegration_WorkspaceRemoveAlias(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")

	// Initialize project and create workspace
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")
	_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")

	workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

	// Use 'remove' alias instead of 'delete'
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "remove", "feature-1")
	if err != nil {
		t.Fatalf("co workspace remove failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "Deleted") {
		t.Errorf("expected deletion confirmation, got: %s", stdout)
	}

	// Verify workspace directory removed
	if _, err := os.Stat(workspaceDir); !os.IsNotExist(err) {
		t.Error("expected workspace directory to be removed")
	}
}

func TestIntegration_RootCommand(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")

	t.Run("FromProjectDir", func(t *testing.T) {
		stdout, stderr, err := runCo(t, projectDir, coHome, "root")
		if err != nil {
			t.Fatalf("co root failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		expected := "__CO_CD__:" + projectDir
		if strings.TrimSpace(stdout) != expected {
			t.Errorf("expected %q, got %q", expected, strings.TrimSpace(stdout))
		}
	})

	t.Run("FromWorkspaceDir", func(t *testing.T) {
		_, _, _ = runCo(t, projectDir, coHome, "workspace", "create", "feature-1")
		workspaceDir := filepath.Join(coHome, "workspaces", "test-proj", "feature-1")

		stdout, stderr, err := runCo(t, workspaceDir, coHome, "root")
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
	stdout, stderr, err := runCo(t, projectDir, coHome, "completion", "bash")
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

		// Run install with fake HOME and SHELL
		cmd := exec.Command(coBinary, "install")
		cmd.Dir = projectDir
		cmd.Env = append(os.Environ(),
			"CO_HOME="+coHome,
			"HOME="+home,
			"SHELL=/bin/bash",
		)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			t.Fatalf("co install failed: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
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

		env := append(os.Environ(),
			"CO_HOME="+coHome,
			"HOME="+home,
			"SHELL=/bin/bash",
		)

		// Run install twice
		for i := 0; i < 2; i++ {
			cmd := exec.Command(coBinary, "install")
			cmd.Dir = projectDir
			cmd.Env = env
			if err := cmd.Run(); err != nil {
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
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")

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

	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "feature-1")
	if err != nil {
		t.Fatalf("co workspace create failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	if !strings.Contains(stdout, "hookran") {
		t.Errorf("expected hook output 'hookran' in stdout, got: %s", stdout)
	}
}

func TestIntegration_PostCreateHooks_Failure(t *testing.T) {
	projectDir, coHome := setupTestEnv(t, "repo1")
	_, _, _ = runCo(t, projectDir, coHome, "init", "test-proj")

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
	stdout, stderr, err := runCo(t, projectDir, coHome, "workspace", "create", "feature-1")
	if err != nil {
		t.Fatalf("workspace create should succeed even with failing hook: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}

	// Should show hook failure warning
	if !strings.Contains(stderr, "Hook failed") {
		t.Errorf("expected hook failure warning in stderr, got: %s", stderr)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

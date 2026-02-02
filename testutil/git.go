package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// CreateTestRepo creates a new git repository in a temp directory for testing.
// It initializes the repo with an initial commit.
// Returns the path to the repository.
func CreateTestRepo(t *testing.T, name string) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("create test repo dir: %v", err)
	}

	// Initialize git repo
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@test.com")
	runGit(t, dir, "config", "user.name", "Test User")

	// Create initial commit
	readmePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readmePath, []byte("# "+name+"\n"), 0644); err != nil {
		t.Fatalf("write readme: %v", err)
	}

	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Initial commit")

	return dir
}

// CreateTestRepoWithBranch creates a test repo with an additional branch.
func CreateTestRepoWithBranch(t *testing.T, name, branchName string) string {
	t.Helper()

	dir := CreateTestRepo(t, name)
	runGit(t, dir, "branch", branchName)
	return dir
}

// CreateTestWorkspace creates a directory with multiple git repos for testing.
// Returns the path to the workspace root.
func CreateTestWorkspace(t *testing.T, repoNames ...string) string {
	t.Helper()

	wsDir := t.TempDir()
	for _, name := range repoNames {
		repoDir := filepath.Join(wsDir, name)
		if err := os.MkdirAll(repoDir, 0755); err != nil {
			t.Fatalf("create repo dir: %v", err)
		}

		// Initialize git repo
		runGit(t, repoDir, "init")
		runGit(t, repoDir, "config", "user.email", "test@test.com")
		runGit(t, repoDir, "config", "user.name", "Test User")

		// Create initial commit
		readmePath := filepath.Join(repoDir, "README.md")
		if err := os.WriteFile(readmePath, []byte("# "+name+"\n"), 0644); err != nil {
			t.Fatalf("write readme: %v", err)
		}

		runGit(t, repoDir, "add", ".")
		runGit(t, repoDir, "commit", "-m", "Initial commit")
	}

	return wsDir
}

// GetCurrentBranch returns the current branch of a git repository.
func GetCurrentBranch(t *testing.T, repoPath string) string {
	t.Helper()
	return runGit(t, repoPath, "rev-parse", "--abbrev-ref", "HEAD")
}

// GetCommitHash returns the current commit hash of a git repository.
func GetCommitHash(t *testing.T, repoPath string) string {
	t.Helper()
	return runGit(t, repoPath, "rev-parse", "HEAD")
}

// BranchExists checks if a branch exists in a git repository.
func BranchExists(t *testing.T, repoPath, branchName string) bool {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--verify", "refs/heads/"+branchName)
	cmd.Dir = repoPath
	return cmd.Run() == nil
}

// WorktreeExists checks if a worktree exists at the given path.
func WorktreeExists(t *testing.T, repoPath, worktreePath string) bool {
	t.Helper()
	output := runGit(t, repoPath, "worktree", "list", "--porcelain")
	return filepath.Clean(worktreePath) != "" &&
		len(output) > 0 &&
		exec.Command("test", "-d", worktreePath).Run() == nil
}

// runGit runs a git command and returns the trimmed output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\nOutput: %s", args, err, output)
	}

	// Trim trailing newline
	result := string(output)
	if len(result) > 0 && result[len(result)-1] == '\n' {
		result = result[:len(result)-1]
	}
	return result
}

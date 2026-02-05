package coordinator

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	co "github.com/christopher/co"
)

// CopyResult contains the result of copying files to a workspace.
type CopyResult struct {
	Copied  int
	Skipped int
	Errors  map[string]error // repo name -> error
}

// ErrNoCopyPath indicates no copy_path is configured for the project.
var ErrNoCopyPath = fmt.Errorf("no copy_path configured")

// CopyWorkspaceFiles copies the project's copy_path from root repos to workspace worktrees.
func (c *Coordinator) CopyWorkspaceFiles(ctx context.Context, proj *co.Project, workspaceName string) (*CopyResult, error) {
	// Check copy_path is configured
	if proj.CopyPath == "" {
		return nil, ErrNoCopyPath
	}

	// Find workspace
	var workspace *co.Workspace
	for i := range proj.Workspaces {
		if proj.Workspaces[i].Name == workspaceName {
			workspace = &proj.Workspaces[i]
			break
		}
	}
	if workspace == nil {
		return nil, co.ErrWorkspaceNotFound
	}

	result := &CopyResult{
		Errors: make(map[string]error),
	}

	// Copy files from each repo
	for _, repo := range proj.Repositories {
		state, ok := workspace.RepoStates[repo.Name]
		if !ok || state.Status != co.RepoStatusCreated {
			result.Skipped++
			continue
		}

		srcPath := filepath.Join(repo.Path, proj.CopyPath)
		dstPath := filepath.Join(state.WorktreePath, proj.CopyPath)

		// Check if source exists
		srcInfo, err := os.Stat(srcPath)
		if err != nil {
			if os.IsNotExist(err) {
				result.Skipped++
				continue
			}
			result.Errors[repo.Name] = fmt.Errorf("stat source: %w", err)
			continue
		}

		// Create destination directory
		if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
			result.Errors[repo.Name] = fmt.Errorf("create directory: %w", err)
			continue
		}

		// Copy file or directory
		if srcInfo.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				result.Errors[repo.Name] = fmt.Errorf("copy directory: %w", err)
				continue
			}
		} else {
			if err := copyFile(srcPath, dstPath); err != nil {
				result.Errors[repo.Name] = fmt.Errorf("copy file: %w", err)
				continue
			}
		}

		result.Copied++
	}

	return result, nil
}

func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

func copyDir(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dst, srcInfo.Mode()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
	}

	return nil
}

package coordinator

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	co "github.com/christopher/co"
)

// CopyResult contains the result of copying files to a project.
type CopyResult struct {
	Copied  int
	Skipped int
	Errors  map[string]error // repo name -> error
}

// ErrNoCopyPath indicates no copy_path is configured for the workspace.
var ErrNoCopyPath = fmt.Errorf("no copy_path configured")

// CopyProjectFiles copies the workspace's copy_path from root repos to project worktrees.
func (c *Coordinator) CopyProjectFiles(ctx context.Context, ws *co.Workspace, projectName string) (*CopyResult, error) {
	// Check copy_path is configured
	if ws.CopyPath == "" {
		return nil, ErrNoCopyPath
	}

	// Find project
	var project *co.Project
	for i := range ws.Projects {
		if ws.Projects[i].Name == projectName {
			project = &ws.Projects[i]
			break
		}
	}
	if project == nil {
		return nil, co.ErrProjectNotFound
	}

	result := &CopyResult{
		Errors: make(map[string]error),
	}

	// Copy files from each repo
	for _, repo := range ws.Repositories {
		state, ok := project.RepoStates[repo.Name]
		if !ok || state.Status != co.RepoStatusCreated {
			result.Skipped++
			continue
		}

		srcPath := filepath.Join(repo.Path, ws.CopyPath)
		dstPath := filepath.Join(state.WorktreePath, ws.CopyPath)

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

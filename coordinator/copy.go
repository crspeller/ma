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

// effectiveCopyPaths returns the merged list of copy paths from CopyPath and CopyPaths.
func effectiveCopyPaths(proj *co.Project) []string {
	var paths []string
	if proj.CopyPath != "" {
		paths = append(paths, proj.CopyPath)
	}
	paths = append(paths, proj.CopyPaths...)
	return paths
}

// HasCopyPaths reports whether the project has any copy paths configured.
func HasCopyPaths(proj *co.Project) bool {
	return len(effectiveCopyPaths(proj)) > 0
}

// CopyWorkspaceFiles copies the project's copy paths from root repos to workspace worktrees.
func (c *Coordinator) CopyWorkspaceFiles(ctx context.Context, proj *co.Project, workspaceName string) (*CopyResult, error) {
	paths := effectiveCopyPaths(proj)
	if len(paths) == 0 {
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

	// Copy files from each repo for each path
	for _, repo := range proj.Repositories {
		state, ok := workspace.RepoStates[repo.Name]
		if !ok || state.Status != co.RepoStatusCreated {
			result.Skipped++
			continue
		}

		repoCopied := false
		for _, copyPath := range paths {
			srcPath := filepath.Join(repo.Path, copyPath)
			dstPath := filepath.Join(state.WorktreePath, copyPath)

			srcInfo, err := os.Stat(srcPath)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				result.Errors[repo.Name+":"+copyPath] = fmt.Errorf("stat source: %w", err)
				continue
			}

			if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
				result.Errors[repo.Name+":"+copyPath] = fmt.Errorf("create directory: %w", err)
				continue
			}

			if srcInfo.IsDir() {
				if err := copyDir(srcPath, dstPath); err != nil {
					result.Errors[repo.Name+":"+copyPath] = fmt.Errorf("copy directory: %w", err)
					continue
				}
			} else {
				if err := copyFile(srcPath, dstPath); err != nil {
					result.Errors[repo.Name+":"+copyPath] = fmt.Errorf("copy file: %w", err)
					continue
				}
			}
			repoCopied = true
		}

		if repoCopied {
			result.Copied++
		} else if len(result.Errors) == 0 {
			result.Skipped++
		}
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

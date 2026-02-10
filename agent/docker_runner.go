package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/christopher/co/sandbox"
)

// DockerRunner implements Runner by executing claude inside a Docker container.
type DockerRunner struct {
	Container *sandbox.Container
}

func (r *DockerRunner) Run(ctx context.Context, opts RunOptions) (*Result, error) {
	// Write prompt to file in workspace
	promptPath := filepath.Join(opts.WorkDir, sandbox.PromptFileName)
	if err := os.WriteFile(promptPath, []byte(opts.Prompt), 0644); err != nil {
		return nil, fmt.Errorf("write prompt file: %w", err)
	}
	defer os.Remove(promptPath)

	// Build claude args — read prompt from file inside container
	claudeCmd := `claude -p "$(cat ` + sandbox.PromptFileName + `)" --output-format json --dangerously-skip-permissions`
	if opts.SessionID != "" {
		claudeCmd += " --session-id " + opts.SessionID
	}
	args := []string{"sh", "-c", claudeCmd}

	cmd, err := r.Container.Command(ctx, args, false)
	if err != nil {
		return nil, fmt.Errorf("build docker command: %w", err)
	}
	cmd.Stderr = os.Stderr

	// Stream stdout in real-time via TeeReader while capturing for JSON parsing
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start container: %w", err)
	}

	var buf bytes.Buffer
	if opts.Quiet {
		_, _ = io.Copy(&buf, stdout)
	} else {
		_, _ = io.Copy(&buf, io.TeeReader(stdout, os.Stderr))
	}

	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("run claude in container: %w", err)
	}

	output := buf.Bytes()
	var parsed struct {
		ResultText string `json:"result"`
		SessionID  string `json:"session_id"`
	}
	if err := json.Unmarshal(output, &parsed); err != nil {
		return &Result{
			Completed: false,
			Output:    strings.TrimSpace(string(output)),
		}, nil
	}

	return &Result{
		Completed: true,
		Output:    parsed.ResultText,
		SessionID: parsed.SessionID,
		PRURLs:    ParsePRURLs(parsed.ResultText),
	}, nil
}

func (r *DockerRunner) Continue(ctx context.Context, sessionID string, prompt string) (*Result, error) {
	return r.Run(ctx, RunOptions{
		WorkDir:   r.Container.WorkspacePath,
		Prompt:    prompt,
		SessionID: sessionID,
	})
}

func (r *DockerRunner) Interactive(ctx context.Context, workDir string, sessionID string, initialPrompt string) error {
	var args []string
	if sessionID != "" {
		args = []string{"claude", "--resume", sessionID}
	} else if initialPrompt != "" {
		// Write prompt file for interactive mode too
		promptPath := filepath.Join(workDir, sandbox.PromptFileName)
		if err := os.WriteFile(promptPath, []byte(initialPrompt), 0644); err != nil {
			return fmt.Errorf("write prompt file: %w", err)
		}
		defer os.Remove(promptPath)
		args = []string{"claude", initialPrompt}
	} else {
		args = []string{"claude"}
	}

	cmd, err := r.Container.Command(ctx, args, true)
	if err != nil {
		return fmt.Errorf("build docker command: %w", err)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

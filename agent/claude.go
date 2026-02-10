package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type ClaudeCodeRunner struct {
	BinaryPath      string
	SkipPermissions bool
	AllowedTools    []string
}

func (r *ClaudeCodeRunner) binaryPath() string {
	if r.BinaryPath != "" {
		return r.BinaryPath
	}
	return "claude"
}

func (r *ClaudeCodeRunner) Run(ctx context.Context, opts RunOptions) (*Result, error) {
	args := []string{"-p", opts.Prompt, "--output-format", "json"}

	if opts.SessionID != "" {
		args = append(args, "--session-id", opts.SessionID)
	}
	if r.SkipPermissions {
		args = append(args, "--dangerously-skip-permissions")
	}
	if len(r.AllowedTools) > 0 {
		args = append(args, "--allowedTools", strings.Join(r.AllowedTools, ","))
	}

	cmd := exec.CommandContext(ctx, r.binaryPath(), args...)
	cmd.Dir = opts.WorkDir
	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("run claude: %w", err)
	}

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
	}, nil
}

func (r *ClaudeCodeRunner) Continue(ctx context.Context, sessionID string, prompt string) (*Result, error) {
	return r.Run(ctx, RunOptions{
		Prompt:    prompt,
		SessionID: sessionID,
	})
}

func (r *ClaudeCodeRunner) Interactive(ctx context.Context, workDir string, sessionID string, initialPrompt string) error {
	var args []string
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	} else if initialPrompt != "" {
		args = append(args, initialPrompt)
	}

	cmd := exec.CommandContext(ctx, r.binaryPath(), args...)
	cmd.Dir = workDir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

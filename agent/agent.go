package agent

import "context"

type Runner interface {
	Run(ctx context.Context, opts RunOptions) (*Result, error)
	Continue(ctx context.Context, sessionID string, prompt string) (*Result, error)
	Interactive(ctx context.Context, workDir string, sessionID string, initialPrompt string) error
}

type RunOptions struct {
	WorkDir   string
	Prompt    string
	SessionID string
	Quiet     bool // suppress live output streaming
}

type Result struct {
	Completed bool
	Output    string
	SessionID string
	PRURLs    []string // PR URLs parsed from agent output
	ExitCode  int      // container/process exit code (0 = success)
}

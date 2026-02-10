package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestExitCodeFor(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"ticket fetch", wrapExit(ExitTicketFetchError, errors.New("fetch")), ExitTicketFetchError},
		{"workspace", wrapExit(ExitWorkspaceError, errors.New("ws")), ExitWorkspaceError},
		{"config", wrapExit(ExitConfigError, errors.New("cfg")), ExitConfigError},
		{"sandbox", wrapExit(ExitSandboxError, errors.New("docker")), ExitSandboxError},
		{"partial", wrapExit(ExitPartialSuccess, errors.New("pr failed")), ExitPartialSuccess},
		{"unknown defaults to agent error", errors.New("unknown"), ExitAgentError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exitCodeFor(tt.err)
			if got != tt.want {
				t.Errorf("exitCodeFor() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestExitError_Unwrap(t *testing.T) {
	inner := errors.New("inner error")
	err := wrapExit(ExitTicketFetchError, inner)

	if !errors.Is(err, inner) {
		t.Error("expected exitError to unwrap to inner error")
	}
}

func TestExitError_WrappedInFmt(t *testing.T) {
	inner := wrapExit(ExitWorkspaceError, errors.New("disk full"))
	wrapped := fmt.Errorf("setup: %w", inner)

	got := exitCodeFor(wrapped)
	if got != ExitWorkspaceError {
		t.Errorf("exitCodeFor(wrapped) = %d, want %d", got, ExitWorkspaceError)
	}
}

func TestExitError_Error(t *testing.T) {
	err := wrapExit(ExitTicketFetchError, errors.New("connection refused"))
	if err.Error() != "connection refused" {
		t.Errorf("Error() = %q, want %q", err.Error(), "connection refused")
	}
}

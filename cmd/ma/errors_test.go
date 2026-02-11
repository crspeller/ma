package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/christopher/co/exitcode"
)

func TestExitCodeFor(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"ticket fetch", exitcode.Wrap(exitcode.TicketFetchError, errors.New("fetch")), exitcode.TicketFetchError},
		{"workspace", exitcode.Wrap(exitcode.WorkspaceError, errors.New("ws")), exitcode.WorkspaceError},
		{"config", exitcode.Wrap(exitcode.ConfigError, errors.New("cfg")), exitcode.ConfigError},
		{"sandbox", exitcode.Wrap(exitcode.SandboxError, errors.New("docker")), exitcode.SandboxError},
		{"partial", exitcode.Wrap(exitcode.PartialSuccess, errors.New("pr failed")), exitcode.PartialSuccess},
		{"unknown defaults to general error", errors.New("unknown"), exitcode.GeneralError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exitcode.CodeFor(tt.err)
			if got != tt.want {
				t.Errorf("CodeFor() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestExitError_Unwrap(t *testing.T) {
	inner := errors.New("inner error")
	err := exitcode.Wrap(exitcode.TicketFetchError, inner)

	if !errors.Is(err, inner) {
		t.Error("expected exitcode.Error to unwrap to inner error")
	}
}

func TestExitError_WrappedInFmt(t *testing.T) {
	inner := exitcode.Wrap(exitcode.WorkspaceError, errors.New("disk full"))
	wrapped := fmt.Errorf("setup: %w", inner)

	got := exitcode.CodeFor(wrapped)
	if got != exitcode.WorkspaceError {
		t.Errorf("CodeFor(wrapped) = %d, want %d", got, exitcode.WorkspaceError)
	}
}

func TestExitError_Error(t *testing.T) {
	err := exitcode.Wrap(exitcode.TicketFetchError, errors.New("connection refused"))
	if err.Error() != "connection refused" {
		t.Errorf("Error() = %q, want %q", err.Error(), "connection refused")
	}
}

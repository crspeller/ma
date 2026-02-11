package exitcode

import "errors"

// Exit codes shared by ma and co CLIs.
const (
	Success          = 0
	GeneralError     = 1
	TicketFetchError = 2
	WorkspaceError   = 3
	ConfigError      = 4
	SandboxError     = 5
	PartialSuccess   = 6
)

// Error wraps an error with a specific exit code.
type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Wrap creates an Error with the given code and underlying error.
func Wrap(code int, err error) error {
	return &Error{Code: code, Err: err}
}

// CodeFor extracts the exit code from an error.
// Returns the exit code if the error is an *Error, otherwise returns GeneralError.
func CodeFor(err error) int {
	var exitErr *Error
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	return GeneralError
}

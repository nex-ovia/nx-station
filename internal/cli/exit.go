// Package cli wires nx-station's commands to the internal packages and owns the
// output contract: one stdout line per successful command, one stderr line per
// failure, and the exit codes below.
package cli

import (
	"errors"

	"github.com/nex-ovia/nx-station/internal/config"
)

// Exit codes returned by Execute.
const (
	ExitOK       = 0 // the command succeeded
	ExitError    = 1 // any other failure
	ExitPlatform = 2 // the host is not macOS
	ExitDeps     = 3 // a dependency is missing or too old, or the config is from a newer nx-station
	ExitBlocked  = 2 // scan found something or could not run; hooks block on 2 (same value as ExitPlatform, by design)
)

// CodeError attaches an exit code to an error. Code returns Code instead of a default.
type CodeError struct {
	Code int
	Err  error
}

// Error returns the message of the wrapped error.
func (e CodeError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error, so errors.Is and errors.As see through it.
func (e CodeError) Unwrap() error { return e.Err }

// Code maps err to an exit code. It returns ExitOK for nil, the Code of the first
// CodeError found with errors.As, ExitDeps when err wraps config.ErrNewerSchema,
// and ExitError for anything else.
func Code(err error) int {
	if err == nil {
		return ExitOK
	}
	var ce CodeError
	if errors.As(err, &ce) {
		return ce.Code
	}
	if errors.Is(err, config.ErrNewerSchema) {
		return ExitDeps
	}
	return ExitError
}

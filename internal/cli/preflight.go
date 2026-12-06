package cli

import (
	"errors"
	"os/exec"

	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/preflight"
)

// execRunner adapts Env.Exec and exec.LookPath to preflight.Runner.
type execRunner struct {
	exec     host.Exec
	lookPath func(name string) (string, error)
}

// LookPath reports where name is installed.
func (r execRunner) LookPath(name string) (string, error) {
	return r.lookPath(name)
}

// Output runs name with args and returns its combined output.
func (r execRunner) Output(name string, args ...string) (string, error) {
	return r.exec(name, args...)
}

// preflightGate runs the dependency checks and fails when any of them is not OK.
// The error is a CodeError: ExitPlatform when the macos check failed, else ExitDeps.
// Every non-OK check is logged as a Warn; the error names the first Blocking one.
// Advisory findings warn without failing.
func preflightGate(app *App) error {
	look := app.LookPath
	if look == nil {
		look = exec.LookPath
	}
	fs := preflight.Check(execRunner{exec: app.Exec, lookPath: look}, app.GOOS, app.UID)
	code := ExitDeps
	var first *preflight.Finding
	for i := range fs {
		f := &fs[i]
		if f.Status == preflight.OK {
			continue
		}
		app.Log.Warn("preflight", "check", f.Name, "detail", preflight.Describe(*f))
		if !f.Blocking() {
			continue
		}
		if f.Name == "macos" {
			code = ExitPlatform
		}
		if first == nil {
			first = f
		}
	}
	if first == nil {
		return nil
	}
	return CodeError{Code: code, Err: errors.New(preflight.Describe(*first))}
}

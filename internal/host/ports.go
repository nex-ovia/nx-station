package host

import (
	"os/exec"
	"strings"
	"time"
)

// Terminal runs and reads the tmux windows that host Remote Control servers.
type Terminal interface {
	// StartWindow ensures the session exists, kills any leftover window
	// named window, and starts command in a new detached window in dir.
	StartWindow(window, dir, command string) error
	// Capture returns the last lines lines of window.
	Capture(window string, lines int) (string, error)
	// KillWindow closes window. A window that is already gone is not an error.
	KillWindow(window string) error
}

// Procs finds and signals the claude rc processes of Remote Control servers.
type Procs interface {
	// ServerPIDs returns the PIDs of the process named exactly server, or
	// nil when there is none.
	ServerPIDs(server string) ([]int, error)
	// CountPrefix returns how many server processes have a name that
	// starts with prefix.
	CountPrefix(prefix string) (int, error)
	// Interrupt sends SIGINT to pid, the same signal as Ctrl+C.
	Interrupt(pid int) error
}

// Clock reads the current time and pauses, so tests can control both.
type Clock interface {
	Now() time.Time
	Sleep(d time.Duration)
}

// Scheduler installs and removes the background job that keeps Remote
// Control servers running.
type Scheduler interface {
	// Install writes the job's definition and (re)loads it.
	Install(job Job) error
	// Uninstall unloads the job named label and removes its definition.
	// A job that is not loaded or has no definition is not an error.
	Uninstall(label string) error
}

// Exec runs a program and returns its trimmed combined output.
type Exec func(name string, args ...string) (string, error)

// OSExec is the real Exec: it runs the program with os/exec and returns its
// combined stdout and stderr, trimmed of surrounding whitespace.
func OSExec(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput() // #nosec G204 -- exec without a shell; name is a fixed program and args are validated by callers
	return strings.TrimSpace(string(out)), err
}

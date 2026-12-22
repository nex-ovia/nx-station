package host

import (
	"fmt"
	"strconv"
	"strings"
)

// Tmux implements Terminal with one hidden tmux session named Session. Exec
// runs the tmux commands, so tests can replace it. Socket isolates a
// separate tmux server (used by tests so they never touch the live one).
type Tmux struct {
	Session string
	Socket  string // optional tmux -L socket name; "" uses the default server
	Exec    Exec
}

var _ Terminal = Tmux{}

// StartWindow makes sure the session exists, removes any window named
// window left by an earlier run, and starts command in a new detached window
// in dir. A failed tmux command is returned with tmux's output.
func (t Tmux) StartWindow(window, dir, command string) error {
	if _, err := t.run("has-session", "-t", t.Session); err != nil {
		if out, err := t.run("new-session", "-d", "-s", t.Session, "-n", "_"); err != nil {
			return tmuxErr("new-session", err, out)
		}
	}
	// A window with this name may be left over from an earlier run. Its
	// absence is expected, so the error is ignored.
	_, _ = t.run("kill-window", "-t", t.target(window))
	if out, err := t.run("new-window", "-d", "-t", t.Session+":", "-n", window, "-c", dir, command); err != nil {
		return tmuxErr("new-window", err, out)
	}
	return nil
}

// Capture returns the last lines lines of window's pane, as tmux prints them.
func (t Tmux) Capture(window string, lines int) (string, error) {
	out, err := t.run("capture-pane", "-p", "-t", t.target(window), "-S", "-"+strconv.Itoa(lines))
	if err != nil {
		return "", tmuxErr("capture-pane", err, out)
	}
	return out, nil
}

// KillWindow closes window. tmux reporting that the window or its server is
// already gone is not an error; any other failure is returned with tmux's
// output.
func (t Tmux) KillWindow(window string) error {
	out, err := t.run("kill-window", "-t", t.target(window))
	if err == nil || isMissing(out) {
		return nil
	}
	return tmuxErr("kill-window", err, out)
}

// run executes tmux with args, on Socket's server when set.
func (t Tmux) run(args ...string) (string, error) {
	if t.Socket != "" {
		args = append([]string{"-L", t.Socket}, args...)
	}
	return t.Exec("tmux", args...)
}

// target is the tmux target for window inside the session.
func (t Tmux) target(window string) string {
	return t.Session + ":" + window
}

// isMissing reports whether tmux output says the window or the server is gone.
func isMissing(out string) bool {
	return strings.Contains(out, "can't find window") || strings.Contains(out, "no server running")
}

// tmuxErr wraps a failed tmux command with its name, error and output.
func tmuxErr(op string, err error, out string) error {
	return fmt.Errorf("host: tmux %s: %w: %s", op, err, out)
}

// SendKey presses one named key (Enter, Down) in window.
func (t Tmux) SendKey(window, key string) error {
	if out, err := t.run("send-keys", "-t", t.target(window), key); err != nil {
		return tmuxErr("send-keys", err, out)
	}
	return nil
}

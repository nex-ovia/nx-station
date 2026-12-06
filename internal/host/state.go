// Package host holds the side-effect-free logic for Remote Control servers
// that run in tmux windows: reading a server's state from its screen,
// building the command that starts it, and matching its processes by name.
// Nothing in this package performs I/O.
package host

import "strings"

// State is the newest status a Remote Control server printed in its terminal.
type State string

// Server states as printed by a Remote Control server; Starting is the initial state.
const (
	Starting   State = "starting"
	Connected  State = "connected"
	NeedsTrust State = "needs-trust"
	Exited     State = "exited"
)

// ExitMarker is echoed after `claude rc` returns, so an exited server is
// visible in its window.
const ExitMarker = "[rc exited"

// PaneState returns the state whose marker appears last in screen, since
// later output wins. "Connected" and "· Ready ·" mean Connected, the trust
// prompt for path means NeedsTrust, and ExitMarker means Exited. With no
// marker present the server is Starting.
func PaneState(screen, path string) State {
	marks := []struct {
		text  string
		state State
	}{
		{"Connected", Connected},
		{"· Ready ·", Connected},
		{"Trust " + path + "? [y/N]", NeedsTrust},
		{ExitMarker, Exited},
	}
	best, at := Starting, -1
	for _, m := range marks {
		if i := strings.LastIndex(screen, m.text); i > at {
			best, at = m.state, i
		}
	}
	return best
}

// LastLines returns the last n non-blank, trimmed lines of screen joined
// with " | ". It returns every non-blank line when n exceeds their count,
// and an empty string when n is zero or negative.
func LastLines(screen string, n int) string {
	var lines []string
	for _, l := range strings.Split(screen, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			lines = append(lines, t)
		}
	}
	if n > len(lines) {
		n = len(lines)
	}
	if n <= 0 {
		return ""
	}
	return strings.Join(lines[len(lines)-n:], " | ")
}

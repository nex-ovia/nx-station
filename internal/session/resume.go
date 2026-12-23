package session

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// Terminal is the part of the tmux adapter that resuming needs.
type Terminal interface {
	StartWindow(window, dir, command string) error
	Capture(window string, lines int) (string, error)
	SendKey(window, key string) error
	KillWindow(window string) error
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

const (
	polls    = 20
	pollWait = 500 * time.Millisecond
)

// Command is the shell command that continues s. The id is validated and the
// Remote Control name is reduced to safe characters, so no transcript text
// reaches the shell.
func Command(s Session, local bool) (string, error) {
	if !idPattern.MatchString(s.ID) {
		return "", fmt.Errorf("bad session id %q", s.ID)
	}
	cmd := "env -u CLAUDECODE claude --resume " + s.ID
	if !local {
		name := strings.Trim(unsafeName.ReplaceAllString(s.Title, "-"), "-.")
		if len(name) > 40 {
			name = name[:40]
		}
		if name == "" {
			name = s.Short()
		}
		cmd += " --remote-control '" + name + "'"
	}
	return cmd + `; echo "[claude exited: $?]"; sleep 600`, nil
}

// Result is what resuming did. Prompt is set when Claude Code waits for the
// owner to trust the folder; Approve or Cancel answers it.
type Result struct {
	Message string `json:"message"`
	Prompt  string `json:"prompt,omitempty"`
}

const trustYes = "Yes, I trust"

// Resume starts s in a detached tmux window and reports what it sees there.
func Resume(t Terminal, sleep func(time.Duration), s Session, local bool) (Result, error) {
	if s.Live {
		return Result{}, errors.New("already running: " + s.Short())
	}
	// tmux silently starts in the home folder when the folder is gone.
	if info, err := os.Stat(s.Dir); err != nil || !info.IsDir() {
		return Result{}, fmt.Errorf("folder no longer exists: %s", s.Dir)
	}
	cmd, err := Command(s, local)
	if err != nil {
		return Result{}, err
	}
	if err := t.StartWindow(s.Window(), s.Dir, cmd); err != nil {
		return Result{}, err
	}
	return watch(t, sleep, s, true)
}

// Approve accepts the trust prompt of s on the owner's behalf. It presses Enter
// only after seeing the cursor on the "Yes" line.
func Approve(t Terminal, sleep func(time.Duration), s Session) (Result, error) {
	screen, err := t.Capture(s.Window(), 0)
	if err != nil {
		return Result{}, err
	}
	if !strings.Contains(screen, trustYes) {
		return Result{}, errors.New("nothing is waiting for approval")
	}
	if !onYes(screen) {
		if err := t.SendKey(s.Window(), "Down"); err != nil {
			return Result{}, err
		}
		sleep(pollWait)
		if screen, err = t.Capture(s.Window(), 0); err != nil {
			return Result{}, err
		}
		if !onYes(screen) {
			return Result{}, errors.New("could not select Yes; attach to the window to answer")
		}
	}
	if err := t.SendKey(s.Window(), "Enter"); err != nil {
		return Result{}, err
	}
	return watch(t, sleep, s, false)
}

// Cancel closes the window of a session that is waiting for approval.
func Cancel(t Terminal, s Session) (Result, error) {
	return Result{Message: "cancelled " + s.Short()}, t.KillWindow(s.Window())
}

func onYes(screen string) bool {
	for _, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, "❯") && strings.Contains(l, trustYes) {
			return true
		}
	}
	return false
}

// watch polls the new window until it shows how the start went.
func watch(t Terminal, sleep func(time.Duration), s Session, askTrust bool) (Result, error) {
	for range polls {
		sleep(pollWait)
		screen, err := t.Capture(s.Window(), 0)
		if err != nil {
			return Result{}, err
		}
		switch {
		case strings.Contains(screen, "[claude exited"):
			return Result{}, fmt.Errorf("claude exited at once; see tmux window %s", s.Window())
		case strings.Contains(screen, "remote-control is active"):
			return Result{Message: "resumed " + s.Short() + " with Remote Control"}, nil
		case askTrust && strings.Contains(screen, trustYes):
			return Result{Message: "waiting for your approval", Prompt: strings.TrimSpace(screen)}, nil
		}
	}
	return Result{Message: "started " + s.Short() + " in tmux window " + s.Window()}, nil
}

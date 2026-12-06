package host

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

var errExit = errors.New("exit status 1")

// reply is the scripted result of one command line.
type reply struct {
	out string
	err error
}

// fakeExec records every command line it runs. A line with a scripted reply
// returns it; any other line succeeds with no output.
type fakeExec struct {
	calls   []string
	replies map[string]reply
}

func newFakeExec() *fakeExec {
	return &fakeExec{replies: map[string]reply{}}
}

// run is the Exec the fake hands to the code under test.
func (f *fakeExec) run(name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, line)
	r := f.replies[line]
	return r.out, r.err
}

// script sets the reply for the full command line.
func (f *fakeExec) script(line, out string, err error) {
	f.replies[line] = reply{out, err}
}

// checkCalls fails the test unless got equals want, in order.
func checkCalls(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls:\n got  %q\n want %q", got, want)
	}
}

func TestStartWindowCreatesMissingSession(t *testing.T) {
	f := newFakeExec()
	f.script("tmux has-session -t rc", "can't find session: rc", errExit)
	tm := Tmux{Session: "rc", Exec: f.run}
	if err := tm.StartWindow("srv", "/dir", "cmd"); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, f.calls, []string{
		"tmux has-session -t rc",
		"tmux new-session -d -s rc -n _",
		"tmux kill-window -t rc:srv",
		"tmux new-window -d -t rc: -n srv -c /dir cmd",
	})
}

func TestStartWindowReusesSession(t *testing.T) {
	f := newFakeExec()
	tm := Tmux{Session: "rc", Exec: f.run}
	if err := tm.StartWindow("srv", "/dir", "cmd"); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, f.calls, []string{
		"tmux has-session -t rc",
		"tmux kill-window -t rc:srv",
		"tmux new-window -d -t rc: -n srv -c /dir cmd",
	})
}

func TestStartWindowNewWindowErrorIncludesOutput(t *testing.T) {
	f := newFakeExec()
	f.script("tmux new-window -d -t rc: -n srv -c /dir cmd", "boom", errExit)
	tm := Tmux{Session: "rc", Exec: f.run}
	err := tm.StartWindow("srv", "/dir", "cmd")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want one containing output %q", err, "boom")
	}
}

func TestCaptureArgs(t *testing.T) {
	f := newFakeExec()
	f.script("tmux capture-pane -p -t rc:w -S -5", "hello", nil)
	tm := Tmux{Session: "rc", Exec: f.run}
	got, err := tm.Capture("w", 5)
	if err != nil {
		t.Fatal(err)
	}
	if got != "hello" {
		t.Errorf("Capture = %q, want %q", got, "hello")
	}
	checkCalls(t, f.calls, []string{"tmux capture-pane -p -t rc:w -S -5"})
}

func TestKillWindowIgnoresMissing(t *testing.T) {
	cases := []struct {
		name    string
		out     string
		err     error
		wantErr bool
	}{
		{"ok", "", nil, false},
		{"missing window", "can't find window: w", errExit, false},
		{"no server", "no server running on /tmp/tmux-501/default", errExit, false},
		{"other failure", "permission denied", errExit, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeExec()
			f.script("tmux kill-window -t rc:w", c.out, c.err)
			tm := Tmux{Session: "rc", Exec: f.run}
			if err := tm.KillWindow("w"); (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
		})
	}
}

// waitFor polls ok every 100ms until it returns true or d has passed.
func waitFor(t *testing.T, d time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %v", d)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestTmuxReal(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping tmux integration in short mode")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not on PATH")
	}
	session := fmt.Sprintf("nxs-test-%d", os.Getpid())
	// Own socket: the test never touches the user's live tmux server.
	t.Cleanup(func() { _, _ = OSExec("tmux", "-L", session, "kill-server") })
	tm := Tmux{Session: session, Socket: session, Exec: OSExec}
	if err := tm.StartWindow("w", t.TempDir(), "echo hello; sleep 30"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool {
		out, err := tm.Capture("w", 50)
		return err == nil && strings.Contains(out, "hello")
	})
	if err := tm.KillWindow("w"); err != nil {
		t.Fatal(err)
	}
}

func TestTmuxSocketPrefix(t *testing.T) {
	f := &fakeExec{}
	tm := Tmux{Session: "rc", Socket: "iso", Exec: f.run}
	_, _ = tm.Capture("w", 5)
	if len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "tmux -L iso capture-pane") {
		t.Fatalf("calls = %v", f.calls)
	}
}

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/station"
)

// noProcsExec answers like a quiet machine: pgrep finds nothing (exit 1, no output)
// and launchctl succeeds. No real command runs.
func noProcsExec(name string, _ ...string) (string, error) {
	if name == "pgrep" {
		return "", errors.New("exit status 1")
	}
	return "", nil
}

// noBinaries stands in for a machine with no tools on PATH.
func noBinaries(string) (string, error) {
	return "", errors.New("not found")
}

// seedRoot writes a config with device "mini" and one always-on root "x" in Home/x,
// creating the folder so the root can be listed.
func seedRoot(t *testing.T, env Env) string {
	t.Helper()
	dir := filepath.Join(env.Home, "x")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	c := config.Config{Device: "mini", Roots: []config.Root{
		{Name: "x", Path: dir, Capacity: 1, AlwaysOn: true},
	}}
	if err := config.Save(env.ConfigPath(), c); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestListNoRootsSaysNone(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Exec = noProcsExec
	if code := Execute(env, []string{"list"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "servers: none") {
		t.Fatalf("stdout = %q, want prefix %q", out.String(), "servers: none")
	}
}

// TestListTable checks the `list --all` table: an idle untrusted row, an idle
// trusted row, and a connected row with two PIDs.
func TestListTable(t *testing.T) {
	rows := []station.Server{
		{Spec: "a", Server: "mini-a", Path: "/r/a"},
		{Spec: "b", Server: "mini-b", Path: "/r/b", Trusted: true},
		{Spec: "c", Server: "mini-c", Path: "/r/c", Trusted: true, State: host.Connected, PIDs: []int{101, 202}},
	}
	want := strings.Join([]string{
		"SERVER  TRUSTED  STATE      PIDS     PATH",
		"mini-a  no       idle       -        /r/a",
		"mini-b  yes      idle       -        /r/b",
		"mini-c  yes      connected  101,202  /r/c",
		"only git repos under a root are candidates; trust with: nx-station trust <root>/<repo>",
	}, "\n") + "\n"
	if got := listTable(rows); got != want {
		t.Fatalf("listTable() =\n%s\nwant:\n%s", got, want)
	}
}

func TestAddUnknownRootFails(t *testing.T) {
	env, _, errOut := testEnv(t)
	env.Exec = noProcsExec
	if code := Execute(env, []string{"add", "nope"}); code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
	if !strings.HasPrefix(errOut.String(), "nx-station: unknown root") {
		t.Fatalf("stderr = %q, want prefix %q", errOut.String(), "nx-station: unknown root")
	}
}

func TestAddUntrustedPointsAtTrust(t *testing.T) {
	env, _, errOut := testEnv(t)
	env.Exec = noProcsExec
	seedRoot(t, env)
	if code := Execute(env, []string{"add", "x"}); code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
	if !strings.Contains(errOut.String(), "nx-station trust") {
		t.Fatalf("stderr = %q, want it to mention %q", errOut.String(), "nx-station trust")
	}
}

func TestStopNotRunning(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Exec = noProcsExec
	seedRoot(t, env)
	if code := Execute(env, []string{"stop", "x"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "not running: mini-x") {
		t.Fatalf("stdout = %q, want prefix %q", out.String(), "not running: mini-x")
	}
}

// TestTrustWritesClaudeJSON runs the real trust path. It waits the 3s trustRecheck,
// because Execute cannot inject a fake clock.
func TestTrustWritesClaudeJSON(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Exec = noProcsExec
	seedRoot(t, env)
	claudeJSON := filepath.Join(env.Home, ".claude.json")
	if err := os.WriteFile(claudeJSON, []byte(`{"projects":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Execute(env, []string{"trust", "x"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "trusted x") {
		t.Fatalf("stdout = %q, want prefix %q", out.String(), "trusted x")
	}
}

func TestServerLabel(t *testing.T) {
	tests := []struct {
		name string
		row  station.Server
		want string
	}{
		{"no pids", station.Server{}, "idle"},
		{"pids, empty state", station.Server{PIDs: []int{1}}, "running"},
		{"pids, connected", station.Server{PIDs: []int{1}, State: host.Connected}, "connected"},
		{"no pids, connected", station.Server{State: host.Connected}, "idle"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := serverLabel(tt.row); got != tt.want {
				t.Fatalf("serverLabel() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnsurePreflightFailsWithDeps(t *testing.T) {
	env, _, errOut := testEnv(t)
	env.Exec = noProcsExec
	env.LookPath = noBinaries
	if code := Execute(env, []string{"ensure"}); code != ExitDeps {
		t.Fatalf("exit = %d, want %d", code, ExitDeps)
	}
	if !strings.Contains(errOut.String(), "claude") {
		t.Fatalf("stderr = %q, want it to mention claude", errOut.String())
	}
}

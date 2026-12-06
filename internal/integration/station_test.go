//go:build integration

package integration

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/station"
)

// TestRootLifecycle starts root "r", checks that a second Add leaves it alone,
// lists it as running, and stops it until its processes are gone.
func TestRootLifecycle(t *testing.T) {
	svc := newStation(t)
	t.Cleanup(func() { _, _ = svc.Stop("r") })
	server := device + "-r"

	out, err := svc.Add("r")
	if err != nil {
		t.Fatalf("Add r: %v", err)
	}
	if !out.Changed || out.State != host.Connected || len(out.PIDs) == 0 {
		t.Fatalf("Add r = %+v, want changed, connected, with pids", out)
	}

	again, err := svc.Add("r")
	if err != nil {
		t.Fatalf("second Add r: %v", err)
	}
	if again.Changed {
		t.Fatalf("second Add r changed the server: %+v", again)
	}

	rows, err := svc.List("r")
	if err != nil {
		t.Fatalf("List r: %v", err)
	}
	row, ok := findRow(rows, "r")
	if !ok {
		t.Fatalf("List r has no row for the root: %+v", rows)
	}
	if row.State != host.Connected || len(row.PIDs) == 0 {
		t.Fatalf("List row for r = %+v, want connected with pids", row)
	}

	stopped, err := svc.Stop("r")
	if err != nil {
		t.Fatalf("Stop r: %v", err)
	}
	if !stopped.Changed {
		t.Fatalf("Stop r did not change the server: %+v", stopped)
	}
	waitGone(t, server)
}

// TestRepoServerUsesWorktreeAndRespectsMax starts a repo server, checks that
// it runs with --spawn worktree, and checks that a second repo server is
// refused with ErrMaxServers while max_servers is 1.
func TestRepoServerUsesWorktreeAndRespectsMax(t *testing.T) {
	svc := newStation(t)
	t.Cleanup(func() {
		_, _ = svc.Stop("r/repo")
		_, _ = svc.Stop("r/repo2")
	})

	if _, err := svc.Add("r/repo"); err != nil {
		t.Fatalf("Add r/repo: %v", err)
	}
	pids := serverPIDs(t, device+"-r/repo")
	if len(pids) == 0 {
		t.Fatalf("no process for r/repo after Add")
	}
	cmdline, err := host.OSExec("ps", "-o", "command=", "-p", strconv.Itoa(pids[0]))
	if err != nil {
		t.Fatalf("ps for pid %d: %v: %s", pids[0], err, cmdline)
	}
	if !strings.Contains(cmdline, "--spawn worktree") {
		t.Fatalf("r/repo command = %q, want --spawn worktree", cmdline)
	}

	_, err = svc.Add("r/repo2")
	if !errors.Is(err, station.ErrMaxServers) {
		t.Fatalf("Add r/repo2 error = %v, want ErrMaxServers", err)
	}
}

// TestExitedServerIsReported checks that a server whose process exits makes Add return ErrExited.
func TestExitedServerIsReported(t *testing.T) {
	svc := newStation(t)
	t.Cleanup(func() { _, _ = svc.Stop("exitroot") })

	_, err := svc.Add("exitroot")
	if !errors.Is(err, station.ErrExited) {
		t.Fatalf("Add exitroot error = %v, want ErrExited", err)
	}
}

// TestTrustPromptIsReportedAndStopped checks that a server stuck at the trust
// prompt makes Add return ErrNeedsTrust, and that Stop clears it.
func TestTrustPromptIsReportedAndStopped(t *testing.T) {
	svc := newStation(t)
	server := device + "-trustroot"
	t.Cleanup(func() { _, _ = svc.Stop("trustroot") })

	_, err := svc.Add("trustroot")
	if !errors.Is(err, station.ErrNeedsTrust) {
		t.Fatalf("Add trustroot error = %v, want ErrNeedsTrust", err)
	}

	stopped, err := svc.Stop("trustroot")
	if err != nil {
		t.Fatalf("Stop trustroot: %v", err)
	}
	if !stopped.Changed {
		t.Fatalf("Stop trustroot did not change the server: %+v", stopped)
	}
	waitGone(t, server)
}

// TestStubScreensMatchFixtures runs the stub in both screen modes and checks
// its printed screen against the testdata fixtures.
func TestStubScreensMatchFixtures(t *testing.T) {
	dir := shortTempDir(t)

	ready := readFixture(t, "ready.txt")
	if got := runStub(t, dir, device+"-ready", "Connected\n"); got != ready {
		t.Fatalf("ready screen = %q, want fixture %q", got, ready)
	}

	trustScreen := strings.ReplaceAll(readFixture(t, "trust.txt"), "<cwd>", dir)
	if got := runStub(t, dir, device+"-trust", "[y/N]\n"); got != trustScreen {
		t.Fatalf("trust screen = %q, want fixture %q", got, trustScreen)
	}
}

// runStub starts the stub in dir with name, waits until its output contains
// marker, stops it with SIGINT, and returns everything it printed.

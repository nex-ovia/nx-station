//go:build integration

// Package integration runs internal/station against a real tmux server and
// real pgrep, with a compiled stub standing in for the claude binary. Every
// tmux call goes to a private socket named for this test process, and the
// config uses a device name unique to this process, so no real server can match.
package integration

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/station"
	"github.com/nex-ovia/nx-station/internal/target"
	"github.com/nex-ovia/nx-station/internal/trust"
)

const (
	tmuxSession = "rc"
	gone        = 3 * time.Second        // budget for a stopped server's processes to disappear
	poll        = 100 * time.Millisecond // interval between process checks
	stubWait    = 10 * time.Second       // budget for the stub to print its screen
)

var (
	// device is unique per test process so pgrep never matches a real server.
	device = fmt.Sprintf("it%d", os.Getpid())
	// socket is the private tmux socket for this test process.
	socket = fmt.Sprintf("nxs-it-%d", os.Getpid())
	// stubBin is the built stub claude binary, set by TestMain.
	stubBin string
)

// TestMain builds the stub, puts it first on PATH, runs the tests, and kills
// the private tmux server. It skips the whole package when tmux is missing
// or the platform is neither darwin nor linux.
func TestMain(m *testing.M) {
	if reason := skipReason(); reason != "" {
		fmt.Fprintln(os.Stderr, "integration: skipped:", reason)
		os.Exit(0)
	}
	os.Exit(run(m))
}

// skipReason returns why the integration tests cannot run here, or "" when they can.
func skipReason() string {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return "GOOS " + runtime.GOOS + " is not darwin or linux"
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		return "tmux is not on PATH"
	}
	return ""
}

// run does the setup and teardown that must happen around m.Run. Deferred
// cleanup runs here because os.Exit in TestMain skips defers.
func run(m *testing.M) int {
	binDir, err := os.MkdirTemp("", "nxs-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration:", err)
		return 1
	}
	defer os.RemoveAll(binDir)

	stubBin = filepath.Join(binDir, "claude")
	if out, err := exec.Command("go", "build", "-o", stubBin, "./stubclaude").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "integration: build stub: %v\n%s", err, out)
		return 1
	}
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		fmt.Fprintln(os.Stderr, "integration:", err)
		return 1
	}
	defer func() { _, _ = host.OSExec("tmux", "-L", socket, "kill-server") }()

	return m.Run()
}

// newStation returns a Service over a temp home with three roots: "r" (capacity 2,
// max_servers 1, holding repos "repo" and "repo2"), "exitroot" and "trustroot".
// Every folder is trusted in the temp ~/.claude.json. The real home is never touched.
func newStation(t *testing.T) *station.Service {
	t.Helper()
	base := shortTempDir(t)
	rootDir := mkdir(t, base, "r")
	repo := mkRepo(t, rootDir, "repo")
	repo2 := mkRepo(t, rootDir, "repo2")
	exitDir := mkdir(t, base, "exit")
	trustDir := mkdir(t, base, "trust")

	claudeJSON := filepath.Join(base, ".claude.json")
	writeTrusted(t, claudeJSON, rootDir, repo, repo2, exitDir, trustDir)

	cfg := config.Config{
		SchemaVersion: config.SchemaVersion,
		Device:        device,
		Roots: []config.Root{
			{Name: "r", Path: rootDir, Capacity: 2, MaxServers: 1},
			{Name: "exitroot", Path: exitDir, Capacity: 1},
			{Name: "trustroot", Path: trustDir, Capacity: 1},
		},
	}
	if err := cfg.Validate(base); err != nil {
		t.Fatalf("config: %v", err)
	}

	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	return station.New(cfg, base, station.Deps{
		Term:  host.Tmux{Session: tmuxSession, Socket: socket, Exec: host.OSExec},
		Procs: host.Pgrep{Exec: host.OSExec, Kill: syscall.Kill},
		Clock: host.RealClock{},
		Trust: trust.Store{Path: claudeJSON},
		IsGit: target.OSIsGit,
		Dirs:  listDirs,
		Risks: trust.Risks,
		Log:   discard,
	})
}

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
func runStub(t *testing.T, dir, name, marker string) string {
	t.Helper()
	buf := &syncBuf{}
	cmd := exec.Command(stubBin, "remote-control", "--name", name, "--spawn", "same-dir", "--capacity", "1")
	cmd.Dir = dir
	cmd.Stdout = buf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start stub: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGINT)
		_ = cmd.Wait()
	})

	deadline := time.Now().Add(stubWait)
	for !strings.Contains(buf.String(), marker) {
		if time.Now().After(deadline) {
			t.Fatalf("stub %s printed %q, never %q", name, buf.String(), marker)
		}
		time.Sleep(poll)
	}
	return buf.String()
}

// syncBuf is a bytes buffer safe for the stub's stdout copier and the test's reader.
type syncBuf struct {
	mu  sync.Mutex
	buf []byte
}

// Write appends p to the buffer.
func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	return len(p), nil
}

// String returns everything written so far.
func (b *syncBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// readFixture returns the named file under testdata/rc-screens.
func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "rc-screens", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(b)
}

// serverPIDs returns the PIDs of the real pgrep match for server.
func serverPIDs(t *testing.T, server string) []int {
	t.Helper()
	pids, err := host.Pgrep{Exec: host.OSExec, Kill: syscall.Kill}.ServerPIDs(server)
	if err != nil {
		t.Fatalf("pgrep %s: %v", server, err)
	}
	return pids
}

// waitGone polls until no process matches server, failing after gone.
func waitGone(t *testing.T, server string) {
	t.Helper()
	deadline := time.Now().Add(gone)
	for {
		pids := serverPIDs(t, server)
		if len(pids) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s still has pids %v after %s", server, pids, gone)
		}
		time.Sleep(poll)
	}
}

// findRow returns the List row whose Spec equals spec.
func findRow(rows []station.Server, spec string) (station.Server, bool) {
	for _, r := range rows {
		if r.Spec == spec {
			return r, true
		}
	}
	return station.Server{}, false
}

// shortTempDir returns a fresh directory under /tmp, removed when the test ends.
// It is short on purpose: a detached tmux pane is 80 columns wide and wraps the
// trust prompt's path, so a long path would never match the state check. Symlinks
// are resolved so the path matches what getcwd reports.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "nxs-it-")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}
	return resolved
}

// mkdir creates parent/name and returns its path.
func mkdir(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	return dir
}

// mkRepo creates parent/name with an empty .git directory and returns its path.
func mkRepo(t *testing.T, parent, name string) string {
	t.Helper()
	dir := mkdir(t, parent, name)
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git in %s: %v", dir, err)
	}
	return dir
}

// writeTrusted writes a ~/.claude.json-shaped file that marks every dir trusted.
func writeTrusted(t *testing.T, path string, dirs ...string) {
	t.Helper()
	projects := make(map[string]map[string]bool, len(dirs))
	for _, d := range dirs {
		projects[d] = map[string]bool{trust.Key: true}
	}
	b, err := json.Marshal(map[string]any{"projects": projects})
	if err != nil {
		t.Fatalf("encode claude.json: %v", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// listDirs returns the names of dir's direct subdirectories.
func listDirs(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

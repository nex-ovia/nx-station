package station

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/target"
	"github.com/nex-ovia/nx-station/internal/trust"
)

const testHome = "/home/tester"

// startCall records one StartWindow call.
type startCall struct {
	window, dir, command string
}

// fakeTerm replays scripted screens in order. Once the script runs out, the
// last screen repeats. onStart, when set, runs after each StartWindow.
type fakeTerm struct {
	captureErr error
	screens    []string
	captures   int
	onStart    func()
	started    []startCall
	killed     []string
}

func (f *fakeTerm) StartWindow(window, dir, command string) error {
	f.started = append(f.started, startCall{window, dir, command})
	if f.onStart != nil {
		f.onStart()
	}
	return nil
}

func (f *fakeTerm) Capture(_ string, _ int) (string, error) {
	if f.captureErr != nil {
		return "", f.captureErr
	}
	if len(f.screens) == 0 {
		return "", nil
	}
	i := min(f.captures, len(f.screens)-1)
	f.captures++
	return f.screens[i], nil
}

func (f *fakeTerm) KillWindow(window string) error {
	f.killed = append(f.killed, window)
	return nil
}

// fakeProcs reports fixed PIDs per server name and counts per prefix, and
// records every Interrupt.
type fakeProcs struct {
	pids        map[string][]int
	counts      map[string]int
	interrupted []int
}

func (f *fakeProcs) ServerPIDs(server string) ([]int, error) {
	return f.pids[server], nil
}

func (f *fakeProcs) CountPrefix(prefix string) (int, error) {
	return f.counts[prefix], nil
}

func (f *fakeProcs) Interrupt(pid int) error {
	f.interrupted = append(f.interrupted, pid)
	return nil
}

// fakeClock records every Sleep and never blocks.
type fakeClock struct {
	sleeps []time.Duration
}

func (c *fakeClock) Now() time.Time {
	return time.Unix(0, 0)
}

func (c *fakeClock) Sleep(d time.Duration) {
	c.sleeps = append(c.sleeps, d)
}

// fakeTrust is an in-memory set of trusted folders. When lost is set, Trust
// reports a change but the folder stays untrusted, as if a running Claude
// session had rewritten the config file.
type fakeTrust struct {
	trusted map[string]bool
	lost    bool
}

func (f *fakeTrust) IsTrusted(dir string) (bool, error) {
	return f.trusted[dir], nil
}

func (f *fakeTrust) Trust(dir string) (bool, string, error) {
	if !f.lost {
		f.trusted[dir] = true
	}
	return true, "", nil
}

// harness wires a Service to fakes that the tests can inspect.
type harness struct {
	svc   *Service
	term  *fakeTerm
	procs *fakeProcs
	clock *fakeClock
	trust *fakeTrust
	dirs  map[string][]string
	risks map[string][]trust.Risk
}

// newHarness builds a device "mini" with roots "nexovia" (trusted, max 2
// repo servers) and "solo" (untrusted). /work/nexovia/genome and
// /work/nexovia/alpha are git repos. /work/nexovia holds them beside a non-git
// folder "scratch" and an invalid name "a b". The screens are fed to the
// terminal in order.
func newHarness(t *testing.T, screens ...string) *harness {
	t.Helper()
	cfg := config.Config{
		Device: "mini",
		Roots: []config.Root{
			{Name: "nexovia", Path: "/work/nexovia", Capacity: 4, MaxServers: 2},
			{Name: "solo", Path: "/work/solo", Capacity: 1},
		},
	}
	gits := map[string]bool{"/work/nexovia/genome": true, "/work/nexovia/alpha": true}
	h := &harness{
		term:  &fakeTerm{screens: screens},
		procs: &fakeProcs{pids: map[string][]int{}, counts: map[string]int{}},
		clock: &fakeClock{},
		trust: &fakeTrust{trusted: map[string]bool{
			"/work/nexovia":        true,
			"/work/nexovia/genome": true,
		}},
		dirs: map[string][]string{
			"/work/nexovia": {"genome", "scratch", "a b", "alpha"},
		},
		risks: map[string][]trust.Risk{},
	}
	isGit := target.IsGit(func(dir string) bool { return gits[dir] })
	h.svc = New(cfg, testHome, Deps{
		Term:  h.term,
		Procs: h.procs,
		Clock: h.clock,
		Trust: h.trust,
		IsGit: isGit,
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Dirs: func(dir string) ([]string, error) {
			return h.dirs[dir], nil
		},
		Risks: func(dir string) []trust.Risk {
			return h.risks[dir]
		},
	})
	return h
}

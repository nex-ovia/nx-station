package station

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/target"
)

const (
	repoSpec    = "nexovia/genome"
	repoServer  = "mini-nexovia/genome"
	repoWindow  = "nexovia__genome"
	repoPath    = "/work/nexovia/genome"
	trustPrompt = "Trust /work/nexovia/genome? [y/N]"
	readyScreen = "· Ready ·"
	startScreen = "starting…"
	exitScreen  = "[rc exited: 1]"
)

func TestAddNotTrusted(t *testing.T) {
	h := newHarness(t)
	_, err := h.svc.Add("solo")
	if !errors.Is(err, ErrNotTrusted) {
		t.Fatalf("err = %v, want ErrNotTrusted", err)
	}
	if len(h.term.started) != 0 {
		t.Errorf("started %d windows, want 0", len(h.term.started))
	}
}

func TestAddErrors(t *testing.T) {
	tests := []struct {
		name    string
		spec    string
		screens []string
		counts  map[string]int
		want    error
	}{
		{name: "unknown root", spec: "nope", want: config.ErrUnknownRoot},
		{name: "repo max servers reached", spec: repoSpec, counts: map[string]int{"mini-nexovia/": 2}, want: ErrMaxServers},
		{name: "trust prompt", spec: repoSpec, screens: []string{trustPrompt}, want: ErrNeedsTrust},
		{name: "server exited", spec: repoSpec, screens: []string{exitScreen}, want: ErrExited},
		{name: "connected then exited", spec: repoSpec, screens: []string{readyScreen, exitScreen}, want: ErrUnstable},
		{name: "connected without process", spec: repoSpec, screens: []string{readyScreen}, want: ErrUnstable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.screens...)
			if tc.counts != nil {
				h.procs.counts = tc.counts
			}
			_, err := h.svc.Add(tc.spec)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if errors.Is(tc.want, ErrMaxServers) && len(h.term.started) != 0 {
				t.Errorf("started %d windows, want 0", len(h.term.started))
			}
		})
	}
}

func TestAddTimesOut(t *testing.T) {
	h := newHarness(t, startScreen)
	_, err := h.svc.Add(repoSpec)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if len(h.clock.sleeps) != maxPolls {
		t.Errorf("slept %d times, want %d", len(h.clock.sleeps), maxPolls)
	}
}

func TestAddAlreadyConnected(t *testing.T) {
	h := newHarness(t, readyScreen)
	h.procs.pids[repoServer] = []int{7}
	out, err := h.svc.Add(repoSpec)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if out.Changed || out.State != host.Connected || !reflect.DeepEqual(out.PIDs, []int{7}) {
		t.Errorf("outcome = %+v, want unchanged connected server with pid 7", out)
	}
	if len(h.term.started) != 0 {
		t.Errorf("started %d windows, want 0", len(h.term.started))
	}
}

func TestAddRestartsServerStuckAtTrustPrompt(t *testing.T) {
	h := newHarness(t, trustPrompt, readyScreen)
	h.procs.pids[repoServer] = []int{42}
	out, err := h.svc.Add(repoSpec)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if !out.Changed {
		t.Errorf("Changed = false, want true")
	}
	if !reflect.DeepEqual(h.procs.interrupted, []int{42}) {
		t.Errorf("interrupted = %v, want [42]", h.procs.interrupted)
	}
	if !reflect.DeepEqual(h.term.killed, []string{repoWindow}) {
		t.Errorf("killed = %v, want [%s]", h.term.killed, repoWindow)
	}
	if len(h.term.started) != 1 {
		t.Errorf("started %d windows, want 1", len(h.term.started))
	}
}

func TestAddRootIgnoresMaxServers(t *testing.T) {
	h := newHarness(t, readyScreen)
	h.procs.counts["mini-nexovia/"] = 5
	h.term.onStart = func() { h.procs.pids["mini-nexovia"] = []int{9} }
	out, err := h.svc.Add("nexovia")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if !out.Changed {
		t.Errorf("Changed = false, want true")
	}
	want := startCall{window: "nexovia", dir: "/work/nexovia"}
	if len(h.term.started) != 1 || h.term.started[0].window != want.window || h.term.started[0].dir != want.dir {
		t.Errorf("started = %+v, want one window %q in %q", h.term.started, want.window, want.dir)
	}
}

func TestAddStartsRepoServer(t *testing.T) {
	h := newHarness(t, startScreen, readyScreen)
	h.term.onStart = func() { h.procs.pids[repoServer] = []int{101} }

	out, err := h.svc.Add(repoSpec)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	cmd, err := host.RCCommand(repoServer, target.SpawnWorktree, 4)
	if err != nil {
		t.Fatalf("RCCommand: %v", err)
	}
	wantStart := []startCall{{window: repoWindow, dir: repoPath, command: cmd}}
	if !reflect.DeepEqual(h.term.started, wantStart) {
		t.Errorf("started = %+v, want %+v", h.term.started, wantStart)
	}
	if !out.Changed || out.State != host.Connected || !reflect.DeepEqual(out.PIDs, []int{101}) {
		t.Errorf("outcome = %+v, want changed connected server with pid 101", out)
	}
	wantSleeps := []time.Duration{pollInterval, pollInterval, stableWait}
	if !reflect.DeepEqual(h.clock.sleeps, wantSleeps) {
		t.Errorf("sleeps = %v, want %v", h.clock.sleeps, wantSleeps)
	}
}

// A server running outside nx-station's tmux session is reported, not restarted.
func TestAddRunningOutsideTmux(t *testing.T) {
	h := newHarness(t)
	h.procs.pids["mini-nexovia"] = []int{99}
	h.term.captureErr = errors.New("can't find window")
	out, err := h.svc.Add("nexovia")
	if err != nil || out.Changed || len(h.term.started) != 0 || len(h.procs.interrupted) != 0 {
		t.Fatalf("out=%+v err=%v started=%v interrupted=%v", out, err, h.term.started, h.procs.interrupted)
	}
}

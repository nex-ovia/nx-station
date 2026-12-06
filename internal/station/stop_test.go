package station

import (
	"reflect"
	"testing"
	"time"
)

func TestStopRunningServer(t *testing.T) {
	h := newHarness(t)
	h.procs.pids[repoServer] = []int{1, 2}
	out, err := h.svc.Stop(repoSpec)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !out.Changed {
		t.Errorf("Changed = false, want true")
	}
	if !reflect.DeepEqual(h.procs.interrupted, []int{1, 2}) {
		t.Errorf("interrupted = %v, want [1 2]", h.procs.interrupted)
	}
	if !reflect.DeepEqual(h.term.killed, []string{repoWindow}) {
		t.Errorf("killed = %v, want [%s]", h.term.killed, repoWindow)
	}
	if !reflect.DeepEqual(h.clock.sleeps, []time.Duration{stopGrace}) {
		t.Errorf("sleeps = %v, want [%v]", h.clock.sleeps, stopGrace)
	}
}

func TestStopNotRunning(t *testing.T) {
	h := newHarness(t)
	out, err := h.svc.Stop(repoSpec)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if out.Changed {
		t.Errorf("Changed = true, want false")
	}
	if len(h.procs.interrupted) != 0 || len(h.term.killed) != 0 {
		t.Errorf("interrupted %v, killed %v; want nothing", h.procs.interrupted, h.term.killed)
	}
}

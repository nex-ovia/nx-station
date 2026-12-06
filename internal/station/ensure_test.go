package station

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestEnsureStartsOnlyDownRoots(t *testing.T) {
	h := newHarness(t, connectedScreen)
	h.svc.cfg.Roots[0].AlwaysOn = true
	h.svc.cfg.Roots[1].AlwaysOn = true
	h.trust.trusted["/work/solo"] = true
	h.procs.pids["mini-nexovia"] = []int{7}
	h.term.onStart = func() { h.procs.pids["mini-solo"] = []int{9} }

	started, err := h.svc.Ensure()
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if want := []string{"solo"}; !reflect.DeepEqual(started, want) {
		t.Fatalf("started = %v, want %v", started, want)
	}
	if len(h.term.started) != 1 || h.term.started[0].window != "solo" {
		t.Fatalf("StartWindow calls = %+v, want one call for solo", h.term.started)
	}
}

func TestEnsureContinuesPastFailure(t *testing.T) {
	h := newHarness(t, connectedScreen)
	h.svc.cfg.Roots[0].AlwaysOn = true
	h.svc.cfg.Roots[1].AlwaysOn = true
	h.term.onStart = func() { h.procs.pids["mini-nexovia"] = []int{7} }

	started, err := h.svc.Ensure()
	if want := []string{"nexovia"}; !reflect.DeepEqual(started, want) {
		t.Fatalf("started = %v, want %v", started, want)
	}
	if !errors.Is(err, ErrNotTrusted) {
		t.Fatalf("err = %v, want ErrNotTrusted", err)
	}
	if !strings.Contains(err.Error(), "solo") {
		t.Fatalf("err = %q, want it to name the failing root solo", err)
	}
}

package station

import (
	"errors"
	"reflect"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
)

const connectedScreen = "Remote Control ready\nConnected\n"

// specsOf returns the Spec of every row, in order.
func specsOf(rows []Server) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Spec)
	}
	return out
}

// rowFor returns the row whose Spec is spec, failing the test when it is absent.
func rowFor(t *testing.T, rows []Server, spec string) Server {
	t.Helper()
	for _, r := range rows {
		if r.Spec == spec {
			return r
		}
	}
	t.Fatalf("no row for %q in %v", spec, specsOf(rows))
	return Server{}
}

func TestListAllRootsInOrder(t *testing.T) {
	h := newHarness(t)
	rows, err := h.svc.List("")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"nexovia", "nexovia/alpha", "nexovia/genome", "solo"}
	if got := specsOf(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("specs = %v, want %v", got, want)
	}
	trusted := map[string]bool{"nexovia": true, "nexovia/alpha": false, "nexovia/genome": true, "solo": false}
	for spec, want := range trusted {
		if got := rowFor(t, rows, spec).Trusted; got != want {
			t.Errorf("%s Trusted = %v, want %v", spec, got, want)
		}
	}
	if got := rowFor(t, rows, "nexovia").Path; got != "/work/nexovia" {
		t.Errorf("root Path = %q, want /work/nexovia", got)
	}
}

func TestListFilterByRoot(t *testing.T) {
	h := newHarness(t)
	rows, err := h.svc.List("nexovia")
	if err != nil {
		t.Fatalf("List(nexovia): %v", err)
	}
	if got, want := specsOf(rows), []string{"nexovia", "nexovia/alpha", "nexovia/genome"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("specs = %v, want %v", got, want)
	}
	rows, err = h.svc.List("solo")
	if err != nil {
		t.Fatalf("List(solo): %v", err)
	}
	if got, want := specsOf(rows), []string{"solo"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("specs = %v, want %v", got, want)
	}
}

func TestListUnknownRoot(t *testing.T) {
	h := newHarness(t)
	_, err := h.svc.List("nope")
	if !errors.Is(err, config.ErrUnknownRoot) {
		t.Fatalf("err = %v, want config.ErrUnknownRoot", err)
	}
}

func TestListRunningRepoShowsState(t *testing.T) {
	h := newHarness(t, connectedScreen)
	h.procs.pids["mini-nexovia/genome"] = []int{42, 43}
	rows, err := h.svc.List("nexovia")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	repo := rowFor(t, rows, "nexovia/genome")
	if repo.State != host.Connected {
		t.Errorf("State = %q, want %q", repo.State, host.Connected)
	}
	if !reflect.DeepEqual(repo.PIDs, []int{42, 43}) {
		t.Errorf("PIDs = %v, want [42 43]", repo.PIDs)
	}
	if idle := rowFor(t, rows, "nexovia/alpha"); idle.State != "" || idle.PIDs != nil {
		t.Errorf("idle row = %+v, want empty State and PIDs", idle)
	}
}

func TestListCaptureErrorLeavesStateEmpty(t *testing.T) {
	h := newHarness(t)
	h.term.captureErr = errors.New("no such window")
	h.procs.pids["mini-nexovia"] = []int{7}
	rows, err := h.svc.List("nexovia")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	root := rowFor(t, rows, "nexovia")
	if root.State != "" {
		t.Errorf("State = %q, want empty after capture error", root.State)
	}
	if !reflect.DeepEqual(root.PIDs, []int{7}) {
		t.Errorf("PIDs = %v, want [7]", root.PIDs)
	}
}

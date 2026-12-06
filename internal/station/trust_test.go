package station

import (
	"bytes"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nex-ovia/nx-station/internal/trust"
)

// captureLogs points the harness service's logger at a buffer and returns it.
func captureLogs(h *harness) *bytes.Buffer {
	var buf bytes.Buffer
	h.svc.d.Log = slog.New(slog.NewTextHandler(&buf, nil))
	return &buf
}

func TestTrustUntrustedLogsRisksAndWaits(t *testing.T) {
	h := newHarness(t)
	logs := captureLogs(h)
	h.risks["/work/solo"] = []trust.Risk{
		{File: ".claude/settings.json", Kind: "allow", Value: "Bash(git:*)"},
		{File: ".claude/settings.local.json", Kind: "hook", Value: "PreToolUse"},
	}

	out, err := h.svc.Trust("solo")
	if err != nil {
		t.Fatalf("Trust: %v", err)
	}
	if !out.Changed {
		t.Fatalf("Changed = false, want true")
	}
	if n := strings.Count(logs.String(), "trust enables"); n != 2 {
		t.Errorf("%d \"trust enables\" warnings, want 2; logs: %s", n, logs)
	}
	if want := []time.Duration{trustRecheck}; !reflect.DeepEqual(h.clock.sleeps, want) {
		t.Errorf("sleeps = %v, want %v", h.clock.sleeps, want)
	}
	if !h.trust.trusted["/work/solo"] {
		t.Errorf("/work/solo not trusted after Trust")
	}
}

func TestTrustAlreadyTrustedIsNoop(t *testing.T) {
	h := newHarness(t)
	logs := captureLogs(h)
	h.risks["/work/nexovia"] = []trust.Risk{{File: ".claude/settings.json", Kind: "hook", Value: "Stop"}}

	out, err := h.svc.Trust("nexovia")
	if err != nil {
		t.Fatalf("Trust: %v", err)
	}
	if out.Changed {
		t.Errorf("Changed = true, want false")
	}
	if len(h.clock.sleeps) != 0 {
		t.Errorf("sleeps = %v, want none", h.clock.sleeps)
	}
	if strings.Contains(logs.String(), "trust enables") {
		t.Errorf("risks logged for an already trusted folder: %s", logs)
	}
}

func TestTrustOverwrittenFails(t *testing.T) {
	h := newHarness(t)
	h.trust.lost = true

	_, err := h.svc.Trust("solo")
	if !errors.Is(err, ErrTrustOverwritten) {
		t.Fatalf("err = %v, want ErrTrustOverwritten", err)
	}
	if want := []time.Duration{trustRecheck}; !reflect.DeepEqual(h.clock.sleeps, want) {
		t.Errorf("sleeps = %v, want %v", h.clock.sleeps, want)
	}
}

// Package station applies nx-station's rules for starting and stopping Remote
// Control servers. It reaches the machine only through the host ports and the
// TrustStore it is given, so every rule can be tested with fakes.
package station

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/target"
)

// Timing and capture sizes, named so the rules read as policy.
const (
	pollInterval  = 500 * time.Millisecond // wait between screen checks while starting
	maxPolls      = 40                     // 40 polls at pollInterval is a 20s start budget
	stableWait    = 2 * time.Second        // wait before rechecking a connected server
	stopGrace     = 2 * time.Second        // wait after SIGINT before the window is killed
	captureLines  = 40                     // scrollback lines read for each state check
	paneTailLines = 8                      // pane lines quoted in error messages
)

// Errors returned by Add. Callers match them with errors.Is.
var (
	ErrNotTrusted = errors.New("folder is not trusted")
	ErrMaxServers = errors.New("max_servers reached for root")
	ErrNeedsTrust = errors.New("server is waiting for the trust prompt")
	ErrExited     = errors.New("server exited")
	ErrUnstable   = errors.New("server connected, then stopped")
	ErrTimeout    = errors.New("server did not connect in time")
)

// TrustStore is the part of internal/trust the service needs. trust.Store satisfies it.
type TrustStore interface {
	IsTrusted(dir string) (bool, error)
	Trust(dir string) (changed bool, backup string, err error)
}

// Deps are the side-effect ports the service is built from.
type Deps struct {
	Term  host.Terminal
	Procs host.Procs
	Clock host.Clock
	Trust TrustStore
	IsGit target.IsGit
	Log   *slog.Logger
}

// Service applies nx-station's rules to one device's config.
type Service struct {
	cfg  config.Config
	home string
	d    Deps
}

// New returns a Service for cfg. A nil Deps.Log discards log events.
func New(cfg config.Config, home string, d Deps) *Service {
	if d.Log == nil {
		d.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Service{cfg: cfg, home: home, d: d}
}

// Outcome describes what Add or Stop did. Changed is false when the server
// was already in the requested state.
type Outcome struct {
	Server  string
	Window  string
	State   host.State
	PIDs    []int
	Changed bool
}

// screen captures the last captureLines lines of t's window and classifies them.
func (s *Service) screen(t target.Target) (string, host.State, error) {
	scr, err := s.d.Term.Capture(t.Window, captureLines)
	if err != nil {
		return "", "", fmt.Errorf("capture window %s: %w", t.Window, err)
	}
	return scr, host.PaneState(scr, t.Path), nil
}

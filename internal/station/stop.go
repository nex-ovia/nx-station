package station

import (
	"fmt"

	"github.com/nex-ovia/nx-station/internal/target"
)

// Stop interrupts every process of the server named by spec, waits stopGrace,
// then kills its window. A server with no processes yields Changed false and
// nothing is signalled or killed.
func (s *Service) Stop(spec string) (Outcome, error) {
	t, err := target.Resolve(s.cfg, s.home, spec, s.d.IsGit)
	if err != nil {
		return Outcome{}, err
	}
	return s.stopTarget(t)
}

// stopTarget is shared by Stop and by Add when it replaces a stuck server.
func (s *Service) stopTarget(t target.Target) (Outcome, error) {
	pids, err := s.d.Procs.ServerPIDs(t.Server)
	if err != nil {
		return Outcome{}, fmt.Errorf("find %s: %w", t.Server, err)
	}
	out := Outcome{Server: t.Server, Window: t.Window, PIDs: pids}
	if len(pids) == 0 {
		return out, nil
	}
	for _, pid := range pids {
		if err := s.d.Procs.Interrupt(pid); err != nil {
			return out, fmt.Errorf("interrupt pid %d: %w", pid, err)
		}
	}
	s.d.Clock.Sleep(stopGrace)
	if err := s.d.Term.KillWindow(t.Window); err != nil {
		return out, fmt.Errorf("kill window %s: %w", t.Window, err)
	}
	out.Changed = true
	s.d.Log.Info("stopped", "server", t.Server, "window", t.Window, "pids", pids)
	return out, nil
}

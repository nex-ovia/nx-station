package station

import (
	"errors"
	"fmt"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/target"
)

// Ensure starts every AlwaysOn root whose server has no process. It continues
// past failures, so one broken root does not block the others. It returns the
// names of the roots it started and errors.Join of all failures, each wrapped
// with its root name.
func (s *Service) Ensure() (started []string, err error) {
	var errs []error
	for _, r := range s.cfg.Roots {
		if !r.AlwaysOn {
			continue
		}
		ok, err := s.ensureRoot(r)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r.Name, err))
			continue
		}
		if ok {
			started = append(started, r.Name)
		}
	}
	return started, errors.Join(errs...)
}

// ensureRoot starts r's server when it has no process. It reports whether it started one.
func (s *Service) ensureRoot(r config.Root) (bool, error) {
	t, err := target.Resolve(s.cfg, s.home, r.Name, s.d.IsGit)
	if err != nil {
		return false, err
	}
	pids, err := s.d.Procs.ServerPIDs(t.Server)
	if err != nil {
		return false, fmt.Errorf("find %s: %w", t.Server, err)
	}
	if len(pids) > 0 {
		return false, nil
	}
	if _, err := s.Add(r.Name); err != nil {
		return false, err
	}
	return true, nil
}

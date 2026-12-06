package station

import (
	"fmt"

	"github.com/nex-ovia/nx-station/internal/target"
)

// Trust marks the folder of spec as trusted. Before it writes, it logs a Warn
// for every permission or hook that the folder's project settings pre-approve,
// since trusting the folder enables them. A folder that is already trusted is
// left alone and reported with Changed false. After the write it waits
// trustRecheck, because a running Claude session can rewrite the config file
// and undo the change; if the folder is no longer trusted, it fails with
// ErrTrustOverwritten.
func (s *Service) Trust(spec string) (Outcome, error) {
	t, err := target.Resolve(s.cfg, s.home, spec, s.d.IsGit)
	if err != nil {
		return Outcome{}, err
	}
	trusted, err := s.d.Trust.IsTrusted(t.Path)
	if err != nil {
		return Outcome{}, fmt.Errorf("check trust for %s: %w", t.Path, err)
	}
	if trusted {
		return Outcome{Server: t.Server, Window: t.Window}, nil
	}
	s.logRisks(t.Path)
	changed, backup, err := s.d.Trust.Trust(t.Path)
	if err != nil {
		return Outcome{}, fmt.Errorf("trust %s: %w", t.Path, err)
	}
	if !changed {
		return Outcome{Server: t.Server, Window: t.Window}, nil
	}
	s.d.Clock.Sleep(trustRecheck)
	trusted, err = s.d.Trust.IsTrusted(t.Path)
	if err != nil {
		return Outcome{}, fmt.Errorf("re-check trust for %s: %w", t.Path, err)
	}
	if !trusted {
		return Outcome{}, fmt.Errorf("%w: %s", ErrTrustOverwritten, t.Path)
	}
	s.d.Log.Info("trusted", "path", t.Path, "backup", backup)
	return Outcome{Server: t.Server, Window: t.Window, Changed: true}, nil
}

// logRisks logs one Warn per permission or hook that dir's project settings pre-approve.
func (s *Service) logRisks(dir string) {
	for _, r := range s.d.Risks(dir) {
		s.d.Log.Warn("trust enables", "path", dir, "file", r.File, "kind", r.Kind, "value", r.Value)
	}
}

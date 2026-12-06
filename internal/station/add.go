package station

import (
	"fmt"

	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/target"
)

// Add starts the server for spec ("root" or "root/repo"). A server that is
// already connected is left alone and reported with Changed false. A server
// stuck at the trust prompt is stopped and restarted.
func (s *Service) Add(spec string) (Outcome, error) {
	t, err := target.Resolve(s.cfg, s.home, spec, s.d.IsGit)
	if err != nil {
		return Outcome{}, err
	}
	if err := s.checkTrusted(t, spec); err != nil {
		return Outcome{}, err
	}
	out, done, err := s.reuseRunning(t)
	if err != nil || done {
		return out, err
	}
	if err := s.enforceMax(t); err != nil {
		return Outcome{}, err
	}
	if err := s.launch(t); err != nil {
		return Outcome{}, err
	}
	return s.waitConnected(t)
}

// checkTrusted fails with ErrNotTrusted unless t's folder is trusted.
func (s *Service) checkTrusted(t target.Target, spec string) error {
	ok, err := s.d.Trust.IsTrusted(t.Path)
	if err != nil {
		return fmt.Errorf("check trust for %s: %w", t.Path, err)
	}
	if !ok {
		return fmt.Errorf("%w: %s (run: nx-station trust %s)", ErrNotTrusted, t.Path, spec)
	}
	return nil
}

// reuseRunning handles a server that already has processes. It returns
// done=true with the running outcome when the server is past the trust
// prompt. When it is stuck at the prompt, it stops the server and returns
// done=false so Add restarts it.
func (s *Service) reuseRunning(t target.Target) (Outcome, bool, error) {
	pids, err := s.d.Procs.ServerPIDs(t.Server)
	if err != nil {
		return Outcome{}, false, fmt.Errorf("find %s: %w", t.Server, err)
	}
	if len(pids) == 0 {
		return Outcome{}, false, nil
	}
	_, state, err := s.screen(t)
	if err != nil {
		// Running, but not in our tmux session (e.g. started by hand): leave it alone.
		s.d.Log.Warn("running outside nx-station", "server", t.Server, "pids", pids, "err", err)
		return Outcome{Server: t.Server, Window: t.Window, PIDs: pids}, true, nil
	}
	if state != host.NeedsTrust {
		return Outcome{Server: t.Server, Window: t.Window, State: state, PIDs: pids}, true, nil
	}
	_, err = s.stopTarget(t)
	return Outcome{}, false, err
}

// enforceMax refuses a repo server when its root already runs max_servers
// repo servers. Root servers are not counted.
func (s *Service) enforceMax(t target.Target) error {
	if t.Repo == "" || t.Root.MaxServers <= 0 {
		return nil
	}
	prefix := s.cfg.Device + "-" + t.Root.Name + "/"
	running, err := s.d.Procs.CountPrefix(prefix)
	if err != nil {
		return fmt.Errorf("count servers under %s: %w", prefix, err)
	}
	if running >= t.Root.MaxServers {
		return fmt.Errorf("%w: %s (%d running, max %d); stop one first",
			ErrMaxServers, t.Root.Name, running, t.Root.MaxServers)
	}
	return nil
}

// launch starts the server's command in a new tmux window.
func (s *Service) launch(t target.Target) error {
	cmd, err := host.RCCommand(t.Server, t.Spawn, t.Root.Capacity)
	if err != nil {
		return err
	}
	if err := s.d.Term.StartWindow(t.Window, t.Path, cmd); err != nil {
		return fmt.Errorf("start window %s: %w", t.Window, err)
	}
	return nil
}

// waitConnected polls t's window until the server reports Connected, exits,
// or asks for trust, giving up after maxPolls polls.
func (s *Service) waitConnected(t target.Target) (Outcome, error) {
	for i := 0; i < maxPolls; i++ {
		s.d.Clock.Sleep(pollInterval)
		scr, state, err := s.screen(t)
		if err != nil {
			return Outcome{}, err
		}
		switch state {
		case host.Exited:
			return Outcome{}, fmt.Errorf("%w: %s | pane: %s",
				ErrExited, t.Server, host.LastLines(scr, paneTailLines))
		case host.NeedsTrust:
			return Outcome{}, fmt.Errorf("%w: %s", ErrNeedsTrust, t.Server)
		case host.Connected:
			return s.confirmConnected(t)
		}
	}
	return Outcome{}, fmt.Errorf("%w: %s after %s", ErrTimeout, t.Server, maxPolls*pollInterval)
}

// confirmConnected rechecks a Connected server after stableWait. It succeeds
// only if the screen still shows Connected and the server has a process.
func (s *Service) confirmConnected(t target.Target) (Outcome, error) {
	s.d.Clock.Sleep(stableWait)
	scr, state, err := s.screen(t)
	if err != nil {
		return Outcome{}, err
	}
	pids, err := s.d.Procs.ServerPIDs(t.Server)
	if err != nil {
		return Outcome{}, fmt.Errorf("find %s: %w", t.Server, err)
	}
	if state != host.Connected || len(pids) == 0 {
		return Outcome{}, fmt.Errorf("%w: %s | pane: %s",
			ErrUnstable, t.Server, host.LastLines(scr, paneTailLines))
	}
	s.d.Log.Info("started", "server", t.Server, "window", t.Window, "path", t.Path,
		"spawn", t.Spawn, "capacity", t.Root.Capacity, "pids", pids)
	return Outcome{Server: t.Server, Window: t.Window, State: state, PIDs: pids, Changed: true}, nil
}

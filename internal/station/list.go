package station

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/target"
)

// Server is one row of List.
type Server struct {
	Spec    string // "root" or "root/repo"
	Server  string // claude rc --name
	Path    string
	Trusted bool
	State   host.State // "" when not running
	PIDs    []int
}

// List returns the root server and one row per direct subdirectory that is a git
// repo and a valid name, for every root, or only rootName when it is non-empty.
// An unknown rootName fails with config.ErrUnknownRoot. State comes from the
// pane only when the server has PIDs, and a capture error leaves State empty.
// Rows come in config order, the root row first, then repos sorted by name.
func (s *Service) List(rootName string) ([]Server, error) {
	roots, err := s.rootsNamed(rootName)
	if err != nil {
		return nil, err
	}
	var out []Server
	for _, r := range roots {
		specs, err := s.specsFor(r)
		if err != nil {
			return nil, err
		}
		for _, spec := range specs {
			row, err := s.serverRow(spec)
			if err != nil {
				return nil, err
			}
			out = append(out, row)
		}
	}
	return out, nil
}

// rootsNamed returns every root when name is empty, else the single named root.
func (s *Service) rootsNamed(name string) ([]config.Root, error) {
	if name == "" {
		return s.cfg.Roots, nil
	}
	_, r := s.cfg.FindRoot(name)
	if r == nil {
		return nil, fmt.Errorf("%w: %s", config.ErrUnknownRoot, name)
	}
	return []config.Root{*r}, nil
}

// specsFor returns r's root spec followed by "root/repo" specs for each valid
// direct subdirectory that is a git repo, sorted by name.
func (s *Service) specsFor(r config.Root) ([]string, error) {
	rootPath := config.Expand(r.Path, s.home)
	dirs, err := s.d.Dirs(rootPath)
	if err != nil {
		return nil, fmt.Errorf("read root %s: %w", r.Name, err)
	}
	var repos []string
	for _, name := range dirs {
		if config.ValidName(name) && s.d.IsGit(filepath.Join(rootPath, name)) {
			repos = append(repos, name)
		}
	}
	sort.Strings(repos)
	specs := []string{r.Name}
	for _, name := range repos {
		specs = append(specs, r.Name+"/"+name)
	}
	return specs, nil
}

// serverRow builds the List row for spec.
func (s *Service) serverRow(spec string) (Server, error) {
	t, err := target.Resolve(s.cfg, s.home, spec, s.d.IsGit)
	if err != nil {
		return Server{}, err
	}
	trusted, err := s.d.Trust.IsTrusted(t.Path)
	if err != nil {
		return Server{}, fmt.Errorf("check trust for %s: %w", t.Path, err)
	}
	row := Server{Spec: spec, Server: t.Server, Path: t.Path, Trusted: trusted}
	row.PIDs, err = s.d.Procs.ServerPIDs(t.Server)
	if err != nil {
		return Server{}, fmt.Errorf("find %s: %w", t.Server, err)
	}
	if len(row.PIDs) == 0 {
		return row, nil
	}
	if _, state, err := s.screen(t); err == nil {
		row.State = state
	}
	return row, nil
}

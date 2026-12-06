// Package target resolves "root" or "root/repo" specs into Remote Control server targets.
package target

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nex-ovia/nx-station/internal/config"
)

// Spawn modes passed to `claude remote-control --spawn`.
const (
	// SpawnSameDir runs sessions in the server's own folder.
	SpawnSameDir = "same-dir"
	// SpawnWorktree runs each session in an isolated git worktree.
	SpawnWorktree = "worktree"
)

// Separators and markers used to build names and paths.
const (
	specSep   = "/"
	windowSep = "__"
	gitDir    = ".git"
)

// ErrNotGitRepo is returned when a repo target's folder is not a git work tree.
var ErrNotGitRepo = errors.New("not a git repo")

// Target is one Remote Control server: a root, or a repo inside a root.
type Target struct {
	Root   config.Root
	Repo   string // "" means the root folder itself
	Path   string // absolute folder the server runs in
	Server string // claude rc --name: "<device>-<root>" or "<device>-<root>/<repo>"
	Window string // tmux window: "<root>" or "<root>__<repo>"
	Spawn  string // SpawnWorktree if Path is a git repo, else SpawnSameDir
}

// IsGit reports whether dir is a git work tree. Injected so Resolve stays pure.
type IsGit func(dir string) bool

// Resolve parses "root" or "root/repo" (exactly one optional slash).
// Errors (wrap sentinels with the offending value via %w):
//   - empty spec, more than one "/", or root/repo failing config.ValidName -> config.ErrInvalidName
//   - root not in cfg -> config.ErrUnknownRoot
//   - repo given but Path not a git repo -> ErrNotGitRepo
//
// Root path is config.Expand(root.Path, home). Repo path = filepath.Join(rootPath, repo).
// A repo target always uses SpawnWorktree.
func Resolve(cfg config.Config, home, spec string, isGit IsGit) (Target, error) {
	if spec == "" {
		return Target{}, fmt.Errorf("%w: empty spec", config.ErrInvalidName)
	}
	if strings.Count(spec, specSep) > 1 {
		return Target{}, fmt.Errorf("%w: %q has more than one %q", config.ErrInvalidName, spec, specSep)
	}
	rootName, repo, hasRepo := strings.Cut(spec, specSep)
	if !config.ValidName(rootName) {
		return Target{}, fmt.Errorf("%w: %q", config.ErrInvalidName, rootName)
	}
	if hasRepo && !config.ValidName(repo) {
		return Target{}, fmt.Errorf("%w: %q", config.ErrInvalidName, repo)
	}

	_, root := cfg.FindRoot(rootName)
	if root == nil {
		return Target{}, fmt.Errorf("%w: %q", config.ErrUnknownRoot, rootName)
	}

	rootPath := config.Expand(root.Path, home)
	t := Target{
		Root:   *root,
		Path:   rootPath,
		Server: cfg.Device + "-" + rootName,
		Window: rootName,
	}
	if hasRepo {
		t.Repo = repo
		t.Path = filepath.Join(rootPath, repo)
		t.Server += specSep + repo
		t.Window += windowSep + repo
		if !isGit(t.Path) {
			return Target{}, fmt.Errorf("%w: %s", ErrNotGitRepo, t.Path)
		}
		t.Spawn = SpawnWorktree
		return t, nil
	}

	t.Spawn = SpawnSameDir
	if isGit(t.Path) {
		t.Spawn = SpawnWorktree
	}
	return t, nil
}

// OSIsGit is the real IsGit: true if dir/.git exists (file or dir).
func OSIsGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, gitDir))
	return err == nil
}

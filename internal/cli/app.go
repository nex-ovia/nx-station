package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/logx"
	"github.com/nex-ovia/nx-station/internal/station"
	"github.com/nex-ovia/nx-station/internal/target"
	"github.com/nex-ovia/nx-station/internal/trust"
)

const (
	tmuxSession   = "rc"     // hidden tmux session that holds the server windows
	fallbackName  = "device" // device name when the hostname gives none
	runIDBytes    = 3        // 3 random bytes is the 6-hex-char run id in each log line
	claudeJSONRel = ".claude.json"
)

// Env is everything the CLI takes from the outside world. Tests inject temp
// dirs and fakes; production fills it from the real machine.
type Env struct {
	Home     string
	Hostname string // os.Hostname() in production
	UID      int
	GOOS     string
	TTY      bool // stdin is a terminal
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	Exec     host.Exec                         // host.OSExec in production
	LookPath func(name string) (string, error) // exec.LookPath when nil
	Version  string
	// Executable is the path of the running binary (os.Executable in production);
	// setup copies it into place when no nx-station is on the PATH.
	Executable string
}

// ConfigPath returns <Home>/.config/nx-station/config.toml.
func (e Env) ConfigPath() string {
	return filepath.Join(e.Home, ".config", "nx-station", "config.toml")
}

// DefaultDevice returns the lowercase first label of Hostname, slugged to a valid
// name, or "device" when nothing is left.
func (e Env) DefaultDevice() string {
	if d := config.Slug(strings.Split(e.Hostname, ".")[0]); config.ValidName(d) {
		return d
	}
	return fallbackName
}

// App is one CLI invocation: the environment, the loaded config and the run log.
type App struct {
	Env
	Cfg config.Config
	Log *logx.Logger
}

// NewApp loads the config, defaulting the device name from the hostname. When
// logging is true it opens the run log in LogDir, tagged with a fresh run id, cmd
// and device; if the log cannot be opened it logs to nowhere instead. When logging
// is false (the log command) Log discards everything.
func NewApp(env Env, cmd string, logging bool) (*App, error) {
	cfg, err := config.Load(env.ConfigPath(), env.DefaultDevice())
	if err != nil {
		return nil, err
	}
	a := &App{Env: env, Cfg: cfg, Log: logx.Discard()}
	if !logging {
		return a, nil
	}
	runID, err := newRunID()
	if err != nil {
		return nil, err
	}
	if lg, err := logx.Open(a.LogDir(), runID, cmd, cfg.Device); err == nil {
		a.Log = lg
		a.Log.Info("run start", "pid", os.Getpid())
	}
	return a, nil
}

// newRunID returns a random run id of 6 hex characters.
func newRunID() (string, error) {
	b := make([]byte, runIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("run id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// LogDir is where the run log lives: the configured log_dir, else the "_logs"
// folder inside the first always-on root (so the claude.ai file viewer can open
// it), else ~/.local/state/nx-station.
func (a *App) LogDir() string {
	if a.Cfg.LogDir != "" {
		return config.Expand(a.Cfg.LogDir, a.Home)
	}
	for _, r := range a.Cfg.Roots {
		if r.AlwaysOn {
			return filepath.Join(config.Expand(r.Path, a.Home), "_logs")
		}
	}
	return filepath.Join(a.Home, ".local", "state", "nx-station")
}

// LogPath is the event log file inside LogDir.
func (a *App) LogPath() string {
	return filepath.Join(a.LogDir(), logx.FileName)
}

// Service builds the station service from the real adapters: tmux, pgrep,
// syscall.Kill, the wall clock, the ~/.claude.json trust store and the filesystem.
func (a *App) Service() *station.Service {
	d := station.Deps{
		Term:  host.Tmux{Session: tmuxSession, Exec: a.Exec},
		Procs: host.Pgrep{Exec: a.Exec, Kill: syscall.Kill},
		Clock: host.RealClock{},
		Trust: trust.Store{Path: filepath.Join(a.Home, claudeJSONRel)},
		IsGit: target.OSIsGit,
		Dirs:  subdirs,
		Risks: trust.Risks,
		Log:   a.Log.Logger,
	}
	return station.New(a.Cfg, a.Home, d)
}

// subdirs returns the names of dir's direct subdirectories.
func subdirs(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Save validates c against Home, writes it to ConfigPath and makes it a.Cfg.
// An invalid config is rejected before anything is written.
func (a *App) Save(c config.Config) error {
	if err := c.Validate(a.Home); err != nil {
		return err
	}
	if err := config.Save(a.ConfigPath(), c); err != nil {
		return err
	}
	a.Cfg = c
	return nil
}

// Done logs msg at INFO with attrs, then prints msg on one stdout line, followed
// by the log link when the run has a log file.
func (a *App) Done(msg string, attrs ...any) {
	a.Log.Info(msg, attrs...)
	line := msg
	if link := a.Log.Link(); link != "" {
		line += "  " + link
	}
	_, _ = fmt.Fprintln(a.Stdout, line)
}

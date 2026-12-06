// Package config loads, validates and saves the nx-station TOML config.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// SchemaVersion is the current on-disk config schema version.
const SchemaVersion = 1

// Limits enforced by Validate.
const (
	MaxNameLen  = 64 // device, root and repo names
	MaxCapacity = 32 // concurrent sessions per server (claude rc --capacity)
	MaxServers  = 16 // repo servers per root
)

// Root is a named folder under which Remote Control servers run.
type Root struct {
	Name       string `toml:"name"`
	Path       string `toml:"path"`
	Capacity   int    `toml:"capacity"`
	MaxServers int    `toml:"max_servers"`
	AlwaysOn   bool   `toml:"always_on"`
	Project    string `toml:"project,omitempty"`
}

// Kit is this device's choice of what it shares and receives. Empty means nothing either way.
type Kit struct {
	Repo      string   `toml:"repo,omitempty"`      // git URL of the private kit repo (SSH)
	Publish   []string `toml:"publish,omitempty"`   // item names this device publishes
	Subscribe []string `toml:"subscribe,omitempty"` // scopes ("personal","work") or item names this device receives
	Targets   []string `toml:"targets,omitempty"`   // tools to render for: "claude", "cursor"; empty = ["claude"]
}

// Config is the top-level nx-station configuration.
type Config struct {
	SchemaVersion int      `toml:"schema_version"`
	Device        string   `toml:"device"`
	LogDir        string   `toml:"log_dir,omitempty"`
	Projects      []string `toml:"projects,omitempty"`
	Roots         []Root   `toml:"root"`
	Kit           Kit      `toml:"kit,omitempty"`
}

// KitTargets returns c.Kit.Targets, or ["claude"] when empty.
func (c Config) KitTargets() []string {
	if len(c.Kit.Targets) == 0 {
		return []string{"claude"}
	}
	return c.Kit.Targets
}

var (
	// ErrUnknownRoot is returned when a named root does not exist.
	ErrUnknownRoot = errors.New("unknown root")
	// ErrInvalidName is returned for names failing ValidName.
	ErrInvalidName = errors.New("invalid name")
	// ErrNewerSchema is returned when the file's schema_version is newer than supported.
	ErrNewerSchema = errors.New("config written by a newer nx-station")
)

var nameRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ValidName reports whether s matches ^[A-Za-z0-9._-]+$ with length 1..MaxNameLen
// and is not "." or ".." (names become path elements).
func ValidName(s string) bool {
	return s != "." && s != ".." && len(s) >= 1 && len(s) <= MaxNameLen && nameRE.MatchString(s)
}

// Expand replaces a leading "~/" (or exact "~") with home.
func Expand(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// Validate checks names, uniqueness, paths and limits.
func (c Config) Validate(home string) error {
	if !ValidName(c.Device) {
		return fmt.Errorf("%w: %q", ErrInvalidName, c.Device)
	}
	seen := make(map[string]bool, len(c.Roots))
	for _, r := range c.Roots {
		if seen[r.Name] {
			return fmt.Errorf("duplicate root %q", r.Name)
		}
		seen[r.Name] = true
		if err := r.validate(home); err != nil {
			return err
		}
	}
	return c.Kit.validate()
}

func (k Kit) validate() error {
	seen := make(map[string]bool, len(k.Targets))
	for _, t := range k.Targets {
		if t != "claude" && t != "cursor" {
			return fmt.Errorf("kit.targets: unknown %q", t)
		}
		if seen[t] {
			return fmt.Errorf("kit.targets: duplicate %q", t)
		}
		seen[t] = true
	}
	if err := checkNames("kit.publish", k.Publish); err != nil {
		return err
	}
	return checkNames("kit.subscribe", k.Subscribe)
}

// checkNames rejects entries failing ValidName and duplicate entries; "personal"
// and "work" are valid names, so scope words need no special case.
func checkNames(field string, items []string) error {
	seen := make(map[string]bool, len(items))
	for _, s := range items {
		if !ValidName(s) {
			return fmt.Errorf("%s: %w: %q", field, ErrInvalidName, s)
		}
		if seen[s] {
			return fmt.Errorf("%s: duplicate %q", field, s)
		}
		seen[s] = true
	}
	return nil
}

func (r Root) validate(home string) error {
	var err error
	switch {
	case !ValidName(r.Name):
		err = fmt.Errorf("%w: %q", ErrInvalidName, r.Name)
	case r.Path == "":
		err = fmt.Errorf("root %q: empty path", r.Name)
	case !filepath.IsAbs(Expand(r.Path, home)):
		err = fmt.Errorf("root %q: path %q is not absolute", r.Name, r.Path)
	case r.Capacity < 1 || r.Capacity > MaxCapacity:
		err = fmt.Errorf("root %q: capacity %d out of range 1..%d", r.Name, r.Capacity, MaxCapacity)
	case r.MaxServers < 0 || r.MaxServers > MaxServers:
		err = fmt.Errorf("root %q: max_servers %d out of range 0..%d", r.Name, r.MaxServers, MaxServers)
	}
	return err
}

// FindRoot returns the index and a pointer into c.Roots, or -1, nil.
func (c *Config) FindRoot(name string) (int, *Root) {
	for i := range c.Roots {
		if c.Roots[i].Name == name {
			return i, &c.Roots[i]
		}
	}
	return -1, nil
}

// Load reads path. A missing file yields a zero Config at SchemaVersion.
// An absent schema_version is migrated to 1; a newer one returns ErrNewerSchema.
// Unknown keys are an error (catches typos). An empty Device defaults to defaultDevice.
func Load(path, defaultDevice string) (Config, error) {
	var c Config
	md, err := toml.DecodeFile(path, &c)
	switch {
	case errors.Is(err, os.ErrNotExist):
		c = Config{}
	case err != nil:
		return Config{}, fmt.Errorf("load %s: %w", path, err)
	case len(md.Undecoded()) > 0:
		return Config{}, fmt.Errorf("load %s: unknown keys %v", path, md.Undecoded())
	}
	if c.SchemaVersion > SchemaVersion {
		return Config{}, fmt.Errorf("%w: schema_version %d > %d", ErrNewerSchema, c.SchemaVersion, SchemaVersion)
	}
	c.SchemaVersion = SchemaVersion
	if c.Device == "" {
		c.Device = defaultDevice
	}
	return c, nil
}

// Save writes c atomically (tmp file 0600 in a 0700 dir, then rename).
func Save(path string, c Config) error {
	c.SchemaVersion = SchemaVersion
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) // #nosec G304 -- tmp is the config path + ".tmp" under the nx-station config dir, not user input
	if err != nil {
		return err
	}
	if err := toml.NewEncoder(f).Encode(c); err != nil {
		_ = f.Close()      // already failing; the encode error is the one to report
		_ = os.Remove(tmp) // best-effort cleanup of the partial temp file
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp) // best-effort cleanup of the partial temp file
		return err
	}
	return os.Rename(tmp, path)
}

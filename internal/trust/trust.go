// Package trust marks a folder as trusted in Claude Code's global config file
// (~/.claude.json) by setting projects[<dir>].hasTrustDialogAccepted, changing
// nothing else. It is a stdlib-only port of the jq-based prototype trust().
package trust

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Key is the documented per-project trust flag in ~/.claude.json: projects[<abs dir>].hasTrustDialogAccepted
const Key = "hasTrustDialogAccepted"

var (
	// ErrShrink is returned when re-encoding would lose more than half the file; nothing is written.
	ErrShrink = errors.New("refusing to write: result is smaller than half the original")
	// ErrNotObject is returned when the config file's top level is not a JSON object.
	ErrNotObject = errors.New("~/.claude.json is not a JSON object")
)

// Store edits one Claude Code global config file.
type Store struct {
	Path string           // usually ~/.claude.json
	Now  func() time.Time // injected for the backup name; nil means time.Now
}

// IsTrusted reports whether projects[dir] has Key set to true.
// A missing config file means not trusted.
func (s Store) IsTrusted(dir string) (bool, error) {
	orig, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	d, err := parse(orig, dir)
	if err != nil {
		return false, err
	}
	return isTrue(d.project[Key]), nil
}

// Trust sets projects[dir][Key] to true and changes nothing else in the file.
// It reports changed=false and writes nothing when dir is already trusted.
// Every other value is kept as raw JSON, so numbers and nesting survive unchanged.
// It refuses with ErrShrink when the new file would be under half the original size,
// backs up the original to <file>.bak.<timestamp> (never overwriting a backup),
// writes through a symlinked Path, and keeps the file's permission bits.
func (s Store) Trust(dir string) (changed bool, backup string, err error) {
	path, err := filepath.EvalSymlinks(s.Path)
	if err != nil {
		return false, "", err
	}
	orig, err := os.ReadFile(path)
	if err != nil {
		return false, "", err
	}
	d, err := parse(orig, dir)
	if err != nil || isTrue(d.project[Key]) {
		return false, "", err
	}
	out, err := d.withTrust(dir)
	if err != nil {
		return false, "", err
	}
	if len(out) < len(orig)/2 {
		return false, "", ErrShrink
	}
	backup = path + ".bak." + s.now().Format(backupStamp)
	if err := createExclusive(backup, orig); err != nil {
		return false, "", err
	}
	if err := replaceAtomic(path, out); err != nil {
		return false, "", err
	}
	return true, backup, nil
}

// backupStamp has nanoseconds so two trusts in one second get distinct backups.
const backupStamp = "20060102-150405.000000000"

func (s Store) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// doc is ~/.claude.json decoded only along the path Trust touches.
type doc struct {
	top, projects, project map[string]json.RawMessage
}

// parse decodes the top object, its "projects" object and projects[dir], creating empty maps when absent.
func parse(orig []byte, dir string) (doc, error) {
	var d doc
	var err error
	if d.top, err = decodeObject(orig); err != nil || d.top == nil {
		return d, ErrNotObject
	}
	if d.projects, err = decodeObject(d.top["projects"]); err != nil {
		return d, fmt.Errorf("projects: %w", err)
	}
	if d.project, err = decodeObject(d.projects[dir]); err != nil {
		return d, fmt.Errorf("projects[%q]: %w", dir, err)
	}
	if d.projects == nil {
		d.projects = map[string]json.RawMessage{}
	}
	if d.project == nil {
		d.project = map[string]json.RawMessage{}
	}
	return d, nil
}

// withTrust returns the whole file re-encoded with projects[dir][Key] = true.
func (d doc) withTrust(dir string) ([]byte, error) {
	d.project[Key] = json.RawMessage("true")
	raw, err := encode(d.project, false)
	if err != nil {
		return nil, err
	}
	d.projects[dir] = raw
	if raw, err = encode(d.projects, false); err != nil {
		return nil, err
	}
	d.top["projects"] = raw
	return encode(d.top, true)
}

// Risk is something a trusted folder's project settings pre-approve.
type Risk struct {
	File  string // ".claude/settings.json" or ".claude/settings.local.json"
	Kind  string // "allow" or "hook"
	Value string // the allow rule, or the hook event name
}

// Risks lists permissions.allow entries and hooks keys from dir/.claude/settings.json and
// settings.local.json (missing or invalid files are skipped). Sorted by File, Kind, Value.
func Risks(dir string) []Risk {
	var out []Risk
	for _, f := range []string{"settings.json", "settings.local.json"} {
		name := ".claude/" + f
		b, err := os.ReadFile(filepath.Join(dir, ".claude", f)) // #nosec G304 -- path is dir/.claude/<fixed settings name>, dir from the user's home, not user input
		if err != nil {
			continue
		}
		var st struct {
			Permissions struct {
				Allow []string `json:"allow"`
			} `json:"permissions"`
			Hooks map[string]json.RawMessage `json:"hooks"`
		}
		if json.Unmarshal(b, &st) != nil {
			continue
		}
		for _, r := range st.Permissions.Allow {
			out = append(out, Risk{File: name, Kind: "allow", Value: r})
		}
		for h := range st.Hooks {
			out = append(out, Risk{File: name, Kind: "hook", Value: h})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Value < b.Value
	})
	return out
}

// decodeObject parses raw as a JSON object, keeping member values raw so they re-encode unchanged.
// Empty input and JSON null yield a nil map with no error.
func decodeObject(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, errors.New("not a JSON object")
	}
	return m, nil
}

// isTrue reports whether raw is the JSON literal true.
func isTrue(raw json.RawMessage) bool {
	var v bool
	return json.Unmarshal(raw, &v) == nil && v
}

// encode marshals v without HTML escaping (so <, > and & stay as written);
// indent adds 2-space indentation and a trailing newline, as Claude Code writes the file.
func encode(v any, indent bool) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if indent {
		e.SetIndent("", "  ")
	}
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	if !indent {
		return bytes.TrimRight(b.Bytes(), "\n"), nil
	}
	return b.Bytes(), nil
}

// createExclusive writes data to a new file (mode 0600); it fails if name exists.
func createExclusive(name string, data []byte) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- name is a settings path built from the user's home, not user input
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close() // already failing; the write error is the one to report
		return err
	}
	return f.Close()
}

// replaceAtomic replaces path with data via a temp file and rename, keeping path's permission bits.
func replaceAtomic(path string, data []byte) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	err = os.WriteFile(tmp, data, fi.Mode().Perm()) // #nosec G703 -- path is the user's settings file under home; tmp is path + ".tmp", not user input
	if err == nil {
		err = os.Chmod(tmp, fi.Mode().Perm()) // WriteFile's mode is subject to umask
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup of the temp file
	}
	return err
}

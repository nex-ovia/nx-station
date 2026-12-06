// Package skill embeds the nx-station Claude Code skill and installs it into
// a user's Claude skills directory.
package skill

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	_ "embed"
)

//go:embed SKILL.md
var content string

// Name is the skill directory name under ~/.claude/skills.
const Name = "nx-station"

// Content returns the embedded SKILL.md.
func Content() string {
	return content
}

// Path returns the installed SKILL.md location under home.
func Path(home string) string {
	return filepath.Join(home, ".claude", "skills", Name, "SKILL.md")
}

// Install writes Content to Path(home). It reports changed=false and writes
// nothing when the file already holds identical content.
func Install(home string) (changed bool, err error) {
	path := Path(home)
	same, err := matches(path)
	if err != nil || same {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- skill dir must be world-readable
		return false, err
	}
	if err := writeAtomic(path, []byte(content)); err != nil {
		return false, err
	}
	return true, nil
}

// Uninstall removes the skill directory under home. A missing directory is
// not an error.
func Uninstall(home string) error {
	return os.RemoveAll(filepath.Dir(Path(home)))
}

// matches reports whether path already holds exactly Content. A missing file
// is not a match and not an error.
func matches(path string) (bool, error) {
	got, err := os.ReadFile(path) // #nosec G304 -- path is the skill file under the user's home, not user input
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, []byte(content)), nil
}

// writeAtomic writes data to a temp file beside path with mode 0644, then
// renames it over path so readers never observe a partial file.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".SKILL.md.*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // rename below moves it; this cleans up on error
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close() // already failing; the write error is the one to report
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close() // already failing; the chmod error is the one to report
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

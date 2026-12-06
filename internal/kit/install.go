package kit

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// backupDirName is the folder under ~/.claude that holds copies of anything Install replaces.
const backupDirName = ".nx-kit-backup"

// Home returns the item's installed path relative to ~/.claude (slash form), or "" for kinds with no install location.
func Home(it LocalItem) string {
	switch it.Kind {
	case KindSkill:
		return path.Join("skills", it.Name)
	case KindTool:
		return path.Join("tools", it.Name)
	case KindCommand:
		return path.Join("commands", it.Name+".md")
	case KindRule:
		return path.Join("rules", it.Name+".toml")
	case KindRouter:
		return "CLAUDE.md"
	}
	return ""
}

// fileEntry is one file to install; rel is "" for single-file items.
type fileEntry struct {
	rel  string
	data []byte
}

// Install copies the item from kitDir (Dest(it)) to claudeDir (Home(it)). stamp names the backup folder.
// If the target is absent it is created and backedUp is false. If it exists with identical content (same
// allowlisted file set and bytes) nothing is written and backedUp is false. Otherwise the existing target is
// first copied to claudeDir/.nx-kit-backup/<stamp>/<Home(it)>, then replaced (folder items wholesale) and
// backedUp is true. A symlink at the target, or at the backup root, is refused and nothing is changed.
func Install(kitDir, claudeDir string, it LocalItem, stamp string) (backedUp bool, err error) {
	dest, home := Dest(it), Home(it)
	if dest == "" || home == "" {
		return false, fmt.Errorf("%s %q: no install location", it.Kind, it.Name)
	}
	if !nameRE.MatchString(it.Name) {
		return false, fmt.Errorf("invalid item name %q", it.Name)
	}
	if stamp == "" || stamp == "." || stamp == ".." || strings.ContainsAny(stamp, `/\`) {
		return false, fmt.Errorf("invalid backup stamp %q", stamp)
	}

	folder := it.Kind == KindSkill || it.Kind == KindTool
	src := filepath.Join(kitDir, filepath.FromSlash(dest))
	target := filepath.Join(claudeDir, filepath.FromSlash(home))
	backupRoot := filepath.Join(claudeDir, backupDirName)
	backup := filepath.Join(backupRoot, stamp, filepath.FromSlash(home))

	want, err := readSource(src, folder)
	if err != nil {
		return false, err
	}

	info, lerr := os.Lstat(target)
	exists := lerr == nil
	if lerr != nil && !errors.Is(lerr, fs.ErrNotExist) {
		return false, lerr
	}
	if exists && info.Mode()&fs.ModeSymlink != 0 {
		return false, fmt.Errorf("refusing to replace symlink %s", target)
	}
	if exists {
		same, err := sameContent(target, want, folder)
		if err != nil {
			return false, err
		}
		if same {
			return false, nil
		}
		for _, p := range []string{backupRoot, filepath.Join(backupRoot, stamp)} {
			if fi, err := os.Lstat(p); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
				return false, fmt.Errorf("refusing to back up into symlink %s", p)
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
		}
		if err := copyOut(target, backup); err != nil {
			return false, err
		}
		if folder && info.IsDir() {
			if err := pruneStale(target, want); err != nil {
				return false, err
			}
		} else if err := os.RemoveAll(target); err != nil {
			return false, err
		}
		backedUp = true
	}

	if folder {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return backedUp, err
		}
		if err := os.Chmod(target, 0o755); err != nil {
			return backedUp, err
		}
	}
	for _, e := range want {
		p := target
		if folder {
			p = filepath.Join(target, filepath.FromSlash(e.rel))
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return backedUp, err
		}
		if err := os.WriteFile(p, e.data, 0o644); err != nil {
			return backedUp, err
		}
		if err := os.Chmod(p, 0o644); err != nil {
			return backedUp, err
		}
	}
	return backedUp, nil
}

// pruneStale removes the allowlisted local files under dir that the kit no longer ships, then the directories
// those removals left empty. Anything Files excludes (.env, bin/, logs, state, symlinks, ...) stays in place,
// and dir itself is never removed.
func pruneStale(dir string, want []fileEntry) error {
	local, err := Files(os.DirFS(dir))
	if err != nil {
		return err
	}
	keep := make(map[string]bool, len(want))
	for _, e := range want {
		keep[e.rel] = true
	}
	for _, rel := range local {
		if keep[rel] {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.Remove(p); err != nil {
			return err
		}
		// os.Remove only deletes empty directories, so the first non-empty parent stops the walk up.
		for d := filepath.Dir(p); d != dir; d = filepath.Dir(d) {
			if os.Remove(d) != nil {
				break
			}
		}
	}
	return nil
}

// readSource loads the kit-side files for an item: the allowlisted tree for folders, the file otherwise.
func readSource(src string, folder bool) ([]fileEntry, error) {
	if !folder {
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		return []fileEntry{{"", data}}, nil
	}
	rels, err := Files(os.DirFS(src))
	if err != nil {
		return nil, err
	}
	out := make([]fileEntry, 0, len(rels))
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		out = append(out, fileEntry{rel, data})
	}
	return out, nil
}

// sameContent reports whether target holds exactly the wanted files with identical bytes. Any read problem
// counts as "not the same", so the caller takes a backup (which surfaces real errors) before replacing.
func sameContent(target string, want []fileEntry, folder bool) (bool, error) {
	if !folder {
		data, err := os.ReadFile(target)
		return err == nil && len(want) == 1 && bytes.Equal(data, want[0].data), nil
	}
	fi, err := os.Stat(target)
	if err != nil || !fi.IsDir() {
		return false, nil
	}
	got, err := readSource(target, true)
	if err != nil || len(got) != len(want) {
		return false, nil
	}
	for i := range want {
		if got[i].rel != want[i].rel || !bytes.Equal(got[i].data, want[i].data) {
			return false, nil
		}
	}
	return true, nil
}

// copyOut copies a file or a whole directory tree from src to dst, which must not already exist.
// Symlinks and special files are refused rather than followed or skipped, so no local content is lost silently.
func copyOut(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("backup path already exists: %s", dst)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return copyFile(src, dst)
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(out, 0o755)
		case d.Type().IsRegular():
			return copyFile(p, out)
		}
		return fmt.Errorf("refusing to back up non-regular entry %s", p)
	})
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return err
	}
	return os.Chmod(dst, 0o644)
}

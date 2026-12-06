package kit

import (
	"io/fs"
	"path"
	"sort"
	"strings"
)

// maxFileSize is the largest file Files will publish (1 MiB).
const maxFileSize = 1 << 20

// excludedDirs are directory names never published, at any depth.
var excludedDirs = map[string]bool{
	".tmp":         true,
	".git":         true,
	"bin":          true,
	"node_modules": true,
	"__pycache__":  true,
	".venv":        true,
}

// excludedSuffixes are file-name suffixes never published.
var excludedSuffixes = []string{
	".lock", ".log", ".pem", ".key", ".p12", ".pfx", ".sqlite", ".db",
	"state.json", ".state.json",
}

// Files returns the publishable files under fsys, as slash paths sorted ascending.
// Excluded: any path segment named .tmp, .git, bin, node_modules, __pycache__, .venv;
// files named .env or starting with ".env."; files ending .lock, .log, .pem, .key, .p12, .pfx, .sqlite, .db;
// files named state.json or ending .state.json; symlinks (any type other than regular file); files over 1 MiB.
func Files(fsys fs.FS) ([]string, error) {
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && excludedDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !publishableName(p) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxFileSize {
			return nil
		}
		out = append(out, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// publishableName reports whether a regular file path passes the name rules.
func publishableName(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if excludedDirs[seg] {
			return false
		}
	}
	base := path.Base(p)
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return false
	}
	for _, s := range excludedSuffixes {
		if strings.HasSuffix(base, s) {
			return false
		}
	}
	return true
}

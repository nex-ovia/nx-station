package kit

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Scanner returns one human-readable finding per problem in data (e.g. "nx-pii-email on line 3"); none means clean.
type Scanner func(data []byte) ([]string, error)

// stagePair is one source file under home and its slash-form destination inside the kit checkout.
type stagePair struct{ src, dst string }

// stagePayload is one scanned file ready to be written to dst.
type stagePayload struct {
	dst  string
	data []byte
}

// Dest returns the item's path inside the kit checkout (slash form), or "" for kinds with no kit layout.
func Dest(it LocalItem) string {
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
		return "routers/claude-md.md"
	}
	return ""
}

// Stage scans every file the item would publish, then copies them to filepath.Join(kitDir, Dest(it)).
// home is an fs.FS rooted at ~/.claude. Folder items (skill, tool) copy Files(sub-FS) preserving relative
// paths and replace the destination folder; file items copy the single file.
// If any file has a finding, nothing is written and the error lists "<relpath>: <finding>" lines.
func Stage(home fs.FS, it LocalItem, kitDir string, scan Scanner) error {
	dest := Dest(it)
	if dest == "" {
		return fmt.Errorf("%s %q: no kit layout for this kind", it.Kind, it.Name)
	}
	if !nameRE.MatchString(it.Name) {
		return fmt.Errorf("invalid item name %q", it.Name)
	}

	folder := it.Kind == KindSkill || it.Kind == KindTool
	pairs, err := planPairs(home, it, dest, folder)
	if err != nil {
		return err
	}

	// Read and scan everything before writing anything.
	out, err := readAndScan(home, it.Name, pairs, scan)
	if err != nil {
		return err
	}

	if folder {
		if err := resetFolder(filepath.Join(kitDir, filepath.FromSlash(dest))); err != nil {
			return err
		}
	}
	return writePayloads(kitDir, out)
}

// planPairs lists the source-to-destination copies for it. A folder item expands to every file under it.Path;
// a file item is the single pair (it.Path, dest).
func planPairs(home fs.FS, it LocalItem, dest string, folder bool) ([]stagePair, error) {
	if !folder {
		return []stagePair{{it.Path, dest}}, nil
	}
	sub, err := fs.Sub(home, it.Path)
	if err != nil {
		return nil, err
	}
	rels, err := Files(sub)
	if err != nil {
		return nil, err
	}
	var pairs []stagePair
	for _, rel := range rels {
		pairs = append(pairs, stagePair{path.Join(it.Path, rel), path.Join(dest, rel)})
	}
	return pairs, nil
}

// readAndScan reads every pair's source from home and runs scan on it. Any finding makes it return an
// error naming the item and every "<src>: <finding>" line, and no payloads are returned.
func readAndScan(home fs.FS, name string, pairs []stagePair, scan Scanner) ([]stagePayload, error) {
	var out []stagePayload
	var problems []string
	for _, p := range pairs {
		data, err := fs.ReadFile(home, p.src)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p.src, err)
		}
		findings, err := scan(data)
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", p.src, err)
		}
		for _, f := range findings {
			problems = append(problems, p.src+": "+f)
		}
		out = append(out, stagePayload{p.dst, data})
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("refusing to stage %s, scan findings:\n%s", name, strings.Join(problems, "\n"))
	}
	return out, nil
}

// resetFolder removes root and recreates it as an empty directory with mode 0700.
func resetFolder(root string) error {
	if err := os.RemoveAll(root); err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	return os.Chmod(root, 0o700) // #nosec G302 -- root is a directory and must be owner-only (0700); G302 expects 0600 for any chmod
}

// writePayloads writes each payload below kitDir at its slash-form destination.
func writePayloads(kitDir string, out []stagePayload) error {
	for _, p := range out {
		if err := writeStagedFile(filepath.Join(kitDir, filepath.FromSlash(p.dst)), p.data); err != nil {
			return err
		}
	}
	return nil
}

// writeStagedFile writes data to target, creating parent directories, with mode 0600.
func writeStagedFile(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(target, 0o600)
}

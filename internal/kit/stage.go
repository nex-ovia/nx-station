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

	type copyPair struct{ src, dst string }
	folder := it.Kind == KindSkill || it.Kind == KindTool
	var pairs []copyPair
	if folder {
		sub, err := fs.Sub(home, it.Path)
		if err != nil {
			return err
		}
		rels, err := Files(sub)
		if err != nil {
			return err
		}
		for _, rel := range rels {
			pairs = append(pairs, copyPair{path.Join(it.Path, rel), path.Join(dest, rel)})
		}
	} else {
		pairs = []copyPair{{it.Path, dest}}
	}

	// Read and scan everything before writing anything.
	type payload struct {
		dst  string
		data []byte
	}
	var out []payload
	var problems []string
	for _, p := range pairs {
		data, err := fs.ReadFile(home, p.src)
		if err != nil {
			return fmt.Errorf("read %s: %w", p.src, err)
		}
		findings, err := scan(data)
		if err != nil {
			return fmt.Errorf("scan %s: %w", p.src, err)
		}
		for _, f := range findings {
			problems = append(problems, p.src+": "+f)
		}
		out = append(out, payload{p.dst, data})
	}
	if len(problems) > 0 {
		return fmt.Errorf("refusing to stage %s, scan findings:\n%s", it.Name, strings.Join(problems, "\n"))
	}

	root := filepath.Join(kitDir, filepath.FromSlash(dest))
	if folder {
		if err := os.RemoveAll(root); err != nil {
			return err
		}
		if err := os.MkdirAll(root, 0o755); err != nil {
			return err
		}
		if err := os.Chmod(root, 0o755); err != nil {
			return err
		}
	}
	for _, p := range out {
		target := filepath.Join(kitDir, filepath.FromSlash(p.dst))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, p.data, 0o644); err != nil {
			return err
		}
		if err := os.Chmod(target, 0o644); err != nil {
			return err
		}
	}
	return nil
}

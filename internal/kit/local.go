package kit

import (
	"errors"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// LocalItem is one item found on this device. Path is relative to the scanned root (slash form).
type LocalItem struct {
	Name string
	Kind Kind
	Path string
}

// Local lists the items under fsys (a ~/.claude tree), sorted by Kind then Name.
// Symlinks, dot-named entries and names failing nameRE are skipped; missing folders are not an error.
func Local(fsys fs.FS) ([]LocalItem, error) {
	var items []LocalItem

	root, err := readDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	for _, e := range root {
		if e.Name() == "CLAUDE.md" && e.Type().IsRegular() {
			items = append(items, LocalItem{Name: "claude-md", Kind: KindRouter, Path: "CLAUDE.md"})
		}
	}

	rules, err := readDir(fsys, "rules")
	if err != nil {
		return nil, err
	}
	for _, e := range rules {
		n, ok := strings.CutSuffix(e.Name(), ".toml")
		if ok && e.Type().IsRegular() && nameRE.MatchString(n) {
			items = append(items, LocalItem{Name: n, Kind: KindRule, Path: path.Join("rules", e.Name())})
		}
	}

	skills, err := readDir(fsys, "skills")
	if err != nil {
		return nil, err
	}
	for _, e := range skills {
		if !e.Type().IsDir() || !nameRE.MatchString(e.Name()) {
			continue
		}
		files, err := readDir(fsys, path.Join("skills", e.Name()))
		if err != nil {
			return nil, err
		}
		if hasRegular(files, "SKILL.md") {
			items = append(items, LocalItem{Name: e.Name(), Kind: KindSkill, Path: path.Join("skills", e.Name())})
		}
	}

	tools, err := readDir(fsys, "tools")
	if err != nil {
		return nil, err
	}
	for _, e := range tools {
		if e.Type().IsDir() && nameRE.MatchString(e.Name()) {
			items = append(items, LocalItem{Name: e.Name(), Kind: KindTool, Path: path.Join("tools", e.Name())})
		}
	}

	commands, err := readDir(fsys, "commands")
	if err != nil {
		return nil, err
	}
	for _, e := range commands {
		n, ok := strings.CutSuffix(e.Name(), ".md")
		if ok && e.Type().IsRegular() && nameRE.MatchString(n) {
			items = append(items, LocalItem{Name: n, Kind: KindCommand, Path: path.Join("commands", e.Name())})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

// readDir returns the entries of dir, or nil when dir does not exist.
func readDir(fsys fs.FS, dir string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

// hasRegular reports whether entries contains a non-symlink regular file called name.
func hasRegular(entries []fs.DirEntry, name string) bool {
	for _, e := range entries {
		if e.Name() == name && e.Type().IsRegular() {
			return true
		}
	}
	return false
}

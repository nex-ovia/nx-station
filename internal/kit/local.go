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

	scans := []func(fs.FS) ([]LocalItem, error){
		localRouter,
		func(f fs.FS) ([]LocalItem, error) { return localFiles(f, "rules", ".toml", KindRule) },
		localSkills,
		localTools,
		func(f fs.FS) ([]LocalItem, error) { return localFiles(f, "commands", ".md", KindCommand) },
	}
	for _, scan := range scans {
		found, err := scan(fsys)
		if err != nil {
			return nil, err
		}
		items = append(items, found...)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

// localRouter returns the root CLAUDE.md router item when it is a regular file.
func localRouter(fsys fs.FS) ([]LocalItem, error) {
	root, err := readDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var items []LocalItem
	for _, e := range root {
		if e.Name() == "CLAUDE.md" && e.Type().IsRegular() {
			items = append(items, LocalItem{Name: "claude-md", Kind: KindRouter, Path: "CLAUDE.md"})
		}
	}
	return items, nil
}

// localFiles lists regular files in dir whose names end in suffix and whose stem passes nameRE, as items of kind.
func localFiles(fsys fs.FS, dir, suffix string, kind Kind) ([]LocalItem, error) {
	entries, err := readDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var items []LocalItem
	for _, e := range entries {
		n, ok := strings.CutSuffix(e.Name(), suffix)
		if ok && e.Type().IsRegular() && nameRE.MatchString(n) {
			items = append(items, LocalItem{Name: n, Kind: kind, Path: path.Join(dir, e.Name())})
		}
	}
	return items, nil
}

// localSkills lists skill folders under skills/ that contain a regular SKILL.md.
func localSkills(fsys fs.FS) ([]LocalItem, error) {
	skills, err := readDir(fsys, "skills")
	if err != nil {
		return nil, err
	}
	var items []LocalItem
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
	return items, nil
}

// localTools lists tool folders under tools/ whose names pass nameRE.
func localTools(fsys fs.FS) ([]LocalItem, error) {
	tools, err := readDir(fsys, "tools")
	if err != nil {
		return nil, err
	}
	var items []LocalItem
	for _, e := range tools {
		if e.Type().IsDir() && nameRE.MatchString(e.Name()) {
			items = append(items, LocalItem{Name: e.Name(), Kind: KindTool, Path: path.Join("tools", e.Name())})
		}
	}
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

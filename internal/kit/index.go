// Package kit syncs chosen agent rules, skills, tools and settings between devices through a private git repo.
package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/BurntSushi/toml"
)

// Kind is the type of a synced item.
type Kind string

// Known item kinds.
const (
	KindRule     Kind = "rule"
	KindRouter   Kind = "router"
	KindSkill    Kind = "skill"
	KindTool     Kind = "tool"
	KindCommand  Kind = "command"
	KindSettings Kind = "settings"
)

// Scope says which devices an item applies to.
type Scope string

// Known scopes.
const (
	ScopePersonal Scope = "personal"
	ScopeWork     Scope = "work"
	ScopeLocal    Scope = "local"
)

// Item is one synced rule, skill, tool or settings entry.
type Item struct {
	Name   string `toml:"name"`
	Kind   Kind   `toml:"kind"`
	Scope  Scope  `toml:"scope"`
	Origin string `toml:"origin"` // device that published it
}

// Index is the kit.toml document listing every item in the kit repo.
type Index struct {
	SchemaVersion int    `toml:"schema_version"`
	Items         []Item `toml:"item"`
}

// IndexSchemaVersion is the current kit.toml schema version.
const IndexSchemaVersion = 1

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

type itemKey struct {
	kind Kind
	name string
}

func validKind(k Kind) bool {
	switch k {
	case KindRule, KindRouter, KindSkill, KindTool, KindCommand, KindSettings:
		return true
	}
	return false
}

func validScope(s Scope) bool {
	switch s {
	case ScopePersonal, ScopeWork, ScopeLocal:
		return true
	}
	return false
}

// Validate checks every item's name, kind, scope and origin, and that (Kind, Name) pairs are unique.
// The error names the first bad item.
func (ix Index) Validate() error {
	seen := make(map[itemKey]bool, len(ix.Items))
	for i, it := range ix.Items {
		switch {
		case !nameRE.MatchString(it.Name):
			return fmt.Errorf("item %d: invalid name %q", i, it.Name)
		case !validKind(it.Kind):
			return fmt.Errorf("item %d (%s): unknown kind %q", i, it.Name, it.Kind)
		case !validScope(it.Scope):
			return fmt.Errorf("item %d (%s): unknown scope %q", i, it.Name, it.Scope)
		case it.Origin == "":
			return fmt.Errorf("item %d (%s): empty origin", i, it.Name)
		}
		k := itemKey{it.Kind, it.Name}
		if seen[k] {
			return fmt.Errorf("item %d: duplicate %s %q", i, it.Kind, it.Name)
		}
		seen[k] = true
	}
	return nil
}

// LoadIndex reads path. A missing file yields an empty Index at IndexSchemaVersion.
// Unknown keys and a schema_version newer than IndexSchemaVersion are errors.
func LoadIndex(path string) (Index, error) {
	ix := Index{SchemaVersion: IndexSchemaVersion}
	md, err := toml.DecodeFile(path, &ix)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return Index{SchemaVersion: IndexSchemaVersion}, nil
	case err != nil:
		return Index{}, fmt.Errorf("load %s: %w", path, err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return Index{}, fmt.Errorf("load %s: unknown keys %v", path, u)
	}
	if ix.SchemaVersion > IndexSchemaVersion {
		return Index{}, fmt.Errorf("load %s: schema_version %d > %d", path, ix.SchemaVersion, IndexSchemaVersion)
	}
	if err := ix.Validate(); err != nil {
		return Index{}, fmt.Errorf("load %s: %w", path, err)
	}
	return ix, nil
}

// SaveIndex validates ix, stamps SchemaVersion, and writes path atomically (mode 0644).
func SaveIndex(path string, ix Index) error {
	ix.SchemaVersion = IndexSchemaVersion
	if err := ix.Validate(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()        // already failing; the original error is the one to report
		_ = os.Remove(tmpName) // best-effort cleanup of the partial temp file
		return err
	}
	if err := toml.NewEncoder(tmp).Encode(ix); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

package config

import (
	"path/filepath"
	"regexp"
	"strings"
)

var nonSlugRE = regexp.MustCompile(`[^a-z0-9]+`)

// Slug lowercases s and replaces each run of characters outside [a-z0-9] with
// "-", trimming "-" from both ends.
func Slug(s string) string {
	return strings.Trim(nonSlugRE.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// ParseProjects splits s on commas, trims each part and drops empty parts.
func ParseProjects(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Unmapped returns the Projects that no root's Project field equals, in Projects order.
func (c Config) Unmapped() []string {
	var out []string
	for _, p := range c.Projects {
		if !c.hasRootFor(p) {
			out = append(out, p)
		}
	}
	return out
}

// hasRootFor reports whether some root's Project field equals project.
func (c Config) hasRootFor(project string) bool {
	for _, r := range c.Roots {
		if r.Project == project {
			return true
		}
	}
	return false
}

// Suggestion is a proposed root for an unmapped Project.
type Suggestion struct {
	Project string
	Root    string
	Folder  string // empty when no folder guess matches
}

// Suggest returns one Suggestion per Unmapped project. Root is Slug(project)
// and Folder is GuessFolder(Root, home, homeDirs).
func (c Config) Suggest(home string, homeDirs []string) []Suggestion {
	var out []Suggestion
	for _, p := range c.Unmapped() {
		root := Slug(p)
		out = append(out, Suggestion{
			Project: p,
			Root:    root,
			Folder:  GuessFolder(root, home, homeDirs),
		})
	}
	return out
}

// minGuessLen is the shortest slug used for substring folder matching;
// shorter ones match too much (e.g. "ai" in "mail").
const minGuessLen = 3

// GuessFolder returns filepath.Join(home, name) for the first entry of homeDirs
// whose slug equals slug, or (both at least 3 characters) contains it or is
// contained by it. Entries starting with "." are skipped. Slugs shorter than
// 3 characters yield "". homeDirs is caller-supplied, so no filesystem access occurs.
func GuessFolder(slug, home string, homeDirs []string) string {
	if len(slug) < minGuessLen {
		return ""
	}
	for _, name := range homeDirs {
		if strings.HasPrefix(name, ".") {
			continue
		}
		f := Slug(strings.TrimSuffix(name, filepath.Ext(name)))
		if f == slug || (len(f) >= minGuessLen && (strings.Contains(f, slug) || strings.Contains(slug, f))) {
			return filepath.Join(home, name)
		}
	}
	return ""
}

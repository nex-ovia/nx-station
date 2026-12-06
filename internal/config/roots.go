package config

import (
	"errors"
	"fmt"
)

// ErrRootExists is returned by AddRoot when the name is already taken.
var ErrRootExists = errors.New("root already exists")

// Defaults applied to a new root before its RootPatch.
const (
	DefaultCapacity   = 4
	DefaultMaxServers = 3
)

// RootPatch holds optional root changes; nil fields are left unchanged.
type RootPatch struct {
	Path       *string
	Capacity   *int
	MaxServers *int
	AlwaysOn   *bool
	Project    *string
}

// AddRoot appends a root named name at path with defaults, then applies p.
// It returns ErrRootExists when name is taken. The result is validated against
// home; on any error the receiver is left unchanged.
func (c Config) AddRoot(name, path string, p RootPatch, home string) (Config, error) {
	n := c.clone()
	if i, _ := n.FindRoot(name); i >= 0 {
		return Config{}, fmt.Errorf("%w: %q", ErrRootExists, name)
	}
	n.Roots = append(n.Roots, Root{
		Name:       name,
		Path:       path,
		Capacity:   DefaultCapacity,
		MaxServers: DefaultMaxServers,
	})
	return n.applyRoot(name, p, home)
}

// SetRoot applies p to the existing root name. It returns ErrUnknownRoot when
// the root does not exist. The result is validated against home; on any error
// the receiver is left unchanged.
func (c Config) SetRoot(name string, p RootPatch, home string) (Config, error) {
	n := c.clone()
	if i, _ := n.FindRoot(name); i < 0 {
		return Config{}, fmt.Errorf("%w: %q", ErrUnknownRoot, name)
	}
	return n.applyRoot(name, p, home)
}

// RemoveRoot deletes the root name, keeping the order of the remaining roots.
// It returns ErrUnknownRoot when the root does not exist.
func (c Config) RemoveRoot(name string) (Config, error) {
	n := c.clone()
	i, _ := n.FindRoot(name)
	if i < 0 {
		return Config{}, fmt.Errorf("%w: %q", ErrUnknownRoot, name)
	}
	n.Roots = append(n.Roots[:i], n.Roots[i+1:]...)
	return n, nil
}

// SetDevice renames the device. It returns ErrInvalidName when name fails ValidName.
func (c Config) SetDevice(name string) (Config, error) {
	if !ValidName(name) {
		return Config{}, fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	n := c.clone()
	n.Device = name
	return n, nil
}

// applyRoot applies p to the root name, sets Project from a matching Projects
// entry when it is still empty, and validates the result against home.
func (c Config) applyRoot(name string, p RootPatch, home string) (Config, error) {
	_, r := c.FindRoot(name)
	applyPatch(r, p)
	if r.Project == "" {
		r.Project = matchProject(c.Projects, name)
	}
	if err := c.Validate(home); err != nil {
		return Config{}, err
	}
	return c, nil
}

// applyPatch copies each non-nil field of p into r.
func applyPatch(r *Root, p RootPatch) {
	if p.Path != nil {
		r.Path = *p.Path
	}
	if p.Capacity != nil {
		r.Capacity = *p.Capacity
	}
	if p.MaxServers != nil {
		r.MaxServers = *p.MaxServers
	}
	if p.AlwaysOn != nil {
		r.AlwaysOn = *p.AlwaysOn
	}
	if p.Project != nil {
		r.Project = *p.Project
	}
}

// matchProject returns the first project whose Slug equals name, or "".
func matchProject(projects []string, name string) string {
	for _, p := range projects {
		if Slug(p) == name {
			return p
		}
	}
	return ""
}

// clone returns a copy of c whose Roots and Projects slices do not alias c's.
func (c Config) clone() Config {
	c.Roots = append([]Root(nil), c.Roots...)
	c.Projects = append([]string(nil), c.Projects...)
	return c
}

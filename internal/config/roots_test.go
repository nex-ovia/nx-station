package config

import (
	"errors"
	"testing"
)

func strp(s string) *string { return &s }
func intp(i int) *int       { return &i }
func boolp(b bool) *bool    { return &b }

// rootsBase returns a config with roots a and b and one project, "Nex-ovia".
func rootsBase() Config {
	return Config{
		SchemaVersion: SchemaVersion,
		Device:        "mac",
		Roots: []Root{
			{Name: "a", Path: "/h/a", Capacity: 2, MaxServers: 1},
			{Name: "b", Path: "/h/b", Capacity: 2, MaxServers: 1},
		},
		Projects: []string{"Nex-ovia"},
	}
}

func TestAddRootDefaults(t *testing.T) {
	c, err := rootsBase().AddRoot("work", "/h/work", RootPatch{}, "/h")
	if err != nil {
		t.Fatalf("AddRoot: %v", err)
	}
	r := c.Roots[len(c.Roots)-1]
	if r.Name != "work" || r.Path != "/h/work" {
		t.Errorf("name/path = %q/%q", r.Name, r.Path)
	}
	if r.Capacity != DefaultCapacity || r.MaxServers != DefaultMaxServers || r.AlwaysOn || r.Project != "" {
		t.Errorf("defaults not applied: %+v", r)
	}
}

func TestAddRootPatch(t *testing.T) {
	p := RootPatch{Capacity: intp(8), MaxServers: intp(0), AlwaysOn: boolp(true), Project: strp("X")}
	c, err := rootsBase().AddRoot("work", "/h/work", p, "/h")
	if err != nil {
		t.Fatalf("AddRoot: %v", err)
	}
	r := c.Roots[len(c.Roots)-1]
	if r.Capacity != 8 || r.MaxServers != 0 || !r.AlwaysOn || r.Project != "X" {
		t.Errorf("patch not applied: %+v", r)
	}
}

func TestAddRootDuplicate(t *testing.T) {
	_, err := rootsBase().AddRoot("a", "/h/a2", RootPatch{}, "/h")
	if !errors.Is(err, ErrRootExists) {
		t.Errorf("err = %v, want ErrRootExists", err)
	}
}

func TestAddRootInvalidPatchKeepsOriginal(t *testing.T) {
	base := rootsBase()
	c, err := base.AddRoot("work", "/h/work", RootPatch{Capacity: intp(99)}, "/h")
	if err == nil {
		t.Fatal("expected capacity error")
	}
	if len(c.Roots) != 0 || len(base.Roots) != 2 || base.Roots[0].Capacity != 2 {
		t.Errorf("receiver or result changed: result=%+v base=%+v", c, base.Roots)
	}
}

func TestAddRootRelativePath(t *testing.T) {
	if _, err := rootsBase().AddRoot("work", "rel/path", RootPatch{}, "/h"); err == nil {
		t.Error("expected error for relative path")
	}
}

func TestAddRootAutoProject(t *testing.T) {
	c, err := rootsBase().AddRoot("nex-ovia", "/h/nex-ovia", RootPatch{}, "/h")
	if err != nil {
		t.Fatalf("AddRoot: %v", err)
	}
	if _, r := c.FindRoot("nex-ovia"); r == nil || r.Project != "Nex-ovia" {
		t.Errorf("Project = %+v, want Nex-ovia", r)
	}
}

func TestSetRootFields(t *testing.T) {
	cases := []struct {
		name  string
		patch RootPatch
		check func(Root) bool
	}{
		{"path", RootPatch{Path: strp("/h/new")}, func(r Root) bool { return r.Path == "/h/new" }},
		{"capacity", RootPatch{Capacity: intp(3)}, func(r Root) bool { return r.Capacity == 3 }},
		{"max_servers", RootPatch{MaxServers: intp(2)}, func(r Root) bool { return r.MaxServers == 2 }},
		{"always_on", RootPatch{AlwaysOn: boolp(true)}, func(r Root) bool { return r.AlwaysOn }},
		{"project", RootPatch{Project: strp("P")}, func(r Root) bool { return r.Project == "P" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := rootsBase().SetRoot("a", tc.patch, "/h")
			if err != nil {
				t.Fatalf("SetRoot: %v", err)
			}
			if _, r := c.FindRoot("a"); !tc.check(*r) {
				t.Errorf("field not set: %+v", *r)
			}
		})
	}
}

func TestSetRootUnknownAndInvalid(t *testing.T) {
	if _, err := rootsBase().SetRoot("zzz", RootPatch{}, "/h"); !errors.Is(err, ErrUnknownRoot) {
		t.Errorf("unknown: err = %v, want ErrUnknownRoot", err)
	}
	if _, err := rootsBase().SetRoot("a", RootPatch{MaxServers: intp(-1)}, "/h"); err == nil {
		t.Error("expected max_servers range error")
	}
}

func TestRemoveRootMiddleKeepsOrder(t *testing.T) {
	base := rootsBase()
	base.Roots = append(base.Roots, Root{Name: "c", Path: "/h/c", Capacity: 1, MaxServers: 1})
	c, err := base.RemoveRoot("b")
	if err != nil {
		t.Fatalf("RemoveRoot: %v", err)
	}
	if len(c.Roots) != 2 || c.Roots[0].Name != "a" || c.Roots[1].Name != "c" {
		t.Errorf("roots = %+v, want [a c]", c.Roots)
	}
	if _, err := base.RemoveRoot("zzz"); !errors.Is(err, ErrUnknownRoot) {
		t.Errorf("unknown: err = %v, want ErrUnknownRoot", err)
	}
}

func TestSetDevice(t *testing.T) {
	c, err := rootsBase().SetDevice("laptop")
	if err != nil || c.Device != "laptop" {
		t.Errorf("valid: device=%q err=%v", c.Device, err)
	}
	if _, err := rootsBase().SetDevice("bad name!"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("invalid: err = %v, want ErrInvalidName", err)
	}
}

func TestResultDoesNotAliasReceiver(t *testing.T) {
	base := rootsBase()
	c, err := base.SetRoot("a", RootPatch{Capacity: intp(5)}, "/h")
	if err != nil {
		t.Fatalf("SetRoot: %v", err)
	}
	c.Roots[0].Name = "mutated"
	c.Projects[0] = "mutated"
	if base.Roots[0].Name != "a" || base.Roots[0].Capacity != 2 || base.Projects[0] != "Nex-ovia" {
		t.Errorf("receiver changed through result: %+v projects=%v", base.Roots, base.Projects)
	}
}

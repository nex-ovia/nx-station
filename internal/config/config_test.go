package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"mini", true}, {"a.b_c-1", true},
		{"", false}, {".", false}, {"..", false}, {"a b", false}, {"a/b", false}, {"x;y", false},
		{strings.Repeat("a", 64), true}, {strings.Repeat("a", 65), false},
	}
	for _, c := range cases {
		if got := ValidName(c.in); got != c.want {
			t.Errorf("ValidName(%q)=%v want %v", c.in, got, c.want)
		}
	}
}

func good() Config {
	return Config{Device: "mini", Roots: []Root{{Name: "r1", Path: "/abs", Capacity: 2, MaxServers: 1}}}
}

func TestValidate(t *testing.T) {
	mut := func(f func(*Config)) Config { c := good(); f(&c); return c }
	cases := []struct {
		name     string
		c        Config
		wantErr  bool
		sentinel error
	}{
		{"ok", good(), false, nil},
		{"tilde path ok", mut(func(c *Config) { c.Roots[0].Path = "~/x" }), false, nil},
		{"bad device", mut(func(c *Config) { c.Device = "a b" }), true, ErrInvalidName},
		{"bad root name", mut(func(c *Config) { c.Roots[0].Name = "x;y" }), true, ErrInvalidName},
		{"dup root", mut(func(c *Config) { c.Roots = append(c.Roots, c.Roots[0]) }), true, nil},
		{"empty path", mut(func(c *Config) { c.Roots[0].Path = "" }), true, nil},
		{"relative path", mut(func(c *Config) { c.Roots[0].Path = "rel" }), true, nil},
		{"capacity 0", mut(func(c *Config) { c.Roots[0].Capacity = 0 }), true, nil},
		{"capacity 33", mut(func(c *Config) { c.Roots[0].Capacity = 33 }), true, nil},
		{"max_servers 17", mut(func(c *Config) { c.Roots[0].MaxServers = 17 }), true, nil},
		{"max_servers -1", mut(func(c *Config) { c.Roots[0].MaxServers = -1 }), true, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.c.Validate("/home/u")
			if (err != nil) != c.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, c.wantErr)
			}
			if c.sentinel != nil && !errors.Is(err, c.sentinel) {
				t.Fatalf("err=%v want %v", err, c.sentinel)
			}
		})
	}
}

func TestExpand(t *testing.T) {
	cases := []struct{ in, want string }{
		{"~", "/h"}, {"~/x", "/h/x"}, {"/abs", "/abs"}, {"rel", "rel"},
	}
	for _, c := range cases {
		if got := Expand(c.in, "/h"); got != c.want {
			t.Errorf("Expand(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestFindRoot(t *testing.T) {
	c := good()
	i, r := c.FindRoot("r1")
	if i != 0 || r != &c.Roots[0] {
		t.Fatalf("got %d %p", i, r)
	}
	if i, r := c.FindRoot("nope"); i != -1 || r != nil {
		t.Fatalf("got %d %v", i, r)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()

	c, err := Load(filepath.Join(dir, "missing.toml"), "dev1")
	if err != nil || c.SchemaVersion != 1 || c.Device != "dev1" {
		t.Fatalf("missing: %+v %v", c, err)
	}

	p := filepath.Join(dir, "old.toml")
	if err := os.WriteFile(p, []byte("device = \"d\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err = Load(p, "x")
	if err != nil || c.SchemaVersion != 1 || c.Device != "d" {
		t.Fatalf("no version: %+v %v", c, err)
	}

	p = filepath.Join(dir, "new.toml")
	if err := os.WriteFile(p, []byte("schema_version = 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(p, "x"); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("err=%v want ErrNewerSchema", err)
	}

	p = filepath.Join(dir, "typo.toml")
	if err := os.WriteFile(p, []byte("device = \"d\"\n[[root]]\nname = \"r\"\ncapacty = 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(p, "x"); err == nil || !strings.Contains(err.Error(), "capacty") {
		t.Fatalf("err=%v want unknown key capacty", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "c.toml")
	in := Config{
		SchemaVersion: SchemaVersion, Device: "mini", LogDir: "/logs",
		Projects: []string{"a", "b"},
		Roots:    []Root{{Name: "r", Path: "/p", Capacity: 3, MaxServers: 2, AlwaysOn: true, Project: "a"}},
	}
	if err := Save(p, in); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode=%v want 0600", st.Mode().Perm())
	}
	out, err := Load(p, "other")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round-trip mismatch:\n in=%+v\nout=%+v", in, out)
	}
}

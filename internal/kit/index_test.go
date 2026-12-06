package kit

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func item(name string, kind Kind) Item {
	return Item{Name: name, Kind: kind, Scope: ScopePersonal, Origin: "mbp"}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		items   []Item
		wantErr bool
	}{
		{"empty index", nil, false},
		{"valid items", []Item{item("a", KindRule), item("b.c-d_e", KindSkill)}, false},
		{"same name different kind allowed", []Item{item("x", KindRule), item("x", KindSkill)}, false},
		{"uppercase name", []Item{item("Bad", KindRule)}, true},
		{"leading dash name", []Item{item("-x", KindRule)}, true},
		{"empty name", []Item{item("", KindRule)}, true},
		{"bad kind", []Item{{Name: "a", Kind: "plugin", Scope: ScopePersonal, Origin: "mbp"}}, true},
		{"bad scope", []Item{{Name: "a", Kind: KindRule, Scope: "public", Origin: "mbp"}}, true},
		{"empty origin", []Item{{Name: "a", Kind: KindRule, Scope: ScopeWork}}, true},
		{"duplicate kind and name", []Item{item("a", KindRule), item("a", KindRule)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Index{Items: tt.items}.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.toml")
	want := Index{Items: []Item{
		{Name: "go-style", Kind: KindRule, Scope: ScopeWork, Origin: "mbp"},
		{Name: "review", Kind: KindSkill, Scope: ScopePersonal, Origin: "studio"},
	}}
	if err := SaveIndex(path, want); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
	got, err := LoadIndex(path)
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	want.SchemaVersion = IndexSchemaVersion
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Fatalf("mode = %o, want 644", perm)
	}
}

func TestLoadMissing(t *testing.T) {
	got, err := LoadIndex(filepath.Join(t.TempDir(), "absent.toml"))
	if err != nil {
		t.Fatalf("LoadIndex missing: %v", err)
	}
	if got.SchemaVersion != IndexSchemaVersion || len(got.Items) != 0 {
		t.Fatalf("got %+v, want empty index at schema %d", got, IndexSchemaVersion)
	}
}

func TestLoadRejects(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantMsg string
	}{
		{"unknown top-level key", "schema_version = 1\nbogus = 1\n", "unknown keys"},
		{"unknown item key", "schema_version = 1\n[[item]]\nname = \"a\"\nkind = \"rule\"\nscope = \"work\"\norigin = \"mbp\"\ncolor = \"red\"\n", "unknown keys"},
		{"newer schema", "schema_version = 2\n", "schema_version 2 > 1"},
		{"bad kind", "schema_version = 1\n[[item]]\nname = \"a\"\nkind = \"plugin\"\nscope = \"work\"\norigin = \"mbp\"\n", "unknown kind"},
		{"bad scope", "schema_version = 1\n[[item]]\nname = \"a\"\nkind = \"rule\"\nscope = \"public\"\norigin = \"mbp\"\n", "unknown scope"},
		{"bad name", "schema_version = 1\n[[item]]\nname = \"Bad Name\"\nkind = \"rule\"\nscope = \"work\"\norigin = \"mbp\"\n", "invalid name"},
		{"duplicate", "schema_version = 1\n[[item]]\nname = \"a\"\nkind = \"rule\"\nscope = \"work\"\norigin = \"mbp\"\n[[item]]\nname = \"a\"\nkind = \"rule\"\nscope = \"work\"\norigin = \"mbp\"\n", "duplicate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "kit.toml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadIndex(path)
			if err == nil {
				t.Fatalf("LoadIndex: want error containing %q, got nil", tt.wantMsg)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("LoadIndex err = %v, want substring %q", err, tt.wantMsg)
			}
		})
	}
}

func TestSaveRejectsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.toml")
	if err := SaveIndex(path, Index{Items: []Item{item("A", KindRule)}}); err == nil {
		t.Fatal("SaveIndex invalid name: want error, got nil")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("invalid save left a file behind: stat err = %v", err)
	}
}

package kit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// flagSecret is a fake Scanner: it flags any file containing "SECRET".
func flagSecret(data []byte) ([]string, error) {
	if bytes.Contains(data, []byte("SECRET")) {
		return []string{"secret marker"}, nil
	}
	return nil, nil
}

func TestStageSkillFolder(t *testing.T) {
	home := fstest.MapFS{
		"skills/x/SKILL.md":     {Data: []byte("# x")},
		"skills/x/sub/a.md":     {Data: []byte("nested")},
		"skills/x/.env":         {Data: []byte("TOKEN=1")},
		"skills/other/SKILL.md": {Data: []byte("# other")},
	}
	kit := t.TempDir()
	it := LocalItem{Name: "x", Kind: KindSkill, Path: "skills/x"}
	if err := Stage(home, it, kit, flagSecret); err != nil {
		t.Fatalf("Stage: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(kit, "skills", "x", "sub", "a.md"))
	if err != nil || string(got) != "nested" {
		t.Fatalf("nested file: got %q, err %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(kit, "skills", "x", "SKILL.md")); err != nil {
		t.Fatalf("SKILL.md not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(kit, "skills", "x", ".env")); !os.IsNotExist(err) {
		t.Fatalf(".env must not be copied, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(kit, "skills", "other")); !os.IsNotExist(err) {
		t.Fatalf("other item must not be staged, stat err = %v", err)
	}
	info, err := os.Stat(filepath.Join(kit, "skills", "x", "sub", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestStageCommandFile(t *testing.T) {
	home := fstest.MapFS{"commands/x.md": {Data: []byte("# cmd")}}
	kit := t.TempDir()
	it := LocalItem{Name: "x", Kind: KindCommand, Path: "commands/x.md"}
	if err := Stage(home, it, kit, flagSecret); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(kit, "commands", "x.md"))
	if err != nil || string(got) != "# cmd" {
		t.Fatalf("command file: got %q, err %v", got, err)
	}
}

func TestStageDirtyFileWritesNothing(t *testing.T) {
	home := fstest.MapFS{
		"skills/x/SKILL.md": {Data: []byte("# clean")},
		"skills/x/bad.md":   {Data: []byte("SECRET inside")},
	}
	kit := t.TempDir()
	it := LocalItem{Name: "x", Kind: KindSkill, Path: "skills/x"}
	err := Stage(home, it, kit, flagSecret)
	if err == nil {
		t.Fatal("expected error for dirty file")
	}
	if !strings.Contains(err.Error(), "skills/x/bad.md: secret marker") {
		t.Fatalf("error should name the dirty file and finding, got: %v", err)
	}
	entries, err := os.ReadDir(kit)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("kit dir should be empty, has %d entries", len(entries))
	}
}

func TestStageRemovesDeletedFiles(t *testing.T) {
	home := fstest.MapFS{
		"skills/x/SKILL.md": {Data: []byte("# x")},
		"skills/x/b.md":     {Data: []byte("b")},
	}
	kit := t.TempDir()
	it := LocalItem{Name: "x", Kind: KindSkill, Path: "skills/x"}
	if err := Stage(home, it, kit, flagSecret); err != nil {
		t.Fatalf("first Stage: %v", err)
	}
	delete(home, "skills/x/b.md")
	if err := Stage(home, it, kit, flagSecret); err != nil {
		t.Fatalf("second Stage: %v", err)
	}
	if _, err := os.Stat(filepath.Join(kit, "skills", "x", "b.md")); !os.IsNotExist(err) {
		t.Fatalf("deleted file should be removed from dest, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(kit, "skills", "x", "SKILL.md")); err != nil {
		t.Fatalf("remaining file missing: %v", err)
	}
}

func TestStageRejectsBadName(t *testing.T) {
	home := fstest.MapFS{"skills/x/SKILL.md": {Data: []byte("# x")}}
	kit := t.TempDir()
	it := LocalItem{Name: "../x", Kind: KindSkill, Path: "skills/x"}
	if err := Stage(home, it, kit, flagSecret); err == nil {
		t.Fatal("expected error for invalid name")
	}
}

func TestDest(t *testing.T) {
	tests := []struct {
		it   LocalItem
		want string
	}{
		{LocalItem{Name: "x", Kind: KindSkill}, "skills/x"},
		{LocalItem{Name: "x", Kind: KindTool}, "tools/x"},
		{LocalItem{Name: "x", Kind: KindCommand}, "commands/x.md"},
		{LocalItem{Name: "x", Kind: KindRule}, "rules/x.toml"},
		{LocalItem{Name: "claude-md", Kind: KindRouter}, "routers/claude-md.md"},
		{LocalItem{Name: "x", Kind: KindSettings}, ""},
	}
	for _, tt := range tests {
		if got := Dest(tt.it); got != tt.want {
			t.Errorf("Dest(%s %q) = %q, want %q", tt.it.Kind, tt.it.Name, got, tt.want)
		}
	}
}

package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/kit"
)

// kitWrite creates path's parent folders and writes content to path.
func kitWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestKitStatusNoCheckout: with no kit checkout every local item is "local" and the
// hint asks for kit init.
func TestKitStatusNoCheckout(t *testing.T) {
	env, _, _ := testEnv(t)
	kitWrite(t, filepath.Join(env.Home, ".claude", "skills", "demo", "SKILL.md"), "s")
	kitWrite(t, filepath.Join(env.Home, ".claude", "commands", "hello.md"), "c")
	app, err := NewApp(env, "kit", false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := kitRows(app)
	if err != nil {
		t.Fatal(err)
	}
	want := []kit.Row{
		{Name: "hello", Kind: kit.KindCommand, State: kit.StateLocal},
		{Name: "demo", Kind: kit.KindSkill, State: kit.StateLocal},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %+v, want %+v", rows, want)
	}
	if h := kitHint(app); !strings.Contains(h, "kit init") {
		t.Fatalf("hint = %q, want it to mention kit init", h)
	}
}

// TestKitStatusPublished: a skill in the kit index with identical files, listed in
// Cfg.Kit.Publish, is "published".
func TestKitStatusPublished(t *testing.T) {
	env, _, _ := testEnv(t)
	kitWrite(t, filepath.Join(env.Home, ".claude", "skills", "demo", "SKILL.md"), "s")
	app, err := NewApp(env, "kit", false)
	if err != nil {
		t.Fatal(err)
	}
	dir := kitDir(app)
	kitWrite(t, filepath.Join(dir, "skills", "demo", "SKILL.md"), "s")
	kitWrite(t, filepath.Join(dir, "kit.toml"), strings.Join([]string{
		"schema_version = 1",
		"",
		"[[item]]",
		`name = "demo"`,
		`kind = "skill"`,
		`scope = "personal"`,
		`origin = "mini"`,
		"",
	}, "\n"))
	app.Cfg.Kit.Publish = []string{"demo"}

	rows, err := kitRows(app)
	if err != nil {
		t.Fatal(err)
	}
	want := []kit.Row{{Name: "demo", Kind: kit.KindSkill, Scope: kit.ScopePersonal, State: kit.StatePublished}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %+v, want %+v", rows, want)
	}
}

// TestKitTable: exact output for fixed rows, including the empty-scope dash and the hint line.
func TestKitTable(t *testing.T) {
	rows := []kit.Row{
		{Name: "claude-md", Kind: kit.KindRouter, State: kit.StateLocal},
		{Name: "demo", Kind: kit.KindSkill, Scope: kit.ScopePersonal, State: kit.StatePublished},
		{Name: "deploy", Kind: kit.KindSkill, Scope: kit.ScopeWork, State: kit.StateAvailable},
	}
	want := strings.Join([]string{
		"ITEM       KIND    SCOPE     STATE",
		"claude-md  router  -         local",
		"demo       skill   personal  published",
		"deploy     skill   work      available",
		"publish with: nx-station kit publish <item> --scope personal|work",
	}, "\n") + "\n"
	if got := kitTable(rows, "publish with: nx-station kit publish <item> --scope personal|work"); got != want {
		t.Fatalf("kitTable =\n%s\nwant\n%s", got, want)
	}
}

// TestKitStatusCommand: `kit status` is wired into the root command and prints the table.
func TestKitStatusCommand(t *testing.T) {
	env, out, _ := testEnv(t)
	if code := Execute(env, []string{"kit", "status"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "ITEM") {
		t.Fatalf("stdout = %q, want the table header first", out.String())
	}
}

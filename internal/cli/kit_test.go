package cli

import (
	"errors"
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

// fakeKitGit records each git call as "dir | args" and fakes the results kit init reads.
type fakeKitGit struct {
	calls  []string
	origin string // what `remote get-url origin` reports
}

func (f *fakeKitGit) run(dir string, args ...string) (string, error) {
	f.calls = append(f.calls, dir+" | "+strings.Join(args, " "))
	switch args[0] {
	case "clone":
		// The clone target is the last argument, relative to dir; an empty repo clones to an empty dir.
		return "", os.MkdirAll(filepath.Join(dir, args[len(args)-1]), 0o755)
	case "remote":
		return f.origin, nil
	case "diff":
		return "", errors.New("staged changes") // non-nil means changes are staged
	}
	return "", nil
}

// kitInitApp returns an app and a fake git installed for the test's duration.
func kitInitApp(t *testing.T) (Env, *App, *fakeKitGit) {
	t.Helper()
	env, _, _ := testEnv(t)
	app, err := NewApp(env, "kit init", false)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeKitGit{}
	old := kitGit
	kitGit = f.run
	t.Cleanup(func() { kitGit = old })
	return env, app, f
}

const testKitURL = "git@github.com:nex-ovia/nx-kit.git"

// TestKitInitFresh: no checkout means clone, checkout dev, seed kit.toml, commit and push it, then save the repo.
func TestKitInitFresh(t *testing.T) {
	env, app, f := kitInitApp(t)
	dir := kitDir(app)
	if err := kitInit(app, testKitURL); err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Dir(dir) + " | clone -q " + testKitURL + " kit",
		dir + " | checkout -q -B dev",
		dir + " | add -A -- kit.toml",
		dir + " | diff --cached --quiet",
		dir + " | commit -q -m kit: init index",
		dir + " | push -q origin HEAD:dev",
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("git calls =\n%q\nwant\n%q", f.calls, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "kit.toml")); err != nil {
		t.Fatalf("kit.toml: %v", err)
	}
	again, err := NewApp(env, "kit", false)
	if err != nil {
		t.Fatal(err)
	}
	if again.Cfg.Kit.Repo != testKitURL {
		t.Fatalf("saved Kit.Repo = %q, want %q", again.Cfg.Kit.Repo, testKitURL)
	}
}

// TestKitInitExistingSameURL: a checkout of the same url is reused without cloning.
func TestKitInitExistingSameURL(t *testing.T) {
	_, app, f := kitInitApp(t)
	dir := kitDir(app)
	kitWrite(t, filepath.Join(dir, "kit.toml"), "schema_version = 1\n")
	f.origin = testKitURL
	if err := kitInit(app, testKitURL); err != nil {
		t.Fatal(err)
	}
	want := []string{dir + " | remote get-url origin"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("git calls = %q, want %q", f.calls, want)
	}
	if app.Cfg.Kit.Repo != testKitURL {
		t.Fatalf("Kit.Repo = %q, want %q", app.Cfg.Kit.Repo, testKitURL)
	}
}

// TestKitInitDifferentURL: a checkout of another url is an error and config stays unsaved.
func TestKitInitDifferentURL(t *testing.T) {
	env, app, f := kitInitApp(t)
	dir := kitDir(app)
	kitWrite(t, filepath.Join(dir, "kit.toml"), "schema_version = 1\n")
	const other = "git@github.com:other/x.git"
	f.origin = other
	err := kitInit(app, testKitURL)
	want := "kit checkout at " + dir + " uses " + other + "; move it away first"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if app.Cfg.Kit.Repo != "" {
		t.Fatalf("Kit.Repo = %q, want empty", app.Cfg.Kit.Repo)
	}
	if _, err := os.Stat(env.ConfigPath()); !os.IsNotExist(err) {
		t.Fatalf("config written or stat failed: %v", err)
	}
}

// TestKitInitRejectsHTTPS: only SSH urls are accepted, and git is never run.
func TestKitInitRejectsHTTPS(t *testing.T) {
	_, app, f := kitInitApp(t)
	err := kitInit(app, "https://github.com/nex-ovia/nx-kit.git")
	const want = "use an SSH url (git@host:owner/repo.git)"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if len(f.calls) != 0 {
		t.Fatalf("git calls = %q, want none", f.calls)
	}
}

// TestKitInitHelp: `kit init` is wired into the root command and requires --repo.
func TestKitInitHelp(t *testing.T) {
	env, out, _ := testEnv(t)
	if code := Execute(env, []string{"kit", "init", "--help"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "--repo") {
		t.Fatalf("help = %q, want the --repo flag", out.String())
	}
}

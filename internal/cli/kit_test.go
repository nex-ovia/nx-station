package cli

import (
	"errors"
	"os"
	"os/exec"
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
	calls       []string
	origin      string // what `remote get-url origin` reports
	noDevBranch bool   // `clone -b dev` fails, leaving a partial dir behind
}

func (f *fakeKitGit) run(dir string, args ...string) (string, error) {
	f.calls = append(f.calls, dir+" | "+strings.Join(args, " "))
	switch args[0] {
	case "clone":
		// The clone target is the last argument, relative to dir; an empty repo clones to an empty dir.
		target := filepath.Join(dir, args[len(args)-1])
		if f.noDevBranch && strings.Contains(strings.Join(args, " "), "-b dev") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(target, "partial"), nil, 0o644); err != nil {
				return "", err
			}
			return "", errors.New("Remote branch dev not found in upstream origin")
		}
		return "", os.MkdirAll(target, 0o755)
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

// TestKitInitFresh: no checkout means clone dev, seed kit.toml, commit and push it, then save the repo.
func TestKitInitFresh(t *testing.T) {
	env, app, f := kitInitApp(t)
	dir := kitDir(app)
	if err := kitInit(app, testKitURL); err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Dir(dir) + " | clone -q -b dev " + testKitURL + " kit",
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

// TestKitInitDevMissingFallsBack: when the remote has no dev, the failed clone's partial dir is
// removed, the default branch is cloned, and dev is created from it.
func TestKitInitDevMissingFallsBack(t *testing.T) {
	_, app, f := kitInitApp(t)
	f.noDevBranch = true
	dir := kitDir(app)
	if err := kitInit(app, testKitURL); err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Dir(dir) + " | clone -q -b dev " + testKitURL + " kit",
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
	if _, err := os.Stat(filepath.Join(dir, "partial")); !os.IsNotExist(err) {
		t.Fatalf("partial clone left behind: %v", err)
	}
}

// kitTestGit runs git in dir with a fixed identity and fails the test on error.
func kitTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestKitInitTracksRemoteDev: with real git and a local bare origin whose HEAD is main, kit init
// checks out origin's dev commit rather than a dev forked from main.
func TestKitInitTracksRemoteDev(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	env, _, _ := testEnv(t)
	app, err := NewApp(env, "kit init", false)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	seed := filepath.Join(root, "seed")
	bare := filepath.Join(root, "origin.git")
	kitTestGit(t, root, "init", "-q", seed)
	kitTestGit(t, seed, "symbolic-ref", "HEAD", "refs/heads/main")
	kitWrite(t, filepath.Join(seed, "m.txt"), "main")
	kitTestGit(t, seed, "add", "-A")
	kitTestGit(t, seed, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "main")
	kitTestGit(t, seed, "checkout", "-q", "-b", "dev")
	kitWrite(t, filepath.Join(seed, "kit.toml"), "schema_version = 1\n")
	kitWrite(t, filepath.Join(seed, "x.txt"), "x")
	kitTestGit(t, seed, "add", "-A")
	kitTestGit(t, seed, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "x")
	kitTestGit(t, root, "init", "-q", "--bare", bare)
	kitTestGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	kitTestGit(t, seed, "push", "-q", bare, "main", "dev")
	devSHA := kitTestGit(t, seed, "rev-parse", "dev")
	mainSHA := kitTestGit(t, seed, "rev-parse", "main")
	if devSHA == mainSHA {
		t.Fatal("setup: dev and main must differ")
	}

	oldAllow, oldGit := allowLocalKitURL, kitGit
	allowLocalKitURL, kitGit = true, kit.OSGit
	t.Cleanup(func() { allowLocalKitURL, kitGit = oldAllow, oldGit })

	if err := kitInit(app, bare); err != nil {
		t.Fatal(err)
	}
	dir := kitDir(app)
	if got := kitTestGit(t, dir, "branch", "--show-current"); got != "dev" {
		t.Fatalf("branch = %q, want dev", got)
	}
	if got := kitTestGit(t, dir, "rev-parse", "HEAD"); got != devSHA {
		t.Fatalf("HEAD = %s, want origin/dev %s (main is %s)", got, devSHA, mainSHA)
	}
	if got := kitTestGit(t, dir, "rev-parse", "origin/dev"); got != devSHA {
		t.Fatalf("origin/dev = %s, want %s", got, devSHA)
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

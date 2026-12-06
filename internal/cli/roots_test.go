package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
)

// runRoots runs args through Execute and returns the exit code with the captured
// stdout and stderr.
func runRoots(t *testing.T, env Env, args ...string) (int, string, string) {
	t.Helper()
	env.Stdout.(*strings.Builder).Reset()
	env.Stderr.(*strings.Builder).Reset()
	code := Execute(env, args)
	return code, env.Stdout.(*strings.Builder).String(), env.Stderr.(*strings.Builder).String()
}

// loadCfg reads the config file that env's commands write.
func loadCfg(t *testing.T, env Env) config.Config {
	t.Helper()
	c, err := config.Load(env.ConfigPath(), "unused")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// mkdirIn creates name under home and returns its path.
func mkdirIn(t *testing.T, home, name string) string {
	t.Helper()
	dir := filepath.Join(home, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRootAddSavesAndPrints(t *testing.T) {
	env := rootsEnv(t)
	dir := mkdirIn(t, env.Home, "docs")
	code, out, _ := runRoots(t, env, "root", "add", "docs", dir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.HasPrefix(out, "root add: docs -> "+dir+" (cap 4, max 3, always_on false") {
		t.Fatalf("stdout = %q", out)
	}
	r := loadCfg(t, env).Roots
	if len(r) != 1 || r[0].Path != dir {
		t.Fatalf("saved roots = %+v", r)
	}
}

func TestRootAddNonExistentFolderFails(t *testing.T) {
	env := rootsEnv(t)
	code, _, errOut := runRoots(t, env, "root", "add", "docs", filepath.Join(env.Home, "nope"))
	if code != 1 || !strings.Contains(errOut, "not a folder") {
		t.Fatalf("exit = %d, stderr = %q; want 1 and \"not a folder\"", code, errOut)
	}
}

func TestRootAddDuplicateFails(t *testing.T) {
	env := rootsEnv(t)
	dir := mkdirIn(t, env.Home, "docs")
	runRoots(t, env, "root", "add", "docs", dir)
	code, _, errOut := runRoots(t, env, "root", "add", "docs", dir)
	if code != 1 || !strings.Contains(errOut, "already exists") {
		t.Fatalf("exit = %d, stderr = %q; want 1 and \"already exists\"", code, errOut)
	}
}

func TestRootSetChangesOnlyGivenFlags(t *testing.T) {
	env := rootsEnv(t)
	dir := mkdirIn(t, env.Home, "docs")
	runRoots(t, env, "root", "add", "docs", dir, "--always-on")
	before := loadCfg(t, env).Roots[0]
	if code, _, errOut := runRoots(t, env, "root", "set", "docs", "--max", "5"); code != 0 {
		t.Fatalf("set --max: exit %d, stderr %q", code, errOut)
	}
	after := loadCfg(t, env).Roots[0]
	if after.MaxServers != 5 || after.Capacity != before.Capacity || after.Path != before.Path || !after.AlwaysOn {
		t.Fatalf("after set --max = %+v, before = %+v", after, before)
	}
	if code, _, _ := runRoots(t, env, "root", "set", "docs", "--always-on=false"); code != 0 {
		t.Fatalf("set --always-on=false: exit %d", code)
	}
	if got := loadCfg(t, env).Roots[0]; got.AlwaysOn || got.MaxServers != 5 {
		t.Fatalf("after --always-on=false = %+v", got)
	}
}

func TestRootSetUnknownFails(t *testing.T) {
	env := rootsEnv(t)
	if code, _, _ := runRoots(t, env, "root", "set", "ghost", "--max", "2"); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
}

func TestRootRmRemovesRoot(t *testing.T) {
	env := rootsEnv(t)
	runRoots(t, env, "root", "add", "docs", mkdirIn(t, env.Home, "docs"))
	code, out, _ := runRoots(t, env, "root", "rm", "docs")
	if code != 0 || !strings.HasPrefix(out, "root removed: docs (its running servers were not stopped)") {
		t.Fatalf("exit = %d, stdout = %q", code, out)
	}
	if n := len(loadCfg(t, env).Roots); n != 0 {
		t.Fatalf("roots left = %d, want 0", n)
	}
}

func TestRootListShowsUnmappedProjects(t *testing.T) {
	env := rootsEnv(t)
	dir := mkdirIn(t, env.Home, "nex")
	c := config.Config{
		Device:   "mini",
		Projects: []string{"Nex-ovia", "AIO"},
		Roots:    []config.Root{{Name: "nex", Path: dir, Capacity: 1, MaxServers: 1, Project: "Nex-ovia"}},
	}
	if err := config.Save(env.ConfigPath(), c); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runRoots(t, env, "root", "list")
	if code != 0 || !strings.Contains(out, "| Projects without a root: AIO") {
		t.Fatalf("exit = %d, stdout = %q", code, out)
	}
}

func TestDeviceRenames(t *testing.T) {
	env := rootsEnv(t)
	code, out, _ := runRoots(t, env, "device", "mini2")
	if code != 0 || !strings.HasPrefix(out, "device: mini2 (servers are now named mini2-<root>)") {
		t.Fatalf("exit = %d, stdout = %q", code, out)
	}
	if got := loadCfg(t, env).Device; got != "mini2" {
		t.Fatalf("device = %q, want mini2", got)
	}
}

func TestDeviceInvalidNameFails(t *testing.T) {
	env := rootsEnv(t)
	if code, _, _ := runRoots(t, env, "device", "a b"); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
}

func TestProjectsSuggestsFolders(t *testing.T) {
	env := rootsEnv(t)
	mkdirIn(t, env.Home, "nex-ovia.com")
	mkdirIn(t, env.Home, "aio")
	code, out, _ := runRoots(t, env, "projects", "Nex-ovia, AIO")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{
		"2 Projects, 2 without a root",
		"Nex-ovia -> nx-station root add nex-ovia " + filepath.Join(env.Home, "nex-ovia.com"),
		"AIO -> nx-station root add aio " + filepath.Join(env.Home, "aio"),
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout = %q, missing %q", out, want)
		}
	}
	if got := loadCfg(t, env).Projects; len(got) != 2 {
		t.Fatalf("saved projects = %v", got)
	}
}

// rootsEnv returns an Env in a fresh temp home whose Stdout and Stderr are
// strings.Builders, so runRoots can read them back.
func rootsEnv(t *testing.T) Env {
	t.Helper()
	return Env{
		Home:     t.TempDir(),
		Hostname: "mini.local",
		UID:      501,
		GOOS:     "darwin",
		Stdin:    strings.NewReader(""),
		Stdout:   &strings.Builder{},
		Stderr:   &strings.Builder{},
		Exec:     fakeExec,
		Version:  "1.2.3",
	}
}

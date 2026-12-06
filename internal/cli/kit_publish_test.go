package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/kit"
)

// publishApp returns an app with a kit repo set and a kit checkout whose kit.toml is empty,
// plus a fake git installed for the test's duration. Gitleaks reports no findings unless the
// test replaces it.
func publishApp(t *testing.T) (*App, *fakeKitGit) {
	t.Helper()
	env, _, _ := testEnv(t)
	app, err := NewApp(env, "kit publish", false)
	if err != nil {
		t.Fatal(err)
	}
	c := app.Cfg
	c.Kit.Repo = testKitURL
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
	kitWrite(t, filepath.Join(kitDir(app), "kit.toml"), "schema_version = 1\n")

	f := &fakeKitGit{}
	oldGit := kitGit
	kitGit = f.run
	t.Cleanup(func() { kitGit = oldGit })
	fakeGitleaks(t, func([]byte, ...string) ([]byte, error) { return nil, nil })
	return app, f
}

// TestKitPublishClean: a clean skill is copied into the kit, recorded in kit.toml with this
// device as origin, committed and pushed, and added to Cfg.Kit.Publish.
func TestKitPublishClean(t *testing.T) {
	app, f := publishApp(t)
	kitWrite(t, filepath.Join(app.Home, ".claude", "skills", "x", "SKILL.md"), "skill body")

	if err := kitPublish(app, "x", kit.ScopePersonal, ""); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(kitDir(app), "skills", "x", "SKILL.md"))
	if err != nil || string(got) != "skill body" {
		t.Fatalf("kit copy = %q, %v; want skill body", got, err)
	}
	ix, err := kit.LoadIndex(filepath.Join(kitDir(app), "kit.toml"))
	if err != nil {
		t.Fatal(err)
	}
	want := []kit.Item{{Name: "x", Kind: kit.KindSkill, Scope: kit.ScopePersonal, Origin: app.Cfg.Device}}
	if !reflect.DeepEqual(ix.Items, want) {
		t.Fatalf("index items = %+v, want %+v", ix.Items, want)
	}
	if !contains(f.calls, kitDir(app)+" | push -q origin HEAD:dev") {
		t.Fatalf("calls = %q, want a push to origin HEAD:dev", f.calls)
	}
	if !contains(f.calls, kitDir(app)+" | commit -q -m kit: publish skill x from "+app.Cfg.Device) {
		t.Fatalf("calls = %q, want the publish commit", f.calls)
	}
	if !reflect.DeepEqual(app.Cfg.Kit.Publish, []string{"x"}) {
		t.Fatalf("Cfg.Kit.Publish = %q, want [x]", app.Cfg.Kit.Publish)
	}
}

// TestKitPublishFindingBlocks: a finding exits ExitBlocked, writes nothing to the kit, leaves
// kit.toml unchanged and makes no commit.
func TestKitPublishFindingBlocks(t *testing.T) {
	app, f := publishApp(t)
	kitWrite(t, filepath.Join(app.Home, ".claude", "skills", "x", "SKILL.md"), "jane.doe@example.com")
	fakeGitleaks(t, func([]byte, ...string) ([]byte, error) {
		return []byte(`[{"RuleID":"nx-pii-email","StartLine":3,"Match":"jane.doe@example.com"}]`), nil
	})
	tomlPath := filepath.Join(kitDir(app), "kit.toml")
	before, err := os.ReadFile(tomlPath)
	if err != nil {
		t.Fatal(err)
	}

	err = kitPublish(app, "x", kit.ScopePersonal, "")
	if code := Code(err); code != ExitBlocked {
		t.Fatalf("exit = %d (err %v), want %d", code, err, ExitBlocked)
	}
	if _, err := os.Stat(filepath.Join(kitDir(app), "skills", "x")); !os.IsNotExist(err) {
		t.Fatalf("kit skill dir exists after a blocked publish (stat err %v)", err)
	}
	after, err := os.ReadFile(tomlPath)
	if err != nil || string(after) != string(before) {
		t.Fatalf("kit.toml = %q, %v; want unchanged %q", after, err, before)
	}
	for _, c := range f.calls {
		if strings.Contains(c, " commit ") || strings.Contains(c, " push ") {
			t.Fatalf("blocked publish ran %q", c)
		}
	}
	if len(app.Cfg.Kit.Publish) != 0 {
		t.Fatalf("Cfg.Kit.Publish = %q, want unchanged", app.Cfg.Kit.Publish)
	}
}

// TestKitPublishUnknownItem: a name with no local item is an error.
func TestKitPublishUnknownItem(t *testing.T) {
	app, _ := publishApp(t)
	err := kitPublish(app, "nope", kit.ScopePersonal, "")
	if err == nil || !strings.Contains(err.Error(), "no local item nope") {
		t.Fatalf("err = %v, want no local item nope", err)
	}
}

// TestKitPublishAmbiguous: one name on two items needs --kind; with --kind it resolves.
func TestKitPublishAmbiguous(t *testing.T) {
	app, _ := publishApp(t)
	kitWrite(t, filepath.Join(app.Home, ".claude", "skills", "demo", "SKILL.md"), "s")
	kitWrite(t, filepath.Join(app.Home, ".claude", "commands", "demo.md"), "c")

	err := kitPublish(app, "demo", kit.ScopePersonal, "")
	if err == nil || !strings.Contains(err.Error(), "--kind") || !strings.Contains(err.Error(), "skill") {
		t.Fatalf("err = %v, want an ambiguity error listing kinds and --kind", err)
	}
	if err := kitPublish(app, "demo", kit.ScopePersonal, kit.KindCommand); err != nil {
		t.Fatalf("with --kind command: %v", err)
	}
}

// TestKitPublishBadScope: a scope outside personal, work and local is an error.
func TestKitPublishBadScope(t *testing.T) {
	app, _ := publishApp(t)
	kitWrite(t, filepath.Join(app.Home, ".claude", "skills", "x", "SKILL.md"), "s")
	if err := kitPublish(app, "x", kit.Scope("team"), ""); err == nil {
		t.Fatal("err = nil, want a bad scope error")
	}
}

// TestKitPublishNoKitRepo: before kit init, publish points at kit init.
func TestKitPublishNoKitRepo(t *testing.T) {
	app, _ := publishApp(t)
	c := app.Cfg
	c.Kit.Repo = ""
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
	err := kitPublish(app, "x", kit.ScopePersonal, "")
	if err == nil || !strings.Contains(err.Error(), "kit init") {
		t.Fatalf("err = %v, want a kit init hint", err)
	}
}

// contains reports whether want is one of the recorded git calls.
func contains(calls []string, want string) bool {
	for _, c := range calls {
		if c == want {
			return true
		}
	}
	return false
}

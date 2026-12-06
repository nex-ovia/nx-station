package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/kit"
)

// syncApp returns a publish-ready app (see publishApp) with the given subscribe and publish lists saved.
func syncApp(t *testing.T, subscribe, publish []string) (*App, *fakeKitGit) {
	t.Helper()
	app, f := publishApp(t)
	c := app.Cfg
	c.Kit.Subscribe = subscribe
	c.Kit.Publish = publish
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
	return app, f
}

// syncItem is an index entry published by another device.
func syncItem(name string, scope kit.Scope) kit.Item {
	return kit.Item{Name: name, Kind: kit.KindSkill, Scope: scope, Origin: "other-mac"}
}

// setKitIndex writes kit.toml with exactly items.
func setKitIndex(t *testing.T, app *App, items ...kit.Item) {
	t.Helper()
	if err := kit.SaveIndex(filepath.Join(kitDir(app), "kit.toml"), kit.Index{Items: items}); err != nil {
		t.Fatal(err)
	}
}

// writeKitSkill writes a skill body into the kit checkout.
func writeKitSkill(t *testing.T, app *App, name, body string) {
	t.Helper()
	kitWrite(t, filepath.Join(kitDir(app), "skills", name, "SKILL.md"), body)
}

// TestKitSyncInstallsSubscribed: a skill subscribed by scope is installed; one outside the subscription is not.
func TestKitSyncInstallsSubscribed(t *testing.T) {
	app, _ := syncApp(t, []string{"personal"}, nil)
	writeKitSkill(t, app, "p", "personal body")
	writeKitSkill(t, app, "w", "work body")
	setKitIndex(t, app, syncItem("p", kit.ScopePersonal), syncItem("w", kit.ScopeWork))

	if err := kitSync(app); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(app.Home, ".claude")
	got, err := os.ReadFile(filepath.Join(claude, "skills", "p", "SKILL.md"))
	if err != nil || string(got) != "personal body" {
		t.Fatalf("installed p = %q, %v; want personal body", got, err)
	}
	if _, err := os.Stat(filepath.Join(claude, "skills", "w")); !os.IsNotExist(err) {
		t.Fatalf("unsubscribed w was installed (stat err %v)", err)
	}
}

// TestKitSyncKeepsPublishedItem: an item this device publishes is never overwritten, even when subscribed.
func TestKitSyncKeepsPublishedItem(t *testing.T) {
	app, _ := syncApp(t, []string{"personal"}, []string{"x"})
	claude := filepath.Join(app.Home, ".claude")
	kitWrite(t, filepath.Join(claude, "skills", "x", "SKILL.md"), "mine")
	writeKitSkill(t, app, "x", "theirs")
	setKitIndex(t, app, syncItem("x", kit.ScopePersonal))

	if err := kitSync(app); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(claude, "skills", "x", "SKILL.md"))
	if err != nil || string(got) != "mine" {
		t.Fatalf("local x = %q, %v; want mine (not overwritten)", got, err)
	}
	if _, err := os.Stat(filepath.Join(claude, ".nx-kit-backup")); !os.IsNotExist(err) {
		t.Fatalf("backup folder exists for a published item (stat err %v)", err)
	}
}

// TestKitSyncBacksUpChangedCopy: a changed local copy of a subscribed item is backed up, then replaced.
func TestKitSyncBacksUpChangedCopy(t *testing.T) {
	app, _ := syncApp(t, []string{"personal"}, nil)
	claude := filepath.Join(app.Home, ".claude")
	kitWrite(t, filepath.Join(claude, "skills", "s", "SKILL.md"), "old")
	writeKitSkill(t, app, "s", "new")
	setKitIndex(t, app, syncItem("s", kit.ScopePersonal))

	if err := kitSync(app); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(claude, "skills", "s", "SKILL.md"))
	if err != nil || string(got) != "new" {
		t.Fatalf("installed s = %q, %v; want new", got, err)
	}
	backups, err := filepath.Glob(filepath.Join(claude, ".nx-kit-backup", "*", "skills", "s", "SKILL.md"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, %v; want exactly one", backups, err)
	}
	if b, _ := os.ReadFile(backups[0]); string(b) != "old" {
		t.Fatalf("backup = %q, want old", b)
	}
	if out := app.Stdout.(*bytes.Buffer).String(); !strings.Contains(out, "kit: installed skill s (old copy in ~/.claude/.nx-kit-backup/") {
		t.Fatalf("stdout = %q, want an installed line naming the backup", out)
	}
}

// TestKitSyncSymlinkSkipped: a symlinked target is skipped and reported, the other item still installs, and sync exits non-zero.
func TestKitSyncSymlinkSkipped(t *testing.T) {
	app, _ := syncApp(t, []string{"personal"}, nil)
	claude := filepath.Join(app.Home, ".claude")
	writeKitSkill(t, app, "a", "A")
	writeKitSkill(t, app, "b", "B")
	setKitIndex(t, app, syncItem("a", kit.ScopePersonal), syncItem("b", kit.ScopePersonal))
	if err := os.MkdirAll(filepath.Join(claude, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(claude, "skills", "a")); err != nil {
		t.Fatal(err)
	}

	if err := kitSync(app); err == nil {
		t.Fatal("err = nil, want a failure for the symlinked item")
	}
	if errOut := app.Stderr.(*bytes.Buffer).String(); !strings.Contains(errOut, "kit: skipped skill a") {
		t.Fatalf("stderr = %q, want a skipped line for a", errOut)
	}
	if fi, err := os.Lstat(filepath.Join(claude, "skills", "a")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink a was replaced (lstat %v, %v)", fi, err)
	}
	got, err := os.ReadFile(filepath.Join(claude, "skills", "b", "SKILL.md"))
	if err != nil || string(got) != "B" {
		t.Fatalf("installed b = %q, %v; want B", got, err)
	}
}

// TestKitSyncBlockedPublish: an own published item with a finding exits ExitBlocked and nothing is committed or pushed.
func TestKitSyncBlockedPublish(t *testing.T) {
	app, f := syncApp(t, nil, []string{"x"})
	kitWrite(t, filepath.Join(app.Home, ".claude", "skills", "x", "SKILL.md"), "SECRET value")
	setKitIndex(t, app, syncItem("x", kit.ScopePersonal))
	fakeGitleaks(t, func(stdin []byte, _ ...string) ([]byte, error) {
		if bytes.Contains(stdin, []byte("SECRET")) {
			return []byte(`[{"RuleID":"nx-pii-email","StartLine":1,"Match":"SECRET"}]`), nil
		}
		return nil, nil
	})

	err := kitSync(app)
	if code := Code(err); code != ExitBlocked {
		t.Fatalf("exit = %d (err %v), want %d", code, err, ExitBlocked)
	}
	for _, c := range f.calls {
		if strings.Contains(c, " commit ") || strings.Contains(c, " push ") {
			t.Fatalf("blocked sync ran %q", c)
		}
	}
}

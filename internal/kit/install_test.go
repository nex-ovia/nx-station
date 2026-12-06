package kit

import (
	"os"
	"path/filepath"
	"testing"
)

func instWrite(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func instRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func instExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestHome(t *testing.T) {
	cases := map[Kind]struct{ name, want string }{
		KindSkill:   {"demo", "skills/demo"},
		KindTool:    {"demo", "tools/demo"},
		KindCommand: {"demo", "commands/demo.md"},
		KindRule:    {"demo", "rules/demo.toml"},
		KindRouter:  {"claude-md", "CLAUDE.md"},
	}
	for kind, c := range cases {
		if got := Home(LocalItem{Name: c.name, Kind: kind}); got != c.want {
			t.Errorf("Home(%s) = %q, want %q", kind, got, c.want)
		}
	}
	if got := Home(LocalItem{Name: "x", Kind: KindSettings}); got != "" {
		t.Errorf("Home(settings) = %q, want empty", got)
	}
}

func TestInstallFreshFolderAndCommand(t *testing.T) {
	kit, claude := t.TempDir(), t.TempDir()
	instWrite(t, filepath.Join(kit, "skills/demo/SKILL.md"), "skill v1")
	instWrite(t, filepath.Join(kit, "skills/demo/sub/x.txt"), "nested")
	instWrite(t, filepath.Join(kit, "commands/cmd.md"), "cmd v1")

	skill := LocalItem{Name: "demo", Kind: KindSkill}
	if backed, err := Install(kit, claude, skill, "s1"); err != nil || backed {
		t.Fatalf("skill fresh install: backedUp=%v err=%v", backed, err)
	}
	if got := instRead(t, filepath.Join(claude, "skills/demo/sub/x.txt")); got != "nested" {
		t.Errorf("nested skill file = %q", got)
	}

	cmd := LocalItem{Name: "cmd", Kind: KindCommand}
	if backed, err := Install(kit, claude, cmd, "s1"); err != nil || backed {
		t.Fatalf("command fresh install: backedUp=%v err=%v", backed, err)
	}
	if got := instRead(t, filepath.Join(claude, "commands/cmd.md")); got != "cmd v1" {
		t.Errorf("command content = %q", got)
	}
	if instExists(filepath.Join(claude, ".nx-kit-backup")) {
		t.Error("fresh install must not create a backup dir")
	}
}

func TestInstallIdenticalIsNoop(t *testing.T) {
	kit, claude := t.TempDir(), t.TempDir()
	instWrite(t, filepath.Join(kit, "skills/demo/SKILL.md"), "same")
	instWrite(t, filepath.Join(kit, "commands/cmd.md"), "same")
	item := LocalItem{Name: "demo", Kind: KindSkill}
	cmd := LocalItem{Name: "cmd", Kind: KindCommand}
	for _, it := range []LocalItem{item, cmd} {
		if _, err := Install(kit, claude, it, "s1"); err != nil {
			t.Fatal(err)
		}
		if backed, err := Install(kit, claude, it, "s2"); err != nil || backed {
			t.Fatalf("%s re-install: backedUp=%v err=%v", it.Name, backed, err)
		}
	}
	if instExists(filepath.Join(claude, ".nx-kit-backup")) {
		t.Error("identical re-install must not create a backup dir")
	}
}

func TestInstallChangedFileBacksUpOldBytes(t *testing.T) {
	kit, claude := t.TempDir(), t.TempDir()
	kitCmd := filepath.Join(kit, "commands/cmd.md")
	localCmd := filepath.Join(claude, "commands/cmd.md")
	instWrite(t, kitCmd, "kit v1")
	if _, err := Install(kit, claude, LocalItem{Name: "cmd", Kind: KindCommand}, "s1"); err != nil {
		t.Fatal(err)
	}
	instWrite(t, localCmd, "local edit")
	instWrite(t, kitCmd, "kit v2")

	backed, err := Install(kit, claude, LocalItem{Name: "cmd", Kind: KindCommand}, "s1")
	if err != nil || !backed {
		t.Fatalf("changed install: backedUp=%v err=%v", backed, err)
	}
	if got := instRead(t, filepath.Join(claude, ".nx-kit-backup/s1/commands/cmd.md")); got != "local edit" {
		t.Errorf("backup = %q, want old bytes", got)
	}
	if got := instRead(t, localCmd); got != "kit v2" {
		t.Errorf("target = %q, want new bytes", got)
	}
}

func TestInstallFolderKeepsExtraLocalFileInBackup(t *testing.T) {
	kit, claude := t.TempDir(), t.TempDir()
	instWrite(t, filepath.Join(kit, "skills/demo/SKILL.md"), "skill")
	instWrite(t, filepath.Join(claude, "skills/demo/SKILL.md"), "skill")
	instWrite(t, filepath.Join(claude, "skills/demo/notes.txt"), "local only")

	backed, err := Install(kit, claude, LocalItem{Name: "demo", Kind: KindSkill}, "s1")
	if err != nil || !backed {
		t.Fatalf("backedUp=%v err=%v", backed, err)
	}
	if got := instRead(t, filepath.Join(claude, ".nx-kit-backup/s1/skills/demo/notes.txt")); got != "local only" {
		t.Errorf("backup notes.txt = %q", got)
	}
	if instExists(filepath.Join(claude, "skills/demo/notes.txt")) {
		t.Error("extra file must be removed from target: folders replace as a whole")
	}
	if got := instRead(t, filepath.Join(claude, "skills/demo/SKILL.md")); got != "skill" {
		t.Errorf("target SKILL.md = %q", got)
	}
}

func TestInstallFolderKeepsLocalOnlyFiles(t *testing.T) {
	kit, claude := t.TempDir(), t.TempDir()
	instWrite(t, filepath.Join(kit, "tools/demo/main.go"), "new")
	instWrite(t, filepath.Join(kit, "tools/demo/README.md"), "readme")

	tool := filepath.Join(claude, "tools/demo")
	instWrite(t, filepath.Join(tool, "main.go"), "old")
	instWrite(t, filepath.Join(tool, "extra.go"), "stale")
	instWrite(t, filepath.Join(tool, "sub/deep/old.go"), "stale nested")
	instWrite(t, filepath.Join(tool, ".env"), "SECRET=1")
	instWrite(t, filepath.Join(tool, "bin/tool"), "compiled")
	instWrite(t, filepath.Join(tool, "run.log"), "log")

	backed, err := Install(kit, claude, LocalItem{Name: "demo", Kind: KindTool}, "s1")
	if err != nil || !backed {
		t.Fatalf("backedUp=%v err=%v", backed, err)
	}
	if got := instRead(t, filepath.Join(tool, "main.go")); got != "new" {
		t.Errorf("main.go = %q, want new", got)
	}
	if got := instRead(t, filepath.Join(tool, "README.md")); got != "readme" {
		t.Errorf("README.md = %q", got)
	}
	if instExists(filepath.Join(tool, "extra.go")) {
		t.Error("stale allowlisted file extra.go must be removed")
	}
	if instExists(filepath.Join(tool, "sub")) {
		t.Error("directory emptied by removal must be removed")
	}
	if !instExists(tool) {
		t.Error("target folder itself must remain")
	}
	for rel, want := range map[string]string{
		".env":     "SECRET=1",
		"bin/tool": "compiled",
		"run.log":  "log",
	} {
		if got := instRead(t, filepath.Join(tool, rel)); got != want {
			t.Errorf("local-only %s = %q, want %q unchanged", rel, got, want)
		}
	}

	backup := filepath.Join(claude, ".nx-kit-backup/s1/tools/demo")
	if got := instRead(t, filepath.Join(backup, "extra.go")); got != "stale" {
		t.Errorf("backup extra.go = %q", got)
	}
	if got := instRead(t, filepath.Join(backup, "sub/deep/old.go")); got != "stale nested" {
		t.Errorf("backup nested file = %q", got)
	}
	if got := instRead(t, filepath.Join(backup, "main.go")); got != "old" {
		t.Errorf("backup main.go = %q, want old bytes", got)
	}
}

func TestInstallRefusesSymlinkedTarget(t *testing.T) {
	kit, claude, outside := t.TempDir(), t.TempDir(), t.TempDir()
	instWrite(t, filepath.Join(kit, "skills/demo/SKILL.md"), "kit")
	instWrite(t, filepath.Join(kit, "commands/cmd.md"), "kit")
	instWrite(t, filepath.Join(outside, "SKILL.md"), "third-party")
	instWrite(t, filepath.Join(outside, "cmd.md"), "third-party")

	if err := os.MkdirAll(filepath.Join(claude, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(claude, "skills/demo")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(claude, "commands"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "cmd.md"), filepath.Join(claude, "commands/cmd.md")); err != nil {
		t.Fatal(err)
	}

	if _, err := Install(kit, claude, LocalItem{Name: "demo", Kind: KindSkill}, "s1"); err == nil {
		t.Error("skill: expected error for symlinked target")
	}
	if _, err := Install(kit, claude, LocalItem{Name: "cmd", Kind: KindCommand}, "s1"); err == nil {
		t.Error("command: expected error for symlinked target")
	}
	if got := instRead(t, filepath.Join(outside, "SKILL.md")); got != "third-party" {
		t.Errorf("symlink target was modified: %q", got)
	}
	if got := instRead(t, filepath.Join(outside, "cmd.md")); got != "third-party" {
		t.Errorf("symlink target was modified: %q", got)
	}
	if fi, err := os.Lstat(filepath.Join(claude, "skills/demo")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("skill symlink was replaced")
	}
	if instExists(filepath.Join(claude, ".nx-kit-backup")) {
		t.Error("refused install must not create a backup dir")
	}
}

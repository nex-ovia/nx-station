package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContentHasFrontmatter(t *testing.T) {
	if !strings.HasPrefix(Content(), "---\nname: nx-station") {
		t.Fatalf("Content() does not start with nx-station frontmatter: %q", firstLine(Content()))
	}
}

func TestInstallCreatesFileWithExactContent(t *testing.T) {
	home := t.TempDir()
	changed, err := Install(home)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !changed {
		t.Fatal("Install on empty home: changed = false, want true")
	}
	got, err := os.ReadFile(Path(home))
	if err != nil {
		t.Fatalf("read installed file: %v", err)
	}
	if string(got) != Content() {
		t.Fatal("installed content differs from Content()")
	}
	info, err := os.Stat(Path(home))
	if err != nil {
		t.Fatalf("stat installed file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Fatalf("file mode = %o, want 644", perm)
	}
}

func TestInstallIdempotentLeavesMtimeAlone(t *testing.T) {
	home := t.TempDir()
	if _, err := Install(home); err != nil {
		t.Fatalf("first Install: %v", err)
	}
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(Path(home), past, past); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	changed, err := Install(home)
	if err != nil {
		t.Fatalf("second Install: %v", err)
	}
	if changed {
		t.Fatal("second Install: changed = true, want false")
	}
	info, err := os.Stat(Path(home))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if !info.ModTime().Equal(past) {
		t.Fatalf("mtime changed to %v, want %v", info.ModTime(), past)
	}
}

func TestInstallRewritesModifiedFile(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(home)), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(Path(home), []byte("stale"), 0o644); err != nil {
		t.Fatalf("seed stale file: %v", err)
	}
	changed, err := Install(home)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !changed {
		t.Fatal("Install over modified file: changed = false, want true")
	}
	got, err := os.ReadFile(Path(home))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != Content() {
		t.Fatal("file not restored to Content()")
	}
}

func TestUninstallTwiceIsNil(t *testing.T) {
	home := t.TempDir()
	if _, err := Install(home); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := Uninstall(home); err != nil {
		t.Fatalf("first Uninstall: %v", err)
	}
	if _, err := os.Stat(Path(home)); !os.IsNotExist(err) {
		t.Fatalf("SKILL.md still present after Uninstall: %v", err)
	}
	if err := Uninstall(home); err != nil {
		t.Fatalf("second Uninstall: %v", err)
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

package trust

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// newStore writes body to a fresh file under t.TempDir() with exact perm and returns a Store with a fixed clock.
func newStore(t *testing.T, body string, perm fs.FileMode) Store {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".claude.json")
	if err := os.WriteFile(p, []byte(body), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, perm); err != nil {
		t.Fatal(err)
	}
	return Store{Path: p, Now: func() time.Time { return time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC) }}
}

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// decodeAny decodes with UseNumber so large integers compare exactly.
func decodeAny(t *testing.T, b []byte) map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func perm(t *testing.T, p string) fs.FileMode {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

func TestIsTrusted(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		s := Store{Path: filepath.Join(t.TempDir(), "absent.json")}
		ok, err := s.IsTrusted("/a")
		if ok || err != nil {
			t.Fatalf("got (%v, %v), want (false, nil)", ok, err)
		}
	})
	t.Run("trusted", func(t *testing.T) {
		s := newStore(t, `{"projects":{"/a":{"hasTrustDialogAccepted":true}}}`, 0o600)
		ok, err := s.IsTrusted("/a")
		if !ok || err != nil {
			t.Fatalf("got (%v, %v), want (true, nil)", ok, err)
		}
	})
	t.Run("untrusted", func(t *testing.T) {
		s := newStore(t, `{"projects":{"/a":{"hasTrustDialogAccepted":false}}}`, 0o600)
		ok, err := s.IsTrusted("/a")
		if ok || err != nil {
			t.Fatalf("got (%v, %v), want (false, nil)", ok, err)
		}
	})
	t.Run("other project trusted only", func(t *testing.T) {
		s := newStore(t, `{"projects":{"/a":{"hasTrustDialogAccepted":true}}}`, 0o600)
		ok, err := s.IsTrusted("/b")
		if ok || err != nil {
			t.Fatalf("got (%v, %v), want (false, nil)", ok, err)
		}
	})
}

func TestTrustPreservesOtherFields(t *testing.T) {
	orig := `{
  "numStartups": 12345678901234567890,
  "theme": "dark",
  "nested": {"a": {"b": [1, 2, {"c": null}]}},
  "projects": {
    "/work/existing": {"allowedTools": ["Bash"], "lastCost": 0.5, "hasTrustDialogAccepted": false},
    "/work/other": {"hasTrustDialogAccepted": true}
  }
}
`
	s := newStore(t, orig, 0o640)

	changed, backup, err := s.Trust("/work/existing")
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}
	if ok, err := s.IsTrusted("/work/existing"); !ok || err != nil {
		t.Fatalf("IsTrusted after Trust = (%v, %v), want (true, nil)", ok, err)
	}

	// Expected = original with only the target flag flipped; everything else must be equal.
	want := decodeAny(t, []byte(orig))
	want["projects"].(map[string]any)["/work/existing"].(map[string]any)[Key] = true
	got := decodeAny(t, readFile(t, s.Path))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fields changed beyond Key:\n got  %v\n want %v", got, want)
	}

	resolved, _ := filepath.EvalSymlinks(s.Path)
	if wantBackup := resolved + ".bak.20261205-103000.000000000"; backup != wantBackup {
		t.Errorf("backup = %q, want %q", backup, wantBackup)
	}
	if b := readFile(t, backup); !bytes.Equal(b, []byte(orig)) {
		t.Error("backup bytes differ from original")
	}
	if p := perm(t, backup); p != 0o600 {
		t.Errorf("backup perm = %o, want 600", p)
	}
	if p := perm(t, s.Path); p != 0o640 {
		t.Errorf("config perm = %o, want 640", p)
	}
	if _, err := os.Stat(s.Path + ".tmp"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("tmp file left behind: %v", err)
	}
}

func TestTrustAlreadyTrusted(t *testing.T) {
	orig := `{"projects":{"/a":{"hasTrustDialogAccepted":true}}}`
	s := newStore(t, orig, 0o600)

	changed, backup, err := s.Trust("/a")
	if err != nil {
		t.Fatal(err)
	}
	if changed || backup != "" {
		t.Errorf("got (changed=%v, backup=%q), want (false, \"\")", changed, backup)
	}
	if b := readFile(t, s.Path); string(b) != orig {
		t.Error("file bytes changed for already-trusted project")
	}
	matches, err := filepath.Glob(s.Path + ".bak.*")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Errorf("backup created for no-op: %v", matches)
	}
}

func TestTrustCreatesProjectsKey(t *testing.T) {
	s := newStore(t, `{"theme":"dark"}`, 0o600)

	changed, _, err := s.Trust("/new")
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}
	if ok, err := s.IsTrusted("/new"); !ok || err != nil {
		t.Fatalf("IsTrusted = (%v, %v), want (true, nil)", ok, err)
	}
	if got := decodeAny(t, readFile(t, s.Path))["theme"]; got != "dark" {
		t.Errorf("theme = %v, want dark", got)
	}
}

func TestTrustErrShrink(t *testing.T) {
	orig := `{"projects":{},` + strings.Repeat(" ", 1000) + `"x":1}`
	s := newStore(t, orig, 0o600)

	changed, backup, err := s.Trust("/p")
	if !errors.Is(err, ErrShrink) {
		t.Fatalf("err = %v, want ErrShrink", err)
	}
	if changed || backup != "" {
		t.Errorf("got (changed=%v, backup=%q), want (false, \"\")", changed, backup)
	}
	if b := readFile(t, s.Path); string(b) != orig {
		t.Error("file changed despite ErrShrink")
	}
	matches, _ := filepath.Glob(s.Path + ".bak.*")
	if len(matches) != 0 {
		t.Errorf("backup written despite ErrShrink: %v", matches)
	}
}

func TestTrustErrNotObject(t *testing.T) {
	s := newStore(t, `[1,2]`, 0o600)

	_, _, err := s.Trust("/p")
	if !errors.Is(err, ErrNotObject) {
		t.Fatalf("err = %v, want ErrNotObject", err)
	}
	if b := readFile(t, s.Path); string(b) != `[1,2]` {
		t.Error("file changed despite ErrNotObject")
	}
}

func TestRisks(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{"permissions":{"allow":["Bash(npm:*)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[]}]}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.local.json"), []byte(`{bad json`), 0o600); err != nil {
		t.Fatal(err)
	}

	got := Risks(dir)
	want := []Risk{
		{File: ".claude/settings.json", Kind: "allow", Value: "Bash(npm:*)"},
		{File: ".claude/settings.json", Kind: "hook", Value: "PreToolUse"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Risks = %+v, want %+v", got, want)
	}
	if n := len(Risks(t.TempDir())); n != 0 {
		t.Errorf("Risks on empty dir = %d entries, want 0", n)
	}
}

func TestTrustSymlinkAndNoHTMLEscape(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.json")
	if err := os.WriteFile(real, []byte(`{"note":"a<b>&c","projects":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "claude.json")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (Store{Path: link}).Trust("/p"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink replaced: %v", err)
	}
	b, _ := os.ReadFile(real)
	if !strings.Contains(string(b), `"a<b>&c"`) {
		t.Fatalf("HTML-escaped or not written through: %s", b)
	}
}

func TestTrustBackupsNeverOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte(`{"projects":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fixed := func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC) }
	s := Store{Path: p, Now: fixed}
	if _, _, err := s.Trust("/a"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Trust("/b"); err == nil {
		t.Fatal("second trust with identical backup name must fail, not overwrite the first backup")
	}
}

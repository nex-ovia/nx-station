package kit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeGit records every call and reports staged changes or a push failure.
type fakeGit struct {
	calls   [][]string
	staged  bool
	pushErr error
}

func (f *fakeGit) run(dir string, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	switch args[0] {
	case "diff":
		if f.staged {
			return "", errors.New("exit status 1")
		}
	case "push":
		return "", f.pushErr
	}
	return "", nil
}

func TestCommitNothingStaged(t *testing.T) {
	f := &fakeGit{}
	committed, err := Commit(f.run, "/kit", "msg", []string{"a.go"})
	if err != nil || committed {
		t.Fatalf("Commit = (%v, %v), want (false, nil)", committed, err)
	}
	want := [][]string{{"add", "-A", "--", "a.go"}, {"diff", "--cached", "--quiet"}}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

func TestCommitStaged(t *testing.T) {
	f := &fakeGit{staged: true}
	committed, err := Commit(f.run, "/kit", "msg", []string{"a.go"})
	if err != nil || !committed {
		t.Fatalf("Commit = (%v, %v), want (true, nil)", committed, err)
	}
	want := [][]string{
		{"add", "-A", "--", "a.go"},
		{"diff", "--cached", "--quiet"},
		{"commit", "-q", "-m", "msg"},
		{"push", "-q", "origin", "HEAD:dev"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

func TestCommitPushError(t *testing.T) {
	f := &fakeGit{staged: true, pushErr: errors.New("denied")}
	_, err := Commit(f.run, "/kit", "msg", []string{"a.go"})
	if err == nil || !strings.Contains(err.Error(), "git push") {
		t.Fatalf("err = %v, want one mentioning git push", err)
	}
}

func TestCommitRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	kit := filepath.Join(root, "kit")
	mustGit(t, root, "init", "-q", "--bare", "-b", "dev", origin)
	mustGit(t, root, "init", "-q", "-b", "dev", kit)
	mustGit(t, kit, "config", "user.name", "test")
	mustGit(t, kit, "config", "user.email", "test@example.invalid")
	mustGit(t, kit, "config", "commit.gpgsign", "false")
	mustGit(t, kit, "remote", "add", "origin", origin)
	if err := os.WriteFile(filepath.Join(kit, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	committed, err := Commit(OSGit, kit, "add a", []string{"a.go"})
	if err != nil || !committed {
		t.Fatalf("Commit = (%v, %v), want (true, nil)", committed, err)
	}
	head := mustGit(t, kit, "rev-parse", "HEAD")
	onOrigin := mustGit(t, origin, "rev-parse", "dev")
	if head == "" || head != onOrigin {
		t.Fatalf("origin dev = %q, want local HEAD %q", onOrigin, head)
	}
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := OSGit(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return out
}

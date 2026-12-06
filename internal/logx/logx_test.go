package logx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	l, err := Open(dir, "abc123", "show", "dev1")
	if err != nil {
		t.Fatal(err)
	}
	l.Info("hello", "k", "v")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("dir perm: err=%v mode=%v, want 0700", err, st.Mode().Perm())
	}
	if l.Path != filepath.Join(dir, FileName) {
		t.Errorf("Path = %q, want %q", l.Path, filepath.Join(dir, FileName))
	}
	st, err := os.Stat(l.Path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("file perm: err=%v mode=%v, want 0600", err, st.Mode().Perm())
	}
	b, err := os.ReadFile(l.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"run=abc123", "cmd=show", "device=dev1", "msg=hello"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("log line missing %q: %s", want, b)
		}
	}
}

func TestOpenRotatesExistingLog(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, FileName)
	if err := os.WriteFile(big, make([]byte, MaxSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Open(dir, "r", "c", "d")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if _, err := os.Stat(big + ".1"); err != nil {
		t.Errorf("expected %s.1 after Open: %v", big, err)
	}
}

func TestRotate(t *testing.T) {
	cases := []struct {
		name      string
		size      int
		wantMoved bool
	}{
		{"over max is rotated", 11, true},
		{"at max is untouched", 10, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "x.log")
			if err := os.WriteFile(p, make([]byte, tc.size), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Rotate(p, 10); err != nil {
				t.Fatal(err)
			}
			_, errOrig := os.Stat(p)
			_, errOld := os.Stat(p + ".1")
			if tc.wantMoved && (errOrig == nil || errOld != nil) {
				t.Errorf("want %s moved to .1: orig err=%v, .1 err=%v", p, errOrig, errOld)
			}
			if !tc.wantMoved && (errOrig != nil || errOld == nil) {
				t.Errorf("want %s untouched: orig err=%v, .1 err=%v", p, errOrig, errOld)
			}
		})
	}
	t.Run("missing file is not an error", func(t *testing.T) {
		if err := Rotate(filepath.Join(t.TempDir(), "nope.log"), 10); err != nil {
			t.Errorf("Rotate on missing file: %v", err)
		}
	})
}

func TestTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(p, []byte("a\n\nb\n   \nc\nd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		n    int
		want string
	}{
		{10, "a|b|c|d"}, // n larger than file
		{2, "c|d"},
		{1, "d"},
	}
	for _, tc := range cases {
		got, err := Tail(p, tc.n)
		if err != nil {
			t.Fatal(err)
		}
		if g := strings.Join(got, "|"); g != tc.want {
			t.Errorf("Tail(n=%d) = %q, want %q", tc.n, g, tc.want)
		}
	}
}

func TestDiscard(t *testing.T) {
	l := Discard()
	l.Info("nowhere")
	if got := l.Link(); got != "" {
		t.Errorf("Discard().Link() = %q, want empty", got)
	}
	if err := l.Close(); err != nil {
		t.Errorf("Discard().Close() = %v", err)
	}
	var nilLogger *Logger
	if err := nilLogger.Close(); err != nil {
		t.Errorf("nil Close() = %v", err)
	}
}

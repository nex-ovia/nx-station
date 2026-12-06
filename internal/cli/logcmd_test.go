package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/logx"
)

// logFile returns the run log path inside env's temp home, the default LogDir.
func logFile(env Env) string {
	return filepath.Join(env.Home, ".local", "state", "nx-station", logx.FileName)
}

func TestLogPrintsLinkAndCreatesNothing(t *testing.T) {
	env, out, _ := testEnv(t)
	if code := Execute(env, []string{"log"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	want := "[nx-station.log](" + logFile(env) + ")\n"
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
	if _, err := os.Stat(filepath.Dir(logFile(env))); !os.IsNotExist(err) {
		t.Fatalf("log dir exists after `log`: stat err = %v", err)
	}
}

func TestLogShowRendersTable(t *testing.T) {
	env, out, _ := testEnv(t)
	path := logFile(env)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	seed := "time=2026-12-05T10:00:00.000Z level=INFO msg=started run=abc123 cmd=add device=mini\n" +
		"time=2026-12-05T10:01:00.000Z level=ERROR msg=boom run=abc123 cmd=add device=mini\n"
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Execute(env, []string{"log", "show", "2"}); code != ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	got := out.String()
	if !strings.HasPrefix(got, "TIME") || !strings.Contains(got, "ERROR") || !strings.Contains(got, "boom") {
		t.Fatalf("stdout = %q, want a table with a TIME header and the ERROR line", got)
	}
	if !strings.HasSuffix(got, "[nx-station.log]("+path+")\n") {
		t.Fatalf("stdout = %q, want it to end with the log link", got)
	}
}

func TestLogShowBadCountIsUsageError(t *testing.T) {
	for _, n := range []string{"0", "501", "many"} {
		env, _, errOut := testEnv(t)
		if code := Execute(env, []string{"log", "show", n}); code != ExitError {
			t.Fatalf("n=%s: exit = %d, want %d", n, code, ExitError)
		}
		if !strings.HasPrefix(errOut.String(), "nx-station: usage: nx-station log show [1-500]") {
			t.Fatalf("n=%s: stderr = %q", n, errOut.String())
		}
	}
}

func TestLogShowMissingFile(t *testing.T) {
	env, _, errOut := testEnv(t)
	if code := Execute(env, []string{"log", "show"}); code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
	if !strings.Contains(errOut.String(), "no log yet at") {
		t.Fatalf("stderr = %q, want it to mention %q", errOut.String(), "no log yet at")
	}
}

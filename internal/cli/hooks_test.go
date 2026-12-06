package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const hookBin = "/opt/homebrew/bin/nx-station"

// hooksEnv returns a testEnv whose PATH finds nx-station at hookBin and whose running
// binary is exe. Settings live at <Home>/.claude/settings.json.
func hooksEnv(t *testing.T, exe string) (Env, *bytes.Buffer, string) {
	t.Helper()
	env, out, _ := testEnv(t)
	env.Executable = exe
	env.LookPath = func(name string) (string, error) {
		if name == binaryName {
			return hookBin, nil
		}
		return "", os.ErrNotExist
	}
	return env, out, filepath.Join(env.Home, ".claude", "settings.json")
}

// foreignSettings is a settings file the user already has, with a hook of their own.
const foreignSettings = `{
  "model": "opus",
  "hooks": {
    "PostToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "echo hi"}]}
    ]
  }
}
`

// readJSON decodes the file at path into a map.
func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("settings not JSON: %v", err)
	}
	return m
}

// backups lists the backup files beside path.
func backups(t *testing.T, path string) []string {
	t.Helper()
	matches, err := filepath.Glob(path + ".bak-*")
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

// hookEvents returns the event names under "hooks".
func hookEvents(m map[string]any) map[string]bool {
	out := map[string]bool{}
	hooks, _ := m["hooks"].(map[string]any)
	for ev := range hooks {
		out[ev] = true
	}
	return out
}

func TestHooksInstallAbsentFile(t *testing.T) {
	env, out, path := hooksEnv(t, "/tmp/not-used/nx-station")
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d", code, ExitOK)
	}
	ev := hookEvents(readJSON(t, path))
	if !ev["UserPromptSubmit"] || !ev["PreToolUse"] {
		t.Fatalf("events = %v, want UserPromptSubmit and PreToolUse", ev)
	}
	if !strings.Contains(readFile(t, path), `"command": "`+hookBin+` scan"`) {
		t.Fatalf("settings lack the %s scan command:\n%s", hookBin, readFile(t, path))
	}
	if b := backups(t, path); len(b) != 0 {
		t.Fatalf("backups = %v, want none for a new file", b)
	}
	if want := "hooks: installed (" + hookBin + " scan) in " + path + "\n"; out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
}

func TestHooksInstallKeepsForeignContentAndBacksUp(t *testing.T) {
	env, _, path := hooksEnv(t, "/tmp/not-used/nx-station")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(foreignSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d", code, ExitOK)
	}
	m := readJSON(t, path)
	if m["model"] != "opus" {
		t.Fatalf("model = %v, want opus", m["model"])
	}
	ev := hookEvents(m)
	if !ev["PostToolUse"] || !ev["UserPromptSubmit"] || !ev["PreToolUse"] {
		t.Fatalf("events = %v, want PostToolUse plus our two", ev)
	}
	b := backups(t, path)
	if len(b) != 1 {
		t.Fatalf("backups = %v, want exactly one", b)
	}
	if got := readFile(t, b[0]); got != foreignSettings {
		t.Fatalf("backup bytes differ from original:\n%s", got)
	}
}

func TestHooksInstallTwiceIsNoOp(t *testing.T) {
	env, _, path := hooksEnv(t, "/tmp/not-used/nx-station")
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("first install exit = %d", code)
	}
	before := readFile(t, path)
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("second install exit = %d", code)
	}
	if got := readFile(t, path); got != before {
		t.Fatalf("second install changed the file:\n%s", got)
	}
	if b := backups(t, path); len(b) != 0 {
		t.Fatalf("backups = %v, want none when nothing changed", b)
	}
}

func TestHooksRemoveReturnsToForeignContent(t *testing.T) {
	env, out, path := hooksEnv(t, "/tmp/not-used/nx-station")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(foreignSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("install exit = %d", code)
	}
	out.Reset()
	if code := Execute(env, []string{"hooks", "remove"}); code != ExitOK {
		t.Fatalf("remove exit = %d", code)
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(foreignSettings), &want); err != nil {
		t.Fatal(err)
	}
	if got := readJSON(t, path); !reflect.DeepEqual(got, want) {
		t.Fatalf("after remove = %v, want %v", got, want)
	}
	if want := "hooks: removed from " + path + "\n"; out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
}

func TestHooksInvalidJSONFailsAndLeavesFile(t *testing.T) {
	env, _, path := hooksEnv(t, "/tmp/not-used/nx-station")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const bad = "{not json"
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Execute(env, []string{"hooks", "install"}); code == ExitOK {
		t.Fatal("exit = 0 for invalid JSON, want non-zero")
	}
	if got := readFile(t, path); got != bad {
		t.Fatalf("invalid file was modified: %q", got)
	}
	if b := backups(t, path); len(b) != 0 {
		t.Fatalf("backups = %v, want none", b)
	}
}

func TestHooksPrefersPathBinaryOverExecutable(t *testing.T) {
	env, _, path := hooksEnv(t, "/Users/me/go/bin/nx-station")
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	raw := readFile(t, path)
	if !strings.Contains(raw, hookBin+" scan") || strings.Contains(raw, "/Users/me/go/bin") {
		t.Fatalf("hook does not use the PATH binary:\n%s", raw)
	}
}

func TestHooksFallsBackToExecutable(t *testing.T) {
	env, _, path := hooksEnv(t, "/Users/me/go/bin/nx-station")
	env.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	if code := Execute(env, []string{"hooks", "install"}); code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(readFile(t, path), "/Users/me/go/bin/nx-station scan") {
		t.Fatalf("hook does not fall back to Executable:\n%s", readFile(t, path))
	}
}

// readFile returns the file at path as a string.
func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGitleaks replaces the gitleaks runner for the rest of the test.
func fakeGitleaks(t *testing.T, run func(stdin []byte, args ...string) ([]byte, error)) {
	t.Helper()
	old := gitleaks
	gitleaks = run
	t.Cleanup(func() { gitleaks = old })
}

func TestScanCleanExitsOK(t *testing.T) {
	fakeGitleaks(t, func(stdin []byte, args ...string) ([]byte, error) {
		return nil, nil
	})
	env, _, errOut := testEnv(t)
	env.Stdin = strings.NewReader("hello world\n")
	if code := Execute(env, []string{"scan"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitOK, errOut.String())
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", errOut.String())
	}
}

func TestScanFindingBlocksWithoutEchoingInput(t *testing.T) {
	const secret = "reach jane.doe@example.com today"
	fakeGitleaks(t, func(stdin []byte, args ...string) ([]byte, error) {
		return []byte(`[{"RuleID":"nx-pii-email","StartLine":3,"Match":"jane.doe@example.com"}]`), nil
	})
	env, _, errOut := testEnv(t)
	env.Stdin = strings.NewReader("one\ntwo\n" + secret + "\n")
	if code := Execute(env, []string{"scan"}); code != ExitBlocked {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitBlocked, errOut.String())
	}
	got := errOut.String()
	if !strings.Contains(got, "blocked: nx-pii-email on line 3") {
		t.Fatalf("stderr = %q, want the finding line", got)
	}
	if strings.Contains(got, "jane.doe") || strings.Contains(got, "reach") {
		t.Fatalf("stderr leaks input text: %q", got)
	}
}

func TestScanRunnerErrorBlocks(t *testing.T) {
	fakeGitleaks(t, func(stdin []byte, args ...string) ([]byte, error) {
		return nil, errors.New("executable file not found")
	})
	env, _, errOut := testEnv(t)
	env.Stdin = strings.NewReader("hello\n")
	if code := Execute(env, []string{"scan"}); code != ExitBlocked {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitBlocked, errOut.String())
	}
	if !strings.Contains(errOut.String(), "scan could not run, blocking") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestScanDenylistReachesConfig(t *testing.T) {
	env, _, errOut := testEnv(t)
	dir := filepath.Join(env.Home, ".config", "nx-station")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "denylist.toml"), []byte(`terms = ["Acme"]`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var seen string
	fakeGitleaks(t, func(stdin []byte, args ...string) ([]byte, error) {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--config" {
				b, err := os.ReadFile(args[i+1]) // scan removes the file after the run
				if err != nil {
					return nil, err
				}
				seen = string(b)
			}
		}
		return nil, nil
	})
	env.Stdin = strings.NewReader("Acme\n")
	if code := Execute(env, []string{"scan"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitOK, errOut.String())
	}
	if !strings.Contains(seen, "nx-deny-1") {
		t.Fatalf("config seen by gitleaks = %q, want nx-deny-1 rule", seen)
	}
}

func TestScanAllowReachesConfig(t *testing.T) {
	env, _, errOut := testEnv(t)
	dir := filepath.Join(env.Home, ".config", "nx-station")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "denylist.toml"), []byte(`allow = ["x@example.org"]`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var seen string
	fakeGitleaks(t, func(stdin []byte, args ...string) ([]byte, error) {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--config" {
				b, err := os.ReadFile(args[i+1]) // scan removes the file after the run
				if err != nil {
					return nil, err
				}
				seen = string(b)
			}
		}
		return nil, nil
	})
	env.Stdin = strings.NewReader("x@example.org\n")
	if code := Execute(env, []string{"scan"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitOK, errOut.String())
	}
	if !strings.Contains(seen, "[allowlist]") {
		t.Fatalf("config seen by gitleaks = %q, want [allowlist] block", seen)
	}
}

func TestScanReadsFileArgument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(path, []byte("from file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []byte
	fakeGitleaks(t, func(stdin []byte, args ...string) ([]byte, error) {
		got = stdin
		return nil, nil
	})
	env, _, errOut := testEnv(t)
	env.Stdin = strings.NewReader("from stdin\n")
	if code := Execute(env, []string{"scan", path}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitOK, errOut.String())
	}
	if string(got) != "from file\n" {
		t.Fatalf("gitleaks stdin = %q, want file contents", got)
	}
}

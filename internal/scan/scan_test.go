package scan

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// fakeRunner returns a Runner that ignores its input and replies with out.
func fakeRunner(out string) Runner {
	return func(stdin []byte, args ...string) ([]byte, error) {
		return []byte(out), nil
	}
}

func TestScanArgsAndConfigFile(t *testing.T) {
	const cfg = "[extend]\nuseDefault = true\n"
	var path string
	run := func(stdin []byte, args ...string) ([]byte, error) {
		want := []string{"stdin", "--config", "", "--report-format", "json", "--report-path", "-",
			"--no-banner", "--log-level", "error", "--exit-code", "0"}
		if len(args) != len(want) {
			t.Fatalf("args = %q, want %d args", args, len(want))
		}
		for i := range want {
			if i == 2 {
				continue
			}
			if args[i] != want[i] {
				t.Errorf("args[%d] = %q, want %q", i, args[i], want[i])
			}
		}
		path = args[2]
		if string(stdin) != "hello" {
			t.Errorf("stdin = %q, want %q", stdin, "hello")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read config: %v", err)
		}
		if string(data) != cfg {
			t.Errorf("config file = %q, want %q", data, cfg)
		}
		return []byte("[]"), nil
	}

	findings, err := Scan([]byte("hello"), cfg, run)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("findings = %v, want none", findings)
	}
	if path == "" {
		t.Fatal("runner was not called")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("config file still exists after Scan: stat err = %v", err)
	}
}

func TestScanMapsFindings(t *testing.T) {
	out := `[{"RuleID":"nx-pii-email","StartLine":2,"Match":"a@b.co","Secret":"a@b.co"},` +
		`{"RuleID":"nx-deny-1","StartLine":7,"Match":"Acme","Secret":"Acme"}]`
	got, err := Scan([]byte("x"), "cfg", fakeRunner(out))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	want := []Finding{{Rule: "nx-pii-email", Line: 2}, {Rule: "nx-deny-1", Line: 7}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %v, want %v", got, want)
	}
}

func TestScanCardLuhnFilter(t *testing.T) {
	out := `[{"RuleID":"nx-pii-card","StartLine":1,"Match":"4111 1111 1111 1111","Secret":"4111 1111 1111 1111"},` +
		`{"RuleID":"nx-pii-card","StartLine":2,"Match":"1700000000123","Secret":"1700000000123"}]`
	got, err := Scan([]byte("x"), "cfg", fakeRunner(out))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	want := []Finding{{Rule: "nx-pii-card", Line: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %v, want %v", got, want)
	}
}

func TestScanEmptyOutput(t *testing.T) {
	for _, out := range []string{"", "null", "  \n"} {
		got, err := Scan([]byte("x"), "cfg", fakeRunner(out))
		if err != nil {
			t.Errorf("output %q: unexpected error %v", out, err)
		}
		if len(got) != 0 {
			t.Errorf("output %q: findings = %v, want none", out, got)
		}
	}
}

func TestScanRunnerError(t *testing.T) {
	errBoom := errors.New("boom")
	run := func(stdin []byte, args ...string) ([]byte, error) {
		return nil, errBoom
	}
	_, err := Scan([]byte("x"), "cfg", run)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want wrapping %v", err, errBoom)
	}
	if !strings.HasPrefix(err.Error(), "scan: gitleaks: ") {
		t.Errorf("err = %q, want prefix %q", err, "scan: gitleaks: ")
	}
}

func TestScanBadJSON(t *testing.T) {
	_, err := Scan([]byte("x"), "cfg", fakeRunner("not json"))
	if err == nil {
		t.Fatal("expected error for bad JSON")
	}
	if !strings.HasPrefix(err.Error(), "scan: parse report: ") {
		t.Errorf("err = %q, want prefix %q", err, "scan: parse report: ")
	}
}

func TestLuhn(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"4111 1111 1111 1111", true},
		{"4111-1111-1111-1111", true},
		{"4222222222222", true},        // 13 digits, valid
		{"4111 1111 1111 1112", false}, // last digit changed
		{"1700000000123", false},
		{"4111", false},                   // too short
		{"1234567890123456789012", false}, // too long
		{"", false},
		{"4111 1111 1111 111a", false}, // non-digit
	}
	for _, tt := range tests {
		if got := luhn(tt.in); got != tt.want {
			t.Errorf("luhn(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

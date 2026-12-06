package scan

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/BurntSushi/toml"
)

var update = flag.Bool("update", false, "rewrite testdata/config.golden.toml")

var goldenInput = []string{"Acme Corp", " acme corp ", "", "proj.x"}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)

	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update to create): %v", err)
	}
	if got != string(want) {
		t.Errorf("Config mismatch in %s\n--- got ---\n%s", name, got)
	}
}

func TestConfigGolden(t *testing.T) {
	checkGolden(t, "config.golden.toml", Config(goldenInput, nil))
}

func TestConfigAllowGolden(t *testing.T) {
	checkGolden(t, "config_allow.golden.toml", Config([]string{"Acme Corp"}, []string{"me@users.noreply.github.com", ""}))
}

func TestConfigAllowParses(t *testing.T) {
	var m struct {
		Rules     []map[string]any `toml:"rules"`
		Allowlist struct {
			Regexes []string `toml:"regexes"`
		} `toml:"allowlist"`
	}
	allow := []string{"me@users.noreply.github.com", "", " ME@users.noreply.github.com "}
	if _, err := toml.Decode(Config(goldenInput, allow), &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(m.Rules) != 7 {
		t.Fatalf("rules = %d, want 7", len(m.Rules))
	}
	if len(m.Allowlist.Regexes) != 1 {
		t.Fatalf("allowlist regexes = %d, want 1 (duplicates and empties dropped)", len(m.Allowlist.Regexes))
	}
	re, err := regexp.Compile(m.Allowlist.Regexes[0])
	if err != nil {
		t.Fatalf("allowlist regex does not compile: %v", err)
	}
	if !re.MatchString("me@users.noreply.github.com") {
		t.Errorf("allowlist regex %q does not match the allowed term", m.Allowlist.Regexes[0])
	}
}

func TestPhoneRule(t *testing.T) {
	var re *regexp.Regexp
	for _, p := range piiRules {
		if p.id == "nx-pii-phone" {
			re = regexp.MustCompile(p.re)
		}
	}
	if re == nil {
		t.Fatal("nx-pii-phone rule not found in piiRules")
	}

	cases := []struct {
		s    string
		want bool
	}{
		{"(415) 555-0123", true},
		{"415-555-0123", true},
		{"415.555.0123", true},
		{"+1 415 555 0123", true},
		{"+44 207-555-0123", true},
		{"1700000000123", false},
		{"1234567890", false},
		{"20261206", false},
		{"v2.1.337", false},
		{"10.0.0.1", false},
	}
	for _, c := range cases {
		if got := re.MatchString(c.s); got != c.want {
			t.Errorf("nx-pii-phone match(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

func TestConfigParses(t *testing.T) {
	var m map[string]any
	if _, err := toml.Decode(Config(goldenInput, nil), &m); err != nil {
		t.Fatalf("decode: %v", err)
	}

	rules, ok := m["rules"].([]map[string]any)
	if !ok {
		t.Fatalf("rules: got %T", m["rules"])
	}
	if len(rules) != 7 {
		t.Fatalf("rules = %d, want 7", len(rules))
	}
	for _, r := range rules {
		re, _ := r["regex"].(string)
		if _, err := regexp.Compile(re); err != nil {
			t.Errorf("rule %v: regex does not compile: %v", r["id"], err)
		}
	}
}

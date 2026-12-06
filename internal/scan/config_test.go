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

func TestConfigGolden(t *testing.T) {
	got := Config(goldenInput)
	path := filepath.Join("testdata", "config.golden.toml")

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
		t.Errorf("Config mismatch\n--- got ---\n%s", got)
	}
}

func TestConfigParses(t *testing.T) {
	var m map[string]any
	if _, err := toml.Decode(Config(goldenInput), &m); err != nil {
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

package preflight

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const fixtureEmail = "fixture-user@example.test"

// fakeRunner answers LookPath from bins and Output from outs, keyed by "name args...".
// Commands without an entry return an error.
type fakeRunner struct {
	bins map[string]bool
	outs map[string]fakeOut
}

type fakeOut struct {
	out string
	err error
}

func (f fakeRunner) LookPath(name string) (string, error) {
	if f.bins[name] {
		return "/usr/bin/" + name, nil
	}
	return "", errors.New("not found")
}

func (f fakeRunner) Output(name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	o, ok := f.outs[key]
	if !ok {
		return "", errors.New("unexpected command: " + key)
	}
	return o.out, o.err
}

// goodRunner returns a host where every check passes. Each call builds fresh maps,
// so tests may mutate the result.
func goodRunner() fakeRunner {
	return fakeRunner{
		bins: map[string]bool{"claude": true, "tmux": true, "gitleaks": true},
		outs: map[string]fakeOut{
			"claude --version":             {out: "2.1.337 (Claude Code)"},
			"claude remote-control --help": {out: "Usage: claude remote-control [--name] [--spawn] [--capacity]"},
			"claude auth status --json":    {out: `{"loggedIn":true,"authMethod":"claude.ai","email":"` + fixtureEmail + `"}`},
			"tmux -V":                      {out: "tmux 3.6b"},
			"gitleaks version":             {out: "v8.30.1"},
			"launchctl print gui/501":      {out: "gui/501 = {}"},
		},
	}
}

func findByName(fs []Finding, name string) (Finding, bool) {
	for _, f := range fs {
		if f.Name == name {
			return f, true
		}
	}
	return Finding{}, false
}

func TestCheckStatuses(t *testing.T) {
	tests := []struct {
		name   string
		goos   string
		mutate func(r *fakeRunner)
		want   map[string]Status // exact expected set: a name absent here must not be checked
	}{
		{
			name: "linux is a single failed macos finding",
			goos: "linux",
			want: map[string]Status{"macos": Failed},
		},
		{
			name: "all good",
			goos: "darwin",
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": OK, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name:   "claude missing skips rc and login",
			goos:   "darwin",
			mutate: func(r *fakeRunner) { delete(r.bins, "claude") },
			want:   map[string]Status{"macos": OK, "claude": Missing, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name: "claude outdated is advisory and still runs rc and login",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["claude --version"] = fakeOut{out: "2.0.77 (Claude Code)"}
			},
			want: map[string]Status{"macos": OK, "claude": Advisory, "claude-rc": OK, "claude-login": OK, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name: "rc help missing --spawn",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["claude remote-control --help"] = fakeOut{out: "Usage: --name --capacity"}
			},
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": Failed, "claude-login": OK, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name: "login loggedIn false",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["claude auth status --json"] = fakeOut{out: `{"loggedIn":false,"authMethod":"claude.ai"}`}
			},
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": Failed, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name: "login authMethod api_key",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["claude auth status --json"] = fakeOut{out: `{"loggedIn":true,"authMethod":"api_key"}`}
			},
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": Failed, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name: "login output not JSON",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["claude auth status --json"] = fakeOut{out: "not json at all"}
			},
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": Failed, "tmux": OK, "gitleaks": OK, "launchd": OK},
		},
		{
			name:   "tmux missing",
			goos:   "darwin",
			mutate: func(r *fakeRunner) { delete(r.bins, "tmux") },
			want:   map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": OK, "tmux": Missing, "gitleaks": OK, "launchd": OK},
		},
		{
			name: "tmux 3.4 outdated",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["tmux -V"] = fakeOut{out: "tmux 3.4"}
			},
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": OK, "tmux": Outdated, "gitleaks": OK, "launchd": OK},
		},
		{
			name:   "gitleaks missing is advisory",
			goos:   "darwin",
			mutate: func(r *fakeRunner) { delete(r.bins, "gitleaks") },
			want:   map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": OK, "tmux": OK, "gitleaks": Advisory, "launchd": OK},
		},
		{
			name: "launchctl error",
			goos: "darwin",
			mutate: func(r *fakeRunner) {
				r.outs["launchctl print gui/501"] = fakeOut{err: errors.New("boom")}
			},
			want: map[string]Status{"macos": OK, "claude": OK, "claude-rc": OK, "claude-login": OK, "tmux": OK, "gitleaks": OK, "launchd": Failed},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := goodRunner()
			if tt.mutate != nil {
				tt.mutate(&r)
			}
			fs := Check(r, tt.goos, 501)
			if len(fs) != len(tt.want) {
				t.Fatalf("got %d findings, want %d: %#v", len(fs), len(tt.want), fs)
			}
			for name, want := range tt.want {
				f, ok := findByName(fs, name)
				if !ok {
					t.Fatalf("finding %q missing", name)
				}
				if f.Status != want {
					t.Errorf("%s status = %v, want %v", name, f.Status, want)
				}
			}
		})
	}
}

func TestGitleaks(t *testing.T) {
	r := goodRunner()
	delete(r.bins, "gitleaks")
	fs := Check(r, "darwin", 501)
	f, ok := findByName(fs, "gitleaks")
	if !ok {
		t.Fatal("gitleaks finding missing")
	}
	if f.Status != Advisory || f.Blocking() {
		t.Fatalf("gitleaks missing: status = %v, blocking = %v, want Advisory and not blocking", f.Status, f.Blocking())
	}
	if f.Fix != "brew install gitleaks" || f.BrewPkg != "gitleaks" {
		t.Errorf("gitleaks missing: Fix = %q, BrewPkg = %q", f.Fix, f.BrewPkg)
	}
	if !AllOK(fs) {
		t.Error("AllOK = false with gitleaks missing, want true: gitleaks must not block ensure or setup")
	}

	f, _ = findByName(Check(goodRunner(), "darwin", 501), "gitleaks")
	if f.Status != OK || f.Found != "8.30.1" {
		t.Errorf("gitleaks v8.30.1: status = %v, Found = %q, want OK with Found 8.30.1", f.Status, f.Found)
	}
}

func TestCheckAllOK(t *testing.T) {
	if !AllOK(Check(goodRunner(), "darwin", 501)) {
		t.Fatal("AllOK = false on a fully good host")
	}
	r := goodRunner()
	delete(r.bins, "tmux")
	if AllOK(Check(r, "darwin", 501)) {
		t.Fatal("AllOK = true with tmux missing")
	}
}

func TestCheckFixAndDetail(t *testing.T) {
	r := goodRunner()
	r.outs["claude remote-control --help"] = fakeOut{out: "Usage: --name --capacity"}
	f, _ := findByName(Check(r, "darwin", 501), "claude-rc")
	if !strings.Contains(f.Found, "--spawn") {
		t.Errorf("claude-rc Found = %q, want it to list --spawn", f.Found)
	}

	r = goodRunner()
	r.outs["claude --version"] = fakeOut{out: "2.0.77 (Claude Code)"}
	f, _ = findByName(Check(r, "darwin", 501), "claude")
	if f.Fix != "claude update" {
		t.Errorf("claude Fix = %q, want %q", f.Fix, "claude update")
	}

	r = goodRunner()
	delete(r.bins, "tmux")
	f, _ = findByName(Check(r, "darwin", 501), "tmux")
	if f.BrewPkg != "tmux" || f.Fix != "brew install tmux" {
		t.Errorf("tmux missing: BrewPkg = %q, Fix = %q", f.BrewPkg, f.Fix)
	}

	r = goodRunner()
	delete(r.bins, "claude")
	f, _ = findByName(Check(r, "darwin", 501), "claude")
	if f.BrewPkg != "" {
		t.Errorf("claude BrewPkg = %q, want empty", f.BrewPkg)
	}
}

func TestAuthEmailNeverInFindings(t *testing.T) {
	bad := goodRunner()
	bad.outs["claude auth status --json"] = fakeOut{out: "email: " + fixtureEmail}
	runners := map[string]fakeRunner{"good login": goodRunner(), "non-JSON login": bad}
	for name, r := range runners {
		dump := fmt.Sprintf("%#v", Check(r, "darwin", 501))
		if strings.Contains(dump, fixtureEmail) {
			t.Errorf("%s: fixture email leaked into findings", name)
		}
	}
}

func TestDecide(t *testing.T) {
	okF := Finding{Name: "launchd"}
	tmuxMissing := Finding{Name: "tmux", Status: Missing, BrewPkg: "tmux", Fix: "brew install tmux"}
	claudeMissing := Finding{Name: "claude", Status: Missing, Fix: "install Claude Code: https://code.claude.com/docs/en/setup"}
	tests := []struct {
		name      string
		fs        []Finding
		tty, brew bool
		want      Action
	}{
		{"all OK", []Finding{okF}, true, true, None},
		{"tmux missing, tty and brew", []Finding{okF, tmuxMissing}, true, true, PromptBrewInstall},
		{"tmux missing, no tty", []Finding{okF, tmuxMissing}, false, true, Report},
		{"tmux missing, no brew", []Finding{okF, tmuxMissing}, true, false, Report},
		{"claude missing, tty and brew", []Finding{claudeMissing, tmuxMissing}, true, true, Report},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Decide(tt.fs, tt.tty, tt.brew); got != tt.want {
				t.Errorf("Decide = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPatchOnMinorLineIsOK(t *testing.T) {
	r := goodRunner()
	r.outs["claude --version"] = fakeOut{out: "2.1.332 (Claude Code)"}
	f, _ := findByName(Check(r, "darwin", 501), "claude")
	if f.Status != OK {
		t.Fatalf("claude 2.1.332 status = %v, want OK (patch versions never warn)", f.Status)
	}
}

func TestOldClaudeIsAdvisory(t *testing.T) {
	r := goodRunner()
	r.outs["claude --version"] = fakeOut{out: "2.0.77 (Claude Code)"}
	fs := Check(r, "darwin", 501)
	f, _ := findByName(fs, "claude")
	if f.Status != Advisory || f.Found != "2.0.77" || f.Fix != "claude update" {
		t.Fatalf("claude = %+v, want Advisory with Found 2.0.77 and Fix claude update", f)
	}
	if !AllOK(fs) {
		t.Error("AllOK = false, want true: an old claude must not block")
	}
	if got := Decide(fs, true, true); got != None {
		t.Errorf("Decide = %v, want None", got)
	}
}

func TestDescribe(t *testing.T) {
	tests := []struct {
		name string
		f    Finding
		want string
	}{
		{"found, want and fix", Finding{Name: "claude", Status: Advisory, Found: "2.1.100", Want: ">= 2.1.337", Fix: "claude update"}, "claude: found 2.1.100, need >= 2.1.337: claude update"},
		{"found and fix, no want", Finding{Name: "tmux", Status: Outdated, Found: "3.4", Fix: "brew upgrade tmux"}, "tmux: found 3.4: brew upgrade tmux"},
		{"no found", Finding{Name: "claude", Status: Missing, Want: ">= 2.1.337", Fix: "install Claude Code"}, "claude: install Claude Code"},
		{"no found and no want", Finding{Name: "launchd", Status: Failed, Fix: "run from a logged-in session"}, "launchd: run from a logged-in session"},
		{"ok", Finding{Name: "macos", Status: OK, Found: "darwin"}, "macos: ok darwin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Describe(tt.f); got != tt.want {
				t.Errorf("Describe = %q, want %q", got, tt.want)
			}
		})
	}
}

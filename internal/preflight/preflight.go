// Package preflight checks the host dependencies that nx-station doctor needs.
// Every system call goes through Runner, so the checks are pure logic and tests
// supply fakes.
package preflight

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Runner is the only side-effect port. The production implementation uses os/exec.
type Runner interface {
	LookPath(name string) (string, error)
	Output(name string, args ...string) (string, error) // combined stdout
}

// Minimums are versions verified on the reference device (2026-12-05).
var (
	// MinClaude is the floor for the 2.1 line: the major.minor line, not a patch.
	// Patch differences never warn. The hard requirement is the remote-control flag
	// probe (checkRC), not this version.
	MinClaude = Version{2, 1, 0}
	MinTmux   = Version{3, 6, 0}
)

// RCFlags must all appear in `claude remote-control --help`.
var RCFlags = []string{"--name", "--spawn", "--capacity"}

// Status is the result of one check.
type Status int

// Check results: OK passes; Missing, Outdated and Failed each carry a Fix.
// Advisory passes, but Fix is recommended.
const (
	OK Status = iota
	Missing
	Outdated
	Failed
	Advisory
)

// Finding is one check result. Fix is a single human-readable command or instruction.
type Finding struct {
	Name    string // "macos", "claude", "claude-rc", "claude-login", "tmux", "gitleaks", "launchd"
	Status  Status
	Found   string // version or detail, "" if none
	Want    string // e.g. ">= 2.1.337"
	Fix     string
	BrewPkg string // set only when `brew install <BrewPkg>` fixes it (tmux)
}

// Blocking reports whether f stops the run: it is neither OK nor Advisory.
func (f Finding) Blocking() bool {
	return f.Status != OK && f.Status != Advisory
}

// Describe returns a one-line summary: "<Name>: found <Found>, need <Want>: <Fix>".
// ", need <Want>" is omitted when Want is empty. When Found is empty the summary is
// "<Name>: <Fix>". OK findings return "<Name>: ok <Found>".
func Describe(f Finding) string {
	if f.Status == OK {
		return f.Name + ": ok " + f.Found
	}
	if f.Found == "" {
		return f.Name + ": " + f.Fix
	}
	s := f.Name + ": found " + f.Found
	if f.Want != "" {
		s += ", need " + f.Want
	}
	return s + ": " + f.Fix
}

// authStatus holds the only fields Check reads from `claude auth status --json`.
// The raw output can contain account details, so it is never stored.
type authStatus struct {
	LoggedIn   bool   `json:"loggedIn"`
	AuthMethod string `json:"authMethod"`
}

// Check runs every check in order: macos, claude, claude-rc, claude-login, tmux,
// gitleaks, launchd. goos is runtime.GOOS and uid selects the launchd gui domain. Non-darwin
// hosts get only the macos finding, and the claude-rc and claude-login checks are
// skipped when the claude binary is missing.
func Check(r Runner, goos string, uid int) []Finding {
	if goos != "darwin" {
		return []Finding{{Name: "macos", Status: Failed, Fix: "nx-station supports macOS only"}}
	}
	claude, present := checkClaude(r)
	fs := []Finding{{Name: "macos", Status: OK, Found: "darwin"}, claude}
	if present {
		fs = append(fs, checkRC(r), checkLogin(r))
	}
	return append(fs, checkTmux(r), checkGitleaks(r), checkLaunchd(r, uid))
}

// AllOK reports whether no finding is Blocking. Advisory findings do not block.
func AllOK(fs []Finding) bool {
	for _, f := range fs {
		if f.Blocking() {
			return false
		}
	}
	return true
}

// Action is what the CLI should do about failures.
type Action int

// Follow-ups the CLI takes after failed checks: nothing, offer a brew install, or report.
const (
	None Action = iota
	PromptBrewInstall
	Report
)

// Decide returns None when no finding is Blocking. It returns PromptBrewInstall when
// the session is interactive, Homebrew is available, and every Blocking finding has a
// BrewPkg. Otherwise it returns Report, and the CLI prints the fixes and exits with
// code 3. Decide never installs Claude Code.
func Decide(fs []Finding, tty, brewAvailable bool) Action {
	if AllOK(fs) {
		return None
	}
	if tty && brewAvailable && allBrewFixable(fs) {
		return PromptBrewInstall
	}
	return Report
}

// allBrewFixable reports whether every Blocking finding names a Homebrew package.
func allBrewFixable(fs []Finding) bool {
	for _, f := range fs {
		if f.Blocking() && f.BrewPkg == "" {
			return false
		}
	}
	return true
}

// fail marks f as failed with the given fix.
func fail(f Finding, s Status, fix string) Finding {
	f.Status, f.Fix = s, fix
	return f
}

// checkClaude reports the Claude Code binary and whether it is present.
func checkClaude(r Runner) (Finding, bool) {
	f := Finding{Name: "claude", Want: ">= " + MinClaude.String()}
	if _, err := r.LookPath("claude"); err != nil {
		return fail(f, Missing, "install Claude Code: https://code.claude.com/docs/en/setup"), false
	}
	out, err := r.Output("claude", "--version")
	v, perr := ParseVersion(out)
	if err != nil || perr != nil {
		return fail(f, Failed, "install Claude Code: https://code.claude.com/docs/en/setup"), true
	}
	f.Found = v.String()
	if v.Less(MinClaude) {
		return fail(f, Advisory, "claude update"), true
	}
	return f, true
}

// checkRC reports whether `claude remote-control` exposes every flag in RCFlags.
// A failed help command counts as every flag missing.
func checkRC(r Runner) Finding {
	f := Finding{Name: "claude-rc", Want: "remote-control flags " + strings.Join(RCFlags, " ")}
	out, err := r.Output("claude", "remote-control", "--help")
	var missing []string
	for _, flag := range RCFlags {
		if err != nil || !strings.Contains(out, flag) {
			missing = append(missing, flag)
		}
	}
	if len(missing) == 0 {
		return f
	}
	f.Found = strings.Join(missing, " ")
	return fail(f, Failed, "claude update")
}

// checkLogin reports whether Claude Code is signed in with a claude.ai account.
// Remote Control needs that login. Output that is not valid JSON fails the check.
func checkLogin(r Runner) Finding {
	f := Finding{Name: "claude-login", Want: "claude.ai login"}
	out, err := r.Output("claude", "auth", "status", "--json")
	var st authStatus
	if err != nil || json.Unmarshal([]byte(out), &st) != nil {
		return fail(f, Failed, "claude auth login")
	}
	f.Found = st.AuthMethod
	switch {
	case !st.LoggedIn:
		return fail(f, Failed, "claude auth login")
	case st.AuthMethod != "claude.ai":
		return fail(f, Failed, "Remote Control needs a claude.ai login: claude auth login")
	}
	return f
}

// checkTmux reports the tmux binary and its version.
func checkTmux(r Runner) Finding {
	f := Finding{Name: "tmux", Want: ">= " + MinTmux.String()}
	if _, err := r.LookPath("tmux"); err != nil {
		return tmuxFail(f, Missing, "brew install tmux")
	}
	out, err := r.Output("tmux", "-V")
	v, perr := ParseVersion(out)
	if err != nil || perr != nil {
		return tmuxFail(f, Failed, "brew reinstall tmux")
	}
	f.Found = v.String()
	if v.Less(MinTmux) {
		return tmuxFail(f, Outdated, "brew upgrade tmux")
	}
	return f
}

// checkGitleaks reports the gitleaks binary used by nx-station scan. It is Advisory
// because only scan needs it, so a missing gitleaks never blocks ensure or setup.
func checkGitleaks(r Runner) Finding {
	f := Finding{Name: "gitleaks", Want: "installed (used by nx-station scan)"}
	if _, err := r.LookPath("gitleaks"); err != nil {
		f = fail(f, Advisory, "brew install gitleaks")
		f.BrewPkg = "gitleaks"
		return f
	}
	f.Found = "installed"
	out, err := r.Output("gitleaks", "version")
	if err != nil {
		return f
	}
	if v, perr := ParseVersion(strings.TrimPrefix(strings.TrimSpace(out), "v")); perr == nil {
		f.Found = v.String()
	}
	return f
}

// tmuxFail marks f as a tmux failure that Homebrew can fix.
func tmuxFail(f Finding, s Status, fix string) Finding {
	f = fail(f, s, fix)
	f.BrewPkg = "tmux"
	return f
}

// checkLaunchd reports whether launchd exposes the gui domain for uid.
func checkLaunchd(r Runner, uid int) Finding {
	f := Finding{Name: "launchd"}
	if _, err := r.Output("launchctl", "print", fmt.Sprintf("gui/%d", uid)); err != nil {
		return fail(f, Failed, "run nx-station from a logged-in macOS user session")
	}
	return f
}

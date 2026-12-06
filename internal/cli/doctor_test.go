package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// fakeHost stands in for the PATH and the commands the doctor runs. bins are the
// names LookPath finds, outs maps "name args..." to its output, and calls records
// every Exec in order. "brew install tmux" puts tmux on the PATH, as Homebrew would.
type fakeHost struct {
	bins  map[string]bool
	outs  map[string]string
	calls []string
}

// lookPath reports name as found when it is in bins.
func (h *fakeHost) lookPath(name string) (string, error) {
	if h.bins[name] {
		return "/opt/homebrew/bin/" + name, nil
	}
	return "", errors.New("not found")
}

// exec answers from outs and records the call. Unknown commands fail.
func (h *fakeHost) exec(name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	h.calls = append(h.calls, key)
	if key == "brew install tmux" {
		h.bins["tmux"] = true
		return "", nil
	}
	if out, ok := h.outs[key]; ok {
		return out, nil
	}
	return "", errors.New("unexpected command: " + key)
}

// calledBrew reports whether `brew install` ran.
func (h *fakeHost) calledBrew() bool {
	for _, c := range h.calls {
		if strings.HasPrefix(c, "brew install") {
			return true
		}
	}
	return false
}

// healthyHost returns a host on which every preflight check passes.
func healthyHost() *fakeHost {
	return &fakeHost{
		bins: map[string]bool{"claude": true, "tmux": true, "brew": true, "gitleaks": true},
		outs: map[string]string{
			"claude --version":             "2.1.337 (Claude Code)",
			"claude remote-control --help": "Usage: claude remote-control [--name] [--spawn] [--capacity]",
			"claude auth status --json":    `{"loggedIn":true,"authMethod":"claude.ai"}`,
			"tmux -V":                      "tmux 3.6b",
			"gitleaks version":             "v8.30.1",
			"launchctl print gui/501":      "gui/501 = {}",
		},
	}
}

// doctorEnv returns a testEnv wired to h, with the given platform, terminal flag
// and stdin. The buffers are the env's stdout and stderr.
func doctorEnv(t *testing.T, h *fakeHost, goos string, tty bool, stdin string) (Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	env, out, errOut := testEnv(t)
	env.GOOS = goos
	env.TTY = tty
	env.Stdin = strings.NewReader(stdin)
	env.Exec = h.exec
	env.LookPath = h.lookPath
	return env, out, errOut
}

func TestDoctorAllOK(t *testing.T) {
	h := healthyHost()
	env, out, errOut := doctorEnv(t, h, "darwin", false, "")
	if code := Execute(env, []string{"doctor"}); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "doctor: ok (claude 2.1.337, tmux 3.6.0)") {
		t.Fatalf("stdout = %q", out.String())
	}
	if h.calledBrew() {
		t.Fatal("brew ran although nothing was missing")
	}
}

func TestDoctorInstallsMissingTmux(t *testing.T) {
	h := healthyHost()
	delete(h.bins, "tmux")
	env, out, errOut := doctorEnv(t, h, "darwin", true, "y\n")
	if code := Execute(env, []string{"doctor"}); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut.String())
	}
	if !h.calledBrew() || !strings.Contains(strings.Join(h.calls, "\n"), "brew install tmux") {
		t.Fatalf("calls = %v, want brew install tmux", h.calls)
	}
	if !strings.Contains(out.String(), "Install tmux with Homebrew? [y/N]") ||
		!strings.Contains(out.String(), "doctor: ok") {
		t.Fatalf("stdout = %q", out.String())
	}
}

func TestDoctorDeclinedInstallExitsDeps(t *testing.T) {
	h := healthyHost()
	delete(h.bins, "tmux")
	env, _, errOut := doctorEnv(t, h, "darwin", true, "n\n")
	if code := Execute(env, []string{"doctor"}); code != ExitDeps {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitDeps, errOut.String())
	}
	if h.calledBrew() {
		t.Fatal("brew ran after a no")
	}
}

func TestDoctorMissingTmuxNoTTYDoesNotPrompt(t *testing.T) {
	h := healthyHost()
	delete(h.bins, "tmux")
	env, out, errOut := doctorEnv(t, h, "darwin", false, "y\n")
	if code := Execute(env, []string{"doctor"}); code != ExitDeps {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitDeps, errOut.String())
	}
	if strings.Contains(out.String(), "Install") || h.calledBrew() {
		t.Fatalf("prompted or installed without a terminal: stdout %q, calls %v", out.String(), h.calls)
	}
	if !strings.Contains(errOut.String(), "doctor: tmux: brew install tmux") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestDoctorMissingClaudeDoesNotPrompt(t *testing.T) {
	h := healthyHost()
	delete(h.bins, "claude")
	env, out, errOut := doctorEnv(t, h, "darwin", true, "y\n")
	if code := Execute(env, []string{"doctor"}); code != ExitDeps {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitDeps, errOut.String())
	}
	if strings.Contains(out.String(), "Install") || h.calledBrew() {
		t.Fatalf("prompted for a non-brew fix: stdout %q", out.String())
	}
}

func TestDoctorOutdatedClaudeIsAdvisory(t *testing.T) {
	h := healthyHost()
	h.outs["claude --version"] = "2.0.77 (Claude Code)"
	env, out, errOut := doctorEnv(t, h, "darwin", false, "")
	if code := Execute(env, []string{"doctor"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitOK, errOut.String())
	}
	if !strings.Contains(out.String(), "found") || !strings.Contains(out.String(), "claude update") {
		t.Fatalf("stdout = %q, want advisory with found and claude update", out.String())
	}
}

func TestDoctorBlockingFailureShowsFoundAndNeed(t *testing.T) {
	h := healthyHost()
	h.outs["tmux -V"] = "tmux 3.5.0"
	env, _, errOut := doctorEnv(t, h, "darwin", false, "")
	if code := Execute(env, []string{"doctor"}); code != ExitDeps {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitDeps, errOut.String())
	}
	if !strings.Contains(errOut.String(), "found 3.5.0") || !strings.Contains(errOut.String(), "need >= 3.6.0") {
		t.Fatalf("stderr = %q, want found and need", errOut.String())
	}
}

func TestDoctorNonMacOSExits2(t *testing.T) {
	h := healthyHost()
	env, _, errOut := doctorEnv(t, h, "linux", false, "")
	if code := Execute(env, []string{"doctor"}); code != ExitPlatform {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, ExitPlatform, errOut.String())
	}
}

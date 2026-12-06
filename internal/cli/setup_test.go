package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/skill"
)

// setupEnv returns a darwin Env over a healthy fake host. launchctl always succeeds
// and each call is recorded in h.calls. nxPath is where LookPath finds nx-station
// ("" means it is not on the PATH); exe is the running binary that setup may copy.
func setupEnv(t *testing.T, h *fakeHost, nxPath, exe string) (Env, *bytes.Buffer) {
	t.Helper()
	env, out, _ := doctorEnv(t, h, "darwin", false, "")
	env.Executable = exe
	env.Exec = func(name string, args ...string) (string, error) {
		if name == "launchctl" {
			h.calls = append(h.calls, strings.Join(append([]string{name}, args...), " "))
			return "", nil
		}
		return h.exec(name, args...)
	}
	env.LookPath = func(name string) (string, error) {
		if name == binaryName && nxPath != "" {
			return nxPath, nil
		}
		return h.lookPath(name)
	}
	return env, out
}

// writeBinary writes a stand-in for the running binary and returns its path.
func writeBinary(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "nx-station-build")
	if err := os.WriteFile(p, []byte("binary"), 0o700); err != nil {
		t.Fatalf("write binary: %v", err)
	}
	return p
}

// plistPath is where the ensure job's plist lands under home.
func plistPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", JobLabel+".plist")
}

// hasCallPrefix reports whether some recorded call starts with prefix.
func hasCallPrefix(calls []string, prefix string) bool {
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func TestSetupCopiesBinaryAndInstallsJob(t *testing.T) {
	h := healthyHost()
	env, out := setupEnv(t, h, "", writeBinary(t))
	if code := Execute(env, []string{"setup", "--device", "mini"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stdout %q", code, ExitOK, out.String())
	}
	c, err := config.Load(env.ConfigPath(), env.DefaultDevice())
	if err != nil || c.Device != "mini" {
		t.Fatalf("device = %q (err %v), want mini", c.Device, err)
	}
	bin := filepath.Join(env.Home, ".local", "bin", binaryName)
	if fi, err := os.Stat(bin); err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("binary at %s: stat err %v, want mode 0755", bin, err)
	}
	if _, err := os.Stat(skill.Path(env.Home)); err != nil {
		t.Fatalf("skill not installed: %v", err)
	}
	plist, err := os.ReadFile(plistPath(env.Home))
	if err != nil {
		t.Fatalf("read plist: %v", err)
	}
	if !strings.Contains(string(plist), "<string>"+bin+"</string>") {
		t.Fatalf("plist does not run %s:\n%s", bin, plist)
	}
	if !hasCallPrefix(h.calls, "launchctl bootstrap") {
		t.Fatalf("launchctl bootstrap not called; calls %v", h.calls)
	}
}

func TestSetupUsesInstalledBinaryWhenOnPath(t *testing.T) {
	h := healthyHost()
	nx := "/opt/homebrew/bin/nx-station"
	env, out := setupEnv(t, h, nx, writeBinary(t))
	if code := Execute(env, []string{"setup", "--device", "mini"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d; stdout %q", code, ExitOK, out.String())
	}
	if _, err := os.Stat(filepath.Join(env.Home, ".local", "bin", binaryName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("binary copied although one is on the PATH: stat err = %v", err)
	}
	plist, err := os.ReadFile(plistPath(env.Home))
	if err != nil {
		t.Fatalf("read plist: %v", err)
	}
	if !strings.Contains(string(plist), "<string>"+nx+"</string>") {
		t.Fatalf("plist does not run %s:\n%s", nx, plist)
	}
}

func TestSetupStopsWhenDoctorFails(t *testing.T) {
	h := healthyHost()
	delete(h.bins, "claude")
	env, _ := setupEnv(t, h, "", writeBinary(t))
	if code := Execute(env, []string{"setup"}); code != ExitDeps {
		t.Fatalf("exit = %d, want %d", code, ExitDeps)
	}
	if _, err := os.Stat(plistPath(env.Home)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("plist written after doctor failed: stat err = %v", err)
	}
}

func TestJobPATH(t *testing.T) {
	const program = "/opt/homebrew/bin/nx-station"
	cases := []struct {
		name   string
		claude bool
		want   string
	}{
		{"claude in ~/.local/bin", true, "<home>/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"},
		{"claude not found", false, "/opt/homebrew/bin:<home>/.local/bin:/usr/local/bin:/usr/bin:/bin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			app := &App{Env: Env{Home: home, LookPath: func(name string) (string, error) {
				if name == "claude" && tc.claude {
					return filepath.Join(home, ".local", "bin", "claude"), nil
				}
				return "", errors.New("not found")
			}}}
			want := strings.ReplaceAll(tc.want, "<home>", home)
			if got := jobPATH(app, program); got != want {
				t.Fatalf("jobPATH = %q, want %q", got, want)
			}
		})
	}
}

func TestUninstallRemovesJobAndSkillKeepsConfig(t *testing.T) {
	h := healthyHost()
	env, _ := setupEnv(t, h, "", writeBinary(t))
	if code := Execute(env, []string{"setup", "--device", "mini"}); code != ExitOK {
		t.Fatalf("setup exit = %d, want %d", code, ExitOK)
	}
	if code := Execute(env, []string{"uninstall"}); code != ExitOK {
		t.Fatalf("uninstall exit = %d, want %d", code, ExitOK)
	}
	if _, err := os.Stat(plistPath(env.Home)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("plist still present: stat err = %v", err)
	}
	if _, err := os.Stat(skill.Path(env.Home)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("skill still present: stat err = %v", err)
	}
	if _, err := os.Stat(env.ConfigPath()); err != nil {
		t.Fatalf("config was not kept: %v", err)
	}
}

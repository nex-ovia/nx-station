package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/skill"
	"github.com/spf13/cobra"
)

// JobLabel is the launchd label of the job that runs `nx-station ensure`.
const JobLabel = "com.nex-ovia.nx-station"

// ensureInterval is how often launchd runs `nx-station ensure`.
const ensureInterval = 5 * time.Minute

// binaryName is the file name of the command on the PATH and in ~/.local/bin.
const binaryName = "nx-station"

// init registers the setup and uninstall commands with the root command.
func init() {
	commands = append(commands, setupCommand, uninstallCommand)
}

// setupCommand builds `setup [--device NAME]`, which checks the host, saves the
// device and roots, and installs the binary, the skill and the launchd job.
func setupCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	var device string
	cmd := &cobra.Command{
		Use:   "setup [--device NAME]",
		Short: "check the host, save the device and roots, and install the launchd job and skill",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("setup", true)
			if err != nil {
				return err
			}
			return runSetup(app, device)
		},
	}
	cmd.Flags().StringVar(&device, "device", "", "name for this device")
	return cmd
}

// runSetup runs the doctor, sets the device, makes the binary reachable, installs
// the skill, and loads the launchd job. The doctor's error is returned as it is.
func runSetup(app *App, device string) error {
	if err := runDoctor(app); err != nil {
		return err
	}
	if err := chooseDevice(app, device); err != nil {
		return err
	}
	program, err := programPath(app)
	if err != nil {
		return err
	}
	if _, err := skill.Install(app.Home); err != nil {
		return err
	}
	if err := launchd(app).Install(ensureJob(app, program)); err != nil {
		return err
	}
	app.Done(fmt.Sprintf("setup: device %s, %d roots (%d always-on), skill + launchd job installed",
		app.Cfg.Device, len(app.Cfg.Roots), alwaysOnCount(app.Cfg)))
	return nil
}

// chooseDevice sets the device name from --device when given. Otherwise, in an
// interactive session, it runs the interview. Otherwise the config stays as it is.
func chooseDevice(app *App, device string) error {
	switch {
	case device != "":
		c, err := app.Cfg.SetDevice(device)
		if err != nil {
			return err
		}
		return app.Save(c)
	case app.TTY:
		return interview(app)
	}
	return nil
}

// programPath returns the absolute path launchd should run. It prefers the
// nx-station already on the PATH, Homebrew's stable link that survives upgrades.
// Otherwise it copies the running binary to <Home>/.local/bin/nx-station.
func programPath(app *App) (string, error) {
	if p, err := lookPathOf(app)(binaryName); err == nil {
		return filepath.Abs(p)
	}
	if app.Executable == "" {
		return "", errors.New("cannot locate the running nx-station binary")
	}
	dst := filepath.Join(app.Home, ".local", "bin", binaryName)
	if filepath.Clean(app.Executable) != dst {
		if err := copyExecutable(app.Executable, dst); err != nil {
			return "", err
		}
	}
	return filepath.Abs(dst)
}

// copyExecutable copies src to dst with mode 0755. It writes a temp file beside
// dst and renames it over dst, so a reader never sees a partial binary.
func copyExecutable(src, dst string) error {
	body, err := os.ReadFile(src) // #nosec G304 -- src is os.Executable() (this binary), not user input
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { // #nosec G301 -- ~/.local/bin must be world-readable/executable
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, body, 0o755); err != nil { // #nosec G703 G306 -- binary must be world-readable/executable; tmp is dst + ".tmp" under ~/.local/bin
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil { // #nosec G302 -- binary must be world-readable/executable
		return err
	}
	return os.Rename(tmp, dst)
}

// ensureJob describes the launchd job that runs `program ensure` every five
// minutes. Its PATH starts with the folder of the claude found at setup, so the job
// runs the same claude the user runs, then the program's folder and the Homebrew
// and system folders (see jobPATH).
func ensureJob(app *App, program string) host.Job {
	return host.Job{
		Label:    JobLabel,
		Program:  program,
		Args:     []string{"ensure"},
		Interval: ensureInterval,
		Env: map[string]string{
			"PATH": jobPATH(app, program),
			"HOME": app.Home,
		},
		LogPath: filepath.Join(app.LogDir(), "nx-station.launchd.log"),
	}
}

// jobPATH returns the PATH for the launchd job as a colon-separated list. It holds,
// in order: the folder of the claude found by lookPathOf (when found), the folder of
// program, <Home>/.local/bin, then /opt/homebrew/bin, /usr/local/bin, /usr/bin and
// /bin. Empty entries are skipped and a repeated folder keeps its first position.
func jobPATH(app *App, program string) string {
	var dirs []string
	if p, err := lookPathOf(app)("claude"); err == nil {
		dirs = append(dirs, filepath.Dir(p))
	}
	if program != "" {
		dirs = append(dirs, filepath.Dir(program))
	}
	dirs = append(dirs, filepath.Join(app.Home, ".local", "bin"),
		"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
	seen := make(map[string]bool, len(dirs))
	var out []string
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return strings.Join(out, ":")
}

// launchd returns the scheduler for the user's LaunchAgents folder.
func launchd(app *App) host.Launchd {
	return host.Launchd{Dir: filepath.Join(app.Home, "Library", "LaunchAgents"), UID: app.UID, Exec: app.Exec}
}

// alwaysOnCount returns how many roots of c keep their servers running.
func alwaysOnCount(c config.Config) int {
	n := 0
	for _, r := range c.Roots {
		if r.AlwaysOn {
			n++
		}
	}
	return n
}

// uninstallCommand builds `uninstall`, which removes the launchd job and the skill.
// The config is kept.
func uninstallCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "remove the launchd job and the skill (the config is kept)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("uninstall", true)
			if err != nil {
				return err
			}
			return runUninstall(app)
		},
	}
}

// runUninstall unloads and removes the launchd job, then removes the skill.
func runUninstall(app *App) error {
	if err := launchd(app).Uninstall(JobLabel); err != nil {
		return err
	}
	if err := skill.Uninstall(app.Home); err != nil {
		return err
	}
	app.Done("uninstalled launchd job and skill; config kept at " + app.ConfigPath())
	return nil
}

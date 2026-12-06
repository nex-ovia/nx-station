package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/nex-ovia/nx-station/internal/preflight"
	"github.com/spf13/cobra"
)

// init registers the doctor command with the root command.
func init() {
	commands = append(commands, doctorCommand)
}

// doctorCommand builds `doctor`, which checks the host dependencies and, in an
// interactive session with Homebrew, offers to install the missing ones.
func doctorCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "check the host dependencies and offer to install missing ones",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("doctor", true)
			if err != nil {
				return err
			}
			return runDoctor(app)
		},
	}
}

// runDoctor checks the host. When preflight.Decide says a Homebrew install is
// possible and the user agrees, it installs the packages and checks again. It
// prints the one OK line, or returns the failure report.
func runDoctor(app *App) error {
	fs := checkHost(app)
	if preflight.Decide(fs, app.TTY, brewAvailable(app)) == preflight.PromptBrewInstall && confirmBrew(app, fs) {
		if err := brewInstall(app, fs); err != nil {
			return err
		}
		fs = checkHost(app)
	}
	if !preflight.AllOK(fs) {
		return doctorReport(fs)
	}
	msg := fmt.Sprintf("doctor: ok (claude %s, tmux %s)", foundOf(fs, "claude"), foundOf(fs, "tmux"))
	if adv := advisoryList(fs); adv != "" {
		msg += " (warning: " + adv + ")"
	}
	app.Done(msg)
	return nil
}

// checkHost runs the preflight checks and logs each one: Info when OK, Warn otherwise.
func checkHost(app *App) []preflight.Finding {
	fs := preflight.Check(execRunner{exec: app.Exec, lookPath: lookPathOf(app)}, app.GOOS, app.UID)
	for _, f := range fs {
		if f.Status == preflight.OK {
			app.Log.Info("check", "name", f.Name, "found", f.Found)
		} else {
			app.Log.Warn("check", "name", f.Name, "detail", preflight.Describe(f))
		}
	}
	return fs
}

// advisoryList joins the Describe line of every Advisory finding in fs with "; ".
// It returns "" when there is none.
func advisoryList(fs []preflight.Finding) string {
	var parts []string
	for _, f := range fs {
		if f.Status == preflight.Advisory {
			parts = append(parts, preflight.Describe(f))
		}
	}
	return strings.Join(parts, "; ")
}

// lookPathOf returns the App's LookPath, or exec.LookPath when none is set.
func lookPathOf(app *App) func(string) (string, error) {
	if app.LookPath != nil {
		return app.LookPath
	}
	return exec.LookPath
}

// brewAvailable reports whether brew is on PATH.
func brewAvailable(app *App) bool {
	_, err := lookPathOf(app)("brew")
	return err == nil
}

// confirmBrew asks whether to run `brew install` for the packages in fs. It prints
// the question to stdout and reads one line from stdin. Only "y" or "yes" in any
// case means yes; a read error counts as no.
func confirmBrew(app *App, fs []preflight.Finding) bool {
	_, _ = fmt.Fprintf(app.Stdout, "Install %s with Homebrew? [y/N] ", strings.Join(brewPkgs(fs), " "))
	line, _ := bufio.NewReader(app.Stdin).ReadString('\n')
	_, _ = fmt.Fprintln(app.Stdout)
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

// brewInstall runs `brew install` for the packages in fs. A failure is returned
// with brew's output.
func brewInstall(app *App, fs []preflight.Finding) error {
	pkgs := brewPkgs(fs)
	out, err := app.Exec("brew", append([]string{"install"}, pkgs...)...)
	if err != nil {
		return fmt.Errorf("brew install %s: %w: %s", strings.Join(pkgs, " "), err, out)
	}
	return nil
}

// brewPkgs lists the Homebrew packages that fix the failing findings in fs.
func brewPkgs(fs []preflight.Finding) []string {
	var pkgs []string
	for _, f := range fs {
		if f.Status != preflight.OK && f.BrewPkg != "" {
			pkgs = append(pkgs, f.BrewPkg)
		}
	}
	return pkgs
}

// doctorReport returns the failure as a CodeError: "doctor: " followed by the
// preflight.Describe line of every Blocking finding, joined by "; ". The exit code is
// ExitPlatform when the macos check failed, else ExitDeps.
func doctorReport(fs []preflight.Finding) error {
	code := ExitDeps
	var parts []string
	for _, f := range fs {
		if !f.Blocking() {
			continue
		}
		if f.Name == "macos" {
			code = ExitPlatform
		}
		parts = append(parts, preflight.Describe(f))
	}
	return CodeError{Code: code, Err: errors.New("doctor: " + strings.Join(parts, "; "))}
}

// foundOf returns the Found value of the finding named name, or "" when absent.
func foundOf(fs []preflight.Finding, name string) string {
	for _, f := range fs {
		if f.Name == name {
			return f.Found
		}
	}
	return ""
}

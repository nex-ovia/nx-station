// Command nx-station runs the nx-station CLI on the local Mac.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"

	"github.com/nex-ovia/nx-station/internal/cli"
	"github.com/nex-ovia/nx-station/internal/host"
)

// version is the release version; set it with -ldflags "-X main.version=...".
var version = "dev"

// main runs the command tree on the arguments and exits with its code.
func main() {
	env, err := productionEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "nx-station: "+err.Error())
		os.Exit(cli.ExitError)
	}
	os.Exit(cli.Execute(env, os.Args[1:]))
}

// productionEnv fills cli.Env from the real machine. An empty hostname or
// executable path is left for the CLI to handle.
func productionEnv() (cli.Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return cli.Env{}, fmt.Errorf("home directory: %w", err)
	}
	hostname, _ := os.Hostname()
	exe, _ := os.Executable()
	return cli.Env{
		Home:       home,
		Hostname:   hostname,
		UID:        os.Getuid(),
		GOOS:       runtime.GOOS,
		TTY:        stdinIsTerminal(),
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Exec:       host.OSExec,
		LookPath:   exec.LookPath,
		Executable: exe,
		Version:    version,
	}, nil
}

// stdinIsTerminal reports whether stdin is a character device, such as a terminal.
func stdinIsTerminal() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

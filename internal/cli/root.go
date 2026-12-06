package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// commandFactory builds one subcommand. app returns the App for the command: it
// calls NewApp on first use and caches the result, so the error path can log.
type commandFactory func(app func(cmd string, logging bool) (*App, error)) *cobra.Command

// commands holds the subcommand factories. Command files append to it in init.
var commands []commandFactory

// appLoader calls NewApp at most once per Execute and keeps the result for the error path.
type appLoader struct {
	env    Env
	app    *App
	err    error
	loaded bool
}

// get returns the cached App, calling NewApp with cmd and logging on the first call.
func (l *appLoader) get(cmd string, logging bool) (*App, error) {
	if !l.loaded {
		l.app, l.err = NewApp(l.env, cmd, logging)
		l.loaded = true
	}
	return l.app, l.err
}

// Execute runs the nx-station command tree on args and returns the exit code.
// On failure it logs the error when an App exists and prints one line to env.Stderr:
// the error's first line, then the log link.
func Execute(env Env, args []string) int {
	l := &appLoader{env: env}
	root := newRoot(env)
	for _, f := range commands {
		root.AddCommand(f(l.get))
	}
	if args == nil {
		args = []string{}
	}
	root.SetArgs(args)
	err := root.Execute()
	if err != nil {
		report(env, l.app, err)
	}
	if l.app != nil {
		_ = l.app.Log.Close() // exit path: nothing useful to do if the log will not close
	}
	return Code(err)
}

// newRoot returns the root command with silenced cobra output, so Execute owns
// every line printed on failure.
func newRoot(env Env) *cobra.Command {
	root := &cobra.Command{
		Use:           "nx-station",
		Version:       env.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	root.SetIn(env.Stdin)
	return root
}

// report logs err when a is set and prints the one-line failure message to env.Stderr.
func report(env Env, a *App, err error) {
	link := ""
	if a != nil {
		a.Log.Error(err.Error())
		link = a.Log.Link()
	}
	line := "nx-station: " + strings.SplitN(err.Error(), "\n", 2)[0]
	if link != "" {
		line += "  " + link
	}
	_, _ = fmt.Fprintln(env.Stderr, line)
}

func init() {
	commands = append(commands, versionCommand)
}

// versionCommand prints "nx-station <version>". It needs no App, so it never
// creates a log file.
func versionCommand(_ func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the nx-station version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "nx-station "+cmd.Root().Version)
		},
	}
}

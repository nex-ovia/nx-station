package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"

	"github.com/nex-ovia/nx-station/internal/logx"
	"github.com/spf13/cobra"
)

// init registers the log command with the root command.
func init() {
	commands = append(commands, logCommand)
}

// logCommand builds `log`, which prints the link to the run log, and its `show`
// subcommand. Neither writes to the log, so both load the App without logging.
func logCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "log",
		Short: "print the run log link",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("log", false)
			if err != nil {
				return err
			}
			app.Done("[nx-station.log](" + app.LogPath() + ")")
			return nil
		},
	}
	cmd.AddCommand(logShowCommand(get))
	return cmd
}

// logShowCommand builds `log show [n]`, which prints the last n log lines as an aligned table.
func logShowCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "show [n]",
		Short: "show the last n run log lines",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			n, err := showCount(args)
			if err != nil {
				return err
			}
			app, err := get("log", false)
			if err != nil {
				return err
			}
			return showLog(app, n)
		},
	}
}

// showCount returns the line count from args, or logx.DefaultShow when none is given.
// Counts outside 1..logx.MaxShow are a usage error.
func showCount(args []string) (int, error) {
	if len(args) == 0 {
		return logx.DefaultShow, nil
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 || n > logx.MaxShow {
		return 0, fmt.Errorf("usage: nx-station log show [1-%d]", logx.MaxShow)
	}
	return n, nil
}

// showLog prints the last n lines of the run log, then the link to the file.
// A missing log file is reported as "no log yet".
func showLog(app *App, n int) error {
	path := app.LogPath()
	lines, err := logx.Tail(path, n)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no log yet at %s", path)
	}
	if err != nil {
		return err
	}
	_, _ = fmt.Fprint(app.Stdout, logx.Table(lines))
	_, _ = fmt.Fprintln(app.Stdout, "[nx-station.log]("+path+")")
	return nil
}

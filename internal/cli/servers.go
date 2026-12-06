package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nex-ovia/nx-station/internal/station"
	"github.com/spf13/cobra"
)

// init registers the server commands with the root command.
func init() {
	commands = append(commands, listCommand, addCommand, stopCommand, trustCommand, ensureCommand)
}

// listCommand builds `list [root]`, which shows the servers that have processes.
// With --all it also prints a table of every candidate server.
func listCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list [root]",
		Short: "list running Remote Control servers",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			all, _ := c.Flags().GetBool("all")
			app, err := get("list", true)
			if err != nil {
				return err
			}
			rows, err := app.Service().List(firstArg(args))
			if err != nil {
				return err
			}
			logRows(app, rows)
			if all {
				_, _ = fmt.Fprint(app.Stdout, listTable(rows))
			}
			app.Done(summarize(rows))
			return nil
		},
	}
	cmd.Flags().BoolP("all", "a", false, "show every candidate server and why it is or is not running")
	return cmd
}

// listTable builds the `list --all` table: one row per candidate server with its
// trust, state, PIDs and path, then a line on how to make a folder a candidate.
func listTable(rows []station.Server) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SERVER\tTRUSTED\tSTATE\tPIDS\tPATH")
	for _, r := range rows {
		trusted := "no"
		if r.Trusted {
			trusted = "yes"
		}
		pids := "-"
		if len(r.PIDs) > 0 {
			s := make([]string, len(r.PIDs))
			for i, p := range r.PIDs {
				s[i] = strconv.Itoa(p)
			}
			pids = strings.Join(s, ",")
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.Server, trusted, serverLabel(r), pids, r.Path)
	}
	_ = tw.Flush()
	b.WriteString("only git repos under a root are candidates; trust with: nx-station trust <root>/<repo>\n")
	return b.String()
}

// addCommand builds `add <root>[/<repo>]`, which starts one server.
func addCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "add <root>[/<repo>]",
		Short: "start a Remote Control server",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("add", true)
			if err != nil {
				return err
			}
			o, err := app.Service().Add(args[0])
			if err != nil {
				return err
			}
			if o.Changed {
				app.Done("started " + o.Server)
			} else {
				app.Done(fmt.Sprintf("already started: %s, state: %s", o.Server, serverLabel(station.Server{State: o.State, PIDs: o.PIDs})))
			}
			return nil
		},
	}
}

// stopCommand builds `stop <root>[/<repo>]`, which stops one server.
func stopCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "stop <root>[/<repo>]",
		Short: "stop a Remote Control server",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("stop", true)
			if err != nil {
				return err
			}
			o, err := app.Service().Stop(args[0])
			if err != nil {
				return err
			}
			if o.Changed {
				app.Done("stopped " + o.Server)
			} else {
				app.Done("not running: " + o.Server)
			}
			return nil
		},
	}
}

// trustCommand builds `trust <root>[/<repo>]`, which marks the folder trusted for Claude.
func trustCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "trust <root>[/<repo>]",
		Short: "mark a server's folder as trusted in ~/.claude.json",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("trust", true)
			if err != nil {
				return err
			}
			o, err := app.Service().Trust(args[0])
			if err != nil {
				return err
			}
			if o.Changed {
				app.Done("trusted " + args[0])
			} else {
				app.Done("already trusted: " + args[0])
			}
			return nil
		},
	}
}

// ensureCommand builds `ensure`, which passes the preflight gate and then starts
// every always-on root whose server is down.
func ensureCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "ensure",
		Short: "start every always-on server that is down",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("ensure", true)
			if err != nil {
				return err
			}
			if err := preflightGate(app); err != nil {
				return err
			}
			started, err := app.Service().Ensure()
			if err != nil {
				return err
			}
			if len(started) == 0 {
				app.Done("ensure: all up")
			} else {
				app.Done("ensure: started " + strings.Join(started, ", "))
			}
			return nil
		},
	}
}

// firstArg returns args[0], or "" when there are no args.
func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// serverLabel shows a row's state: "idle" when no process is up, "running" when a
// process is up but its state is not captured yet, else the captured state.
func serverLabel(r station.Server) string {
	if len(r.PIDs) == 0 {
		return "idle"
	}
	if r.State == "" {
		return "running"
	}
	return string(r.State)
}

// summarize builds the one-line list output: "servers: spec=state, ..." for the
// rows that have processes, or "servers: none".
func summarize(rows []station.Server) string {
	var parts []string
	for _, r := range rows {
		if len(r.PIDs) > 0 {
			parts = append(parts, r.Spec+"="+serverLabel(r))
		}
	}
	if len(parts) == 0 {
		return "servers: none"
	}
	return "servers: " + strings.Join(parts, ", ")
}

// logRows writes one INFO "server" record for each row that is running or trusted.
func logRows(app *App, rows []station.Server) {
	for _, r := range rows {
		if len(r.PIDs) == 0 && !r.Trusted {
			continue
		}
		app.Log.Info("server", "server", r.Server, "path", r.Path,
			"trusted", r.Trusted, "state", serverLabel(r), "pids", r.PIDs)
	}
}

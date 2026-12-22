package cli

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nex-ovia/nx-station/internal/dashboard"
	"github.com/nex-ovia/nx-station/internal/host"
	"github.com/nex-ovia/nx-station/internal/session"
	"github.com/spf13/cobra"
)

const (
	dashboardLabel = JobLabel + ".dashboard"
	dashboardPort  = 8799
	mountPath      = "/station"
	sessionRows    = 20
)

func init() {
	commands = append(commands, sessionsCommand, resumeCommand, attachCommand, dashboardCommand)
}

type getApp = func(cmd string, logging bool) (*App, error)

func (a *App) index() *session.Index { return &session.Index{Home: a.Home} }

func (a *App) terminal() host.Tmux { return host.Tmux{Session: tmuxSession, Exec: a.Exec} }

func (a *App) find(ref string) (session.Session, error) {
	all, err := a.index().List()
	if err != nil {
		return session.Session{}, err
	}
	return session.Find(all, ref)
}

// sessionsCommand builds `sessions [text]`, which lists the sessions on this device.
func sessionsCommand(get getApp) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sessions [text]",
		Short: "list Claude Code sessions on this device",
		RunE: func(c *cobra.Command, args []string) error {
			app, err := get("sessions", false)
			if err != nil {
				return err
			}
			all, err := app.index().List()
			if err != nil {
				return err
			}
			rows := session.Filter(all, strings.Join(args, " "))
			if more, _ := c.Flags().GetBool("all"); !more && len(rows) > sessionRows {
				rows = rows[:sessionRows]
			}
			tw := tabwriter.NewWriter(app.Stdout, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "ID\tSTATE\tUPDATED\tTITLE\tFOLDER")
			for _, s := range rows {
				state := "stopped"
				if s.Live {
					state = "live"
				}
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%.60s\t%s\n", s.Short(), state, s.Updated.Format("01-02 15:04"), s.Title, s.Dir)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolP("all", "a", false, "show every match, not the newest 20")
	return cmd
}

// resumeCommand builds `resume <id|title>`.
func resumeCommand(get getApp) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resume <id|title>",
		Short: "continue a session in tmux, with Remote Control",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			app, err := get("resume", true)
			if err != nil {
				return err
			}
			s, err := app.find(args[0])
			if err != nil {
				return err
			}
			local, _ := c.Flags().GetBool("local")
			res, err := session.Resume(app.terminal(), time.Sleep, s, local)
			if err != nil {
				return err
			}
			if res.Prompt != "" {
				res.Message += ": nx-station attach " + s.Short()
			}
			app.Done(res.Message)
			return nil
		},
	}
	cmd.Flags().Bool("local", false, "no Remote Control: the session stays off claude.ai")
	return cmd
}

// attachCommand builds `attach <id|title>`, which shows a resumed session here.
func attachCommand(get getApp) *cobra.Command {
	return &cobra.Command{
		Use:   "attach <id|title>",
		Short: "attach this terminal to a resumed session",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("attach", false)
			if err != nil {
				return err
			}
			s, err := app.find(args[0])
			if err != nil {
				return err
			}
			target := s.Tmux
			if target == "" {
				target = tmuxSession + ":" + s.Window()
			}
			c := exec.Command("tmux", "attach-session", "-t", target) // #nosec G204 -- fixed program, no shell, target from the owner's tmux
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			return c.Run()
		},
	}
}

// dashboardOpts are the flags shared by `dashboard serve` and `dashboard on`.
type dashboardOpts struct {
	port   int
	allow  []string
	models []string
	ollama string
}

// args is the command line launchd runs.
func (o *dashboardOpts) args() []string {
	args := []string{"dashboard", "serve", "--port", strconv.Itoa(o.port)}
	for _, a := range o.allow {
		args = append(args, "--allow", a)
	}
	if o.ollama != "" {
		args = append(args, "--ollama", o.ollama)
	}
	for _, m := range o.models {
		args = append(args, "--model", m)
	}
	return args
}

// dashboardCommand builds `dashboard serve|on|off`.
func dashboardCommand(get getApp) *cobra.Command {
	o := &dashboardOpts{}
	root := &cobra.Command{Use: "dashboard", Short: "the session web page on your tailnet"}
	root.AddCommand(passcodeCommand(get))
	f := root.PersistentFlags()
	f.IntVar(&o.port, "port", dashboardPort, "loopback port")
	f.StringSliceVar(&o.allow, "allow", nil, "Tailscale logins allowed (default: this machine's owner)")
	f.StringVar(&o.ollama, "ollama", "", "Ollama model offered as \"local\" for Ask")
	f.StringArrayVar(&o.models, "model", nil, "extra Ask model, name=command (prompt on stdin)")
	for _, c := range []struct {
		use, short string
		run        func(*App, *dashboardOpts) error
	}{
		{"serve", "run the web page in this terminal", serveDashboard},
		{"on", "keep the page running and publish it at https://<device>/station/", dashboardOn},
		{"off", "stop and unpublish the page", dashboardOff},
	} {
		root.AddCommand(&cobra.Command{
			Use:   c.use,
			Short: c.short,
			Args:  cobra.NoArgs,
			RunE: func(_ *cobra.Command, _ []string) error {
				app, err := get("dashboard", true)
				if err != nil {
					return err
				}
				return c.run(app, o)
			},
		})
	}
	return root
}

func serveDashboard(app *App, o *dashboardOpts) error {
	self, err := tailscaleSelf(app.Exec)
	if err != nil {
		return err
	}
	allow := o.allow
	if len(allow) == 0 {
		allow = []string{self.login}
	}
	cmds, err := askModels(o.ollama, o.models)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(o.port))
	index := app.index()
	srv := &http.Server{
		Addr:              addr,
		ReadHeaderTimeout: 10 * time.Second,
		Handler: dashboard.Handler(dashboard.Config{
			Passcode:   app.passcodePath(),
			Stations:   app.stations,
			StationAct: app.stationAct,
			Device:     app.Cfg.Device,
			User:       filepath.Base(app.Home),
			Allow:      allow,
			Hosts:      []string{self.dns, addr},
			Models:     cmds,
			List:       index.List,
			History:    index.History,
			Resume: func(s session.Session, local bool) (session.Result, error) {
				app.Log.Info("dashboard resume", "session", s.ID, "local", local)
				return session.Resume(app.terminal(), time.Sleep, s, local)
			},
			Answer: func(s session.Session, yes bool) (session.Result, error) {
				app.Log.Info("dashboard trust answer", "session", s.ID, "dir", s.Dir, "yes", yes)
				if !yes {
					return session.Cancel(app.terminal(), s)
				}
				return session.Approve(app.terminal(), time.Sleep, s)
			},
		}),
	}
	app.Log.Info("dashboard listening", "addr", addr)
	return srv.ListenAndServe()
}

func dashboardOn(app *App, o *dashboardOpts) error {
	self, err := tailscaleSelf(app.Exec)
	if err != nil {
		return err
	}
	// The PATH link, not the resolved file: a Homebrew upgrade removes the old one.
	program, err := programPath(app)
	if err != nil {
		return err
	}
	job := ensureJob(app, program)
	job.Label, job.Args, job.KeepAlive = dashboardLabel, o.args(), true
	job.LogPath = filepath.Join(app.LogDir(), "nx-station.dashboard.log")
	if err := launchd(app).Install(job); err != nil {
		return err
	}
	// serve, never funnel: the page stays inside the tailnet.
	out, err := app.Exec("tailscale", "serve", "--bg", "--https=443", "--set-path", mountPath,
		fmt.Sprintf("http://127.0.0.1:%d", o.port))
	if err != nil {
		return wrapOut(err, out)
	}
	app.Done("dashboard on: https://" + self.dns + mountPath + "/")
	return nil
}

func dashboardOff(app *App, _ *dashboardOpts) error {
	out, serveErr := app.Exec("tailscale", "serve", "--https=443", "--set-path", mountPath, "off")
	err := errors.Join(wrapOut(serveErr, out), launchd(app).Uninstall(dashboardLabel))
	if err == nil {
		app.Done("dashboard off")
	}
	return err
}

func wrapOut(err error, out string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("tailscale serve: %w: %s", err, out)
}

// askModels builds the Ask commands. claude runs with no tools and keeps no
// session, so session text cannot make it act and Ask does not fill the list.
func askModels(ollama string, extra []string) (map[string][]string, error) {
	m := map[string][]string{
		"claude": {"claude", "-p", "--no-session-persistence", "--tools", "", "--model", "haiku"},
	}
	if ollama != "" {
		m["local"] = []string{"ollama", "run", "--think=false", ollama}
	}
	for _, e := range extra {
		name, command, ok := strings.Cut(e, "=")
		if !ok || name == "" || len(strings.Fields(command)) == 0 {
			return nil, fmt.Errorf("--model %q: want name=command", e)
		}
		m[name] = strings.Fields(command)
	}
	return m, nil
}

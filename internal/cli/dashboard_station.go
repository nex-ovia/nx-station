package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/dashboard"
	"github.com/nex-ovia/nx-station/internal/station"
	"github.com/spf13/cobra"
)

func (a *App) passcodePath() string {
	return filepath.Join(filepath.Dir(a.ConfigPath()), "dashboard.pass")
}

// service reads the config again, so roots added while the page runs show up.
func (a *App) service() (*station.Service, error) {
	cfg, err := config.Load(a.ConfigPath(), a.DefaultDevice())
	if err != nil {
		return nil, err
	}
	fresh := *a
	fresh.Cfg = cfg
	return fresh.Service(), nil
}

func (a *App) stations() ([]dashboard.Station, error) {
	s, err := a.service()
	if err != nil {
		return nil, err
	}
	rows, err := s.List("")
	if err != nil {
		return nil, err
	}
	out := make([]dashboard.Station, 0, len(rows))
	for _, r := range rows {
		out = append(out, dashboard.Station{Spec: r.Spec, State: serverLabel(r), Running: len(r.PIDs) > 0, Trusted: r.Trusted})
	}
	return out, nil
}

func (a *App) stationAct(spec string, start bool) (string, error) {
	s, err := a.service()
	if err != nil {
		return "", err
	}
	a.Log.Info("dashboard station", "spec", spec, "start", start)
	act, verb := s.Stop, "stopped "
	if start {
		act, verb = s.Add, "started "
	}
	o, err := act(spec)
	if err != nil {
		return "", err
	}
	return verb + o.Server, nil
}

// passcodeCommand builds `dashboard passcode`, which only works at a terminal so
// the passcode never appears in arguments, history or logs.
func passcodeCommand(get getApp) *cobra.Command {
	return &cobra.Command{
		Use:   "passcode",
		Short: "set the passcode the web page asks for",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("dashboard", false)
			if err != nil {
				return err
			}
			if !app.TTY {
				return errors.New("run this in a terminal")
			}
			_ = stty("-echo")
			defer func() { _ = stty("echo") }()
			in := bufio.NewReader(app.Stdin)
			read := func(prompt string) string {
				_, _ = fmt.Fprint(app.Stdout, prompt)
				line, _ := in.ReadString('\n')
				_, _ = fmt.Fprintln(app.Stdout)
				return strings.TrimRight(line, "\r\n")
			}
			pass := read(fmt.Sprintf("New passcode (%d+ characters): ", dashboard.MinPasscode))
			if pass != read("Again: ") {
				return errors.New("the two entries differ")
			}
			if err := dashboard.SavePasscode(app.passcodePath(), pass); err != nil {
				return err
			}
			app.Done("passcode saved")
			return nil
		},
	}
}

func stty(arg string) error {
	c := exec.Command("stty", arg) // #nosec G204 -- fixed program and argument
	c.Stdin = os.Stdin
	return c.Run()
}

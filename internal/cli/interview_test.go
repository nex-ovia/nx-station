package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/logx"
)

// interviewApp returns an App over a temp home whose stdin is answers. Each name
// in folders is created as a directory in the home. Stdout is returned captured.
func interviewApp(t *testing.T, answers string, folders ...string) (*App, *bytes.Buffer) {
	t.Helper()
	env, out, _ := testEnv(t)
	env.Stdin = strings.NewReader(answers)
	for _, f := range folders {
		if err := os.MkdirAll(filepath.Join(env.Home, f), 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", f, err)
		}
	}
	return &App{Env: env, Cfg: config.Config{Device: "old"}, Log: logx.Discard()}, out
}

func TestInterviewAddsRootAndListsMissingFolder(t *testing.T) {
	app, out := interviewApp(t, "mini2\nNex-ovia, AIO\ny\ny\n", "nex-ovia.com")
	if err := interview(app); err != nil {
		t.Fatalf("interview: %v", err)
	}
	c := app.Cfg
	if c.Device != "mini2" {
		t.Fatalf("Device = %q, want mini2", c.Device)
	}
	_, r := c.FindRoot("nex-ovia")
	if r == nil {
		t.Fatalf("no root nex-ovia in %+v", c.Roots)
	}
	if !r.AlwaysOn || r.Project != "Nex-ovia" {
		t.Fatalf("root nex-ovia = %+v, want always_on and project Nex-ovia", *r)
	}
	if want := filepath.Join(app.Home, "nex-ovia.com"); r.Path != want {
		t.Fatalf("root path = %q, want %q", r.Path, want)
	}
	if !strings.Contains(out.String(), "No folder found for: AIO") {
		t.Fatalf("stdout %q does not list AIO as missing a folder", out.String())
	}
	loaded, err := config.Load(app.ConfigPath(), "unused")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Device != "mini2" || len(loaded.Roots) != 1 {
		t.Fatalf("saved config = %+v, want device mini2 and one root", loaded)
	}
}

func TestInterviewEmptyAnswersKeepDefaults(t *testing.T) {
	app, _ := interviewApp(t, "\n\n\n\n", "nex-ovia.com")
	app.Cfg = config.Config{Device: "mini", Projects: []string{"Nex-ovia"}}
	if err := interview(app); err != nil {
		t.Fatalf("interview: %v", err)
	}
	if app.Cfg.Device != "mini" {
		t.Fatalf("Device = %q, want mini", app.Cfg.Device)
	}
	if !reflect.DeepEqual(app.Cfg.Projects, []string{"Nex-ovia"}) {
		t.Fatalf("Projects = %v, want [Nex-ovia]", app.Cfg.Projects)
	}
	_, r := app.Cfg.FindRoot("nex-ovia")
	if r == nil || r.AlwaysOn {
		t.Fatalf("root nex-ovia = %+v, want added and not always on", r)
	}
}

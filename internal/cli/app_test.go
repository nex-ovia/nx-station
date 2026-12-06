package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/logx"
)

// fakeExec stands in for host.OSExec so no test runs a real command.
func fakeExec(string, ...string) (string, error) { return "", nil }

// testEnv returns an Env rooted in a fresh temp home, with its stdout and stderr captured.
func testEnv(t *testing.T) (Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := Env{
		Home:     t.TempDir(),
		Hostname: "Amits-Mac-mini.local",
		UID:      501,
		GOOS:     "darwin",
		Stdin:    strings.NewReader(""),
		Stdout:   &out,
		Stderr:   &errOut,
		Exec:     fakeExec,
		Version:  "1.2.3",
	}
	return env, &out, &errOut
}

func TestDefaultDevice(t *testing.T) {
	env, _, _ := testEnv(t)
	if got := env.DefaultDevice(); got != "amits-mac-mini" {
		t.Fatalf("DefaultDevice() = %q, want amits-mac-mini", got)
	}
	env.Hostname = ""
	if got := env.DefaultDevice(); got != "device" {
		t.Fatalf("empty hostname: DefaultDevice() = %q, want device", got)
	}
}

func TestNewAppMissingConfigUsesDefaults(t *testing.T) {
	env, _, _ := testEnv(t)
	app, err := NewApp(env, "list", true)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	if app.Cfg.Device != "amits-mac-mini" {
		t.Fatalf("Device = %q, want amits-mac-mini", app.Cfg.Device)
	}
	want := filepath.Join(env.Home, ".local", "state", "nx-station", logx.FileName)
	if app.Log.Path != want {
		t.Fatalf("log path = %q, want %q", app.Log.Path, want)
	}
}

func TestLogDir(t *testing.T) {
	env, _, _ := testEnv(t)
	root := filepath.Join(env.Home, "nexovia")
	app := &App{Env: env, Cfg: config.Config{Roots: []config.Root{
		{Name: "nexovia", Path: root, AlwaysOn: true},
	}}}
	if got, want := app.LogDir(), filepath.Join(root, "_logs"); got != want {
		t.Fatalf("always-on LogDir = %q, want %q", got, want)
	}
	app.Cfg.LogDir = "~/logs"
	if got, want := app.LogDir(), filepath.Join(env.Home, "logs"); got != want {
		t.Fatalf("configured LogDir = %q, want %q", got, want)
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	env, _, _ := testEnv(t)
	app := &App{Env: env, Log: logx.Discard()}
	want := config.Config{
		SchemaVersion: config.SchemaVersion,
		Device:        "mini",
		Roots: []config.Root{
			{Name: "nexovia", Path: filepath.Join(env.Home, "nexovia"), Capacity: 4, MaxServers: 3},
		},
	}
	if err := app.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := config.Load(env.ConfigPath(), env.DefaultDevice())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reloaded config = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(app.Cfg, want) {
		t.Fatalf("app.Cfg not updated after Save")
	}
}

func TestSaveInvalidWritesNothing(t *testing.T) {
	env, _, _ := testEnv(t)
	app := &App{Env: env, Log: logx.Discard()}
	err := app.Save(config.Config{Device: "bad name!"})
	if !errors.Is(err, config.ErrInvalidName) {
		t.Fatalf("Save invalid: err = %v, want ErrInvalidName", err)
	}
	if _, err := os.Stat(env.ConfigPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("config file exists after invalid Save: stat err = %v", err)
	}
}

func TestDonePrintsOneLineWithLogLink(t *testing.T) {
	env, out, _ := testEnv(t)
	app, err := NewApp(env, "list", true)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	app.Done("servers: none", "count", 0)
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	want := "servers: none  [nx-station.log](" + app.LogPath() + ")"
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("stdout = %q, want one line %q", out.String(), want)
	}
}

func TestNewAppWithoutLoggingCreatesNoLog(t *testing.T) {
	env, _, _ := testEnv(t)
	app, err := NewApp(env, "log", false)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	if _, err := os.Stat(app.LogPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("log file exists with logging=false: stat err = %v", err)
	}
}

func TestExecuteVersion(t *testing.T) {
	env, out, _ := testEnv(t)
	if code := Execute(env, []string{"version"}); code != ExitOK {
		t.Fatalf("exit = %d, want %d", code, ExitOK)
	}
	if got := out.String(); got != "nx-station 1.2.3\n" {
		t.Fatalf("stdout = %q, want %q", got, "nx-station 1.2.3\n")
	}
}

func TestExecuteUnknownCommand(t *testing.T) {
	env, _, errOut := testEnv(t)
	if code := Execute(env, []string{"nope"}); code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
	if !strings.HasPrefix(errOut.String(), "nx-station: ") {
		t.Fatalf("stderr = %q, want prefix %q", errOut.String(), "nx-station: ")
	}
}

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/nex-ovia/nx-station/internal/kit"
	"github.com/spf13/cobra"
)

const (
	settingsMode   = 0o600 // a settings file we create
	settingsDirMod = 0o700 // ~/.claude when we create it
	backupStamp    = "20060102T150405Z"
)

// init registers the hooks command with the root command.
func init() {
	commands = append(commands, hooksCommand)
}

// hooksCommand builds `hooks`, with the install and remove subcommands that manage
// the scan hooks in ~/.claude/settings.json. Cursor reads the same file.
func hooksCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	root := &cobra.Command{
		Use:   "hooks",
		Short: "Install or remove the scan hooks in Claude Code settings (Cursor reads them too)",
	}
	root.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "add the scan hooks to ~/.claude/settings.json",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("hooks install", true)
			if err != nil {
				return err
			}
			return runHooksInstall(app)
		},
	}, &cobra.Command{
		Use:   "remove",
		Short: "remove the scan hooks from ~/.claude/settings.json",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("hooks remove", true)
			if err != nil {
				return err
			}
			return runHooksRemove(app)
		},
	})
	return root
}

// runHooksInstall points the scan hooks at the stable nx-station binary.
func runHooksInstall(app *App) error {
	bin, err := hooksBin(app)
	if err != nil {
		return err
	}
	p := settingsPath(app)
	backup, err := editSettings(p, func(s map[string]any) map[string]any {
		return kit.ScanHooks(s, bin)
	})
	if err != nil {
		return err
	}
	app.Log.Info("hooks install", "path", p, "backup", backup)
	_, _ = fmt.Fprintf(app.Stdout, "hooks: installed (%s scan) in %s\n", bin, p)
	if !slices.Contains(app.Cfg.KitTargets(), "cursor") {
		return nil
	}
	cp := cursorHooksPath(app)
	backup, err = editSettings(cp, func(d map[string]any) map[string]any {
		return kit.CursorScanHooks(d, bin)
	})
	if err != nil {
		return err
	}
	app.Log.Info("hooks install cursor", "path", cp, "backup", backup)
	_, _ = fmt.Fprintf(app.Stdout, "hooks: installed (%s scan, fail-closed) in %s\n", bin, cp)
	return nil
}

// runHooksRemove takes the scan hooks out of the settings file. It also takes them out
// of ~/.cursor/hooks.json when that file exists, whatever the targets, and never creates it.
func runHooksRemove(app *App) error {
	p := settingsPath(app)
	backup, err := editSettings(p, kit.RemoveScanHooks)
	if err != nil {
		return err
	}
	app.Log.Info("hooks remove", "path", p, "backup", backup)
	_, _ = fmt.Fprintf(app.Stdout, "hooks: removed from %s\n", p)
	cp := cursorHooksPath(app)
	if _, err := os.Stat(cp); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	backup, err = editSettings(cp, kit.RemoveCursorScanHooks)
	if err != nil {
		return err
	}
	app.Log.Info("hooks remove cursor", "path", cp, "backup", backup)
	_, _ = fmt.Fprintf(app.Stdout, "hooks: removed from %s\n", cp)
	return nil
}

// settingsPath is the Claude Code settings file under the App's home.
func settingsPath(app *App) string {
	return filepath.Join(app.Home, ".claude", "settings.json")
}

// cursorHooksPath is the Cursor hooks file under the App's home.
func cursorHooksPath(app *App) string {
	return filepath.Join(app.Home, ".cursor", "hooks.json")
}

// hooksBin is the command the hooks run. It prefers the nx-station on the PATH
// (Homebrew's link, which survives upgrades) and falls back to the running binary.
func hooksBin(app *App) (string, error) {
	if p, err := lookPathOf(app)(binaryName); err == nil {
		return filepath.Abs(p)
	}
	if app.Executable == "" {
		return "", errors.New("cannot locate the running nx-station binary")
	}
	return filepath.Abs(app.Executable)
}

// editSettings reads the JSON object at path (a missing file counts as {}), applies f,
// and writes the result back only when it differs from what was read. Before a write
// the existing file is copied to path+".bak-<UTC stamp>" with mode 0600. The write goes
// through a temp file in the same directory and an atomic rename, keeping the existing
// file's mode. It returns the backup path, or "" when no backup was made. An invalid
// JSON file is an error and is left untouched.
func editSettings(path string, f func(map[string]any) map[string]any) (string, error) {
	raw, settings, exists, err := readSettings(path)
	if err != nil {
		return "", err
	}
	result := f(settings)
	if reflect.DeepEqual(result, settings) {
		return "", nil
	}
	mode, backup, err := prepareWrite(path, raw, exists)
	if err != nil {
		return "", err
	}
	out, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return "", err
	}
	return backup, writeAtomic(path, append(out, '\n'), mode)
}

// readSettings reads the raw bytes and the decoded JSON object at path. A missing file
// gives an empty object and exists false. An invalid JSON file is an error.
func readSettings(path string) (raw []byte, settings map[string]any, exists bool, err error) {
	raw, err = os.ReadFile(path) // #nosec G304 -- path is the user's ~/.claude/settings.json
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false, err
	}
	settings = map[string]any{}
	if err != nil {
		return raw, settings, false, nil
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, nil, false, fmt.Errorf("%s is not valid JSON, left untouched: %w", path, err)
	}
	if settings == nil {
		settings = map[string]any{}
	}
	return raw, settings, true, nil
}

// prepareWrite gets ready to replace the settings file at path. An existing file is
// backed up and its mode is kept. A new file gets its directory created and settingsMode.
// It returns the mode to write with and the backup path, or "" when there is none.
func prepareWrite(path string, raw []byte, exists bool) (fs.FileMode, string, error) {
	if !exists {
		if err := os.MkdirAll(filepath.Dir(path), settingsDirMod); err != nil {
			return 0, "", err
		}
		return settingsMode, "", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, "", err
	}
	backup, err := writeBackup(path, raw, time.Now())
	if err != nil {
		return 0, "", err
	}
	return info.Mode().Perm(), backup, nil
}

// writeBackup copies raw to path+".bak-<stamp>" with mode 0600. It never overwrites:
// a second backup in the same second gets a "-N" suffix. It returns the backup path.
func writeBackup(path string, raw []byte, now time.Time) (string, error) {
	base := path + ".bak-" + now.UTC().Format(backupStamp)
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, settingsMode) // #nosec G304 -- name is derived from the settings path
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(raw)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			_ = os.Remove(name)
			return "", werr
		}
		return name, nil
	}
}

// writeAtomic writes data to path through a temp file beside it, sets mode, and
// renames it over path, so a reader never sees a half-written file.
func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, mode)
	}
	if werr == nil {
		werr = os.Rename(name, path)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

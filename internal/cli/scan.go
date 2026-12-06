package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/nex-ovia/nx-station/internal/scan"
	"github.com/spf13/cobra"
)

// init registers the scan command with the root command.
func init() {
	commands = append(commands, scanCommand)
}

// gitleaks runs the gitleaks binary; tests replace it.
var gitleaks scan.Runner = func(stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("gitleaks", args...) // #nosec G204 -- exec without a shell; program is the fixed string gitleaks, args are fixed
	cmd.Stdin = bytes.NewReader(stdin)
	return cmd.Output()
}

// scanCommand builds `scan [file]`, which exits ExitBlocked when the input has a
// finding or the scan cannot run, so the Claude Code and Cursor hooks block.
func scanCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "scan [file]",
		Short: "Block secrets, PII and company terms (exit 2 on finding)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := get("scan", true)
			if err != nil {
				return blocked(err)
			}
			return runScan(cmd, app, args)
		},
	}
}

// runScan reads the input, scans it with the device deny-list and prints one line
// per finding. It never prints or logs the input text.
func runScan(cmd *cobra.Command, app *App, args []string) error {
	input, err := readScanInput(cmd, args)
	if err != nil {
		return blocked(err)
	}
	deny, allow, err := loadDenylist(filepath.Join(app.Home, ".config", "nx-station", "denylist.toml"))
	if err != nil {
		return blocked(err)
	}
	findings, err := scan.Scan(input, scan.Config(deny, allow), gitleaks)
	if err != nil {
		return blocked(err)
	}
	for _, f := range findings {
		app.Log.Info("scan finding", "rule", f.Rule, "line", f.Line)
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "blocked: %s on line %d\n", f.Rule, f.Line)
	}
	if len(findings) > 0 {
		return CodeError{Code: ExitBlocked, Err: fmt.Errorf("scan: %d finding(s)", len(findings))}
	}
	return nil
}

// readScanInput returns the file named by args, or all of stdin when there is no
// argument or the argument is "-".
func readScanInput(cmd *cobra.Command, args []string) ([]byte, error) {
	if len(args) == 0 || args[0] == "-" {
		return io.ReadAll(cmd.InOrStdin())
	}
	return os.ReadFile(args[0])
}

// blocked wraps err so the hook blocks. A scan that cannot run must not let the action through.
// The brew hint is added only when gitleaks is missing from PATH.
func blocked(err error) error {
	hint := ""
	if errors.Is(err, exec.ErrNotFound) {
		hint = " (brew install gitleaks)"
	}
	return CodeError{Code: ExitBlocked, Err: fmt.Errorf("scan could not run, blocking: %w%s", err, hint)}
}

// loadDenylist reads the deny terms and the allow terms (known-safe strings that must not
// block) from the TOML file at path. A missing file yields nil, nil, nil.
// Unknown keys are an error, so a typo cannot silently disable the deny-list.
func loadDenylist(path string) (deny, allow []string, err error) {
	b, err := os.ReadFile(path) // #nosec G304 -- path is the denylist under the user's home (~/.config/nx-station), not user input
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var f struct {
		Terms []string `toml:"terms"`
		Allow []string `toml:"allow"`
	}
	md, err := toml.Decode(string(b), &f)
	if err != nil {
		return nil, nil, fmt.Errorf("denylist %s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return nil, nil, fmt.Errorf("denylist %s: unknown key %s", path, undecoded[0])
	}
	return f.Terms, f.Allow, nil
}

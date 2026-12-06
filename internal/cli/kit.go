package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nex-ovia/nx-station/internal/kit"
	"github.com/spf13/cobra"
)

// init registers the kit command group with the root command.
func init() {
	commands = append(commands, kitCommand)
}

// kitDir is the fixed kit checkout location. It may not exist before `kit init`.
func kitDir(app *App) string {
	return filepath.Join(app.Home, ".local", "share", "nx-station", "kit")
}

// kitCommand builds `kit`, the group that shares chosen items between devices.
func kitCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "kit",
		Short: "Share chosen rules, skills, tools and settings between your devices",
	}
	cmd.AddCommand(kitStatusCommand(get), kitInitCommand(get))
	cmd.AddCommand(kitPublishCommand(get))
	cmd.AddCommand(kitSyncCommand(get))
	cmd.AddCommand(kitSubscribeCommand(get))
	cmd.AddCommand(kitUnsubscribeCommand(get))
	return cmd
}

// kitStatusCommand builds `kit status`, which prints each item's state on this device.
func kitStatusCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "show each item's state on this device against the kit",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("kit status", true)
			if err != nil {
				return err
			}
			rows, err := kitRows(app)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprint(app.Stdout, kitTable(rows, kitHint(app)))
			return nil
		},
	}
}

// kitRows loads the kit index and merges it with this device's ~/.claude and config choices.
func kitRows(app *App) ([]kit.Row, error) {
	dir := kitDir(app)
	ix, err := kit.LoadIndex(filepath.Join(dir, "kit.toml"))
	if err != nil {
		return nil, err
	}
	return kit.Status(os.DirFS(filepath.Join(app.Home, ".claude")), os.DirFS(dir), ix,
		app.Cfg.Kit.Publish, app.Cfg.Kit.Subscribe, nil)
}

// kitHint names the next step: set up a kit repo, or how to publish an item.
func kitHint(app *App) string {
	if app.Cfg.Kit.Repo == "" {
		return "no kit repo yet; set one with: nx-station kit init --repo <ssh url>"
	}
	return "publish with: nx-station kit publish <item> --scope personal|work"
}

// kitTable builds the `kit status` table: ITEM, KIND, SCOPE ("-" when empty) and STATE,
// then the hint line.
func kitTable(rows []kit.Row, hint string) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ITEM\tKIND\tSCOPE\tSTATE")
	for _, r := range rows {
		scope := string(r.Scope)
		if scope == "" {
			scope = "-"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Name, r.Kind, scope, r.State)
	}
	_ = tw.Flush()
	b.WriteString(hint + "\n")
	return b.String()
}

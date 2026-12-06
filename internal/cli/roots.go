package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/spf13/cobra"
)

// init registers the root, device and projects commands with the root command.
func init() {
	commands = append(commands, rootsCommand, deviceCommand, projectsCommand)
}

// rootFlags holds the flag values shared by root add and root set.
type rootFlags struct {
	path       string
	capacity   int
	maxServers int
	alwaysOn   bool
	project    string
}

// rootsCommand builds `root`, the parent of list, add, set and rm.
func rootsCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	root := &cobra.Command{
		Use:   "root",
		Short: "manage the folders that Remote Control servers run under",
	}
	root.AddCommand(rootListCommand(get), rootAddCommand(get), rootSetCommand(get), rootRmCommand(get))
	return root
}

// rootListCommand builds `root list`, which prints every root on one line.
func rootListCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list the roots",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("root list", true)
			if err != nil {
				return err
			}
			app.Done(listLine(app.Cfg))
			return nil
		},
	}
}

// listLine describes the roots of c on one line, and appends the Projects that no
// root serves when there are any.
func listLine(c config.Config) string {
	var parts []string
	for _, r := range c.Roots {
		parts = append(parts, fmt.Sprintf("%s=%s (cap %d, max %d, always_on %t)", r.Name, r.Path, r.Capacity, r.MaxServers, r.AlwaysOn))
	}
	line := "roots on " + c.Device + ": "
	if len(parts) == 0 {
		line += "none (nx-station root add <name> <path>)"
	} else {
		line += strings.Join(parts, "; ")
	}
	if un := c.Unmapped(); len(un) > 0 {
		line += " | Projects without a root: " + strings.Join(un, ", ")
	}
	return line
}

// rootAddCommand builds `root add <name> <path>`.
func rootAddCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	var f rootFlags
	cmd := &cobra.Command{
		Use:   "add <name> <path>",
		Short: "add a root folder",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := get("root add", true)
			if err != nil {
				return err
			}
			folder, err := resolveFolder(app, args[1])
			if err != nil {
				return err
			}
			c, err := app.Cfg.AddRoot(args[0], folder, buildPatch(cmd, f), app.Home)
			if err != nil {
				return err
			}
			return saveRoot(app, c, args[0], "add")
		},
	}
	addRootFlags(cmd, &f)
	return cmd
}

// rootSetCommand builds `root set <name>`, which changes only the flags given.
func rootSetCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	var f rootFlags
	cmd := &cobra.Command{
		Use:   "set <name>",
		Short: "change a root's settings",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := get("root set", true)
			if err != nil {
				return err
			}
			p, err := setPatch(app, cmd, f)
			if err != nil {
				return err
			}
			c, err := app.Cfg.SetRoot(args[0], p, app.Home)
			if err != nil {
				return err
			}
			return saveRoot(app, c, args[0], "set")
		},
	}
	addRootFlags(cmd, &f)
	cmd.Flags().StringVar(&f.path, "path", "", "new folder for the root")
	return cmd
}

// rootRmCommand builds `root rm <name>`. It removes the root from the config only.
func rootRmCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "rm <name>",
		Short: "remove a root",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("root rm", true)
			if err != nil {
				return err
			}
			c, err := app.Cfg.RemoveRoot(args[0])
			if err != nil {
				return err
			}
			if err := app.Save(c); err != nil {
				return err
			}
			app.Done("root removed: " + args[0] + " (its running servers were not stopped)")
			return nil
		},
	}
}

// addRootFlags defines the flags that root add and root set share.
func addRootFlags(cmd *cobra.Command, f *rootFlags) {
	fl := cmd.Flags()
	fl.IntVar(&f.capacity, "capacity", 0, "concurrent sessions on the root")
	fl.IntVar(&f.maxServers, "max", 0, "repo servers the root may run")
	fl.BoolVar(&f.alwaysOn, "always-on", false, "keep the root's servers running")
	fl.StringVar(&f.project, "project", "", "project this root serves")
}

// buildPatch copies only the flags the user set into a RootPatch, so unset flags
// leave the root unchanged.
func buildPatch(cmd *cobra.Command, f rootFlags) config.RootPatch {
	var p config.RootPatch
	fl := cmd.Flags()
	if fl.Changed("capacity") {
		p.Capacity = &f.capacity
	}
	if fl.Changed("max") {
		p.MaxServers = &f.maxServers
	}
	if fl.Changed("always-on") {
		p.AlwaysOn = &f.alwaysOn
	}
	if fl.Changed("project") {
		p.Project = &f.project
	}
	return p
}

// setPatch builds the RootPatch for root set. A --path is resolved the same way as
// the path of root add.
func setPatch(app *App, cmd *cobra.Command, f rootFlags) (config.RootPatch, error) {
	p := buildPatch(cmd, f)
	if cmd.Flags().Changed("path") {
		folder, err := resolveFolder(app, f.path)
		if err != nil {
			return p, err
		}
		p.Path = &folder
	}
	return p, nil
}

// resolveFolder expands raw, makes it absolute and requires an existing directory.
// It returns "not a folder: <raw>" otherwise.
func resolveFolder(app *App, raw string) (string, error) {
	abs, err := filepath.Abs(config.Expand(raw, app.Home))
	if raw == "" || err != nil {
		return "", fmt.Errorf("not a folder: %s", raw)
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.IsDir() {
		return "", fmt.Errorf("not a folder: %s", raw)
	}
	return abs, nil
}

// saveRoot saves c and prints the summary of the root named name, using verb
// ("add" or "set") as the line's prefix.
func saveRoot(app *App, c config.Config, name, verb string) error {
	if err := app.Save(c); err != nil {
		return err
	}
	_, r := app.Cfg.FindRoot(name)
	app.Done(fmt.Sprintf("root %s: %s -> %s (cap %d, max %d, always_on %t, project %q)",
		verb, r.Name, r.Path, r.Capacity, r.MaxServers, r.AlwaysOn, r.Project))
	return nil
}

// deviceCommand builds `device <name>`, which renames this device.
func deviceCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "device <name>",
		Short: "rename this device",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("device", true)
			if err != nil {
				return err
			}
			c, err := app.Cfg.SetDevice(args[0])
			if err != nil {
				return err
			}
			if err := app.Save(c); err != nil {
				return err
			}
			app.Done(fmt.Sprintf("device: %s (servers are now named %s-<root>)", args[0], args[0]))
			return nil
		},
	}
}

// projectsCommand builds `projects ["A, B, C"]`. With an argument it replaces the
// project list; either way it reports the projects that have no root.
func projectsCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   `projects ["A, B, C"]`,
		Short: "set the projects this device serves and list those without a root",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("projects", true)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				c := app.Cfg
				c.Projects = config.ParseProjects(args[0])
				if err := app.Save(c); err != nil {
					return err
				}
			}
			dirs, err := subdirs(app.Home)
			if err != nil {
				return err
			}
			sort.Strings(dirs)
			app.Done(projectsLine(app.Cfg, app.Home, dirs))
			return nil
		},
	}
}

// projectsLine reports the project count and, for each project without a root, the
// root command that would add it. The folder is the guess from dirs, or "<folder>".
func projectsLine(c config.Config, home string, dirs []string) string {
	sugg := c.Suggest(home, dirs)
	line := fmt.Sprintf("%d Projects, %d without a root", len(c.Projects), len(sugg))
	if len(sugg) == 0 {
		return line
	}
	var hints []string
	for _, s := range sugg {
		folder := s.Folder
		if folder == "" {
			folder = "<folder>"
		}
		hints = append(hints, fmt.Sprintf("%s -> nx-station root add %s %s", s.Project, s.Root, folder))
	}
	return line + ": " + strings.Join(hints, "; ")
}

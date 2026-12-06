package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/nex-ovia/nx-station/internal/config"
)

// interview asks for the device name, then the claude.ai Project names, then for
// each Project with a folder guess whether to add its root. Empty answers keep the
// default. Projects with no folder guess are listed once at the end. The config is
// saved once, after the last question.
func interview(app *App) error {
	in := bufio.NewScanner(app.Stdin)
	w := app.Stdout
	c := app.Cfg
	c.Device = ask(in, w, fmt.Sprintf("Device name [%s]: ", c.Device), c.Device)
	c.Projects = askProjects(in, w, c.Projects)
	dirs, err := subdirs(app.Home)
	if err != nil {
		return err
	}
	var missing []string
	for _, s := range c.Suggest(app.Home, dirs) {
		if s.Folder == "" {
			missing = append(missing, s.Project)
			continue
		}
		if c, err = addSuggested(in, w, c, s, app.Home); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		_, _ = fmt.Fprintf(w, "No folder found for: %s (add later: nx-station root add <name> <path>)\n", strings.Join(missing, ", "))
	}
	return app.Save(c)
}

// askProjects asks for the claude.ai Project names, comma separated, and returns
// the parsed list. An empty answer keeps current.
func askProjects(in *bufio.Scanner, w io.Writer, current []string) []string {
	cur := strings.Join(current, ", ")
	return config.ParseProjects(ask(in, w, fmt.Sprintf("claude.ai Project names, comma separated [%s]: ", cur), cur))
}

// addSuggested asks whether to add the root for s, and on yes whether it stays
// always on. It returns c with the root added, or c unchanged on no.
func addSuggested(in *bufio.Scanner, w io.Writer, c config.Config, s config.Suggestion, home string) (config.Config, error) {
	q := fmt.Sprintf("Add root %s at %s for Project %q? [Y/n] ", s.Root, s.Folder, s.Project)
	if !yes(ask(in, w, q, "y")) {
		return c, nil
	}
	alwaysOn := yes(ask(in, w, fmt.Sprintf("Keep %s always on? [y/N] ", s.Root), "n"))
	project := s.Project
	return c.AddRoot(s.Root, s.Folder, config.RootPatch{AlwaysOn: &alwaysOn, Project: &project}, home)
}

// ask prints q to w, reads one line and returns it trimmed. An empty answer, or
// input that has ended, returns def.
func ask(in *bufio.Scanner, w io.Writer, q, def string) string {
	_, _ = fmt.Fprint(w, q)
	if !in.Scan() {
		return def
	}
	if ans := strings.TrimSpace(in.Text()); ans != "" {
		return ans
	}
	return def
}

// yes reports whether ans starts with y or Y.
func yes(ans string) bool {
	return strings.HasPrefix(strings.ToLower(ans), "y")
}

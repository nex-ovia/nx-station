package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nex-ovia/nx-station/internal/kit"
	"github.com/spf13/cobra"
)

// kitGit runs git for the kit checkout. Tests replace it.
var kitGit kit.Git = kit.OSGit

// allowLocalKitURL lets tests clone a local bare repo; production accepts SSH urls only.
var allowLocalKitURL bool

// kitInitCommand builds `kit init --repo <ssh url>`, which clones the kit repo and remembers it.
func kitInitCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	var repo string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "clone your private kit repo on this device and remember it",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("kit init", true)
			if err != nil {
				return err
			}
			return kitInit(app, repo)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "SSH url of your private kit repo, e.g. git@github.com:owner/nx-kit.git")
	_ = cmd.MarkFlagRequired("repo")
	return cmd
}

// kitInit clones url into kitDir (or reuses a checkout of the same url), seeds kit.toml when
// missing, and saves url as Cfg.Kit.Repo.
func kitInit(app *App, url string) error {
	if !allowLocalKitURL && !strings.HasPrefix(url, "git@") && !strings.HasPrefix(url, "ssh://") {
		return fmt.Errorf("use an SSH url (git@host:owner/repo.git)")
	}
	dir := kitDir(app)
	switch _, err := os.Stat(dir); {
	case err == nil:
		cur, err := kitGit(dir, "remote", "get-url", "origin")
		if err != nil {
			return fmt.Errorf("kit: read origin of %s: %w", dir, err)
		}
		if cur != url {
			return fmt.Errorf("kit checkout at %s uses %s; move it away first", dir, cur)
		}
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
			return err
		}
		// Clone dev so this device tracks origin/dev. If the remote has no dev yet (or the
		// clone failed), start over from the default branch and create dev there.
		if _, err := kitGit(filepath.Dir(dir), "clone", "-q", "-b", "dev", url, "kit"); err != nil {
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
			if _, err := kitGit(filepath.Dir(dir), "clone", "-q", url, "kit"); err != nil {
				return fmt.Errorf("kit: git clone: %w", err)
			}
			if _, err := kitGit(dir, "checkout", "-q", "-B", "dev"); err != nil {
				return fmt.Errorf("kit: git checkout dev: %w", err)
			}
		}
	default:
		return err
	}
	ixPath := filepath.Join(dir, "kit.toml")
	if _, err := os.Stat(ixPath); errors.Is(err, os.ErrNotExist) {
		if err := kit.SaveIndex(ixPath, kit.Index{}); err != nil {
			return err
		}
		if _, err := kit.Commit(kitGit, dir, "kit: init index", []string{"kit.toml"}); err != nil {
			return err
		}
	}
	c := app.Cfg
	c.Kit.Repo = url
	if err := app.Save(c); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(app.Stdout, "kit: ready at %s (%s)\n", dir, url)
	return nil
}

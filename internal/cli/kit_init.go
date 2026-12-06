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
	if err := validateKitURL(url); err != nil {
		return err
	}
	dir := kitDir(app)
	if err := ensureKitCheckout(dir, url); err != nil {
		return err
	}
	if err := ensureKitIndex(dir); err != nil {
		return err
	}
	c := app.Cfg
	c.Kit.Repo = url
	if err := app.Save(c); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(app.Stdout, "kit: ready at %s (%s)\n", dir, url)
	return nil
}

// validateKitURL rejects non-SSH urls unless local urls are allowed (tests only).
func validateKitURL(url string) error {
	if !allowLocalKitURL && !strings.HasPrefix(url, "git@") && !strings.HasPrefix(url, "ssh://") {
		return fmt.Errorf("use an SSH url (git@host:owner/repo.git)")
	}
	return nil
}

// ensureKitCheckout makes dir a checkout of url: it verifies an existing checkout's origin,
// or clones url when dir does not exist yet.
func ensureKitCheckout(dir, url string) error {
	_, err := os.Stat(dir)
	switch {
	case err == nil:
		return checkKitOrigin(dir, url)
	case errors.Is(err, os.ErrNotExist):
		return cloneKit(dir, url)
	default:
		return err
	}
}

// checkKitOrigin errors unless the existing checkout in dir has origin url.
func checkKitOrigin(dir, url string) error {
	cur, err := kitGit(dir, "remote", "get-url", "origin")
	if err != nil {
		return fmt.Errorf("kit: read origin of %s: %w", dir, err)
	}
	if cur != url {
		return fmt.Errorf("kit checkout at %s uses %s; move it away first", dir, cur)
	}
	return nil
}

// cloneKit clones url into dir, preferring the dev branch.
// Clone dev so this device tracks origin/dev. If the remote has no dev yet (or the
// clone failed), it falls back to the default branch and creates dev there.
func cloneKit(dir, url string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	if _, err := kitGit(filepath.Dir(dir), "clone", "-q", "-b", "dev", url, "kit"); err != nil {
		return recloneDefaultBranch(dir, url)
	}
	return nil
}

// recloneDefaultBranch removes dir and clones url from its default branch, then creates dev.
func recloneDefaultBranch(dir, url string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if _, err := kitGit(filepath.Dir(dir), "clone", "-q", url, "kit"); err != nil {
		return fmt.Errorf("kit: git clone: %w", err)
	}
	if _, err := kitGit(dir, "checkout", "-q", "-B", "dev"); err != nil {
		return fmt.Errorf("kit: git checkout dev: %w", err)
	}
	return nil
}

// ensureKitIndex seeds kit.toml in dir and commits it when the file is missing.
func ensureKitIndex(dir string) error {
	ixPath := filepath.Join(dir, "kit.toml")
	if _, err := os.Stat(ixPath); errors.Is(err, os.ErrNotExist) {
		return seedKitIndex(dir, ixPath)
	}
	return nil
}

// seedKitIndex writes an empty index to ixPath and commits it in dir.
func seedKitIndex(dir, ixPath string) error {
	if err := kit.SaveIndex(ixPath, kit.Index{}); err != nil {
		return err
	}
	_, err := kit.Commit(kitGit, dir, "kit: init index", []string{"kit.toml"})
	return err
}

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nex-ovia/nx-station/internal/kit"
	"github.com/spf13/cobra"
)

// kitSyncCommand builds `kit sync`, the unattended pass the launchd job runs. It never prompts.
func kitSyncCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "pull the kit, install subscribed items here and re-publish this device's own",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			app, err := get("kit sync", true)
			if err != nil {
				return err
			}
			return kitSync(app)
		},
	}
}

// kitSync pulls the kit, installs each subscribed item this device does not publish (backing up any
// local copy it replaces), then re-publishes this device's items through the scan. A bad item is
// reported and skipped; the rest still run. A scan finding on a publish exits ExitBlocked.
func kitSync(app *App) error {
	if app.Cfg.Kit.Repo == "" {
		return errNoKit
	}
	dir := kitDir(app)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return errNoKit
	} else if err != nil {
		return err
	}

	if out, err := kitGit(dir, "pull", "-q", "--ff-only", "origin", "dev"); err != nil && !strings.Contains(out, "couldn't find remote ref") {
		return fmt.Errorf("kit: git pull: %w", err)
	}
	ix, err := kit.LoadIndex(filepath.Join(dir, "kit.toml"))
	if err != nil {
		return err
	}

	claude := filepath.Join(app.Home, ".claude")
	stamp := time.Now().UTC().Format("20060102T150405Z")
	installed, published, failed := 0, 0, 0
	blockedAny := false

	for _, it := range ix.Items {
		if slices.Contains(app.Cfg.Kit.Publish, it.Name) || !kitSubscribed(app.Cfg.Kit.Subscribe, it) {
			continue
		}
		li := kit.LocalItem{Name: it.Name, Kind: it.Kind}
		_, lerr := os.Lstat(filepath.Join(claude, filepath.FromSlash(kit.Home(li))))
		existed := lerr == nil

		backedUp, err := kit.Install(dir, claude, li, stamp)
		if err != nil {
			failed++
			_, _ = fmt.Fprintf(app.Stderr, "kit: skipped %s %s: %v\n", it.Kind, it.Name, err)
			continue
		}
		switch {
		case backedUp:
			installed++
			_, _ = fmt.Fprintf(app.Stdout, "kit: installed %s %s (old copy in ~/.claude/.nx-kit-backup/%s)\n", it.Kind, it.Name, stamp)
		case !existed:
			installed++
			_, _ = fmt.Fprintf(app.Stdout, "kit: installed %s %s\n", it.Kind, it.Name)
		}
	}

	for _, name := range app.Cfg.Kit.Publish {
		it, ok := kitIndexItem(ix, name)
		if !ok {
			continue
		}
		err := kitPublish(app, it.Name, it.Scope, it.Kind)
		switch {
		case err == nil:
			published++
		case Code(err) == ExitBlocked:
			blockedAny = true
			failed++
			_, _ = fmt.Fprintf(app.Stderr, "kit: publish %s %s blocked: %v\n", it.Kind, it.Name, err)
		default:
			failed++
			_, _ = fmt.Fprintf(app.Stderr, "kit: publish %s %s failed: %v\n", it.Kind, it.Name, err)
		}
	}

	app.Log.Info("kit sync", "installed", installed, "published", published, "failed", failed)
	switch {
	case blockedAny:
		return CodeError{Code: ExitBlocked, Err: errors.New("kit sync: publish blocked by scan")}
	case failed > 0:
		return fmt.Errorf("kit sync: %d item(s) failed", failed)
	}
	return nil
}

// kitSubscribed reports whether subscribe names it by its scope word or by its name.
func kitSubscribed(subscribe []string, it kit.Item) bool {
	return slices.Contains(subscribe, string(it.Scope)) || slices.Contains(subscribe, it.Name)
}

// kitIndexItem returns the first index entry called name.
func kitIndexItem(ix kit.Index, name string) (kit.Item, bool) {
	for _, it := range ix.Items {
		if it.Name == name {
			return it, true
		}
	}
	return kit.Item{}, false
}

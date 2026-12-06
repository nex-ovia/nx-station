package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nex-ovia/nx-station/internal/kit"
	"github.com/nex-ovia/nx-station/internal/scan"
	"github.com/spf13/cobra"
)

// errNoKit is the error for publishing before `kit init` has set up a checkout.
var errNoKit = errors.New("no kit yet; run: nx-station kit init --repo <ssh url>")

// kitPublishCommand builds `kit publish <item> --scope ...`, which scans a local item,
// copies it into the kit, records it in kit.toml and pushes.
func kitPublishCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	var scope, kind string
	cmd := &cobra.Command{
		Use:   "publish <item>",
		Short: "scan a local item, copy it into the kit and push",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("kit publish", true)
			if err != nil {
				return err
			}
			return kitPublish(app, args[0], kit.Scope(scope), kit.Kind(kind))
		},
	}
	cmd.Flags().StringVar(&scope, "scope", "", "who gets it: personal, work or local")
	cmd.Flags().StringVar(&kind, "kind", "", "item kind, needed when the name matches more than one item")
	_ = cmd.MarkFlagRequired("scope")
	return cmd
}

// publishItem is a local item being published: the kit checkout it goes into, the kit index
// loaded from ixPath, and the Claude home it was found under.
type publishItem struct {
	claude string
	dir    string
	ixPath string
	ix     kit.Index
	item   kit.LocalItem
}

// kitPublish copies the local item name into the kit checkout after a clean scan, records
// it in kit.toml and pushes. A finding exits ExitBlocked and writes nothing.
func kitPublish(app *App, name string, scope kit.Scope, kind kit.Kind) error {
	p, err := openPublish(app, name, scope, kind)
	if err != nil {
		return err
	}
	if err := stageItem(app, p); err != nil {
		return err
	}
	upsertIndexItem(&p.ix, kit.Item{Name: p.item.Name, Kind: p.item.Kind, Scope: scope, Origin: app.Cfg.Device})
	if err := kit.SaveIndex(p.ixPath, p.ix); err != nil {
		return err
	}
	committed, err := commitPublish(app, p)
	if err != nil {
		return err
	}
	if err := recordPublished(app, p.item.Name); err != nil {
		return err
	}
	reportPublish(app, p.item, scope, committed)
	return nil
}

// openPublish checks the request, finds the kit checkout and the local item, pulls the
// checkout and loads its index. It writes nothing.
func openPublish(app *App, name string, scope kit.Scope, kind kit.Kind) (publishItem, error) {
	if err := checkScope(scope); err != nil {
		return publishItem{}, err
	}
	dir, err := kitCheckout(app)
	if err != nil {
		return publishItem{}, err
	}
	claude := filepath.Join(app.Home, ".claude")
	item, err := findLocalItem(os.DirFS(claude), name, kind)
	if err != nil {
		return publishItem{}, err
	}
	if err := pullKit(dir); err != nil {
		return publishItem{}, err
	}
	ixPath := filepath.Join(dir, "kit.toml")
	ix, err := kit.LoadIndex(ixPath)
	if err != nil {
		return publishItem{}, err
	}
	return publishItem{claude: claude, dir: dir, ixPath: ixPath, ix: ix, item: item}, nil
}

// checkScope rejects a scope that is not personal, work or local.
func checkScope(scope kit.Scope) error {
	switch scope {
	case kit.ScopePersonal, kit.ScopeWork, kit.ScopeLocal:
		return nil
	}
	return fmt.Errorf("--scope must be personal, work or local, not %q", scope)
}

// kitCheckout returns the kit checkout directory, or errNoKit when there is none yet.
func kitCheckout(app *App) (string, error) {
	if app.Cfg.Kit.Repo == "" {
		return "", errNoKit
	}
	dir := kitDir(app)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return "", errNoKit
	} else if err != nil {
		return "", err
	}
	return dir, nil
}

// pullKit fast-forwards the checkout from origin dev so the index and kit files are current.
// An empty remote has no dev yet, which is not an error.
func pullKit(dir string) error {
	if out, err := kitGit(dir, "pull", "-q", "--ff-only", "origin", "dev"); err != nil && !strings.Contains(out, "couldn't find remote ref") {
		return fmt.Errorf("kit: git pull: %w", err)
	}
	return nil
}

// stageItem scans the item against the denylist and copies it into the checkout. A scan
// that cannot run, or a finding, blocks the publish.
func stageItem(app *App, p publishItem) error {
	deny, allow, err := loadDenylist(filepath.Join(app.Home, ".config", "nx-station", "denylist.toml"))
	if err != nil {
		return blocked(err)
	}
	cfg := scan.Config(deny, allow)
	var scanErr error // a scan that cannot run blocks; Stage reports it wrapped, so keep the cause here
	scanner := func(data []byte) ([]string, error) {
		findings, err := scan.Scan(data, cfg, gitleaks)
		if err != nil {
			scanErr = err
			return nil, err
		}
		out := make([]string, 0, len(findings))
		for _, f := range findings {
			out = append(out, fmt.Sprintf("%s on line %d", f.Rule, f.Line))
		}
		return out, nil
	}
	if err := kit.Stage(os.DirFS(p.claude), p.item, p.dir, scanner); err != nil {
		if scanErr != nil {
			return blocked(scanErr)
		}
		if strings.HasPrefix(err.Error(), "refusing to stage") {
			_, _ = fmt.Fprintln(app.Stderr, err)
			return CodeError{Code: ExitBlocked, Err: errors.New("publish blocked by scan")}
		}
		return fmt.Errorf("kit: stage: %w", err)
	}
	return nil
}

// commitPublish commits the staged item and kit.toml. It reports whether a commit was made.
func commitPublish(app *App, p publishItem) (bool, error) {
	msg := fmt.Sprintf("kit: publish %s %s from %s", p.item.Kind, p.item.Name, app.Cfg.Device)
	return kit.Commit(kitGit, p.dir, msg, []string{kit.Dest(p.item), "kit.toml"})
}

// recordPublished adds name to the publish list in the config, once.
func recordPublished(app *App, name string) error {
	c := app.Cfg
	if !slices.Contains(c.Kit.Publish, name) {
		c.Kit.Publish = append(c.Kit.Publish, name)
	}
	return app.Save(c)
}

// reportPublish tells the user the item was published, or that it was already up to date.
func reportPublish(app *App, item kit.LocalItem, scope kit.Scope, committed bool) {
	if !committed {
		_, _ = fmt.Fprintf(app.Stdout, "kit: %s %s unchanged\n", item.Kind, item.Name)
		return
	}
	_, _ = fmt.Fprintf(app.Stdout, "kit: published %s %s (%s)\n", item.Kind, item.Name, scope)
}

// findLocalItem returns the one local item called name, narrowed to kind when kind is set.
// No match and more than one match are both errors; the second names the kinds to pick from.
func findLocalItem(fsys fs.FS, name string, kind kit.Kind) (kit.LocalItem, error) {
	items, err := kit.Local(fsys)
	if err != nil {
		return kit.LocalItem{}, err
	}
	var matches []kit.LocalItem
	for _, it := range items {
		if it.Name == name && (kind == "" || it.Kind == kind) {
			matches = append(matches, it)
		}
	}
	switch len(matches) {
	case 0:
		return kit.LocalItem{}, fmt.Errorf("no local item %s", name)
	case 1:
		return matches[0], nil
	}
	kinds := make([]string, len(matches))
	for i, m := range matches {
		kinds[i] = string(m.Kind)
	}
	return kit.LocalItem{}, fmt.Errorf("%s matches more than one item (kinds: %s); add --kind", name, strings.Join(kinds, ", "))
}

// upsertIndexItem replaces the entry with the same Kind and Name in ix, or appends it.
func upsertIndexItem(ix *kit.Index, it kit.Item) {
	for i := range ix.Items {
		if ix.Items[i].Kind == it.Kind && ix.Items[i].Name == it.Name {
			ix.Items[i] = it
			return
		}
	}
	ix.Items = append(ix.Items, it)
}

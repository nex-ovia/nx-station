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

// kitPublish copies the local item name into the kit checkout after a clean scan, records
// it in kit.toml and pushes. A finding exits ExitBlocked and writes nothing.
func kitPublish(app *App, name string, scope kit.Scope, kind kit.Kind) error {
	switch scope {
	case kit.ScopePersonal, kit.ScopeWork, kit.ScopeLocal:
	default:
		return fmt.Errorf("--scope must be personal, work or local, not %q", scope)
	}
	if app.Cfg.Kit.Repo == "" {
		return errNoKit
	}
	dir := kitDir(app)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return errNoKit
	} else if err != nil {
		return err
	}

	claude := filepath.Join(app.Home, ".claude")
	item, err := findLocalItem(os.DirFS(claude), name, kind)
	if err != nil {
		return err
	}

	// Pull first so the index and kit files are current. An empty remote has no dev yet.
	if out, err := kitGit(dir, "pull", "-q", "--ff-only", "origin", "dev"); err != nil && !strings.Contains(out, "couldn't find remote ref") {
		return fmt.Errorf("kit: git pull: %w", err)
	}

	ixPath := filepath.Join(dir, "kit.toml")
	ix, err := kit.LoadIndex(ixPath)
	if err != nil {
		return err
	}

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
	if err := kit.Stage(os.DirFS(claude), item, dir, scanner); err != nil {
		if scanErr != nil {
			return blocked(scanErr)
		}
		if strings.HasPrefix(err.Error(), "refusing to stage") {
			_, _ = fmt.Fprintln(app.Stderr, err)
			return CodeError{Code: ExitBlocked, Err: errors.New("publish blocked by scan")}
		}
		return fmt.Errorf("kit: stage: %w", err)
	}

	device := app.Cfg.Device
	upsertIndexItem(&ix, kit.Item{Name: item.Name, Kind: item.Kind, Scope: scope, Origin: device})
	if err := kit.SaveIndex(ixPath, ix); err != nil {
		return err
	}

	msg := fmt.Sprintf("kit: publish %s %s from %s", item.Kind, item.Name, device)
	committed, err := kit.Commit(kitGit, dir, msg, []string{kit.Dest(item), "kit.toml"})
	if err != nil {
		return err
	}

	c := app.Cfg
	if !slices.Contains(c.Kit.Publish, item.Name) {
		c.Kit.Publish = append(c.Kit.Publish, item.Name)
	}
	if err := app.Save(c); err != nil {
		return err
	}

	if !committed {
		_, _ = fmt.Fprintf(app.Stdout, "kit: %s %s unchanged\n", item.Kind, item.Name)
		return nil
	}
	_, _ = fmt.Fprintf(app.Stdout, "kit: published %s %s (%s)\n", item.Kind, item.Name, scope)
	return nil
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

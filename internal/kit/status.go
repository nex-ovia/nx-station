package kit

import (
	"bytes"
	"errors"
	"io/fs"
	"path"
	"slices"
	"sort"
)

// State is where one item stands on this device relative to the kit.
type State string

// Item states reported by Status.
const (
	StateLocal      State = "local"      // on this device only, not in kit.toml, not held
	StatePublished  State = "published"  // on this device, same content as the kit, and published from here
	StateSubscribed State = "subscribed" // in the kit and subscribed to (or present locally, not published)
	StateDrifted    State = "drifted"    // in the kit and on this device, content differs
	StateHeld       State = "held"       // on this device only, held back from publishing
	StateAvailable  State = "available"  // in the kit, not subscribed, not on this device
)

// Row is one item's status on this device.
type Row struct {
	Name  string
	Kind  Kind
	Scope Scope // "" when not in the index
	State State
}

// Status merges the items under claude (a ~/.claude tree) with the kit index ix and the
// per-device choices: publish and subscribe hold item names (subscribe also takes scope words),
// held holds names of local-only items. Content is compared between Home(it) in claude and
// Dest(it) in kitFS. Rows are sorted by Kind then Name.
func Status(claude, kitFS fs.FS, ix Index, publish, subscribe, held []string) ([]Row, error) {
	local, err := Local(claude)
	if err != nil {
		return nil, err
	}
	pub, sub, hold := toSet(publish), toSet(subscribe), toSet(held)

	indexed := make(map[itemKey]Item, len(ix.Items))
	for _, it := range ix.Items {
		indexed[itemKey{it.Kind, it.Name}] = it
	}

	var rows []Row
	seen := make(map[itemKey]bool)
	for _, li := range local {
		k := itemKey{li.Kind, li.Name}
		it, ok := indexed[k]
		if !ok {
			st := StateLocal
			if hold[li.Name] {
				st = StateHeld
			}
			rows = append(rows, Row{Name: li.Name, Kind: li.Kind, State: st})
			continue
		}
		seen[k] = true
		same, err := itemMatchesKit(claude, kitFS, it)
		if err != nil {
			return nil, err
		}
		st := StateSubscribed
		switch {
		case !same:
			st = StateDrifted
		case pub[it.Name]:
			st = StatePublished
		}
		rows = append(rows, Row{Name: it.Name, Kind: it.Kind, Scope: it.Scope, State: st})
	}

	for _, it := range ix.Items {
		if seen[itemKey{it.Kind, it.Name}] {
			continue
		}
		st := StateAvailable
		if sub[string(it.Scope)] || sub[it.Name] {
			st = StateSubscribed
		}
		rows = append(rows, Row{Name: it.Name, Kind: it.Kind, Scope: it.Scope, State: st})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].Name < rows[j].Name
	})
	return rows, nil
}

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// itemMatchesKit reports whether the item's bytes on this device match the kit copy.
// Folder items (skill, tool) compare the allowlisted file set and each file's bytes.
func itemMatchesKit(claude, kitFS fs.FS, it Item) (bool, error) {
	li := LocalItem{Name: it.Name, Kind: it.Kind}
	home, dest := Home(li), Dest(li)
	if home == "" || dest == "" {
		return false, nil
	}
	if it.Kind == KindSkill || it.Kind == KindTool {
		return sameFolder(claude, home, kitFS, dest)
	}
	return sameFile(claude, home, kitFS, dest)
}

// sameFile reports whether both files exist and hold identical bytes.
func sameFile(a fs.FS, ap string, b fs.FS, bp string) (bool, error) {
	x, okA, err := readOpt(a, ap)
	if err != nil || !okA {
		return false, err
	}
	y, okB, err := readOpt(b, bp)
	if err != nil || !okB {
		return false, err
	}
	return bytes.Equal(x, y), nil
}

// sameFolder reports whether both folders exist with the same allowlisted files and identical bytes.
func sameFolder(a fs.FS, ap string, b fs.FS, bp string) (bool, error) {
	fa, okA, err := folderFiles(a, ap)
	if err != nil || !okA {
		return false, err
	}
	fb, okB, err := folderFiles(b, bp)
	if err != nil || !okB {
		return false, err
	}
	if !slices.Equal(fa, fb) {
		return false, nil
	}
	for _, rel := range fa {
		same, err := sameFile(a, path.Join(ap, rel), b, path.Join(bp, rel))
		if err != nil || !same {
			return false, err
		}
	}
	return true, nil
}

// folderFiles lists the publishable files under dir in fsys; ok is false when dir does not exist.
func folderFiles(fsys fs.FS, dir string) (files []string, ok bool, err error) {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		return nil, false, err
	}
	files, err = Files(sub)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return files, true, nil
}

// readOpt reads name from fsys; ok is false when it does not exist.
func readOpt(fsys fs.FS, name string) (data []byte, ok bool, err error) {
	data, err = fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

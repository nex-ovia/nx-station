package kit

import (
	"path/filepath"
	"strings"
)

const (
	scanSuffix  = " scan"
	scanBinName = "nx-station"
	scanTimeout = 30
)

// scanEvents lists the events we install, with the matcher each entry carries ("" = no matcher).
var scanEvents = []struct{ event, matcher string }{
	{"UserPromptSubmit", ""},
	{"PreToolUse", "Write|Edit"},
}

// ScanHooks returns a copy of settings with our scan hooks present exactly once, pointing at bin.
// Any existing hook of ours (under any bin path, in any event) is removed first, so re-running with a
// new bin path updates rather than duplicates. Foreign entries and keys are kept in order. settings is not modified.
func ScanHooks(settings map[string]any, bin string) map[string]any {
	out := RemoveScanHooks(settings)
	hooks, _ := out["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	for _, se := range scanEvents {
		list, _ := hooks[se.event].([]any)
		hooks[se.event] = append(list, scanEntry(bin, se.matcher))
	}
	out["hooks"] = hooks
	return out
}

// RemoveScanHooks returns a copy of settings without our hooks. An entry whose "hooks" list becomes empty
// is dropped, an event whose list becomes empty is dropped, and "hooks" is dropped if it becomes empty.
// Nothing that was not removed is changed. settings is not modified.
func RemoveScanHooks(settings map[string]any) map[string]any {
	out := mapStrings(settings, identity).(map[string]any)
	hooks, ok := out["hooks"].(map[string]any)
	if !ok {
		return out
	}
	removed := pruneHooks(hooks)
	if removed && len(hooks) == 0 {
		delete(out, "hooks")
	}
	return out
}

// pruneHooks removes our hooks from every event in hooks, deleting events left empty.
// It reports whether any event was changed.
func pruneHooks(hooks map[string]any) bool {
	removed := false
	for event, v := range hooks {
		list, ok := v.([]any)
		if !ok {
			continue
		}
		kept, changed := filterEventList(list)
		if !changed {
			continue
		}
		removed = true
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}
	return removed
}

// filterEventList returns the entries of one event's list with our hooks stripped,
// and whether any entry was changed or dropped.
func filterEventList(list []any) ([]any, bool) {
	kept := make([]any, 0, len(list))
	changed := false
	for _, e := range list {
		next, keep, touched := filterEntry(e)
		if touched {
			changed = true
		}
		if keep {
			kept = append(kept, next)
		}
	}
	return kept, changed
}

// filterEntry strips our hooks from one event entry. It returns the entry to keep (possibly edited),
// whether to keep it at all (false when its hooks list becomes empty), and whether it was touched.
func filterEntry(e any) (next any, keep bool, touched bool) {
	entry, ok := e.(map[string]any)
	if !ok {
		return e, true, false
	}
	inner, ok := entry["hooks"].([]any)
	if !ok {
		return e, true, false
	}
	rest := make([]any, 0, len(inner))
	for _, h := range inner {
		if !isOurs(h) {
			rest = append(rest, h)
		}
	}
	switch {
	case len(rest) == len(inner):
		return e, true, false
	case len(rest) == 0:
		return nil, false, true
	default:
		entry["hooks"] = rest
		return entry, true, true
	}
}

func scanEntry(bin, matcher string) map[string]any {
	entry := map[string]any{
		"hooks": []any{map[string]any{
			"type":    "command",
			"command": bin + scanSuffix,
			"timeout": float64(scanTimeout),
		}},
	}
	if matcher != "" {
		entry["matcher"] = matcher
	}
	return entry
}

// isOurs reports whether h is a single hook object that runs nx-station's scan:
// a command hook whose command ends with " scan" and whose first word's base name is "nx-station".
func isOurs(h any) bool {
	m, ok := h.(map[string]any)
	if !ok {
		return false
	}
	if t, _ := m["type"].(string); t != "command" {
		return false
	}
	cmd, ok := m["command"].(string)
	if !ok || !strings.HasSuffix(cmd, scanSuffix) {
		return false
	}
	fields := strings.Fields(cmd)
	return len(fields) > 0 && filepath.Base(fields[0]) == scanBinName
}

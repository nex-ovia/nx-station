package kit

import (
	"path/filepath"
	"strings"
)

// cursorScanEvents lists the Cursor events we install, with the matcher each entry carries ("" = no matcher).
var cursorScanEvents = []struct{ event, matcher string }{
	{"beforeSubmitPrompt", ""},
	{"preToolUse", "Shell|Write"},
}

// CursorScanHooks returns a copy of a decoded ~/.cursor/hooks.json with our scan hooks present exactly once,
// pointing at bin. Existing hooks of ours (any bin) are removed first; foreign hooks are kept in order.
// Our entries are fail-closed so a crash or timeout blocks instead of letting data through.
func CursorScanHooks(doc map[string]any, bin string) map[string]any {
	out := copyCursorDoc(doc)
	if _, ok := out["version"]; !ok {
		out["version"] = float64(1)
	}
	hooks, _ := out["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	filterCursorHooks(hooks)
	for _, ev := range cursorScanEvents {
		list, _ := hooks[ev.event].([]any)
		hooks[ev.event] = append(list, cursorScanEntry(bin, ev.matcher))
	}
	out["hooks"] = hooks
	return out
}

// RemoveCursorScanHooks returns a copy of a decoded hooks.json without our entries.
// Event lists left empty and an empty "hooks" object are dropped; "version" is kept.
func RemoveCursorScanHooks(doc map[string]any) map[string]any {
	out := copyCursorDoc(doc)
	if hooks, ok := out["hooks"].(map[string]any); ok {
		filterCursorHooks(hooks)
		if len(hooks) == 0 {
			delete(out, "hooks")
		}
	}
	return out
}

func cursorScanEntry(bin, matcher string) map[string]any {
	e := map[string]any{
		"command":    bin + scanSuffix,
		"failClosed": true,
		"timeout":    float64(scanTimeout),
	}
	if matcher != "" {
		e["matcher"] = matcher
	}
	return e
}

// filterCursorHooks drops our entries from every event list, deleting events left empty.
// Non-list values are left untouched.
func filterCursorHooks(hooks map[string]any) {
	for event, v := range hooks {
		list, ok := v.([]any)
		if !ok {
			continue
		}
		kept := make([]any, 0, len(list))
		for _, h := range list {
			if !isOursCursor(h) {
				kept = append(kept, h)
			}
		}
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}
}

// isOursCursor reports whether h is a single Cursor hook object that runs nx-station's scan.
// Cursor hooks carry no "type" field, so unlike isOurs this does not require one.
func isOursCursor(h any) bool {
	m, ok := h.(map[string]any)
	if !ok {
		return false
	}
	cmd, ok := m["command"].(string)
	if !ok || !strings.HasSuffix(cmd, scanSuffix) {
		return false
	}
	fields := strings.Fields(cmd)
	return len(fields) > 0 && filepath.Base(fields[0]) == scanBinName
}

// copyCursorDoc deep-copies a decoded hooks.json so callers' maps are never mutated.
func copyCursorDoc(doc map[string]any) map[string]any {
	return mapStrings(doc, func(s string) string { return s }).(map[string]any)
}

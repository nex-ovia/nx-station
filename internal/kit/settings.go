package kit

import "strings"

// homeToken stands in for the device's home directory in shared settings.
const homeToken = "$HOME"

// PickSettings returns only the named keys of local (missing keys skipped), with every string value
// (at any depth, inside maps and slices) having each occurrence of home replaced by "$HOME".
func PickSettings(local map[string]any, keys []string, home string) map[string]any {
	toShared := replacer(home, home, homeToken)
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		v, ok := local[k]
		if !ok {
			continue
		}
		out[k] = mapStrings(v, toShared)
	}
	return out
}

// ApplySettings returns a copy of local where each named key present in shared is replaced by shared's value,
// with "$HOME" in string values (any depth) expanded to home. Keys not named, and named keys absent from shared,
// keep local's value. local is not modified.
func ApplySettings(local, shared map[string]any, keys []string, home string) map[string]any {
	fromShared := replacer(home, homeToken, home)
	out := make(map[string]any, len(local))
	for k, v := range local {
		out[k] = mapStrings(v, identity)
	}
	for _, k := range keys {
		v, ok := shared[k]
		if !ok {
			continue
		}
		out[k] = mapStrings(v, fromShared)
	}
	return out
}

// replacer returns a func that replaces from with to in strings. An empty or "/" home is never rewritten:
// replacing "/" would corrupt every path.
func replacer(home, from, to string) func(string) string {
	if home == "" || home == "/" {
		return identity
	}
	return func(s string) string { return strings.ReplaceAll(s, from, to) }
}

func identity(s string) string { return s }

// mapStrings deep-copies maps and slices, applying f to every string.
func mapStrings(v any, f func(string) string) any {
	switch x := v.(type) {
	case string:
		return f(x)
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = mapStrings(e, f)
		}
		return m
	case []any:
		s := make([]any, len(x))
		for i, e := range x {
			s[i] = mapStrings(e, f)
		}
		return s
	default:
		return v
	}
}

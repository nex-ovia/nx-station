package logx

import (
	"fmt"
	"strings"
	"text/tabwriter"
	"time"
)

// ParseLogfmt splits one slog TextHandler line into its values and key order.
// Quoted values are unescaped (\" becomes "); a bare value ends at the next space.
func ParseLogfmt(line string) (map[string]string, []string) {
	kv := map[string]string{}
	var order []string
	for len(line) > 0 {
		line = strings.TrimLeft(line, " ")
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			break
		}
		k, rest := line[:eq], line[eq+1:]
		var v string
		if strings.HasPrefix(rest, `"`) {
			end := 1
			for end < len(rest) && (rest[end] != '"' || rest[end-1] == '\\') {
				end++
			}
			v = strings.ReplaceAll(rest[1:min(end, len(rest))], `\"`, `"`)
			line = rest[min(end+1, len(rest)):]
		} else {
			sp := strings.IndexByte(rest, ' ')
			if sp < 0 {
				sp = len(rest)
			}
			v, line = rest[:sp], rest[sp:]
		}
		kv[k] = v
		order = append(order, k)
	}
	return kv, order
}

// maxEvent caps the EVENT column at this many runes. Longer msg values are cut to
// maxEvent-1 runes plus "…" so one long summary line does not widen every row.
const maxEvent = 40

// Table formats log lines as an aligned table with a header row:
// TIME, LEVEL, EVENT (msg), SERVER and DETAIL (the remaining k=v pairs).
// TIME is the local clock; lines with no msg are skipped. The result ends with a newline.
func Table(lines []string) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "TIME\tLEVEL\tEVENT\tSERVER\tDETAIL")
	for _, l := range lines {
		kv, order := ParseLogfmt(l)
		msg := kv["msg"]
		if msg == "" {
			continue
		}
		if r := []rune(msg); len(r) > maxEvent {
			msg = string(r[:maxEvent-1]) + "…"
		}
		t := kv["time"]
		if ts, err := time.Parse(time.RFC3339Nano, t); err == nil {
			t = ts.Local().Format(time.TimeOnly)
		}
		server := kv["server"]
		if server == "" {
			server = "-"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", t, kv["level"], msg, server, detail(kv, order))
	}
	_ = tw.Flush()
	return b.String()
}

// detail joins the k=v pairs of kv in key order, skipping the keys Table shows
// elsewhere and quoting values that contain a space or "=". It returns "-" when
// no pairs remain.
func detail(kv map[string]string, order []string) string {
	var parts []string
	for _, k := range order {
		switch k {
		case "time", "level", "msg", "run", "cmd", "device", "server":
			continue
		}
		v := kv[k]
		if strings.ContainsAny(v, " =") {
			v = `"` + v + `"`
		}
		parts = append(parts, k+"="+v)
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " ")
}

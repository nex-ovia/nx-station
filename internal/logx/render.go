package logx

import (
	"fmt"
	"strings"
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

// Pretty formats one log line as "<mark> HH:MM:SS LEVEL msg  k=v ...".
// The mark is "-" for ERROR, "!" for WARN, "+" for an INFO whose msg starts with
// started, stopped or trusted, and " " otherwise. The time, level, msg, run, cmd
// and device keys are dropped from the trailing k=v list; values containing a
// space or "=" are quoted.
func Pretty(line string) string {
	kv, order := ParseLogfmt(line)
	t := kv["time"]
	if ts, err := time.Parse(time.RFC3339Nano, t); err == nil {
		t = ts.Format(time.TimeOnly)
	}
	lvl, msg := kv["level"], kv["msg"]
	out := fmt.Sprintf("%s %s %-5s %s", markFor(lvl, msg), t, lvl, msg)
	if extra := extraFields(kv, order); len(extra) > 0 {
		out += "  " + strings.Join(extra, " ")
	}
	return out
}

// markFor returns the one-character mark for a level and message (see Pretty).
func markFor(lvl, msg string) string {
	switch {
	case lvl == "ERROR":
		return "-"
	case lvl == "WARN":
		return "!"
	case lvl == "INFO" && (strings.HasPrefix(msg, "started") || strings.HasPrefix(msg, "stopped") || strings.HasPrefix(msg, "trusted")):
		return "+"
	}
	return " "
}

// extraFields returns the k=v pairs of kv in key order, skipping the keys Pretty
// already shows, with values containing a space or "=" quoted.
func extraFields(kv map[string]string, order []string) []string {
	var extra []string
	for _, k := range order {
		switch k {
		case "time", "level", "msg", "run", "cmd", "device":
		default:
			v := kv[k]
			if strings.ContainsAny(v, " =") {
				v = `"` + v + `"`
			}
			extra = append(extra, k+"="+v)
		}
	}
	return extra
}

// Render wraps Pretty applied to each line in a ```diff fenced block so chat
// colours the levels. The result ends with a newline.
func Render(lines []string) string {
	var b strings.Builder
	b.WriteString("```diff\n")
	for _, l := range lines {
		b.WriteString(Pretty(l))
		b.WriteByte('\n')
	}
	b.WriteString("```\n")
	return b.String()
}

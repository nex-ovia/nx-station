package host

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/nex-ovia/nx-station/internal/config"
	"github.com/nex-ovia/nx-station/internal/target"
)

const minCapacity = 1

var spawnModes = map[string]bool{target.SpawnSameDir: true, target.SpawnWorktree: true}

// processHead matches the claude process whose argv is `rc` or
// `remote-control` with a --name flag, and not its shell wrapper, whose
// first word is "sh". The name itself may be quoted with ' or ".
const processHead = `^[^ ]*claude[^ ]* (rc|remote-control) --name '?"?`

// RCCommand returns the shell command run in a server's tmux window. The
// server name is single-quoted, and a rejected spawn mode or a capacity
// outside 1..32 is an error.
func RCCommand(server, spawn string, capacity int) (string, error) {
	if !spawnModes[spawn] {
		return "", fmt.Errorf("host: spawn must be same-dir or worktree, got %q", spawn)
	}
	if capacity < minCapacity || capacity > config.MaxCapacity {
		return "", fmt.Errorf("host: capacity must be %d..%d, got %d", minCapacity, config.MaxCapacity, capacity)
	}
	return fmt.Sprintf(`claude remote-control --name %s --spawn %s --capacity %d; echo "[rc exited: $?]"; sleep 600`,
		shellQuote(server), spawn, capacity), nil
}

// shellQuote wraps s in single quotes, escaping embedded single quotes.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ServerPattern is the `pgrep -f` regex that matches exactly the claude
// rc/remote-control process named server.
func ServerPattern(server string) string {
	return processHead + regexp.QuoteMeta(server) + `'?"?( |$)`
}

// PrefixPattern is the `pgrep -f` regex that matches every such process
// whose name starts with prefix.
func PrefixPattern(prefix string) string {
	return processHead + regexp.QuoteMeta(prefix)
}

package host

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
)

// Pgrep implements Procs with pgrep -f, and Kill delivers signals. In
// production Kill is syscall.Kill.
type Pgrep struct {
	Exec Exec
	Kill func(pid int, sig syscall.Signal) error
}

var _ Procs = Pgrep{}

// ServerPIDs returns the PIDs of the claude rc process named exactly server.
func (p Pgrep) ServerPIDs(server string) ([]int, error) {
	return p.match(ServerPattern(server))
}

// CountPrefix returns how many claude rc processes have a name starting with
// prefix.
func (p Pgrep) CountPrefix(prefix string) (int, error) {
	pids, err := p.match(PrefixPattern(prefix))
	return len(pids), err
}

// Interrupt sends SIGINT to pid, as Ctrl+C does in a terminal.
func (p Pgrep) Interrupt(pid int) error {
	return p.Kill(pid, syscall.SIGINT)
}

// match runs pgrep -f with pattern. Output is combined, so pgrep's failure
// with no output means nothing matched and yields nil, nil. Failure with
// output is an error carrying that output.
func (p Pgrep) match(pattern string) ([]int, error) {
	out, err := p.Exec("pgrep", "-f", pattern)
	if err != nil && out == "" {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("host: pgrep: %w: %s", err, out)
	}
	return parsePIDs(out)
}

// parsePIDs reads one decimal PID per line of out. Empty output has no PIDs.
func parsePIDs(out string) ([]int, error) {
	if out == "" {
		return nil, nil
	}
	var pids []int
	for _, line := range strings.Split(out, "\n") {
		pid, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			return nil, fmt.Errorf("host: pgrep output %q is not a pid: %w", line, err)
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

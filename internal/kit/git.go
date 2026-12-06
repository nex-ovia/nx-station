package kit

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Git runs git with args in dir and returns trimmed combined output.
type Git func(dir string, args ...string) (string, error)

// OSGit is the real Git. GIT_TERMINAL_PROMPT=0 stops git waiting for a password; the kit uses the device's SSH key.
func OSGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...) // #nosec G204 -- exec without a shell; program is the fixed string git, args are built by this package
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Commit stages paths, and if anything is staged commits with msg and pushes to origin dev.
// Returns committed=false and nothing else when nothing is staged.
func Commit(git Git, dir, msg string, paths []string) (committed bool, err error) {
	if _, err := git(dir, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return false, fmt.Errorf("kit: git add: %w", err)
	}
	// ponytail: `diff --cached --quiet` exits 1 on changes but also on real git errors; the Git port hides the exit code, so any error counts as "changes".
	if _, err := git(dir, "diff", "--cached", "--quiet"); err == nil {
		return false, nil
	}
	if _, err := git(dir, "commit", "-q", "-m", msg); err != nil {
		return false, fmt.Errorf("kit: git commit: %w", err)
	}
	if _, err := git(dir, "push", "-q", "origin", "HEAD:dev"); err != nil {
		return true, fmt.Errorf("kit: git push: %w", err)
	}
	return true, nil
}

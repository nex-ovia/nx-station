package host

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// labelPattern is the set of characters a launchd label may use. It keeps the
// label safe to embed in a file name and in a launchctl service target.
var labelPattern = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// plistHeader opens every plist: the XML prolog, the DOCTYPE, and the root dict.
const plistHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`

// Job is a per-user background job that runs Program with Args at load and
// every Interval.
type Job struct {
	Label    string            // reverse-DNS, e.g. "com.nex-ovia.nx-station"
	Program  string            // absolute path
	Args     []string          // e.g. ["ensure"]
	Interval time.Duration     // StartInterval, whole seconds, >= 60s
	Env      map[string]string // EnvironmentVariables (e.g. PATH, HOME), keys sorted in output
	LogPath  string            // StandardOutPath and StandardErrorPath
	// KeepAlive restarts Program whenever it exits, for a long-running job.
	KeepAlive bool
}

// Launchd implements Scheduler for the logged-in user's GUI domain.
type Launchd struct {
	Dir  string // LaunchAgents directory, normally ~/Library/LaunchAgents
	UID  int
	Exec Exec
}

// Plist renders job as an XML property list. It returns an error when the job
// fails validation, so no plist is produced for a job launchd would reject.
func Plist(job Job) ([]byte, error) {
	if err := validateJob(job); err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(plistHeader)
	writeString(&b, "Label", job.Label)
	writeArray(&b, "ProgramArguments", append([]string{job.Program}, job.Args...))
	writeEnv(&b, job.Env)
	b.WriteString("  <key>RunAtLoad</key>\n  <true/>\n")
	if job.KeepAlive {
		b.WriteString("  <key>KeepAlive</key>\n  <true/>\n")
	}
	fmt.Fprintf(&b, "  <key>StartInterval</key>\n  <integer>%d</integer>\n", int64(job.Interval/time.Second))
	writeString(&b, "StandardOutPath", job.LogPath)
	writeString(&b, "StandardErrorPath", job.LogPath)
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String()), nil
}

// validateJob checks the fields launchd needs to load the job.
func validateJob(job Job) error {
	if !labelPattern.MatchString(job.Label) {
		return fmt.Errorf("launchd label %q must match %s", job.Label, labelPattern)
	}
	if !filepath.IsAbs(job.Program) {
		return fmt.Errorf("launchd program %q must be an absolute path", job.Program)
	}
	if job.Interval < time.Minute {
		return fmt.Errorf("launchd interval %s must be at least 1m", job.Interval)
	}
	if !filepath.IsAbs(job.LogPath) {
		return fmt.Errorf("launchd log path %q must be an absolute path", job.LogPath)
	}
	return nil
}

// writeString appends a string-valued key to the plist body.
func writeString(b *strings.Builder, key, value string) {
	fmt.Fprintf(b, "  <key>%s</key>\n  <string>%s</string>\n", key, xmlEscape(value))
}

// writeArray appends an array of strings under key.
func writeArray(b *strings.Builder, key string, items []string) {
	fmt.Fprintf(b, "  <key>%s</key>\n  <array>\n", key)
	for _, item := range items {
		fmt.Fprintf(b, "    <string>%s</string>\n", xmlEscape(item))
	}
	b.WriteString("  </array>\n")
}

// writeEnv appends EnvironmentVariables with its keys in sorted order.
func writeEnv(b *strings.Builder, env map[string]string) {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString("  <key>EnvironmentVariables</key>\n  <dict>\n")
	for _, k := range keys {
		fmt.Fprintf(b, "    <key>%s</key>\n    <string>%s</string>\n", xmlEscape(k), xmlEscape(env[k]))
	}
	b.WriteString("  </dict>\n")
}

// xmlEscape escapes s for use as XML character data.
func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// Install writes the job's plist into Dir, then reloads it into the user's GUI
// domain. The plist is written atomically, so launchd never reads a partial file.
func (l Launchd) Install(job Job) error {
	body, err := Plist(job)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.Dir, 0o755); err != nil { // #nosec G301 -- LaunchAgents dir must be world-readable
		return err
	}
	path := l.plistPath(job.Label)
	if err := writeAtomic(path, body, 0o644); err != nil {
		return err
	}
	l.bootout(job.Label)
	out, err := l.Exec("launchctl", "bootstrap", l.domain(), path)
	// bootout returns before a running job has gone; bootstrap then fails
	// with an I/O error until it has.
	for i := 0; i < 10 && err != nil && strings.Contains(out, "Input/output error"); i++ {
		time.Sleep(500 * time.Millisecond)
		out, err = l.Exec("launchctl", "bootstrap", l.domain(), path)
	}
	if err != nil {
		return fmt.Errorf("launchctl bootstrap: %w: %s", err, out)
	}
	return nil
}

// Uninstall unloads the job and removes its plist. A job that is not loaded,
// or a plist that does not exist, is not an error.
func (l Launchd) Uninstall(label string) error {
	if !labelPattern.MatchString(label) {
		return fmt.Errorf("launchd label %q must match %s", label, labelPattern)
	}
	l.bootout(label)
	if err := os.Remove(l.plistPath(label)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// bootout unloads the job from the GUI domain. Its error is ignored because the
// job is often not loaded yet, which is the normal state before the first install.
func (l Launchd) bootout(label string) {
	_, _ = l.Exec("launchctl", "bootout", l.domain()+"/"+label)
}

// domain is the launchd GUI domain of the logged-in user.
func (l Launchd) domain() string {
	return fmt.Sprintf("gui/%d", l.UID)
}

// plistPath is where the plist for label lives inside Dir.
func (l Launchd) plistPath(label string) string {
	return filepath.Join(l.Dir, label+".plist")
}

// writeAtomic writes data to a temporary file beside path, sets mode, and
// renames it over path, so readers see either the old file or the new one.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

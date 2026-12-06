// Package logx writes nx-station's logfmt event log and reads it back.
package logx

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

const (
	// FileName is the event log written by Open.
	FileName = "nx-station.log"
	// LaunchdFileName is the launchd output log rotated alongside FileName.
	LaunchdFileName = "nx-station.launchd.log"
	// MaxSize is the size in bytes above which a log is rotated to one ".1" generation.
	MaxSize int64 = 1 << 20
	// DefaultShow is the number of lines the log command shows when no count is given.
	DefaultShow = 20
	// MaxShow is the largest number of lines the log command may show.
	MaxShow = 500
)

// Logger is an slog.Logger writing logfmt to Path.
type Logger struct {
	*slog.Logger
	// Path is the event log file, or "" for a Logger from Discard.
	Path string
	f    *os.File
}

// Open creates dir (0700), rotates FileName and LaunchdFileName inside it,
// opens FileName append-only (0600) and returns a Logger whose records carry
// run, cmd and device attributes.
func Open(dir, runID, cmd, device string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	for _, name := range []string{FileName, LaunchdFileName} {
		if err := Rotate(filepath.Join(dir, name), MaxSize); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dir, FileName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- path is the nx-station log file under its log dir, not user input
	if err != nil {
		return nil, err
	}
	lg := slog.New(slog.NewTextHandler(f, nil)).With("run", runID, "cmd", cmd, "device", device)
	return &Logger{Logger: lg, Path: path, f: f}, nil
}

// Discard returns a Logger that writes nowhere. Use it when Open fails.
func Discard() *Logger {
	return &Logger{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// Close closes the log file. It is nil-safe and a no-op for a Discard Logger.
func (l *Logger) Close() error {
	if l == nil || l.f == nil {
		return nil
	}
	return l.f.Close()
}

// Link returns the chat markdown link to the log file, or "" when there is no file.
func (l *Logger) Link() string {
	if l == nil || l.Path == "" {
		return ""
	}
	return "[nx-station.log](" + l.Path + ")"
}

// Rotate renames path to path+".1" when its size exceeds max bytes.
// A missing file is not an error.
func Rotate(path string, max int64) error {
	st, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.Size() <= max {
		return nil
	}
	return os.Rename(path, path+".1")
}

// Tail returns the last n non-blank lines of path, oldest first.
// ponytail: reads the whole file line by line; fine at MaxSize, use a seek-from-end reader if logs grow.
func Tail(path string, n int) ([]string, error) {
	f, err := os.Open(path) // #nosec G304 -- path is the nx-station log file under its log dir, not user input
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var ls []string
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, int(MaxSize)) // a line can never exceed the rotation size
	for sc.Scan() {
		t := sc.Text()
		if strings.TrimSpace(t) == "" {
			continue
		}
		ls = append(ls, t)
		if len(ls) > n {
			ls = ls[1:]
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("tail %s: %w", path, err)
	}
	return ls, nil
}

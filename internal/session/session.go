// Package session finds Claude Code sessions from the files Claude Code keeps
// under ~/.claude, so they can be listed, searched and resumed. The transcript
// format is not documented: anything that does not parse is skipped.
package session

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	snippet      = 200  // runes kept of the first and last prompt
	historyTurns = 40   // turns a history shows, newest last
	turnRunes    = 2000 // runes kept of one turn's text
)

var errUnknown = errors.New("unknown session")

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Session is one conversation found on this machine.
type Session struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Dir     string    `json:"dir"`
	Updated time.Time `json:"updated"`
	Live    bool      `json:"live"`
	Tmux    string    `json:"tmux,omitempty"`   // tmux target, when the live session is in tmux
	Bridge  string    `json:"bridge,omitempty"` // claude.ai session id, when Remote Control was on
	First   string    `json:"first"`
	Last    string    `json:"last"`
}

// Short is the id prefix shown to people.
func (s Session) Short() string { return s.ID[:8] }

// Window is the tmux window a resumed session runs in.
func (s Session) Window() string { return "s-" + s.Short() }

// Index reads sessions under <home>/.claude and caches each transcript by its
// size and modification time.
type Index struct {
	Home  string
	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	size int64
	mod  time.Time
	s    Session
}

// List returns every session with a prompt, live ones first, then newest.
func (x *Index) List() ([]Session, error) {
	paths, err := x.transcripts()
	if err != nil {
		return nil, err
	}
	live := x.live()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.cache == nil {
		x.cache = map[string]cached{}
	}
	var out []Session
	for _, p := range paths {
		s, ok := x.load(p)
		if !ok {
			continue
		}
		if s.First == "" || !isDir(s.Dir) {
			continue
		}
		s.Tmux, s.Live = live[s.ID]
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Live != out[j].Live {
			return out[i].Live
		}
		return out[i].Updated.After(out[j].Updated)
	})
	return out, nil
}

// live maps each running session id to its tmux target, "" outside tmux.
func (x *Index) live() map[string]string {
	ids := map[string]string{}
	paths, _ := filepath.Glob(filepath.Join(x.Home, ".claude", "sessions", "*.json"))
	for _, p := range paths {
		var f struct {
			PID       int             `json:"pid"`
			SessionID string          `json:"sessionId"`
			Tmux      json.RawMessage `json:"tmux"`
		}
		b, err := os.ReadFile(p) // #nosec G304 -- path comes from a glob under ~/.claude
		if err != nil || json.Unmarshal(b, &f) != nil || f.PID <= 0 {
			continue
		}
		if syscall.Kill(f.PID, 0) == nil {
			var target string
			_ = json.Unmarshal(f.Tmux, &target)
			ids[f.SessionID], _, _ = strings.Cut(target, ".")
		}
	}
	return ids
}

type line struct {
	Type        string `json:"type"`
	CWD         string `json:"cwd"`
	AITitle     string `json:"aiTitle"`
	CustomTitle string `json:"customTitle"`
	LastPrompt  string `json:"lastPrompt"`
	Bridge      string `json:"bridgeSessionId"`
	Meta        bool   `json:"isMeta"`
	Sidechain   bool   `json:"isSidechain"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// read extracts what the list needs from one transcript.
func read(path string) Session {
	f, err := os.Open(path) // #nosec G304 -- path comes from a glob under ~/.claude
	if err != nil {
		return Session{}
	}
	defer func() { _ = f.Close() }()
	var t transcript
	r := bufio.NewReader(f)
	for {
		b, readErr := r.ReadBytes('\n')
		var l line
		if len(b) > 0 && json.Unmarshal(b, &l) == nil {
			t.add(l)
		}
		if readErr != nil {
			return t.session()
		}
	}
}

// transcript gathers a session line by line.
type transcript struct {
	s          Session
	custom, ai string
}

func (t *transcript) add(l line) {
	s := &t.s
	s.Dir = cmp.Or(s.Dir, l.CWD)
	t.custom = cmp.Or(l.CustomTitle, t.custom)
	t.ai = cmp.Or(l.AITitle, t.ai)
	s.Last = cmp.Or(clip(l.LastPrompt), s.Last)
	s.Bridge = cmp.Or(strings.Replace(l.Bridge, "cse_", "session_", 1), s.Bridge)
	if s.First == "" && l.Type == "user" && !l.Meta && !l.Sidechain {
		s.First = prompt(l.Message.Content)
	}
}

func (t *transcript) session() Session {
	t.s.Title = cmp.Or(t.custom, t.ai, t.s.First)
	return t.s
}

// prompt returns the text a person typed, clipped to one line.
func prompt(raw json.RawMessage) string { return clip(promptText(raw)) }

// promptText returns the text a person typed, or "" for tool results and
// harness-made messages, which start with a tag.
func promptText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		var parts []struct{ Type, Text string }
		if json.Unmarshal(raw, &parts) != nil {
			return ""
		}
		for _, p := range parts {
			if p.Type == "text" && !strings.HasPrefix(strings.TrimSpace(p.Text), "<") {
				text = p.Text
				break
			}
		}
	}
	if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return ""
	}
	return text
}

func clip(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > snippet {
		r = r[:snippet]
	}
	return string(r)
}

// Turn is one message of a session, as the history page shows it.
type Turn struct {
	Who  string `json:"who"`  // "you", "claude" or "tool"
	Text string `json:"text"` // for "tool", the tool name only
}

// transcripts lists every transcript file under <home>/.claude/projects.
func (x *Index) transcripts() ([]string, error) {
	return filepath.Glob(filepath.Join(x.Home, ".claude", "projects", "*", "*.jsonl"))
}

// History returns the last historyTurns turns of session id, oldest first. The
// id must match idPattern and be one List returns; its path comes from the same
// glob List reads, so no path is built from unchecked input.
func (x *Index) History(id string) ([]Turn, error) {
	if !idPattern.MatchString(id) {
		return nil, errUnknown
	}
	all, err := x.List()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(all, func(s Session) bool { return s.ID == id }) {
		return nil, errUnknown
	}
	paths, err := x.transcripts()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(paths, func(p string) bool { return filepath.Base(p) == id+".jsonl" })
	if i < 0 {
		return nil, errUnknown
	}
	return readTurns(paths[i])
}

// readTurns keeps the last historyTurns turns of one transcript.
func readTurns(path string) ([]Turn, error) {
	f, err := os.Open(path) // #nosec G304 -- path comes from the glob in transcripts under ~/.claude
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	out := []Turn{}
	r := bufio.NewReader(f)
	for {
		b, readErr := r.ReadBytes('\n')
		var l line
		if len(b) > 0 && json.Unmarshal(b, &l) == nil {
			out = keepTurns(out, turnsOf(l))
		}
		if readErr != nil {
			return out, nil
		}
	}
}

// keepTurns appends add to out, clipping each text, and keeps the last historyTurns.
func keepTurns(out, add []Turn) []Turn {
	for _, t := range add {
		t.Text = clipRunes(strings.TrimSpace(t.Text), turnRunes)
		if t.Text != "" {
			out = append(out, t)
		}
	}
	if len(out) > historyTurns {
		out = out[len(out)-historyTurns:]
	}
	return out
}

// turnsOf returns the turns one transcript line holds, in order. Meta and
// sidechain lines are left out, as in the list's first prompt.
func turnsOf(l line) []Turn {
	if l.Meta || l.Sidechain {
		return nil
	}
	switch l.Type {
	case "user":
		if t := promptText(l.Message.Content); t != "" {
			return []Turn{{Who: "you", Text: t}}
		}
	case "assistant":
		return assistantTurns(l.Message.Content)
	}
	return nil
}

// assistantTurns returns the text and tool_use blocks of an assistant message.
// A tool's input is never read.
func assistantTurns(raw json.RawMessage) []Turn {
	var parts []struct {
		Type, Text, Name string
	}
	if json.Unmarshal(raw, &parts) != nil {
		return nil
	}
	var out []Turn
	for _, p := range parts {
		switch p.Type {
		case "text":
			out = append(out, Turn{Who: "claude", Text: p.Text})
		case "tool_use":
			out = append(out, Turn{Who: "tool", Text: p.Name})
		}
	}
	return out
}

// clipRunes keeps the first n runes of s, newlines included.
func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Filter keeps the sessions that contain every word of q.
func Filter(all []Session, q string) []Session {
	words := strings.Fields(strings.ToLower(q))
	var out []Session
next:
	for _, s := range all {
		hay := strings.ToLower(strings.Join([]string{s.ID, s.Title, s.Dir, s.First, s.Last}, " "))
		for _, w := range words {
			if !strings.Contains(hay, w) {
				continue next
			}
		}
		out = append(out, s)
	}
	return out
}

// Find resolves ref, an id prefix or an exact title, to one session.
func Find(all []Session, ref string) (Session, error) {
	var hits []Session
	for _, s := range all {
		if ref != "" && (strings.HasPrefix(s.ID, ref) || strings.EqualFold(s.Title, ref)) {
			hits = append(hits, s)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return Session{}, fmt.Errorf("no session matches %q", ref)
	}
	ids := make([]string, 0, len(hits))
	for _, s := range hits {
		ids = append(ids, s.Short())
	}
	return Session{}, fmt.Errorf("%q matches %d sessions: %s", ref, len(hits), strings.Join(ids, ", "))
}

// load returns the transcript at p, reading it again only when it changed. The
// caller holds x.mu.
func (x *Index) load(p string) (Session, bool) {
	id := strings.TrimSuffix(filepath.Base(p), ".jsonl")
	info, err := os.Stat(p)
	if err != nil || !idPattern.MatchString(id) {
		return Session{}, false
	}
	c, ok := x.cache[p]
	if !ok || c.size != info.Size() || !c.mod.Equal(info.ModTime()) {
		c = cached{size: info.Size(), mod: info.ModTime(), s: read(p)}
		c.s.ID, c.s.Updated = id, info.ModTime()
		x.cache[p] = c
	}
	return c.s, true
}

// isDir reports whether a session can still be resumed where it ran.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return path != "" && err == nil && info.IsDir()
}

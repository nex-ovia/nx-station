package host

import (
	"regexp"
	"testing"
)

func TestRCCommand(t *testing.T) {
	const tail = `; echo "[rc exited: $?]"; sleep 600`
	cases := []struct {
		name     string
		server   string
		spawn    string
		capacity int
		want     string
	}{
		{"root server", "mini-nexovia", "worktree", 4,
			"claude remote-control --name 'mini-nexovia' --spawn worktree --capacity 4" + tail},
		{"repo server", "mini-nexovia/genome", "worktree", 4,
			"claude remote-control --name 'mini-nexovia/genome' --spawn worktree --capacity 4" + tail},
		{"quote escaped", "it's", "same-dir", 1,
			`claude remote-control --name 'it'\''s' --spawn same-dir --capacity 1` + tail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := RCCommand(c.server, c.spawn, c.capacity)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Fatalf("RCCommand = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRCCommandRejectsBadInput(t *testing.T) {
	cases := []struct {
		name     string
		spawn    string
		capacity int
	}{
		{"bad spawn", "elsewhere", 4},
		{"capacity zero", "worktree", 0},
		{"capacity too large", "worktree", 33},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := RCCommand("mini-nexovia", c.spawn, c.capacity); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestServerPattern(t *testing.T) {
	re := regexp.MustCompile(ServerPattern("mini-nexovia"))
	match := []string{
		"claude rc --name mini-nexovia",
		"/opt/homebrew/bin/claude remote-control --name 'mini-nexovia' --spawn worktree",
	}
	noMatch := []string{
		"claude rc --name mini-nexovia/genome",
		"sh -c claude rc --name mini-nexovia",
		"claude rc --name mini-nexovia2",
	}
	for _, s := range match {
		if !re.MatchString(s) {
			t.Errorf("ServerPattern should match %q", s)
		}
	}
	for _, s := range noMatch {
		if re.MatchString(s) {
			t.Errorf("ServerPattern should not match %q", s)
		}
	}
}

func TestPrefixPattern(t *testing.T) {
	re := regexp.MustCompile(PrefixPattern("mini-nexovia/"))
	if !re.MatchString("claude rc --name mini-nexovia/genome") {
		t.Error("PrefixPattern should match the genome server")
	}
	if re.MatchString("claude rc --name mini-nexovia") {
		t.Error("PrefixPattern should not match the root server")
	}
}

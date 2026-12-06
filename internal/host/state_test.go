package host

import "testing"

func TestPaneState(t *testing.T) {
	const path = "/Users/me/repo"
	trust := "Trust " + path + "? [y/N]"
	cases := []struct {
		name   string
		screen string
		path   string
		want   State
	}{
		{"empty", "", path, Starting},
		{"connected", "Connected", path, Connected},
		{"ready", "· Ready ·", path, Connected},
		{"trust for path", trust, path, NeedsTrust},
		{"trust for other path", "Trust /elsewhere? [y/N]", path, Starting},
		{"exited after connected", "Connected\n[rc exited: 1]", path, Exited},
		{"restarted after exit", "[rc exited: 1]\nConnected", path, Connected},
		{"trust after connected", "Connected\n" + trust, path, NeedsTrust},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := PaneState(c.screen, c.path); got != c.want {
				t.Fatalf("PaneState(%q) = %q, want %q", c.screen, got, c.want)
			}
		})
	}
}

func TestLastLines(t *testing.T) {
	cases := []struct {
		name   string
		screen string
		n      int
		want   string
	}{
		{"skips blanks and trims", "a\n\n  b  \n\n c\n", 2, "b | c"},
		{"n exceeds count", "a\n\n  b  \n\n c\n", 10, "a | b | c"},
		{"zero", "a\nb", 0, ""},
		{"empty screen", "\n  \n", 3, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := LastLines(c.screen, c.n); got != c.want {
				t.Fatalf("LastLines(%q, %d) = %q, want %q", c.screen, c.n, got, c.want)
			}
		})
	}
}

package preflight

import "testing"

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in      string
		want    Version
		wantErr bool
	}{
		{in: "2.1.337 (Claude Code)", want: Version{2, 1, 337}},
		{in: "tmux 3.6b", want: Version{3, 6, 0}},
		{in: "next-3.7", want: Version{3, 7, 0}},
		{in: "v10.2", want: Version{10, 2, 0}},
		{in: "garbage", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseVersion(tt.in)
		if (err != nil) != tt.wantErr {
			t.Fatalf("ParseVersion(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
		}
		if got != tt.want {
			t.Errorf("ParseVersion(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestVersionLess(t *testing.T) {
	tests := []struct {
		a, b Version
		want bool
	}{
		{Version{2, 1, 337}, Version{2, 1, 337}, false},
		{Version{2, 1, 336}, Version{2, 1, 337}, true},
		{Version{2, 1, 337}, Version{2, 1, 336}, false},
		{Version{2, 0, 999}, Version{2, 1, 0}, true},
		{Version{2, 2, 0}, Version{2, 1, 999}, false},
		{Version{1, 9, 9}, Version{2, 0, 0}, true},
		{Version{3, 0, 0}, Version{2, 9, 9}, false},
	}
	for _, tt := range tests {
		if got := tt.a.Less(tt.b); got != tt.want {
			t.Errorf("%v.Less(%v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestVersionString(t *testing.T) {
	if got := (Version{2, 1, 337}).String(); got != "2.1.337" {
		t.Errorf("String() = %q, want %q", got, "2.1.337")
	}
}

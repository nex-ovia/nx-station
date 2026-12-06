package kit

import (
	"encoding/json"
	"reflect"
	"testing"
)

func mustDecode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}
	return m
}

func mustEncode(t *testing.T, m map[string]any) string {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(b)
}

const (
	foreignUPS  = `{"hooks":[{"type":"command","command":"/usr/bin/foo"}]}`
	foreignBash = `{"matcher":"Bash","hooks":[{"type":"command","command":"/usr/bin/bar"}]}`
)

func TestScanHooks(t *testing.T) {
	const bin = "/opt/nx/nx-station"
	ours := `{"hooks":[{"type":"command","command":"` + bin + ` scan","timeout":30}]}`
	oursPre := `{"matcher":"Write|Edit","hooks":[{"type":"command","command":"` + bin + ` scan","timeout":30}]}`

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty settings gets both entries",
			in:   `{}`,
			want: `{"hooks":{"UserPromptSubmit":[` + ours + `],"PreToolUse":[` + oursPre + `]}}`,
		},
		{
			name: "foreign entries kept in order, ours appended, other keys kept",
			in:   `{"model":"opus","hooks":{"UserPromptSubmit":[` + foreignUPS + `],"PreToolUse":[` + foreignBash + `]}}`,
			want: `{"model":"opus","hooks":{"UserPromptSubmit":[` + foreignUPS + `,` + ours + `],"PreToolUse":[` + foreignBash + `,` + oursPre + `]}}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ScanHooks(mustDecode(t, tc.in), bin)
			if want := mustDecode(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("ScanHooks:\n got  %s\n want %s", mustEncode(t, got), tc.want)
			}
		})
	}
}

func TestScanHooksIdempotent(t *testing.T) {
	in := mustDecode(t, `{"hooks":{"PreToolUse":[`+foreignBash+`]}}`)
	once := ScanHooks(in, "/a/nx-station")
	twice := ScanHooks(once, "/a/nx-station")
	if !reflect.DeepEqual(once, twice) {
		t.Errorf("running twice differs:\n once  %s\n twice %s", mustEncode(t, once), mustEncode(t, twice))
	}
}

func TestScanHooksBinChangeReplaces(t *testing.T) {
	in := mustDecode(t, `{"hooks":{"UserPromptSubmit":[`+foreignUPS+`]}}`)
	moved := ScanHooks(ScanHooks(in, "/old/nx-station"), "/new/nx-station")
	want := ScanHooks(in, "/new/nx-station")
	if !reflect.DeepEqual(moved, want) {
		t.Errorf("bin change:\n got  %s\n want %s", mustEncode(t, moved), mustEncode(t, want))
	}
}

func TestRemoveScanHooksRestoresForeign(t *testing.T) {
	tests := []string{
		`{}`,
		`{"model":"opus"}`,
		`{"hooks":{"UserPromptSubmit":[` + foreignUPS + `],"PreToolUse":[` + foreignBash + `]}}`,
		// Foreign hook sharing an entry with ours must survive removal.
		`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"/usr/bin/foo"}]}]}}`,
	}
	for _, in := range tests {
		foreign := mustDecode(t, in)
		got := RemoveScanHooks(ScanHooks(foreign, "/x/nx-station"))
		if !reflect.DeepEqual(got, foreign) {
			t.Errorf("round trip of %s:\n got  %s", in, mustEncode(t, got))
		}
	}
}

func TestRemoveScanHooksDropsEmpty(t *testing.T) {
	in := mustDecode(t, `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"/x/nx-station scan"}]}]}}`)
	if got := RemoveScanHooks(in); !reflect.DeepEqual(got, map[string]any{}) {
		t.Errorf("got %s, want {}", mustEncode(t, got))
	}
}

func TestScanHooksDoesNotModifyInput(t *testing.T) {
	in := mustDecode(t, `{"hooks":{"UserPromptSubmit":[`+foreignUPS+`]}}`)
	before := mustEncode(t, in)
	ScanHooks(in, "/x/nx-station")
	RemoveScanHooks(in)
	if after := mustEncode(t, in); after != before {
		t.Errorf("input modified:\n before %s\n after  %s", before, after)
	}
}

func TestIsOurs(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want bool
	}{
		{"nil", nil, false},
		{"string", "nx-station scan", false},
		{"no type", map[string]any{"command": "nx-station scan"}, false},
		{"not command", map[string]any{"type": "prompt", "command": "nx-station scan"}, false},
		{"command not string", map[string]any{"type": "command", "command": 1.0}, false},
		{"no suffix", map[string]any{"type": "command", "command": "nx-station run"}, false},
		{"other binary", map[string]any{"type": "command", "command": "/x/other scan"}, false},
		{"suffix not word", map[string]any{"type": "command", "command": "nx-station-x scan"}, false},
		{"bare", map[string]any{"type": "command", "command": "nx-station scan"}, true},
		{"absolute path", map[string]any{"type": "command", "command": "/opt/nx/nx-station scan"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isOurs(tc.in); got != tc.want {
				t.Errorf("isOurs = %v, want %v", got, tc.want)
			}
		})
	}
}

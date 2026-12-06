package kit

import (
	"encoding/json"
	"reflect"
	"testing"
)

// jsonCopy is an independent deep copy (JSON round trip) used to detect mutation of inputs.
func jsonCopy(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPickSettings(t *testing.T) {
	local := map[string]any{
		"permissions": map[string]any{"allow": []any{"Bash(ls:*)", "Read(/Users/a/x)"}},
		"hooks":       map[string]any{"Stop": []any{map[string]any{"cmd": "/Users/a/bin/x"}}},
		"model":       "opus",
		"env":         map[string]any{"P": "/Users/a"},
	}
	tests := []struct {
		name string
		keys []string
		home string
		want map[string]any
	}{
		{
			name: "drops unnamed keys and rewrites nested strings",
			keys: []string{"permissions", "hooks"},
			home: "/Users/a",
			want: map[string]any{
				"permissions": map[string]any{"allow": []any{"Bash(ls:*)", "Read($HOME/x)"}},
				"hooks":       map[string]any{"Stop": []any{map[string]any{"cmd": "$HOME/bin/x"}}},
			},
		},
		{
			name: "missing key skipped",
			keys: []string{"enabledPlugins"},
			home: "/Users/a",
			want: map[string]any{},
		},
		{
			name: "root home is never rewritten",
			keys: []string{"permissions"},
			home: "/",
			want: map[string]any{
				"permissions": map[string]any{"allow": []any{"Bash(ls:*)", "Read(/Users/a/x)"}},
			},
		},
		{
			name: "empty home is never rewritten",
			keys: []string{"model"},
			home: "",
			want: map[string]any{"model": "opus"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := jsonCopy(t, local)
			got := PickSettings(local, tt.keys, tt.home)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("PickSettings() = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(local, before) {
				t.Errorf("PickSettings modified local")
			}
		})
	}
}

func TestApplySettings(t *testing.T) {
	tests := []struct {
		name   string
		local  map[string]any
		shared map[string]any
		keys   []string
		home   string
		want   map[string]any
	}{
		{
			name:   "keeps unnamed local keys and expands $HOME",
			local:  map[string]any{"model": "sonnet", "permissions": map[string]any{"allow": []any{"old"}}, "hooks": map[string]any{"Stop": "keep"}},
			shared: map[string]any{"permissions": map[string]any{"allow": []any{"Read($HOME/x)"}}},
			keys:   []string{"permissions"},
			home:   "/Users/b",
			want: map[string]any{
				"model":       "sonnet",
				"permissions": map[string]any{"allow": []any{"Read(/Users/b/x)"}},
				"hooks":       map[string]any{"Stop": "keep"},
			},
		},
		{
			name:   "named key absent from shared keeps local value",
			local:  map[string]any{"hooks": map[string]any{"Stop": "local"}},
			shared: map[string]any{"permissions": map[string]any{}},
			keys:   []string{"hooks"},
			home:   "/Users/b",
			want:   map[string]any{"hooks": map[string]any{"Stop": "local"}},
		},
		{
			name:   "unnamed shared key is not applied",
			local:  map[string]any{"model": "sonnet"},
			shared: map[string]any{"model": "opus", "hooks": "$HOME/h"},
			keys:   []string{"hooks"},
			home:   "/Users/b",
			want:   map[string]any{"model": "sonnet", "hooks": "/Users/b/h"},
		},
		{
			name:   "root home leaves $HOME as is",
			local:  map[string]any{},
			shared: map[string]any{"hooks": []any{"$HOME/h"}},
			keys:   []string{"hooks"},
			home:   "/",
			want:   map[string]any{"hooks": []any{"$HOME/h"}},
		},
		{
			name:   "empty home leaves $HOME as is",
			local:  map[string]any{},
			shared: map[string]any{"hooks": "$HOME/h"},
			keys:   []string{"hooks"},
			home:   "",
			want:   map[string]any{"hooks": "$HOME/h"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := jsonCopy(t, tt.local)
			got := ApplySettings(tt.local, tt.shared, tt.keys, tt.home)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ApplySettings() = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(tt.local, before) {
				t.Errorf("ApplySettings modified local")
			}
		})
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	deviceA := map[string]any{
		"permissions": map[string]any{"allow": []any{"Read(/Users/a/x)"}},
		"hooks":       map[string]any{"Stop": []any{map[string]any{"cmd": "/Users/a/bin/x"}}},
		"model":       "opus",
	}
	deviceB := map[string]any{
		"permissions": map[string]any{"allow": []any{"Read(/Users/b/old)"}},
		"model":       "sonnet",
	}
	shared := PickSettings(deviceA, []string{"permissions", "hooks"}, "/Users/a")
	if _, ok := shared["model"]; ok {
		t.Fatalf("model leaked into shared settings: %v", shared)
	}

	got := ApplySettings(deviceB, shared, []string{"permissions", "hooks"}, "/Users/b")
	want := map[string]any{
		"permissions": map[string]any{"allow": []any{"Read(/Users/b/x)"}},
		"hooks":       map[string]any{"Stop": []any{map[string]any{"cmd": "/Users/b/bin/x"}}},
		"model":       "sonnet",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip = %v, want %v", got, want)
	}
}

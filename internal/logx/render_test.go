package logx

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/render.golden")

func TestParseLogfmt(t *testing.T) {
	cases := []struct {
		name  string
		line  string
		want  map[string]string
		order []string
	}{
		{
			name:  "quoted value with escaped quote",
			line:  `msg="say \"hi\" now" level=INFO`,
			want:  map[string]string{"msg": `say "hi" now`, "level": "INFO"},
			order: []string{"msg", "level"},
		},
		{
			name:  "bare values",
			line:  "a=1 b=two c=3",
			want:  map[string]string{"a": "1", "b": "two", "c": "3"},
			order: []string{"a", "b", "c"},
		},
		{
			name:  "trailing key with empty value",
			line:  "x=1 last=",
			want:  map[string]string{"x": "1", "last": ""},
			order: []string{"x", "last"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, order := ParseLogfmt(tc.line)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("values = %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(order, tc.order) {
				t.Errorf("order = %v, want %v", order, tc.order)
			}
		})
	}
}

func TestTableGolden(t *testing.T) {
	// Table prints the local clock; pin the zone so the golden file holds on any machine.
	prev := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = prev })

	lines := []string{
		`time=2026-05-01T10:00:00Z level=INFO msg="run start" run=0a1b2c cmd=show device=dev1 args="log show" pid=42`,
		`time=2026-05-01T10:00:01Z level=INFO msg="started station" run=0a1b2c cmd=show device=dev1`,
		`time=2026-05-01T10:00:02Z level=WARN msg="retry scheduled" run=0a1b2c cmd=show device=dev1 attempt=2`,
		`time=2026-05-01T10:00:03Z level=ERROR msg="connect failed" run=0a1b2c cmd=show device=dev1 err="dial tcp: timeout"`,
	}
	got := Table(lines)
	golden := filepath.Join("testdata", "render.golden")
	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("Table output differs from %s (run with -update to rewrite):\n%s", golden, got)
	}
}

package kit

import (
	"reflect"
	"testing"
	"testing/fstest"
)

func TestStatus(t *testing.T) {
	claude := fstest.MapFS{
		"rules/pub-same.toml":   {Data: []byte("A")},
		"rules/sub-same.toml":   {Data: []byte("B")},
		"rules/drift.toml":      {Data: []byte("X")},
		"rules/held-x.toml":     {Data: []byte("H")},
		"rules/local-only.toml": {Data: []byte("L")},
		"skills/tuned/SKILL.md": {Data: []byte("s")},
		"skills/tuned/extra.md": {Data: []byte("e")},
	}
	kit := fstest.MapFS{
		"rules/pub-same.toml":   {Data: []byte("A")},
		"rules/sub-same.toml":   {Data: []byte("B")},
		"rules/drift.toml":      {Data: []byte("Y")},
		"skills/tuned/SKILL.md": {Data: []byte("s")},
		"skills/tuned/extra.md": {Data: []byte("e")},
		"skills/avail/SKILL.md": {Data: []byte("a")},
		"skills/bysc/SKILL.md":  {Data: []byte("b")},
		"commands/byname.md":    {Data: []byte("c")},
	}
	ix := Index{Items: []Item{
		{Name: "pub-same", Kind: KindRule, Scope: ScopePersonal},
		{Name: "sub-same", Kind: KindRule, Scope: ScopePersonal},
		{Name: "drift", Kind: KindRule, Scope: ScopePersonal},
		{Name: "tuned", Kind: KindSkill, Scope: ScopeWork},
		{Name: "avail", Kind: KindSkill, Scope: ScopeWork},
		{Name: "bysc", Kind: KindSkill, Scope: ScopePersonal},
		{Name: "byname", Kind: KindCommand, Scope: ScopeWork},
	}}

	got, err := Status(claude, kit, ix,
		[]string{"pub-same", "tuned"},
		[]string{"personal", "byname"},
		[]string{"held-x"},
	)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}

	want := []Row{
		{Name: "byname", Kind: KindCommand, Scope: ScopeWork, State: StateSubscribed},
		{Name: "drift", Kind: KindRule, Scope: ScopePersonal, State: StateDrifted},
		{Name: "held-x", Kind: KindRule, State: StateHeld},
		{Name: "local-only", Kind: KindRule, State: StateLocal},
		{Name: "pub-same", Kind: KindRule, Scope: ScopePersonal, State: StatePublished},
		{Name: "sub-same", Kind: KindRule, Scope: ScopePersonal, State: StateSubscribed},
		{Name: "avail", Kind: KindSkill, Scope: ScopeWork, State: StateAvailable},
		{Name: "bysc", Kind: KindSkill, Scope: ScopePersonal, State: StateSubscribed},
		{Name: "tuned", Kind: KindSkill, Scope: ScopeWork, State: StatePublished},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestStatusFolderDriftAndMissingKit(t *testing.T) {
	claude := fstest.MapFS{
		"skills/a/SKILL.md": {Data: []byte("1")},
		"skills/a/more.md":  {Data: []byte("2")},
		"tools/t/main.go":   {Data: []byte("x")},
	}
	kit := fstest.MapFS{
		"skills/a/SKILL.md": {Data: []byte("1")},
		"tools/t/main.go":   {Data: []byte("y")},
	}
	ix := Index{Items: []Item{
		{Name: "a", Kind: KindSkill, Scope: ScopeLocal},
		{Name: "t", Kind: KindTool, Scope: ScopeLocal},
	}}

	got, err := Status(claude, kit, ix, nil, nil, nil)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	want := []Row{
		{Name: "a", Kind: KindSkill, Scope: ScopeLocal, State: StateDrifted},
		{Name: "t", Kind: KindTool, Scope: ScopeLocal, State: StateDrifted},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

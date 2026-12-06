package kit

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
)

func TestLocal(t *testing.T) {
	fsys := fstest.MapFS{
		"CLAUDE.md":                  {Data: []byte("router")},
		"rules/style.toml":           {Data: []byte("x")},
		"rules/Bad.toml":             {Data: []byte("x")},
		"rules/notes.txt":            {Data: []byte("x")},
		"skills/alpha/SKILL.md":      {Data: []byte("x")},
		"skills/linked":              {Mode: fs.ModeSymlink, Data: []byte("../../.agents/skills/linked")},
		"skills/.trash/old/SKILL.md": {Data: []byte("x")},
		"skills/synced/readme.txt":   {Data: []byte("x")},
		"tools/gotool/main.go":       {Data: []byte("x")},
		"tools/loose.go":             {Data: []byte("x")},
		"tools/symtool":              {Mode: fs.ModeSymlink, Data: []byte("/elsewhere")},
		"commands/deploy.md":         {Data: []byte("x")},
		"commands/Upper.md":          {Data: []byte("x")},
		"commands/x.txt":             {Data: []byte("x")},
		"projects/p/session.jsonl":   {Data: []byte("x")},
		"settings.json":              {Data: []byte("x")},
		"history.jsonl":              {Data: []byte("x")},
	}

	got, err := Local(fsys)
	if err != nil {
		t.Fatalf("Local: %v", err)
	}
	want := []LocalItem{
		{Name: "deploy", Kind: KindCommand, Path: "commands/deploy.md"},
		{Name: "claude-md", Kind: KindRouter, Path: "CLAUDE.md"},
		{Name: "style", Kind: KindRule, Path: "rules/style.toml"},
		{Name: "alpha", Kind: KindSkill, Path: "skills/alpha"},
		{Name: "gotool", Kind: KindTool, Path: "tools/gotool"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Local mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestLocalMissingFolders(t *testing.T) {
	got, err := Local(fstest.MapFS{"CLAUDE.md": {Data: []byte("router")}})
	if err != nil {
		t.Fatalf("Local: %v", err)
	}
	want := []LocalItem{{Name: "claude-md", Kind: KindRouter, Path: "CLAUDE.md"}}
	if !slices.Equal(got, want) {
		t.Fatalf("Local mismatch\n got: %+v\nwant: %+v", got, want)
	}

	got, err = Local(fstest.MapFS{})
	if err != nil {
		t.Fatalf("Local on empty tree: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("empty tree: got %+v, want none", got)
	}
}

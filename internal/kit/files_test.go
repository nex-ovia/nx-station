package kit

import (
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestFiles(t *testing.T) {
	fsys := fstest.MapFS{
		// kept
		"SKILL.md":             {Data: []byte("# skill")},
		"scripts/run.go":       {Data: []byte("package main")},
		"references/a.md":      {Data: []byte("ref")},
		"fits.bin":             {Data: make([]byte, 1<<20)}, // exactly 1 MiB: kept
		"notes/statefile.json": {Data: []byte("{}")},

		// excluded: directories
		".tmp/x.txt":            {Data: []byte("x")},
		".git/config":           {Data: []byte("x")},
		"bin/tool":              {Data: []byte("x")},
		"node_modules/pkg/i.js": {Data: []byte("x")},
		"__pycache__/m.pyc":     {Data: []byte("x")},
		".venv/lib/x.py":        {Data: []byte("x")},
		"scripts/bin/run":       {Data: []byte("x")},

		// excluded: env files
		".env":                {Data: []byte("TOKEN=1")},
		"config/.env.local":   {Data: []byte("TOKEN=1")},
		"config/.env.example": {Data: []byte("TOKEN=1")},

		// excluded: suffixes
		"secret.pem":  {Data: []byte("x")},
		"id.key":      {Data: []byte("x")},
		"cert.p12":    {Data: []byte("x")},
		"cert.pfx":    {Data: []byte("x")},
		"cache.lock":  {Data: []byte("x")},
		"run.log":     {Data: []byte("x")},
		"data.sqlite": {Data: []byte("x")},
		"app.db":      {Data: []byte("x")},

		// excluded: state files
		"state.json":       {Data: []byte("{}")},
		"sub/x.state.json": {Data: []byte("{}")},

		// excluded: oversize (2 MiB)
		"big.bin": {Data: make([]byte, 2<<20)},

		// excluded: symlink
		"link": {Mode: fs.ModeSymlink, Data: []byte("SKILL.md")},
	}

	got, err := Files(fsys)
	if err != nil {
		t.Fatalf("Files: %v", err)
	}
	want := []string{
		"SKILL.md",
		"fits.bin",
		"notes/statefile.json",
		"references/a.md",
		"scripts/run.go",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Files = %q, want %q", got, want)
	}
}

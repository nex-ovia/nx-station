package target

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
)

// fakeIsGit returns an IsGit backed by a set of directories.
func fakeIsGit(dirs map[string]bool) IsGit {
	return func(dir string) bool { return dirs[dir] }
}

func TestResolve(t *testing.T) {
	const home = "/h"
	cfg := config.Config{
		Device: "mini",
		Roots:  []config.Root{{Name: "nexovia", Path: "~/nx", Capacity: 4}},
	}
	root := cfg.Roots[0]

	tests := []struct {
		name    string
		spec    string
		git     map[string]bool
		want    Target
		wantErr error
	}{
		{
			name: "root non-git",
			spec: "nexovia",
			want: Target{Root: root, Path: "/h/nx", Server: "mini-nexovia", Window: "nexovia", Spawn: SpawnSameDir},
		},
		{
			name: "root git",
			spec: "nexovia",
			git:  map[string]bool{"/h/nx": true},
			want: Target{Root: root, Path: "/h/nx", Server: "mini-nexovia", Window: "nexovia", Spawn: SpawnWorktree},
		},
		{
			name: "repo git",
			spec: "nexovia/genome",
			git:  map[string]bool{"/h/nx/genome": true},
			want: Target{Root: root, Repo: "genome", Path: "/h/nx/genome", Server: "mini-nexovia/genome", Window: "nexovia__genome", Spawn: SpawnWorktree},
		},
		{
			name:    "repo non-git",
			spec:    "nexovia/genome",
			wantErr: ErrNotGitRepo,
		},
		{
			name:    "unknown root",
			spec:    "nope",
			wantErr: config.ErrUnknownRoot,
		},
		{
			name:    "empty spec",
			spec:    "",
			wantErr: config.ErrInvalidName,
		},
		{
			name:    "too many slashes",
			spec:    "a/b/c",
			wantErr: config.ErrInvalidName,
		},
		{
			name:    "dotdot repo",
			spec:    "nexovia/..",
			wantErr: config.ErrInvalidName,
		},
		{
			name:    "space in repo",
			spec:    "nexovia/a b",
			wantErr: config.ErrInvalidName,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(cfg, home, tc.spec, fakeIsGit(tc.git))
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Resolve(%q) error = %v, want %v", tc.spec, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve(%q) unexpected error: %v", tc.spec, err)
			}
			if got != tc.want {
				t.Errorf("Resolve(%q) = %+v, want %+v", tc.spec, got, tc.want)
			}
		})
	}
}

func TestOSIsGit(t *testing.T) {
	withDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(withDir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	withFile := t.TempDir()
	if err := os.WriteFile(filepath.Join(withFile, ".git"), []byte("gitdir: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	without := t.TempDir()

	if !OSIsGit(withDir) {
		t.Errorf("OSIsGit(%q) = false, want true (.git dir)", withDir)
	}
	if !OSIsGit(withFile) {
		t.Errorf("OSIsGit(%q) = false, want true (.git file)", withFile)
	}
	if OSIsGit(without) {
		t.Errorf("OSIsGit(%q) = true, want false (no .git)", without)
	}
}

package config

import (
	"reflect"
	"testing"
)

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"Ami Career":   "ami-career",
		"AI lab":       "ai-lab",
		"  Nex-ovia! ": "nex-ovia",
		"":             "",
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseProjects(t *testing.T) {
	got := ParseProjects("A, B ,C,, ,")
	want := []string{"A", "B", "C"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseProjects = %v, want %v", got, want)
	}
	if got := ParseProjects(" , "); len(got) != 0 {
		t.Errorf("all-empty input = %v, want none", got)
	}
}

func TestUnmapped(t *testing.T) {
	c := Config{
		Roots:    []Root{{Name: "nx", Project: "Nex-ovia"}},
		Projects: []string{"Nex-ovia", "AI lab", "Ami Career"},
	}
	got := c.Unmapped()
	want := []string{"AI lab", "Ami Career"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Unmapped = %v, want %v", got, want)
	}
}

func TestSuggestAndGuessFolder(t *testing.T) {
	const home = "/h"
	homeDirs := []string{"nex-ovia.com", "aio", ".hidden", "Documents"}
	cases := []struct {
		project string
		root    string
		folder  string
	}{
		{"nex-ovia", "nex-ovia", "/h/nex-ovia.com"},
		{"aio", "aio", "/h/aio"},
		{"ai-lab", "ai-lab", ""},
		{"ab", "ab", ""},
	}
	for _, tc := range cases {
		c := Config{Projects: []string{tc.project}}
		got := c.Suggest(home, homeDirs)
		want := []Suggestion{{Project: tc.project, Root: tc.root, Folder: tc.folder}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Suggest(%q) = %+v, want %+v", tc.project, got, want)
		}
	}
}

func TestGuessFolderSkipsHidden(t *testing.T) {
	if got := GuessFolder("hidden", "/h", []string{".hidden"}); got != "" {
		t.Errorf("GuessFolder hidden = %q, want empty", got)
	}
}

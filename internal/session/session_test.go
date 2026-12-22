package session

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	idA = "aaaaaaaa-0000-4000-8000-000000000001"
	idB = "bbbbbbbb-0000-4000-8000-000000000002"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListFindAndLive(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, ".claude", "projects", "-w")
	write(t, filepath.Join(p, idA+".jsonl"), fmt.Sprintf(`broken
{"type":"user","cwd":"%[1]s","message":{"content":"<system>x</system>"}}
{"type":"user","cwd":"/nope","message":{"content":[{"type":"text","text":"free disk space"}]}}
{"type":"ai-title","aiTitle":"High disk usage"}
{"type":"bridge-session","bridgeSessionId":"cse_1"}
`, home))
	write(t, filepath.Join(p, idB+".jsonl"), fmt.Sprintf(`{"type":"user","cwd":"%[1]s","message":{"content":"no title here"}}`, home))
	write(t, filepath.Join(home, ".claude", "sessions", "1.json"), fmt.Sprintf(`{"pid":%d,"sessionId":%q}`, os.Getpid(), idB))

	all, err := (&Index{Home: home}).List()
	if err != nil || len(all) != 2 {
		t.Fatalf("List = %v, %v", all, err)
	}
	if all[0].ID != idB || !all[0].Live || all[0].Title != "no title here" {
		t.Fatalf("live session first: %+v", all[0])
	}
	a, err := Find(all, "high disk usage")
	if err != nil || a.Dir != home || a.First != "free disk space" || a.Bridge != "session_1" {
		t.Fatalf("Find = %+v, %v", a, err)
	}
	if _, err := Find(all, ""); err == nil {
		t.Fatal("empty ref must not match")
	}
	if _, err := Find(append(all, a), "aaaa"); err == nil || !strings.Contains(err.Error(), "2 sessions") {
		t.Fatalf("ambiguous: %v", err)
	}
	if got := Filter(all, "DISK free"); len(got) != 1 || got[0].ID != idA {
		t.Fatalf("Filter = %v", got)
	}
}

func TestHistory(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, ".claude", "projects", "-w")
	long := strings.Repeat("é", 2500)
	write(t, filepath.Join(p, idA+".jsonl"), fmt.Sprintf(`{"type":"user","cwd":"%[1]s","message":{"content":"first prompt"}}
not json
{"type":"user","cwd":"%[1]s","isMeta":true,"message":{"content":"meta text"}}
{"type":"user","cwd":"%[1]s","isSidechain":true,"message":{"content":"side text"}}
{"type":"user","cwd":"%[1]s","message":{"content":[{"type":"tool_result","content":"tool output"}]}}
{"type":"user","cwd":"%[1]s","message":{"content":"<command-name>x</command-name>"}}
{"type":"assistant","cwd":"%[1]s","message":{"content":[{"type":"text","text":"line one\nline two"},{"type":"tool_use","name":"Bash","input":{"command":"echo SECRET_INPUT"}}]}}
{"type":"user","cwd":"%[1]s","message":{"content":%[2]q}}
`, home, long))
	var many strings.Builder
	for i := 1; i <= 45; i++ {
		fmt.Fprintf(&many, `{"type":"user","cwd":"%s","message":{"content":"p%02d"}}`+"\n", home, i)
	}
	write(t, filepath.Join(p, idB+".jsonl"), many.String())

	ix := &Index{Home: home}
	got, err := ix.History(idA)
	want := []Turn{
		{Who: "you", Text: "first prompt"},
		{Who: "claude", Text: "line one\nline two"},
		{Who: "tool", Text: "Bash"},
		{Who: "you", Text: strings.Repeat("é", 2000)},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("History = %+v, %v", got, err)
	}
	if strings.Contains(fmt.Sprint(got), "SECRET_INPUT") {
		t.Fatal("tool input leaked")
	}

	turns, err := ix.History(idB)
	if err != nil || len(turns) != 40 || turns[0].Text != "p06" || turns[39].Text != "p45" {
		t.Fatalf("last 40 oldest first: %d turns, %v", len(turns), err)
	}

	for _, id := range []string{"", "../" + idA, idA[:8], "aaaaaaaa-0000-4000-8000-0000000000ff", "x/../../etc/passwd"} {
		if _, err := ix.History(id); err == nil {
			t.Errorf("History(%q) accepted", id)
		}
	}
}

type fakeTerm struct {
	screen, command string
	keys            []string
}

func (f *fakeTerm) StartWindow(_, _, c string) error    { f.command = c; return nil }
func (f *fakeTerm) Capture(string, int) (string, error) { return f.screen, nil }
func (f *fakeTerm) KillWindow(string) error             { f.keys = append(f.keys, "kill"); return nil }
func (f *fakeTerm) SendKey(_, k string) error {
	f.keys = append(f.keys, k)
	switch k {
	case "Down":
		f.screen = "  No, exit\n❯ Yes, I trust this folder"
	case "Enter":
		f.screen = "/remote-control is active"
	}
	return nil
}

const prompt0 = "Trust this folder?\n❯ No, exit\n  Yes, I trust this folder"

func TestResume(t *testing.T) {
	sleep := func(time.Duration) {}
	s := Session{ID: idA, Title: "it's $(rm -rf) fine", Dir: t.TempDir()}
	f := &fakeTerm{screen: "/remote-control is active"}
	res, err := Resume(f, sleep, s, false)
	if err != nil || !strings.HasPrefix(res.Message, "resumed") {
		t.Fatalf("Resume = %+v, %v", res, err)
	}
	if !strings.Contains(f.command, "--remote-control 'it-s-rm--rf-fine'") {
		t.Fatalf("name not sanitized: %s", f.command)
	}
	f.screen = prompt0
	if res, _ := Resume(f, sleep, s, true); res.Prompt == "" || strings.Contains(f.command, "remote-control") {
		t.Fatalf("local/trust: %+v %s", res, f.command)
	}
	if res, err := Approve(f, sleep, s); err != nil || strings.Join(f.keys, ",") != "Down,Enter" || res.Prompt != "" {
		t.Fatalf("Approve = %+v, %v, keys %v", res, err, f.keys)
	}
	if _, err := Approve(f, sleep, s); err == nil {
		t.Fatal("approve with nothing waiting")
	}
	if _, err := Cancel(f, s); err != nil || f.keys[len(f.keys)-1] != "kill" {
		t.Fatal("cancel")
	}
	gone := s
	gone.Dir = "/does/not/exist"
	if _, err := Resume(f, sleep, gone, false); err == nil {
		t.Fatal("missing folder must be refused")
	}
	s.Live = true
	if _, err := Resume(f, sleep, s, false); err == nil {
		t.Fatal("live session must be refused")
	}
	if _, err := Command(Session{ID: "x; ls"}, false); err == nil {
		t.Fatal("bad id accepted")
	}
}

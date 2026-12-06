package host

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata golden files")

const (
	testLabel = "com.nex-ovia.nx-station"
	testUID   = 501
)

// testJob is the job the golden file was rendered from.
func testJob() Job {
	return Job{
		Label:    testLabel,
		Program:  "/opt/homebrew/bin/nx-station",
		Args:     []string{"ensure"},
		Interval: 5 * time.Minute,
		Env:      map[string]string{"PATH": "/a:/b", "HOME": "/h"},
		LogPath:  "/l/nx-station.launchd.log",
	}
}

func TestPlistGolden(t *testing.T) {
	got, err := Plist(testJob())
	if err != nil {
		t.Fatalf("Plist: %v", err)
	}
	golden := filepath.Join("testdata", "job.plist.golden")
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("plist differs from %s:\n%s", golden, got)
	}
}

func TestPlistPlutilLint(t *testing.T) {
	plutil, err := exec.LookPath("plutil")
	if err != nil {
		t.Skip("plutil not on PATH")
	}
	body, err := Plist(testJob())
	if err != nil {
		t.Fatalf("Plist: %v", err)
	}
	path := filepath.Join(t.TempDir(), testLabel+".plist")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatalf("write plist: %v", err)
	}
	if out, err := exec.Command(plutil, "-lint", path).CombinedOutput(); err != nil {
		t.Errorf("plutil -lint: %v: %s", err, out)
	}
}

func TestPlistEscapesXML(t *testing.T) {
	job := testJob()
	job.Program = "/a&b/<x>"
	got, err := Plist(job)
	if err != nil {
		t.Fatalf("Plist: %v", err)
	}
	if !strings.Contains(string(got), "/a&amp;b/&lt;x&gt;") {
		t.Errorf("program not escaped in plist:\n%s", got)
	}
	if strings.Contains(string(got), "/a&b/<x>") {
		t.Errorf("raw program leaked into plist:\n%s", got)
	}
}

func TestPlistValidation(t *testing.T) {
	cases := map[string]func(*Job){
		"relative program":  func(j *Job) { j.Program = "bin/nx-station" },
		"interval 30s":      func(j *Job) { j.Interval = 30 * time.Second },
		"label with space":  func(j *Job) { j.Label = "com.nex ovia" },
		"relative log path": func(j *Job) { j.LogPath = "l/nx-station.log" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			job := testJob()
			mutate(&job)
			if _, err := Plist(job); err == nil {
				t.Error("Plist accepted an invalid job")
			}
		})
	}
}

func TestLaunchdInstallWritesAndLoads(t *testing.T) {
	dir := t.TempDir()
	f := newFakeExec()
	path := filepath.Join(dir, testLabel+".plist")
	f.replies["launchctl bootout gui/501/"+testLabel] = reply{out: "not loaded", err: errExit}
	l := Launchd{Dir: dir, UID: testUID, Exec: f.run}

	if err := l.Install(testJob()); err != nil {
		t.Fatalf("Install: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("plist not written: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o644 {
		t.Errorf("plist mode = %o, want 644", mode)
	}
	want, _ := Plist(testJob())
	if got, _ := os.ReadFile(path); !bytes.Equal(got, want) {
		t.Error("plist on disk differs from Plist(job)")
	}
	wantCalls := []string{
		"launchctl bootout gui/501/" + testLabel,
		"launchctl bootstrap gui/501 " + path,
	}
	if !reflect.DeepEqual(f.calls, wantCalls) {
		t.Errorf("launchctl calls = %q, want %q", f.calls, wantCalls)
	}
}

func TestLaunchdInstallReturnsBootstrapError(t *testing.T) {
	dir := t.TempDir()
	f := newFakeExec()
	path := filepath.Join(dir, testLabel+".plist")
	f.replies["launchctl bootstrap gui/501 "+path] = reply{out: "Bootstrap failed: 5", err: errExit}
	l := Launchd{Dir: dir, UID: testUID, Exec: f.run}

	err := l.Install(testJob())
	if err == nil {
		t.Fatal("Install returned nil when bootstrap failed")
	}
	if !strings.Contains(err.Error(), "Bootstrap failed: 5") {
		t.Errorf("error %q does not carry launchctl output", err)
	}
}

func TestLaunchdUninstall(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, testLabel+".plist")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("seed plist: %v", err)
	}
	f := newFakeExec()
	f.replies["launchctl bootout gui/501/"+testLabel] = reply{err: errExit}
	l := Launchd{Dir: dir, UID: testUID, Exec: f.run}

	if err := l.Uninstall(testLabel); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("plist still present after Uninstall: %v", err)
	}
	if want := []string{"launchctl bootout gui/501/" + testLabel}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("launchctl calls = %q, want %q", f.calls, want)
	}
}

func TestLaunchdUninstallMissingPlistIsNil(t *testing.T) {
	l := Launchd{Dir: t.TempDir(), UID: testUID, Exec: newFakeExec().run}
	if err := l.Uninstall(testLabel); err != nil {
		t.Errorf("Uninstall of missing plist: %v", err)
	}
}

func TestLaunchdUninstallRejectsBadLabel(t *testing.T) {
	l := Launchd{Dir: t.TempDir(), UID: testUID, Exec: newFakeExec().run}
	if err := l.Uninstall("../escape"); err == nil {
		t.Error("Uninstall accepted a label that is not a safe file name")
	}
}

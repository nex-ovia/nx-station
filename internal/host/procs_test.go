package host

import (
	"reflect"
	"syscall"
	"testing"
)

func TestServerPIDs(t *testing.T) {
	f := newFakeExec()
	f.script("pgrep -f "+ServerPattern("srv"), "123\n456", nil)
	got, err := Pgrep{Exec: f.run}.ServerPIDs("srv")
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{123, 456}; !reflect.DeepEqual(got, want) {
		t.Errorf("ServerPIDs = %v, want %v", got, want)
	}
}

func TestServerPIDsNoMatchIsNil(t *testing.T) {
	f := newFakeExec()
	f.script("pgrep -f "+ServerPattern("srv"), "", errExit)
	got, err := Pgrep{Exec: f.run}.ServerPIDs("srv")
	if err != nil || got != nil {
		t.Fatalf("ServerPIDs = %v, %v; want nil, nil", got, err)
	}
}

func TestServerPIDsNonNumericIsError(t *testing.T) {
	f := newFakeExec()
	f.script("pgrep -f "+ServerPattern("srv"), "12x\n34", nil)
	if _, err := (Pgrep{Exec: f.run}).ServerPIDs("srv"); err == nil {
		t.Fatal("ServerPIDs returned no error for non-numeric output")
	}
}

func TestCountPrefix(t *testing.T) {
	f := newFakeExec()
	f.script("pgrep -f "+PrefixPattern("nx"), "1\n2\n3", nil)
	n, err := Pgrep{Exec: f.run}.CountPrefix("nx")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("CountPrefix = %d, want 3", n)
	}
}

func TestInterruptSendsSIGINT(t *testing.T) {
	var gotPID int
	var gotSig syscall.Signal
	p := Pgrep{Kill: func(pid int, sig syscall.Signal) error {
		gotPID, gotSig = pid, sig
		return nil
	}}
	if err := p.Interrupt(42); err != nil {
		t.Fatal(err)
	}
	if gotPID != 42 || gotSig != syscall.SIGINT {
		t.Errorf("Kill got pid %d sig %v, want 42 SIGINT", gotPID, gotSig)
	}
}

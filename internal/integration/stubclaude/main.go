// Command stubclaude stands in for the real claude binary in integration tests.
// It accepts exactly `remote-control --name N --spawn S --capacity C` and
// chooses its screen from N: a trust prompt when N contains "trust", an error
// exit when N contains "exit", and a connected screen otherwise. It blocks
// until SIGINT or SIGTERM, then exits 0.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// connectDelay is how long the connected screen waits between its ready line and its Connected line.
const connectDelay = 300 * time.Millisecond

func main() {
	name, ok := parseArgs(os.Args[1:])
	if !ok {
		fmt.Fprintln(os.Stderr, "stubclaude: unsupported arguments")
		os.Exit(2)
	}
	switch {
	case strings.Contains(name, "trust"):
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, "stubclaude:", err)
			os.Exit(1)
		}
		fmt.Printf("Trust %s? [y/N]\n", cwd)
	case strings.Contains(name, "exit"):
		fmt.Println("error: boom")
		os.Exit(1)
	default:
		fmt.Println("· Ready ·")
		time.Sleep(connectDelay)
		fmt.Println("Connected")
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
}

// parseArgs accepts `remote-control --name N --spawn S --capacity C`, parsed with
// the flag package as claude would, and returns N.
func parseArgs(args []string) (string, bool) {
	if len(args) == 0 || args[0] != "remote-control" {
		return "", false
	}
	fs := flag.NewFlagSet("remote-control", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("name", "", "server name")
	spawn := fs.String("spawn", "", "spawn mode")
	capacity := fs.Int("capacity", 0, "concurrent sessions")
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || *name == "" || *spawn == "" || *capacity < 1 {
		return "", false
	}
	return *name, true
}

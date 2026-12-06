// Command stubclaude stands in for the real claude binary in integration tests.
// It accepts exactly `remote-control --name N --spawn S --capacity C` and
// chooses its screen from N: a trust prompt when N contains "trust", an error
// exit when N contains "exit", and a connected screen otherwise. It blocks
// until SIGINT or SIGTERM, then exits 0.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// connectDelay is how long the connected screen waits between its ready line and its Connected line.
const connectDelay = 300 * time.Millisecond

// argCount is the number of arguments after the program name.
const argCount = 7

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

// parseArgs checks that args has the shape `remote-control --name N --spawn S --capacity C`
// and returns N.
func parseArgs(args []string) (string, bool) {
	if len(args) != argCount ||
		args[0] != "remote-control" ||
		args[1] != "--name" ||
		args[3] != "--spawn" ||
		args[5] != "--capacity" {
		return "", false
	}
	return args[2], true
}

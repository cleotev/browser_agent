//go:build lbatest

// Command cc6verdict prints the CC6 verdict of one evidence folder, the folder cc6 that
// test/acceptance/m2/cc6.sh writes under LBA_GATE_OUT. Only a build with the tag
// lbatest has it. The gate script takes it from M1_BIN and builds nothing:
//
//	go build -tags lbatest -o "$M1_BIN/cc6verdict" ./test/acceptance/m2/cmd/cc6verdict
//
// Usage: cc6verdict <evidence folder>
//
// It prints one line, CC6 PASS or CC6 FAIL <reasons>. Exit codes: 0 on CC6 PASS, 1 on
// CC6 FAIL, 2 on bad usage.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/test/acceptance/m2"
)

const usage = "usage: cc6verdict <evidence folder>"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	line := m2.CC6VerdictDir(args[0])
	fmt.Fprintln(stdout, line)
	if line == m2.CC6Pass {
		return 0
	}
	return 1
}

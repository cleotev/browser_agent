// Command lba is the Local Browser Agent program. It has the modes host, mcp,
// register, and unregister.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/cleotev/browser_agent/internal/host"
	"github.com/cleotev/browser_agent/internal/paths"

	// Keeps the SDK linked until #11 imports it, so otool and go list see the real link set.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = "usage: lba <host|mcp|register|unregister>\n"

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run returns the exit code for args: 2 on a usage error, 1 for a mode that is
// not implemented, and the code of runHost for the host mode.
func run(args []string, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "host":
			return runHost(stderr)
		case "mcp", "register", "unregister":
			fmt.Fprintf(stderr, "lba %s: not implemented\n", args[0])
			return 1
		}
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// runHost runs the native host until it ends. It returns 0 at a clean EOF on
// stdin, and 1 with one line on stderr for any other end.
func runHost(stderr io.Writer) int {
	dir, err := paths.SocketDir()
	if err == nil {
		err = host.Run(dir, os.Stdin, os.Stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "lba %v\n", err)
		return 1
	}
	return 0
}

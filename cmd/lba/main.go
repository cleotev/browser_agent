// Command lba is the Local Browser Agent program. It has the modes host, mcp,
// register, and unregister.
package main

import (
	"fmt"
	"io"
	"os"

	// Keeps the SDK linked until #11 imports it, so otool and go list see the real link set.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = "usage: lba <host|mcp|register|unregister>\n"

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run returns the exit code for args: 2 on a usage error, 1 for a mode that is
// not implemented.
func run(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "host", "mcp", "register", "unregister":
		fmt.Fprintf(stderr, "lba %s: not implemented\n", args[0])
		return 1
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}

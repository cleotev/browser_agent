// Command lba is the Local Browser Agent program. It has the modes host, mcp,
// register, and unregister.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/daemon"
	"github.com/cleotev/browser_agent/internal/host"
	"github.com/cleotev/browser_agent/internal/paths"

	// Not needed for the link: internal/daemon imports the SDK. #11 removes this.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = "usage: lba <host|mcp|register|unregister>\n"

// lastLogWait limits the last stderr line of a mode. Chrome gives the host 2
// seconds to exit, as Hermes gives the daemon, and a full stderr pipe must not use
// them up.
const lastLogWait = time.Second

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run returns the exit code for args: 2 on a usage error, 1 for a mode that is
// not implemented, and the code of runHost or runMCP for those modes.
func run(args []string, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "host":
			return runHost(stderr)
		case "mcp":
			return runMCP(args[1:], stderr)
		case "register", "unregister":
			fmt.Fprintf(stderr, "lba %s: not implemented\n", args[0])
			return 1
		}
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// runHost runs the native host until it ends. It returns 0 at a clean EOF on
// stdin, and 1 with one line on stderr for any other end. It does not wait more
// than lastLogWait for that line.
func runHost(stderr io.Writer) int {
	dir, err := paths.SocketDir()
	if err == nil {
		err = host.Run(dir, os.Stdin, os.Stdout)
	}
	if err == nil {
		return 0
	}
	logLast(stderr, "lba %v\n", err)
	return 1
}

// runMCP runs the daemon until stdin closes or a signal ends it. It returns 0 for
// those ends and for --help, 2 for a bad flag, and 1 with one line on stderr for
// any other end. It does not wait more than lastLogWait for that line.
func runMCP(args []string, stderr io.Writer) int {
	settings, err := config.Load(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}
	cfg := daemon.Config{
		Settings: settings,
		Identity: daemon.NewIdentity(settings.ClientName, stderr),
		Stderr:   stderr,
	}
	if err := daemon.Run(context.Background(), cfg, waitStdin); err != nil {
		logLast(stderr, "lba mcp: %v\n", err)
		return 1
	}
	return 0
}

// waitStdin stands in for the MCP server until #11 replaces it. It returns nil at
// EOF on stdin, or ctx.Err(). A read that is still blocked at exit ends with the
// process.
func waitStdin(ctx context.Context, _ *daemon.Daemon) error {
	eof := make(chan struct{})
	go func() {
		defer close(eof)
		io.Copy(io.Discard, os.Stdin)
	}()
	select {
	case <-eof:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// logLast writes one line to stderr and waits at most lastLogWait for the write.
func logLast(stderr io.Writer, format string, args ...any) {
	logged := make(chan struct{})
	go func() {
		defer close(logged)
		fmt.Fprintf(stderr, format, args...)
	}()
	select {
	case <-logged:
	case <-time.After(lastLogWait):
	}
}

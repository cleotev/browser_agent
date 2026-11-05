// Command lba is the Local Browser Agent program. It has the modes host, mcp,
// register, and unregister. Chrome starts the host with no mode word: the first
// argument is the origin of the extension, and that also selects host mode.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/daemon"
	"github.com/cleotev/browser_agent/internal/host"
	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/paths"
)

const usage = "usage: lba <host|mcp|register|unregister>\n"

// lastLogWait limits the last stderr line of a mode. Chrome gives the host 2
// seconds to exit, as Hermes gives the daemon, and a full stderr pipe must not use
// them up.
const lastLogWait = time.Second

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run returns the exit code for args: 2 on a usage error, and the code of the
// mode for any other args. A first argument with the origin prefix selects host
// mode, and host mode ignores the arguments after it. The register and unregister
// modes take no other argument.
func run(args []string, stderr io.Writer) int {
	if len(args) > 0 {
		mode := args[0]
		if strings.HasPrefix(mode, install.OriginPrefix) {
			mode = "host"
		}
		switch mode {
		case "host":
			return runHost(stderr)
		case "mcp":
			return runMCP(args[1:], stderr)
		case "register":
			if len(args) == 1 {
				return runRegister(stderr)
			}
		case "unregister":
			if len(args) == 1 {
				return runUnregister(stderr)
			}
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

// runRegister writes the registration file, with this program as the path that
// Chrome runs. The path keeps any symbolic link and any "..". It returns 0, or 1
// with one line on stderr.
func runRegister(stderr io.Writer) int {
	dir, err := paths.RegistrationDir()
	var exe string
	if err == nil {
		exe, err = os.Executable()
	}
	if err == nil {
		err = install.Register(dir, exe)
	}
	if err != nil {
		fmt.Fprintf(stderr, "lba register: %v\n", err)
		return 1
	}
	fmt.Printf("registered %s in %s\n", exe, install.File(dir))
	return 0
}

// runUnregister removes the registration file. A missing file is not an error. It
// returns 0, or 1 with one line on stderr.
func runUnregister(stderr io.Writer) int {
	dir, err := paths.RegistrationDir()
	var removed bool
	if err == nil {
		removed, err = install.Unregister(dir)
	}
	if err != nil {
		fmt.Fprintf(stderr, "lba unregister: %v\n", err)
		return 1
	}
	if removed {
		fmt.Printf("removed %s\n", install.File(dir))
	} else {
		fmt.Printf("not registered: %s\n", install.File(dir))
	}
	return 0
}

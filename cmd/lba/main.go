// Command lba is the Local Browser Agent program. It has the modes host, mcp,
// register, and unregister. Chrome starts the host with no mode word: the first
// argument is the origin of the extension, and that also selects host mode.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/host"
	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/paths"

	// Keeps the SDK linked until #11 imports it, so otool and go list see the real link set.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = "usage: lba <host|mcp|register|unregister>\n"

// hostLogWait limits the last stderr line of the host. Chrome gives the host 2
// seconds to exit, and a full stderr pipe must not use them up.
const hostLogWait = time.Second

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run returns the exit code for args: 2 on a usage error, 1 for a mode that is
// not implemented, and the code of the mode for any other mode. A first argument
// with the origin prefix selects host mode, and host mode ignores the arguments
// after it. The register and unregister modes take no other argument. stdout is
// for those two modes only, because in host mode it carries the frames.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		mode := args[0]
		if strings.HasPrefix(mode, install.OriginPrefix) {
			mode = "host"
		}
		switch mode {
		case "host":
			return runHost(stderr)
		case "mcp":
			fmt.Fprintf(stderr, "lba %s: not implemented\n", mode)
			return 1
		case "register":
			if len(args) == 1 {
				return runRegister(stdout, stderr)
			}
		case "unregister":
			if len(args) == 1 {
				return runUnregister(stdout, stderr)
			}
		}
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// runHost runs the native host until it ends. It returns 0 at a clean EOF on
// stdin, and 1 with one line on stderr for any other end. It does not wait more
// than hostLogWait for that line.
func runHost(stderr io.Writer) int {
	dir, err := paths.SocketDir()
	if err == nil {
		err = host.Run(dir, os.Stdin, os.Stdout)
	}
	if err == nil {
		return 0
	}
	logged := make(chan struct{})
	go func() {
		defer close(logged)
		fmt.Fprintf(stderr, "lba %v\n", err)
	}()
	select {
	case <-logged:
	case <-time.After(hostLogWait):
	}
	return 1
}

// runRegister writes the registration file, with this program as the path that
// Chrome runs. The path keeps any symbolic link. It returns 0, or 1 with one line
// on stderr.
func runRegister(stdout, stderr io.Writer) int {
	dir, err := paths.RegistrationDir()
	var exe string
	if err == nil {
		exe, err = os.Executable()
	}
	if err == nil {
		exe = filepath.Clean(exe)
		err = install.Register(dir, exe)
	}
	if err != nil {
		fmt.Fprintf(stderr, "lba register: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "registered %s in %s\n", exe, install.File(dir))
	return 0
}

// runUnregister removes the registration file. A missing file is not an error. It
// returns 0, or 1 with one line on stderr.
func runUnregister(stdout, stderr io.Writer) int {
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
		fmt.Fprintf(stdout, "removed %s\n", install.File(dir))
	} else {
		fmt.Fprintf(stdout, "not registered: %s\n", install.File(dir))
	}
	return 0
}

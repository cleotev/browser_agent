// Command lba is the Local Browser Agent program. It has the modes mcp, register,
// unregister, version, uninstall, doctor, and host. Chrome starts the host with no
// mode word: the first argument is the origin of the extension that asked for the
// host. Only the origin of the LBA extension selects host mode, and each other origin
// is refused (spec 17.6, S7).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/daemon"
	"github.com/cleotev/browser_agent/internal/doctor"
	"github.com/cleotev/browser_agent/internal/host"
	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/uninstall"
	"github.com/cleotev/browser_agent/internal/version"
)

// usage is the help text: one line for each mode (spec 17.6, S7).
const usage = "usage: lba <mode>\n" +
	"  mcp         run the MCP server (an MCP client starts it)\n" +
	"  register    write the native messaging file of Google Chrome\n" +
	"  unregister  remove the native messaging file\n" +
	"  version     print the version of this program\n" +
	"  uninstall   remove LBA from this user account\n" +
	"  doctor      check the install and print the fix for each fault\n" +
	"  host        run the native host (Chrome starts it)\n"

// lastLogWait limits the last stderr line of a mode. Chrome gives the host 2
// seconds to exit, as Hermes gives the daemon, and a full stderr pipe must not use
// them up.
const lastLogWait = time.Second

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run returns the exit code for args: 2 on a usage error, and the code of the
// mode for any other args. A first argument with the origin prefix selects host mode
// only when it is the origin of the LBA extension. Each other origin gets one line on
// stderr and the code 1, before the host makes a folder or opens a socket. Host mode
// ignores the arguments after the first. The register, unregister, and version modes
// take no other argument. The doctor and uninstall modes read their own flags, and
// each prints its own line for a usage error.
func run(args []string, stderr io.Writer) int {
	if len(args) > 0 {
		mode := args[0]
		if strings.HasPrefix(mode, install.OriginPrefix) {
			if !install.AllowedOrigin(mode) {
				// The argument comes from a program that is not known, so the line
				// does not repeat it.
				logLast(stderr, "lba host: this origin is not the LBA extension\n")
				return 1
			}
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
		case "version":
			if len(args) == 1 {
				return runVersion(os.Stdout)
			}
		case "uninstall":
			return uninstall.Main(args[1:], os.Stdin, os.Stdout, stderr)
		case "doctor":
			return doctor.Main(args[1:], os.Stdin, os.Stdout, stderr)
		}
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// runVersion prints the four lines of spec 17.6, S8: the release version, the commit of
// the build or "none", the protocol version, and the Go toolchain. It reads and writes
// no file, and it returns 0.
func runVersion(stdout io.Writer) int {
	commit := version.Commit
	if commit == "" {
		commit = "none"
	}
	fmt.Fprintf(stdout, "lba %s\ncommit %s\nprotocol %d\ngo %s\n",
		version.Release, commit, proto.ProtocolVersion, strings.TrimPrefix(runtime.Version(), "go"))
	return 0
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
	if err := daemon.Run(context.Background(), cfg, daemon.ServeStdio); err != nil {
		logLast(stderr, "lba mcp: %v\n", err)
		return 1
	}
	return 0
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

// registerNoChrome is the warning of spec 17.6, S7. lba register writes the file also
// then, because Chrome reads it at its next start.
const registerNoChrome = "lba register: warning: Google Chrome is not in /Applications. Install Google Chrome, then start it.\n"

// runRegister writes the registration file, with this program as the path that
// Chrome runs. The path keeps any symbolic link and any "..". It returns 0, with the
// warning of S7 on stderr when Google Chrome is absent, or 1 with one line on stderr.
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
	// The application folder of S7. The fake Chrome of a test root has none, so it
	// reads the fake program. Another read error (no access) gives no warning.
	app := paths.ChromeAppPath()
	if app == "" {
		app = paths.ChromePath()
	}
	if _, err := os.Stat(app); errors.Is(err, os.ErrNotExist) {
		fmt.Fprint(stderr, registerNoChrome)
	}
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

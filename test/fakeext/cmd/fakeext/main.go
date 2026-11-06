// Command fakeext is the scripted fake extension as a program, for tests that
// need a real process. With no host it serves native frames on its own stdin and
// stdout. With a host it starts that host, as Chrome does.
//
//	fakeext [--script f] [--results dir] [--record f] [-- <host path> [args...]]
//
// It exits 0 at a clean link end, 1 on a frame or host error, and 2 on a usage,
// script, record file, or fixture error. SIGTERM ends the link.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/cleotev/browser_agent/test/fakeext"
)

const usage = "usage: fakeext [--script f] [--results dir] [--record f] [-- <host path> [args...]]\n"

func main() {
	// A closed stdout is the end of a link, not a reason to die on the signal.
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run returns the exit code. In stdio mode it closes stdin and stdout at the end
// of the link.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fakeext", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	scriptPath := fs.String("script", "", "script file")
	results := fs.String("results", "", "results fixture directory")
	recordPath := fs.String("record", "", "append one JSON line for each frame to this file")
	flags, host := args, []string(nil)
	dash := slices.Index(args, "--")
	hasDash := dash >= 0
	if hasDash {
		flags, host = args[:dash], args[dash+1:]
	}
	if err := fs.Parse(flags); err != nil {
		return 2
	}
	// A host comes after --, and -- comes before a host. An unset host path must
	// not fall through to stdio mode.
	if fs.NArg() > 0 || hasDash != (len(host) > 0) {
		fmt.Fprint(stderr, usage)
		return 2
	}

	cfg := fakeext.Config{ResultsDir: *results, Stderr: stderr}
	if *scriptPath != "" {
		script, err := fakeext.LoadScript(*scriptPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		cfg.Script = script
	}
	if *recordPath != "" {
		f, err := os.OpenFile(*recordPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		defer f.Close()
		cfg.Record = f
	}
	ext, err := fakeext.New(cfg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	if len(host) > 0 {
		err = ext.ServeHost(ctx, host[0], host[1:]...)
	} else {
		err = ext.Serve(ctx, stdin, stdout)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

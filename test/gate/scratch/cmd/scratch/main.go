//go:build lbatest

// Command scratch runs a scratch Chrome for the gate runs of spec 17.1. Only a
// build with the tag lbatest has it.
//
// Usage: scratch <verb> [flags]
//
// Exit codes: 0 ok, 1 failure, 2 bad usage. test/gate/README.md
// has the verbs. A script passes --owner $$ to start and adopt: the default owner
// is the parent, and in $(scratch start) that is a subshell that ends at once.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/cleotev/browser_agent/test/gate/scratch"
)

const usage = "usage: scratch prepare|setup|start|stop|debug|second|pid|adopt|watch|preflight|barstudy [flags]"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	verbs := map[string]func([]string, io.Writer, io.Writer) error{
		"prepare": prepare, "setup": setup, "start": start, "stop": stop, "debug": debug,
		"second": second, "pid": pid, "adopt": adopt, "watch": watch, "preflight": preflight,
		"barstudy": barstudy,
	}
	verb, ok := verbs[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "scratch: unknown verb %q\n%s\n", args[0], usage)
		return 2
	}
	err := verb(args[1:], stdout, stderr)
	var bad usageError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 2
	case errors.As(err, &bad):
		fmt.Fprintf(stderr, "scratch: %v\n", err)
		return 2
	default:
		fmt.Fprintln(stderr, err)
		return 1
	}
}

// usageError is a bad flag or argument.
type usageError struct{ text string }

func (e usageError) Error() string { return e.text }

// flags is the shared flag set of a verb.
type flags struct {
	*flag.FlagSet
	owner    int
	profile  string
	lockWait time.Duration
	stopWait time.Duration
}

func newFlags(verb string, stderr io.Writer) *flags {
	f := &flags{FlagSet: flag.NewFlagSet(verb, flag.ContinueOnError)}
	f.SetOutput(stderr)
	return f
}

func (f *flags) addOwner() { f.IntVar(&f.owner, "owner", 0, "pid whose death stops this Chrome") }

func (f *flags) addRun() {
	f.addOwner()
	f.StringVar(&f.profile, "profile", "", "Chrome profile directory")
	f.addWaits()
}

func (f *flags) addWaits() {
	f.DurationVar(&f.lockWait, "lock-wait", scratch.DefaultLockWait, "time limit for the Chrome lock")
	f.DurationVar(&f.stopWait, "stop-wait", scratch.DefaultStopWait, "wait between SIGTERM and SIGKILL")
}

// parse handles the flags and the checks of every verb. A verb with no positional
// arguments passes false.
func (f *flags) parse(args []string, positional bool) error {
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usageError{err.Error()}
	}
	switch {
	case !positional && f.NArg() > 0:
		return usageError{"stray argument " + f.Arg(0)}
	case f.owner < 0 || f.owner > math.MaxInt32:
		return usageError{"--owner must be a pid"}
	case f.lockWait < 0 || f.stopWait < 0:
		return usageError{"waits must not be negative"}
	}
	return nil
}

// harness returns a harness on the scratch environment, which the verb refuses to
// run without.
func (f *flags) harness(stderr io.Writer) (*scratch.Harness, error) {
	l, err := scratch.LayoutFromEnv()
	if err != nil {
		return nil, err
	}
	return f.harnessOn(l, stderr), nil
}

func (f *flags) harnessOn(l scratch.Layout, stderr io.Writer) *scratch.Harness {
	h := scratch.New(l, scratch.ChromePath(), stderr)
	if f.lockWait > 0 {
		h.LockWait = f.lockWait
	}
	if f.stopWait > 0 {
		h.StopWait = f.stopWait
	}
	return h
}

// ownerOr returns the owner flag, or the default.
func (f *flags) ownerOr(fallback int) int {
	if f.owner != 0 {
		return f.owner
	}
	return fallback
}

// profileOr returns the profile flag, or the default.
func (f *flags) profileOr(fallback string) string {
	if f.profile != "" {
		return f.profile
	}
	return fallback
}

func prepare(args []string, stdout, stderr io.Writer) error {
	f := newFlags("prepare", stderr)
	var o scratch.PrepareOptions
	f.StringVar(&o.Home, "home", "", "scratch home")
	f.StringVar(&o.Root, "root", "", "scratch root")
	f.StringVar(&o.Out, "out", "", "output folder, default "+scratch.EnvOut)
	if err := f.parse(args, false); err != nil {
		return err
	}
	o = o.Resolve()
	l := scratch.Layout{Home: o.Home, Root: o.Root}
	if err := f.harnessOn(l, stderr).Prepare(o.Out); err != nil {
		return err
	}
	_, err := io.WriteString(stdout, scratch.ExportLines(l, o.Out))
	return err
}

// The setup and debug verbs stay in the foreground, so their default owner is the
// verb itself: if it dies, its Chrome has no one to talk to.
func setup(args []string, stdout, stderr io.Writer) error {
	f := newFlags("setup", stderr)
	f.addRun()
	var ext string
	var noSeed bool
	f.StringVar(&ext, "ext", "", "unpacked extension folder")
	f.BoolVar(&noSeed, "no-seed", false, "keep the count of the session restore bar, so that bar can show")
	if err := f.parse(args, false); err != nil {
		return err
	}
	if ext == "" {
		return usageError{"--ext is required"}
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	id, err := h.Setup(scratch.SetupOptions{Ext: ext, Profile: f.profile, Owner: f.ownerOr(os.Getpid()), NoSeed: noSeed})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, id)
	return err
}

func start(args []string, stdout, stderr io.Writer) error {
	f := newFlags("start", stderr)
	f.addRun()
	if err := f.parse(args, false); err != nil {
		return err
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	pid, err := h.Start(f.profileOr(scratch.DefaultProfile), f.ownerOr(os.Getppid()))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, pid)
	return err
}

func stop(args []string, _, stderr io.Writer) error {
	f := newFlags("stop", stderr)
	f.addWaits()
	var pass bool
	f.BoolVar(&pass, "pass", false, "compare the real pids and remove the home")
	if err := f.parse(args, false); err != nil {
		return err
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	return h.Stop(pass)
}

func debug(args []string, stdout, stderr io.Writer) error {
	f := newFlags("debug", stderr)
	f.addRun()
	var o scratch.DebugOptions
	f.StringVar(&o.ExtID, "ext-id", "", "extension ID, default from gate/ext.json")
	f.DurationVar(&o.Timeout, "timeout", scratch.DefaultDebugTimeout, "time limit of the evaluate of one file")
	if err := f.parse(args, true); err != nil {
		return err
	}
	if f.NArg() == 0 {
		return usageError{"debug needs at least one snippet file"}
	}
	if o.Timeout <= 0 {
		return usageError{"--timeout must be positive"}
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	o.Profile, o.Owner, o.Files = f.profile, f.ownerOr(os.Getpid()), f.Args()
	return h.Debug(o, stdout)
}

// second prints one JSON line. Any exit of the second Chrome is a result, so only a
// refusal or a failed spawn gives a failure.
func second(args []string, stdout, stderr io.Writer) error {
	f := newFlags("second", stderr)
	f.addWaits()
	f.StringVar(&f.profile, "profile", "", "Chrome profile directory")
	var limit time.Duration
	f.DurationVar(&limit, "timeout", scratch.DefaultSecondTimeout, "time limit of the process")
	if err := f.parse(args, false); err != nil {
		return err
	}
	if limit <= 0 {
		return usageError{"--timeout must be positive"}
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	r, err := h.Second(f.profileOr(scratch.DefaultProfile), limit)
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(r)
}

func pid(args []string, stdout, stderr io.Writer) error {
	f := newFlags("pid", stderr)
	if err := f.parse(args, false); err != nil {
		return err
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	n, err := h.LockPID()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, n)
	return err
}

func adopt(args []string, stdout, stderr io.Writer) error {
	f := newFlags("adopt", stderr)
	f.addOwner()
	f.addWaits()
	if err := f.parse(args, false); err != nil {
		return err
	}
	h, err := f.harness(stderr)
	if err != nil {
		return err
	}
	n, err := h.Adopt(f.ownerOr(os.Getppid()))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, n)
	return err
}

// watch is internal: chrome.go starts it. It gets its folder from --home, because
// it reads only the records and the lock.
func watch(args []string, _, stderr io.Writer) error {
	f := newFlags("watch", stderr)
	f.addOwner()
	f.addWaits()
	var home string
	f.StringVar(&home, "home", "", "scratch home")
	if err := f.parse(args, false); err != nil {
		return err
	}
	if home == "" || f.owner == 0 {
		return usageError{"--home and --owner are required"}
	}
	if err := scratch.CheckHome(home); err != nil {
		return err
	}
	return f.harnessOn(scratch.Layout{Home: home}, stderr).Watch(f.owner)
}

// barstudy runs the bar study of #72 in its own folders, as preflight runs its
// self-test. It needs uidrive with its grants before any Chrome starts.
func barstudy(args []string, stdout, stderr io.Writer) error {
	f := newFlags("barstudy", stderr)
	f.addWaits()
	o := scratch.DefaultBarStudy
	f.DurationVar(&o.Hold, "hold", o.Hold, "how long the first start runs before the press of close")
	f.DurationVar(&o.Every, "every", o.Every, "time between two reads of the window")
	f.IntVar(&o.Restarts, "restarts", 0, "starts after the first one, each only read")
	f.DurationVar(&o.RestartHold, "restart-hold", o.RestartHold, "how long each later start is read")
	if err := f.parse(args, false); err != nil {
		return err
	}
	if o.Every <= 0 || o.Hold < 0 || o.RestartHold < 0 || o.Restarts < 0 || o.Restarts > 3 {
		return usageError{"--every must be positive, the holds not negative, and --restarts 0 to 3"}
	}
	l, out := scratch.BarStudyLayout()
	h := f.harnessOn(l, stderr)
	bin, err := scratch.FindUIDrive()
	if err != nil {
		return err
	}
	d := scratch.UIDrive{Bin: bin}
	g, err := d.Check()
	if err != nil {
		return err
	}
	if err := g.ReadyToPress(); err != nil {
		return err
	}
	h.Driver = d
	ext, err := scratch.BarStudyDir()
	if err != nil {
		return err
	}
	return h.BarStudy(ext, out, o, stdout)
}

func preflight(args []string, stdout, stderr io.Writer) error {
	f := newFlags("preflight", stderr)
	f.addWaits()
	if err := f.parse(args, false); err != nil {
		return err
	}
	l, out := scratch.SelfTestLayout()
	h := f.harnessOn(l, stderr)
	o := scratch.PreflightOptions{
		Chrome:     h.Chrome,
		DryRun:     os.Getenv(scratch.EnvDryRun) == "1",
		Out:        stdout,
		PrefsFiles: scratch.PrefsFiles(),
	}
	if bin, err := scratch.FindUIDrive(); err != nil {
		o.Grants = func() (scratch.Grants, error) { return scratch.Grants{}, err }
	} else {
		d := scratch.UIDrive{Bin: bin}
		o.Grants, h.Driver = d.Check, d
	}
	o.SelfTest = func() error {
		dir, err := scratch.StubextDir()
		if err != nil {
			return err
		}
		return h.SelfTest(dir, out, stdout)
	}
	return scratch.Preflight(o)
}

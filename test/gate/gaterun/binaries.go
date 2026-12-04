//go:build lbatest

package main

import (
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
)

// binNeed lists the programs of --bin that a run starts.
type binNeed struct{ lba, scratch, uidrive, server bool }

// needsOf returns the programs that a run of these rows starts. A row with a Chrome
// needs all four. With no Chrome, the run needs only lba, and only when a row has a
// call.
func needsOf(rows []*Row) binNeed {
	if anyChrome(rows) {
		return binNeed{lba: true, scratch: true, uidrive: true, server: true}
	}
	return binNeed{lba: anyCall(rows)}
}

// anyChrome reports whether one of the rows starts a Chrome.
func anyChrome(rows []*Row) bool {
	return slices.ContainsFunc(rows, func(r *Row) bool { return !r.Chrome.Off })
}

// anyCall reports whether one of the rows has a call step, or a cleanup step of kind
// call, so the run starts lba mcp.
func anyCall(rows []*Row) bool {
	isCall := func(s Step) bool { return s.Kind == kindCall }
	return slices.ContainsFunc(rows, func(r *Row) bool {
		return slices.ContainsFunc(r.Steps, isCall) || slices.ContainsFunc(r.Cleanup, isCall)
	})
}

// seedNeeds returns the programs that the verb seed starts: uidrive, lba when no
// --lba names another program, and scratch when no --pid is given. The verb starts
// no server, and the script built the program of --lba.
func seedNeeds(o seedOptions) binNeed {
	return binNeed{uidrive: true, lba: o.lba == "", scratch: o.pid == 0}
}

// errBinaries is the error of checkBinaries. The FAIL line is already printed.
var errBinaries = errors.New("gate binaries failed")

// uidriveSource is the source of uidrive, from the repository root.
var uidriveSource = filepath.Join("test", "gate", "uidrive", "main.swift")

// vcsOf returns the settings vcs.revision and vcs.modified of a build.
func vcsOf(settings []debug.BuildSetting) (revision, modified string) {
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	return revision, modified
}

// checkBinaries is the check gate binaries: each needed program of the folder bin
// comes from the build of this gaterun. For a Go program, the settings vcs.revision
// and vcs.modified equal those of gaterun. uidrive is not older than its source
// below root. The check prints its own lines on w: NOTE lines, and then one PASS
// line or one FAIL line. After a FAIL line it returns errBinaries.
//
// Limit: two builds from one changed tree both have vcs.modified=true, so a source
// change between them does not show.
func checkBinaries(bin, root string, need binNeed, w io.Writer) error {
	fail := func(format string, args ...any) error {
		fmt.Fprintf(w, "FAIL gate binaries: %s\n", fmt.Sprintf(format, args...))
		return errBinaries
	}
	var ownRev, ownMod string
	if info, ok := debug.ReadBuildInfo(); ok {
		ownRev, ownMod = vcsOf(info.Settings)
	}
	if ownRev == "" {
		fmt.Fprintln(w, "NOTE gate binaries: no build settings in gaterun")
	}

	present := func(name string) error {
		info, err := os.Stat(filepath.Join(bin, name))
		switch {
		case errors.Is(err, os.ErrNotExist) || err == nil && info.IsDir():
			return fail("%s is not in %s, run make gate-run-tools", name, bin)
		case err != nil:
			return fail("%s: %v", name, err)
		}
		return nil
	}
	goProgram := func(name string) error {
		if err := present(name); err != nil {
			return err
		}
		if ownRev == "" {
			return nil
		}
		info, err := buildinfo.ReadFile(filepath.Join(bin, name))
		if err != nil {
			fmt.Fprintf(w, "NOTE gate binaries: no build settings in %s\n", name)
			return nil
		}
		rev, mod := vcsOf(info.Settings)
		switch {
		case rev == "":
			fmt.Fprintf(w, "NOTE gate binaries: no build settings in %s\n", name)
		case rev != ownRev || mod != ownMod:
			return fail("%s is stale, run make gate-run-tools", name)
		}
		return nil
	}
	uidrive := func() error {
		if err := present("uidrive"); err != nil {
			return err
		}
		built, err := os.Stat(filepath.Join(bin, "uidrive"))
		if err != nil {
			return fail("uidrive: %v", err)
		}
		source, err := os.Stat(filepath.Join(root, uidriveSource))
		if err != nil {
			return fail("the source of uidrive: %v", err)
		}
		if built.ModTime().Before(source.ModTime()) {
			return fail("uidrive is stale, run make gate-run-tools")
		}
		return nil
	}

	for _, c := range []struct {
		need  bool
		check func() error
	}{
		{need.lba, func() error { return goProgram("lba") }},
		{need.scratch, func() error { return goProgram("scratch") }},
		{need.uidrive, uidrive},
		{need.server, func() error { return goProgram("server") }},
	} {
		if !c.need {
			continue
		}
		if err := c.check(); err != nil {
			return err
		}
	}
	fmt.Fprintln(w, "PASS gate binaries")
	return nil
}

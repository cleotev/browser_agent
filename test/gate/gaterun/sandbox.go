//go:build lbatest

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/test/gate/scratch"
)

// This file holds the row field sandbox (#493; plan AM14, AM16, and AM63): the daemon of
// each client of the row, and each native host of its home, run under
// /usr/bin/sandbox-exec with one profile file of test/gate/sandbox. The ready loop, the
// pairing, and the seed of the runner keep the plain lba, because browser_launch runs a
// Chrome process.

const (
	sandboxExec = "/usr/bin/sandbox-exec"
	// sandboxDir is the folder of the profile files, as a slash path from the repository
	// root.
	sandboxDir = "test/gate/sandbox"
	// sandboxNoNetwork is the profile that ends a process at a network operation. A
	// Chrome that a daemon under it starts would get the profile too, so a row with it has
	// no browser_launch call. Each other profile keeps the call (plan AM63, item 4).
	sandboxNoNetwork = "no-network"
	// sandboxHostFile is the wrapper of the host, in the root of the home: $root/sandbox-host.
	sandboxHostFile = "sandbox-host"
)

// sandboxNameForm is the form of a sandbox value: one file name with no extension.
var sandboxNameForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// sandboxProfile returns the profile file of a sandbox value below the repository root.
func sandboxProfile(root, name string) string {
	return filepath.Join(root, filepath.FromSlash(sandboxDir), name+".sb")
}

// sandboxArgv puts sandbox-exec with a profile file before a command. With no profile
// the command stays as it is. sandbox-exec replaces itself with the command, so the pid
// stays.
func sandboxArgv(profile string, argv ...string) []string {
	if profile == "" {
		return argv
	}
	return append([]string{sandboxExec, "-f", profile}, argv...)
}

// sandboxHost makes Chrome start each host of a home under a profile. It writes a
// wrapper in the root of the home, and then the registration file again, with the
// wrapper as its path in the place of the lba that lba register wrote. Chrome gives the
// wrapper the origin as its one argument, and the wrapper gives it to lba. setupHome
// calls it before the first Chrome start of the home, so the host of the pairing and of
// the seed is under the profile too, as in row K6 of the M5 investigation.
func (e *engine) sandboxHost(h *home, name string) error {
	argv := sandboxArgv(sandboxProfile(e.repo, name), e.launch.lba)
	for i, item := range argv {
		argv[i] = scratch.ShellQuote(item)
	}
	wrapper := filepath.Join(h.root, sandboxHostFile)
	text := "#!/bin/sh\nexec " + strings.Join(argv, " ") + " \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(text), 0o755); err != nil {
		return err
	}
	if err := os.Chmod(wrapper, 0o755); err != nil { // WriteFile takes the umask off the mode.
		return err
	}
	e.logf("sandbox %s: the host wrapper %s", name, wrapper)
	return install.Register(filepath.Dir(h.registration()), wrapper)
}

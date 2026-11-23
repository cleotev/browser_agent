//go:build lbatest

package main

import (
	"fmt"
	"io"
)

// This file holds the two entry points of the live side until the live engine is
// there. The files engine.go and seed.go take its place.

// runLive runs the rows of one gate step on a scratch Chrome. run calls it after the
// table passed the validator and after the check gate binaries.
func runLive(o runOptions, t *Table, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "gaterun: the live run is not built yet")
	return 1
}

// runSeed is the live part of the verb seed. run calls it after the check gate
// binaries, and only with no --dry-run.
func runSeed(o seedOptions, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "gaterun: the seed is not built yet")
	return 1
}

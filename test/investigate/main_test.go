package main

import (
	"bytes"
	"strings"
	"testing"
)

// runMain runs the program in this process. Its children are built binaries or
// scripts, and only toolsize starts any.
func runMain(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestMainUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"nope"},
		{"toolsize"},
		{"toolsize", "--lba", "x"},
		{"toolsize", "--probe", "x"},
		{"toolsize", "--lba", "", "--probe", "x"},
		{"toolsize", "--lba", "x", "--probe", "y", "stray"},
		{"toolsize", "--nope"},
		{"enable"},
		{"enable", "a", "stray"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, stdout, stderr := runMain(args...)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if stderr != usage {
				t.Errorf("stderr = %q, want the usage", stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
		})
	}
}

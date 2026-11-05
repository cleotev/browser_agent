package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunNoArgs(t *testing.T) {
	var stderr bytes.Buffer
	if got := run(nil, &stderr); got != 2 {
		t.Errorf("run(nil) = %d, want 2", got)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunUnknownMode(t *testing.T) {
	var stderr bytes.Buffer
	if got := run([]string{"nope"}, &stderr); got != 2 {
		t.Errorf("run(nope) = %d, want 2", got)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunStubs(t *testing.T) {
	for _, mode := range []string{"host", "mcp", "register", "unregister"} {
		t.Run(mode, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := run([]string{mode}, &stderr); got != 1 {
				t.Errorf("run(%s) = %d, want 1", mode, got)
			}
			want := "lba " + mode + ": not implemented\n"
			if stderr.String() != want {
				t.Errorf("stderr = %q, want %q", stderr.String(), want)
			}
		})
	}
}

//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// This file makes the copies of the extension that a run loads: the plain copy, and
// the tap copy with test/gate/tap/gate_tap.js. The extension folder of the repository
// never changes.

// copyExtension copies <root>/extension to dest, with no node_modules. It removes an
// old dest first, because the output folder outlives a run.
func copyExtension(root, dest string) error {
	src := filepath.Join(root, "extension")
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		switch {
		case d.IsDir() && rel == "node_modules":
			return filepath.SkipDir
		case d.IsDir():
			return os.MkdirAll(target, 0o700)
		case !d.Type().IsRegular():
			return nil // A link has no place in what Chrome loads.
		}
		return copyFile(path, target, 0o600)
	})
}

// copyFile copies one file. A missing source is an error.
func copyFile(from, to string, mode os.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

const (
	tapSource   = "test/gate/tap/gate_tap.js"
	tapLineHead = `const TAP = "`
	tapImport   = "import \"./gate_tap.js\";\n"
)

// installTap changes a copy of the extension, as tap_install of
// test/acceptance/m1_lifecycle.sh does: the tap goes first in the worker, with the
// port of the page server of this run in its TAP line, and the manifest names that
// server, so a request from the worker needs no prompt. The copy gets no other
// permission: the tap must report what the product can do.
func installTap(root, dest string, port int) error {
	source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tapSource)))
	if err != nil {
		return err
	}
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	lines := strings.Split(string(source), "\n")
	found := 0
	for i, line := range lines {
		if strings.HasPrefix(line, tapLineHead) {
			lines[i] = tapLineHead + base + `/gate-tap/";`
			found++
		}
	}
	if found != 1 {
		return fmt.Errorf("%s has %d lines that start with %s, want 1", tapSource, found, tapLineHead)
	}
	dist := filepath.Join(dest, "dist")
	if err := os.WriteFile(filepath.Join(dist, "gate_tap.js"), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}

	worker := filepath.Join(dist, "worker.js")
	code, err := os.ReadFile(worker)
	if err != nil {
		return err
	}
	if err := os.WriteFile(worker, append([]byte(tapImport), code...), 0o600); err != nil {
		return err
	}

	manifest := filepath.Join(dest, "manifest.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return errors.New("the manifest of the copy is no JSON object")
	}
	// The host goes after the list that the product has, so a list of a later issue
	// stays.
	hosts, _ := m["host_permissions"].([]any)
	m["host_permissions"] = append(hosts, base+"/*")
	data, err = proto.EncodeValue(m)
	if err != nil {
		return err
	}
	return os.WriteFile(manifest, data, 0o600)
}

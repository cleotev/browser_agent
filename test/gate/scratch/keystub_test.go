//go:build lbatest

package scratch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cleotev/browser_agent/internal/install"
)

// keystubManifest is the part of a manifest that UC40 needs (#146).
type keystubManifest struct {
	Key         string          `json:"key"`
	Permissions []string        `json:"permissions"`
	Background  json.RawMessage `json:"background"`
	Commands    map[string]struct {
		SuggestedKey map[string]string `json:"suggested_key"`
	} `json:"commands"`
	WebAccessible json.RawMessage `json:"web_accessible_resources"`
	External      json.RawMessage `json:"externally_connectable"`
}

func readKeystubManifest(t *testing.T, dir string) keystubManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m keystubManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// The key stub of UC40 (test/gate/keystub) is what scratch setup can load: a key, so its
// ID is fixed and is neither the LBA ID nor the self-test stub, and a worker, which setup
// waits for. Its one command claims the macOS key that stop-agent of LBA suggests, so an
// LBA set up after it gets no key. It asks for no permission and opens nothing to pages.
func TestKeystubClaimsTheStopKey(t *testing.T) {
	dir := repoPath(t, "test/gate/keystub")
	id, err := manifestID(dir)
	if err != nil {
		t.Fatal(err)
	}
	stub, err := manifestID(repoPath(t, stubRel))
	if err != nil {
		t.Fatal(err)
	}
	if id == install.ExtensionID || id == stub {
		t.Errorf("keystub ID %s is the ID of another extension", id)
	}
	m := readKeystubManifest(t, dir)
	lba := readKeystubManifest(t, repoPath(t, "extension"))
	want := lba.Commands["stop-agent"].SuggestedKey["mac"]
	if want != "MacCtrl+Shift+S" {
		t.Fatalf("stop-agent of LBA suggests %q on macOS, want MacCtrl+Shift+S", want)
	}
	if len(m.Commands) != 1 {
		t.Errorf("keystub has %d commands, want 1", len(m.Commands))
	}
	for name, c := range m.Commands {
		if c.SuggestedKey["mac"] != want || name == "stop-agent" {
			t.Errorf("command %s suggests %q on macOS, want %s under another name", name, c.SuggestedKey["mac"], want)
		}
	}
	var bg struct {
		Worker string `json:"service_worker"`
	}
	if err := json.Unmarshal(m.Background, &bg); err != nil || bg.Worker == "" {
		t.Fatalf("keystub has no service worker: %s", m.Background)
	}
	if _, err := os.Stat(filepath.Join(dir, bg.Worker)); err != nil {
		t.Error(err)
	}
	if len(m.Permissions) > 0 || m.WebAccessible != nil || m.External != nil {
		t.Errorf("keystub asks for %v, %s, %s, want nothing", m.Permissions, m.WebAccessible, m.External)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{"manifest.json", "worker.js"}) {
		t.Errorf("keystub holds %v, want only manifest.json and worker.js", names)
	}
}

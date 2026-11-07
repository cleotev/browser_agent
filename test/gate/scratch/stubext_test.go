//go:build lbatest

package scratch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/install"
)

// testExtensions are the extensions of the harness that talk to the stub host.
var testExtensions = []string{stubRel, barStudyRel}

func TestStubextKeyParses(t *testing.T) {
	for _, rel := range testExtensions {
		id, err := manifestID(repoPath(t, rel))
		if err != nil {
			t.Fatal(err)
		}
		if id == install.ExtensionID {
			t.Errorf("%s has the ID of the product extension", rel)
		}
	}
}

func TestStubextHostNameDiffers(t *testing.T) {
	if stubHost == install.HostName {
		t.Errorf("the stub host is %q, the name of the real host", stubHost)
	}
}

func TestStubextWorkerNamesHost(t *testing.T) {
	for _, rel := range testExtensions {
		data, err := os.ReadFile(filepath.Join(repoPath(t, rel), "worker.js"))
		if err != nil {
			t.Fatal(err)
		}
		if want := "connectNative('" + stubHost + "')"; !strings.Contains(string(data), want) {
			t.Errorf("%s/worker.js has no %s", rel, want)
		}
	}
}

// R8 applies to the stub too: a test page must see nothing of it.
func TestStubextManifestShape(t *testing.T) {
	for _, rel := range testExtensions {
		data, err := os.ReadFile(filepath.Join(repoPath(t, rel), "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"web_accessible_resources", "externally_connectable", "content_scripts"} {
			if _, ok := m[name]; ok {
				t.Errorf("%s manifest has %s", rel, name)
			}
		}
	}
}

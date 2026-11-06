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

func TestStubextKeyParses(t *testing.T) {
	id, err := manifestID(repoPath(t, stubRel))
	if err != nil {
		t.Fatal(err)
	}
	if id == install.ExtensionID {
		t.Error("the stub has the ID of the product extension")
	}
}

func TestStubextHostNameDiffers(t *testing.T) {
	if stubHost == install.HostName {
		t.Errorf("the stub host is %q, the name of the real host", stubHost)
	}
}

func TestStubextWorkerNamesHost(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoPath(t, stubRel), "worker.js"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "connectNative('" + stubHost + "')"; !strings.Contains(string(data), want) {
		t.Errorf("worker.js has no %s", want)
	}
}

// R8 applies to the stub too: a test page must see nothing of it.
func TestStubextManifestShape(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoPath(t, stubRel), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"web_accessible_resources", "externally_connectable", "content_scripts"} {
		if _, ok := m[name]; ok {
			t.Errorf("manifest has %s", name)
		}
	}
}

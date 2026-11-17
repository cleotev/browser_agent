package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakeext"
)

// pickProfiles is Chrome's profile data with two profiles.
const pickProfiles = `{"profile":{"last_used":"Default","info_cache":{"Default":{"name":"Home"},"Profile 1":{"name":"Work"}}}}`

// TestUC30ProfilePickChain is the daemon half of the UC30 chain (spec 17.3, Profile
// pick): Local State gives the profiles of the hello of the real lba mcp, a pick of
// the fake extension goes through the real lba host with no client, the daemon
// writes the record with the label, mode 0600, sends a new hello with it, and
// browser_status shows it. The pick has the shape of
// schema/fixtures/valid/event_bind_pick.json, which the extension half sends. It
// fails if the host or the daemon drops the pick: the wait for the hello with the
// label ends the test.
func TestUC30ProfilePickChain(t *testing.T) {
	root := newRoot(t)
	writeFile(t, filepath.Join(root, "chrome", "Local State"), pickProfiles, 0o600)
	ext := startExt(t, root, &fakeext.Script{BrowserID: "pick-browser"})
	file := filepath.Join(root, "go")
	p := startProbe(t, root, listOf(fmt.Sprintf(`{"wait_file":%q}`, file), `{"call":"browser_status"}`))

	// Receives (1): the hello of a daemon that knows the browser lists the profiles.
	hello := waitRecord(t, ext, func(e proto.Envelope) bool {
		return e.Name == proto.EventHello && e.From == proto.FromDaemon && e.Paired != nil
	})
	want := []proto.Profile{{Directory: "Default", Name: "Home"}, {Directory: "Profile 1", Name: "Work"}}
	if !slices.Equal(hello.Profiles, want) {
		t.Errorf("profiles %+v, want %+v", hello.Profiles, want)
	}

	// Receives (2): the pick of the person, with no client.
	pick := `{"name":"bind_pick","browser_id":"$browser_id","profile_directory":"Profile 1","label":"LBA-LABEL-1"}`
	if err := ext.Send("", json.RawMessage(pick)); err != nil {
		t.Fatal(err)
	}

	// Hands on: the new hello, the record, and browser_status.
	waitRecord(t, ext, func(e proto.Envelope) bool {
		return e.Name == proto.EventHello && e.From == proto.FromDaemon && string(e.Label) == `"LBA-LABEL-1"` &&
			string(e.ProfileDirectory) == `"Profile 1"` && e.Paired != nil && *e.Paired
	})
	path := filepath.Join(root, "state", "pairing.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records []pairing.Record
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatalf("pairing file %q: %v", data, err)
	}
	record := pairing.Record{BrowserID: "pick-browser", Label: "LBA-LABEL-1", ProfileDirectory: "Profile 1"}
	if !slices.Equal(records, []pairing.Record{record}) {
		t.Errorf("records %+v, want %+v", records, record)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Errorf("pairing file mode %04o, want 0600", got)
	}

	resume(t, file)
	lines, end := p.finish()
	if end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %+v, stderr %q", end, p.stderr.String())
	}
	block := lines.wantOK(t, 2)
	browser, _ := block["browser"].(map[string]any)
	if browser["label"] != "LBA-LABEL-1" || browser["profile"] != "Profile 1" {
		t.Errorf("browser = %v, want the label and profile of the pick", block["browser"])
	}
	if result, _ := block["result"].(map[string]any); result["paired"] != true {
		t.Errorf("result = %v, want paired", block["result"])
	}
}

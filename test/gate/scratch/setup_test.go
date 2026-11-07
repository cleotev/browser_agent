//go:build lbatest

package scratch

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

func stubID(t *testing.T) string {
	t.Helper()
	id, err := manifestID(repoPath(t, stubRel))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// setupBed returns a bed for a setup run of the stub extension.
func setupBed(t *testing.T, mode string) (*realBed, *fakeDriver, SetupOptions) {
	t.Helper()
	b := newRealBed(t, mode)
	t.Setenv("FAKECHROME_EXT_ID", stubID(t))
	d := &fakeDriver{}
	b.Driver = d
	return b, d, SetupOptions{Ext: repoPath(t, stubRel), Owner: os.Getpid()}
}

func TestSetupHappyPathSequence(t *testing.T) {
	b, d, o := setupBed(t, "ok")
	id, err := b.Setup(o)
	if err != nil {
		t.Fatal(err)
	}
	if id != stubID(t) {
		t.Errorf("id = %q", id)
	}
	list := gatetest.ReadLog(t, b.log)
	wantArgv := []string{"--user-data-dir=" + b.l.Data(), "--remote-debugging-pipe",
		"--enable-unsafe-extension-debugging", "about:blank"}
	if !slices.Equal(list[0].Argv, wantArgv) {
		t.Errorf("argv = %q, want %q", list[0].Argv, wantArgv)
	}
	// The page comes first, so the CDP load lands in the profile of the page.
	wantMethods := []string{"Target.createTarget", "Target.attachToTarget", "Runtime.evaluate",
		"Runtime.evaluate", "Extensions.loadUnpacked", "Runtime.evaluate", "Target.getTargets", "Browser.close"}
	if got := cdpMethods(list); !slices.Equal(got, wantMethods) {
		t.Errorf("methods = %q, want %q", got, wantMethods)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver calls = %q", d.calls)
	}
	info, err := readExtInfo(b.l)
	if err != nil {
		t.Fatal(err)
	}
	if info.ID != id {
		t.Errorf("ext.json = %+v", info)
	}
	if records, err := ReadRecords(b.l); err != nil || len(records) != 0 {
		t.Errorf("records = %+v, %v", records, err)
	}
	waitDeadPid(t, list[0].PID, 3*time.Second)
}

func TestSetupProfileFlag(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	o.Profile = "Profile 3"
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
	argv := gatetest.ReadLog(t, b.log)[0].Argv
	if !slices.Contains(argv, "--profile-directory=Profile 3") {
		t.Errorf("argv = %q", argv)
	}
}

// cdpEntry returns the one CDP entry of a method.
func cdpEntry(t *testing.T, list []gatetest.Entry, method string) gatetest.Entry {
	t.Helper()
	var found []gatetest.Entry
	for _, e := range list {
		if e.Event == "cdp" && e.Method == method {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d entries of %s", len(found), method)
	}
	return found[0]
}

// A relative folder reaches Chrome as an absolute path, and Chrome loads that path.
func TestSetupSendsAbsoluteExtPath(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	t.Chdir(filepath.Dir(o.Ext))
	want := o.Ext
	o.Ext = filepath.Base(o.Ext)
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
	if got := cdpEntry(t, gatetest.ReadLog(t, b.log), "Extensions.loadUnpacked").Path; got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}

func TestSetupReloadNamesTheID(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
	var reload string
	for _, e := range gatetest.ReadLog(t, b.log) {
		if strings.Contains(e.Expr, "developerPrivate.reload") {
			reload = e.Expr
		}
	}
	for _, want := range []string{`"` + stubID(t) + `"`, "failQuietly:true", "populateErrorForUnpacked:true"} {
		if !strings.Contains(reload, want) {
			t.Errorf("reload %q has no %s", reload, want)
		}
	}
}

// The file panel of Load unpacked wrote to the preferences of the real Chrome, and
// its keys needed the focus: test/gate/README.md, The real preferences file.
func TestSetupOpensNoPanel(t *testing.T) {
	b, d, o := setupBed(t, "ok")
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
	for _, e := range gatetest.ReadLog(t, b.log) {
		if strings.Contains(e.Expr, "loadUnpacked") || strings.Contains(e.Expr, "userGesture") {
			t.Errorf("sent %q", e.Expr)
		}
	}
	if len(d.calls) != 0 {
		t.Errorf("driver calls = %q", d.calls)
	}
}

func TestSetupRunsWithNoDriver(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	b.Driver = nil
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
}

// failedSetup runs a setup that must fail, and checks that it stops its Chrome.
func failedSetup(t *testing.T, b *realBed, o SetupOptions, want string) {
	t.Helper()
	_, err := b.Setup(o)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want one with %q", err, want)
	}
	pids := gatetest.StartedPids(gatetest.ReadLog(t, b.log))
	if len(pids) != 1 {
		t.Fatalf("pids = %v", pids)
	}
	if _, alive := b.procs.Info(pids[0]); alive {
		t.Errorf("pid %d is alive", pids[0])
	}
	if records, err := ReadRecords(b.l); err != nil || len(records) != 0 {
		t.Errorf("records = %+v, %v", records, err)
	}
	if exists(b.l.extFile()) {
		t.Error("a failed run wrote ext.json")
	}
}

// A call that lands during the navigation to chrome://extensions fails, and the
// next poll goes on.
func TestSetupRetriesEvaluateDuringNavigation(t *testing.T) {
	b, _, o := setupBed(t, "navigating")
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
}

func TestSetupLoadErrorFails(t *testing.T) {
	b, _, o := setupBed(t, "load-error")
	failedSetup(t, b, o, "bad manifest")
}

func TestSetupWrongIDFails(t *testing.T) {
	b, _, o := setupBed(t, "wrong-id")
	failedSetup(t, b, o, "the manifest key gives "+stubID(t))
}

func TestSetupReloadErrorFails(t *testing.T) {
	b, _, o := setupBed(t, "reload-error")
	failedSetup(t, b, o, "reload of the extension failed")
}

func TestSetupHungCDPStopsChild(t *testing.T) {
	b, _, o := setupBed(t, "hang-cdp")
	b.timing.Reply = 100 * time.Millisecond
	failedSetup(t, b, o, "no reply")
}

func TestSetupNoWorkerFails(t *testing.T) {
	b, _, o := setupBed(t, "no-worker")
	b.timing.Ready = 100 * time.Millisecond
	failedSetup(t, b, o, "no worker target")
}

func TestSetupNoLockStopsChild(t *testing.T) {
	b, d, o := setupBed(t, "nolock")
	b.LockWait = 100 * time.Millisecond
	failedSetup(t, b, o, "no scratch lock")
	if len(d.calls) != 0 {
		t.Errorf("driver calls = %q", d.calls)
	}
}

func TestSetupMissingExtDir(t *testing.T) {
	b, d, o := setupBed(t, "ok")
	o.Ext = filepath.Join(t.TempDir(), "none")
	if _, err := b.Setup(o); err == nil {
		t.Fatal("Setup passed")
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 || len(d.calls) != 0 {
		t.Errorf("a run started: %+v, %q", list, d.calls)
	}
}

func TestSetupManifestWithoutKey(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	o.Ext = t.TempDir()
	if err := os.WriteFile(filepath.Join(o.Ext, "manifest.json"), []byte(`{"name":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := b.Setup(o)
	if err == nil || !strings.Contains(err.Error(), "no key") {
		t.Fatalf("err = %v", err)
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}

// writePrefs writes the Preferences of a profile and returns the path.
func writePrefs(t *testing.T, l Layout, folder, text string) string {
	t.Helper()
	path := filepath.Join(l.Data(), folder, "Preferences")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// wantSeed returns the parsed file, and fails the test unless it has the seed.
func wantSeed(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	prefs, err := decodePrefs(data)
	if err != nil {
		t.Fatal(err)
	}
	browser, _ := prefs["browser"].(map[string]any)
	if got := fmt.Sprint(browser["session_restore_infobar_times_shown"]); got != "3" {
		t.Errorf("%s: count = %s", path, got)
	}
	return prefs
}

func TestSeedProfileKeepsOtherPrefs(t *testing.T) {
	b, _, _ := setupBed(t, "ok")
	path := writePrefs(t, b.l, DefaultProfile,
		`{"browser":{"session_restore_infobar_times_shown":1,"x":"a&b"},"big":13438413521978688}`)
	if err := b.seedProfile(DefaultProfile); err != nil {
		t.Fatal(err)
	}
	prefs := wantSeed(t, path)
	if prefs["browser"].(map[string]any)["x"] != "a&b" || fmt.Sprint(prefs["big"]) != "13438413521978688" {
		t.Errorf("prefs = %v", prefs)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("a&b")) {
		t.Errorf("the write changed the bytes of a value: %s", data)
	}
}

func TestSeedProfileBadFile(t *testing.T) {
	b, _, _ := setupBed(t, "ok")
	for _, text := range []string{"not json", "null", "[]"} {
		writePrefs(t, b.l, DefaultProfile, text)
		if err := b.seedProfile(DefaultProfile); err == nil {
			t.Errorf("%q gave no error", text)
		}
	}
}

func TestSetupSeedsItsProfile(t *testing.T) {
	for option, folder := range map[string]string{"": DefaultProfile, "Profile 2": "Profile 2"} {
		b, _, o := setupBed(t, "ok")
		o.Profile = option
		path := writePrefs(t, b.l, folder, "{}")
		if _, err := b.Setup(o); err != nil {
			t.Fatal(err)
		}
		wantSeed(t, path)
	}
}

func TestSeedProfileMissingFileWritesNothing(t *testing.T) {
	b, _, _ := setupBed(t, "ok")
	if err := b.seedProfile(DefaultProfile); err != nil {
		t.Fatal(err)
	}
	if path := filepath.Join(b.l.Data(), DefaultProfile, "Preferences"); exists(path) {
		t.Errorf("%s was written", path)
	}
}

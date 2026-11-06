//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
	"errors"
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
	wantMethods := []string{"Target.createTarget", "Target.attachToTarget", "Runtime.evaluate",
		"Runtime.evaluate", "Runtime.evaluate", "Target.getTargets", "Browser.close"}
	if got := cdpMethods(list); !slices.Equal(got, wantMethods) {
		t.Errorf("methods = %q, want %q", got, wantMethods)
	}
	wantKeys := []string{"key cmd+shift+g", "type " + o.Ext, "key return", "key return"}
	if got := d.keyCalls(); !slices.Equal(got, wantKeys) {
		t.Errorf("keys = %q, want %q", got, wantKeys)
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

func TestSetupNeverSendsExtensionsLoadUnpacked(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	if _, err := b.Setup(o); err != nil {
		t.Fatal(err)
	}
	for _, e := range gatetest.ReadLog(t, b.log) {
		if strings.HasPrefix(e.Method, "Extensions.") {
			t.Errorf("sent %s", e.Method)
		}
	}
}

func dialogTiming() timing { return timing{Focus: 1, GoSheet: 2, Typed: 3, Confirm: 4} }

func TestDialogHappyOrder(t *testing.T) {
	d := &fakeDriver{front: 7}
	clock := &fakeClock{}
	if err := answerDialog(d, clock, dialogTiming(), 7, "/ext"); err != nil {
		t.Fatal(err)
	}
	want := []string{"activate", "guard", "key cmd+shift+g", "guard", "type /ext",
		"guard", "key return", "guard", "key return"}
	if !slices.Equal(d.calls, want) {
		t.Errorf("calls = %q, want %q", d.calls, want)
	}
}

func TestDialogFakeFrontSendsNoKey(t *testing.T) {
	d := &fakeDriver{front: 99}
	err := answerDialog(d, &fakeClock{}, dialogTiming(), 7, "/ext")
	if !errors.Is(err, ErrFocus) {
		t.Fatalf("err = %v", err)
	}
	if got := d.keyCalls(); len(got) != 0 {
		t.Errorf("keys = %q", got)
	}
}

func TestDialogFrontMovesMidway(t *testing.T) {
	d := &fakeDriver{front: 7, moveAfter: 1}
	err := answerDialog(d, &fakeClock{}, dialogTiming(), 7, "/ext")
	if !errors.Is(err, ErrFocus) {
		t.Fatalf("err = %v", err)
	}
	if got := d.keyCalls(); !slices.Equal(got, []string{"key cmd+shift+g"}) {
		t.Errorf("keys = %q", got)
	}
}

func TestDialogFrontErrorSendsNoKey(t *testing.T) {
	d := &fakeDriver{guardErr: errors.New("front unknown")}
	if err := answerDialog(d, &fakeClock{}, dialogTiming(), 7, "/ext"); err == nil {
		t.Fatal("answerDialog passed")
	}
	if got := d.keyCalls(); len(got) != 0 {
		t.Errorf("keys = %q", got)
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

func TestSetupFocusGuardStopsChild(t *testing.T) {
	b, d, o := setupBed(t, "ok")
	d.front = -1
	failedSetup(t, b, o, "focus guard")
	if got := d.keyCalls(); len(got) != 0 {
		t.Errorf("keys = %q", got)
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

func TestSetupNeedsDriver(t *testing.T) {
	b, _, o := setupBed(t, "ok")
	b.Driver = nil
	if _, err := b.Setup(o); err == nil {
		t.Fatal("Setup passed")
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}

func readPrefs(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	prefs := map[string]any{}
	if err := decoder.Decode(&prefs); err != nil {
		t.Fatal(err)
	}
	return prefs
}

func TestSeedProfileKeepsOtherPrefs(t *testing.T) {
	b, _, _ := setupBed(t, "ok")
	path := filepath.Join(b.l.Data(), DefaultProfile, "Preferences")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"browser":{"session_restore_infobar_times_shown":1,"x":"y"},"big":13438413521978688}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.seedProfile(DefaultProfile); err != nil {
		t.Fatal(err)
	}
	prefs := readPrefs(t, path)
	browser := prefs["browser"].(map[string]any)
	if got := fmt.Sprint(browser["session_restore_infobar_times_shown"]); got != "3" {
		t.Errorf("count = %s", got)
	}
	if browser["x"] != "y" || fmt.Sprint(prefs["big"]) != "13438413521978688" {
		t.Errorf("prefs = %v", prefs)
	}
}

func TestSeedProfileBadFile(t *testing.T) {
	b, _, _ := setupBed(t, "ok")
	path := filepath.Join(b.l.Data(), DefaultProfile, "Preferences")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"not json", "null", "[]"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := b.seedProfile(DefaultProfile); err == nil {
			t.Errorf("%q gave no error", text)
		}
	}
}

func TestSetupSeedsItsProfile(t *testing.T) {
	for option, folder := range map[string]string{"": DefaultProfile, "Profile 2": "Profile 2"} {
		b, _, o := setupBed(t, "ok")
		o.Profile = option
		path := filepath.Join(b.l.Data(), folder, "Preferences")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Setup(o); err != nil {
			t.Fatal(err)
		}
		prefs := readPrefs(t, path)
		if got := fmt.Sprint(prefs["browser"].(map[string]any)["session_restore_infobar_times_shown"]); got != "3" {
			t.Errorf("%q: count = %s", option, got)
		}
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

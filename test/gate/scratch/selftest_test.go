//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

// selfTestBed runs the self-test on the fake Chrome in the mode native, which plays
// the part of the real Chrome and the stub worker.
func selfTestBed(t *testing.T) (*realBed, *fakeDriver, string) {
	t.Helper()
	b := newRealBed(t, "native")
	t.Setenv("FAKECHROME_EXT_ID", stubID(t))
	for _, dir := range []string{b.l.Home, b.l.Root} { // SelfTest prepares its own folders.
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeDriver{}
	d.onPress = func() error {
		return os.WriteFile(filepath.Join(b.l.Data(), "cancel-pressed"), nil, 0o600)
	}
	b.Driver = d
	return b, d, filepath.Join(filepath.Dir(b.l.Home), "out")
}

func TestSelfTestPassRemovesHome(t *testing.T) {
	b, d, out := selfTestBed(t)
	var w bytes.Buffer
	if err := b.SelfTest(repoPath(t, stubRel), out, &w); err != nil {
		t.Fatalf("%v\n%s", err, w.String())
	}
	for _, want := range []string{"setup run", "lock pid", "ps", "host log", "Cancel press",
		"detach:canceled_by_user", "real pids unchanged"} {
		if !strings.Contains(w.String(), "PASS "+want+"\n") {
			t.Errorf("no PASS %s in %q", want, w.String())
		}
	}
	if exists(b.l.Home) || exists(b.l.Root) {
		t.Error("a pass kept the home or the root")
	}
	if want := "press AXButton cancel"; len(d.calls) == 0 || d.calls[len(d.calls)-1] != want {
		t.Errorf("calls = %q", d.calls)
	}
}

func TestSelfTestPressRetriesNoMatch(t *testing.T) {
	b, d, out := selfTestBed(t)
	tries := 0
	press := d.onPress
	d.onPress = func() error {
		if tries++; tries < 3 {
			return errNoMatch
		}
		return press()
	}
	if err := b.SelfTest(repoPath(t, stubRel), out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if tries != 3 {
		t.Errorf("%d presses", tries)
	}
}

func TestSelfTestFailureKeepsHomeAndStops(t *testing.T) {
	b, d, out := selfTestBed(t)
	d.onPress = func() error { return errors.New("press failed") }
	err := b.SelfTest(repoPath(t, stubRel), out, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), b.l.Home) {
		t.Fatalf("err = %v, want one that names the home", err)
	}
	if !exists(b.l.homeMarker()) {
		t.Error("a failure removed the home")
	}
	for _, pid := range gatetest.StartedPids(gatetest.ReadLog(t, b.log)) {
		if _, alive := b.procs.Info(pid); alive {
			t.Errorf("pid %d is alive", pid)
		}
	}
}

func TestSelfTestLayoutIsApart(t *testing.T) {
	l, out := SelfTestLayout()
	o := PrepareOptions{}.Resolve()
	if l.Home == o.Home || l.Root == o.Root || out == o.Out {
		t.Errorf("self-test folders %+v, %s overlap %+v", l, out, o)
	}
}

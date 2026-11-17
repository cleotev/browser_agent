//go:build lbatest

package scratch

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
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
	for _, want := range []string{"setup run", "lock pid", "ps", "host log", "attached: startup by onStartup",
		"Cancel press", "detach:canceled_by_user", "real pids unchanged"} {
		if !strings.Contains(w.String(), "PASS "+want+"\n") {
			t.Errorf("no PASS %s in %q", want, w.String())
		}
	}
	if exists(b.l.Home) || exists(b.l.Root) {
		t.Error("a pass kept the home or the root")
	}
	if want := "press AXButton cancel"; len(d.calls) == 0 || d.calls[len(d.calls)-1] != want {
		t.Errorf("calls = %q", d.calls) // So a pass saves no list, window list, or image.
	}
}

func TestSelfTestNeedsDriver(t *testing.T) {
	b, _, out := selfTestBed(t)
	b.Driver = nil
	var w bytes.Buffer
	if err := b.SelfTest(repoPath(t, stubRel), out, &w); err == nil || !strings.Contains(err.Error(), "needs uidrive") {
		t.Fatalf("err = %v", err)
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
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

func TestSelfTestSavesWindowOnFailure(t *testing.T) {
	b, d, out := selfTestBed(t)
	d.onPress = func() error { return errors.New("press failed") }
	err := b.SelfTest(repoPath(t, stubRel), out, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "press failed") {
		t.Fatalf("err = %v", err)
	}
	for name, want := range map[string]string{".ax.txt": "the list\n", ".windows.txt": "the windows\n", ".png": "image"} {
		path := filepath.Join(b.l.Gate(), "selftest-failure"+name)
		if !strings.Contains(err.Error(), path) {
			t.Errorf("err = %v, want one that names %s", err, path)
		}
		if data, readErr := os.ReadFile(path); readErr != nil || string(data) != want {
			t.Errorf("%s = %q, %v", name, data, readErr)
		}
	}
	// Each read names the pid that the self-test started, and no other.
	pids := gatetest.StartedPids(gatetest.ReadLog(t, b.log))
	if len(pids) == 0 {
		t.Fatal("no started pid")
	}
	last := pids[len(pids)-1]
	for _, verb := range []string{"list", "windows", "shot"} {
		if want := fmt.Sprintf("%s %d", verb, last); !slices.Contains(d.calls, want) {
			t.Errorf("calls = %q, want %q", d.calls, want)
		}
	}
}

func TestBarTexts(t *testing.T) {
	list := `[29] role=AXGroup depth=6 AXTitle="Infobar Container" frame=22,139,1200,56
[30] role=AXGroup depth=7 AXTitle="Infobar" frame=22,139,1200,56
[34] role=AXStaticText depth=9 AXValue="Continue where you left off" frame=297,157,627,20
[35] role=AXLink depth=9 AXTitle="Settings" frame=928,157,55,20
[36] role=AXGroup depth=7 frame=22,195,1200,14
[37] role=AXStaticText depth=8 AXValue="not a bar" frame=1,1,1,1
`
	if got, want := barTexts(list), `"Continue where you left off"`; got != want {
		t.Errorf("barTexts = %q, want %q", got, want)
	}
	if got := barTexts("[1] role=AXWindow depth=1 AXTitle=\"x\"\n"); got != "none" {
		t.Errorf("no bar: %q", got)
	}
	noText := "[1] role=AXGroup depth=7 AXTitle=\"Infobar\" frame=1,1,1,1\n[2] role=AXButton depth=8 AXDescription=\"Close\"\n"
	if got, want := barTexts(noText), "1 with no text"; got != want {
		t.Errorf("no text: %q, want %q", got, want)
	}
	help := "[1] role=AXGroup depth=7 AXTitle=\"Infobar\"\n[2] role=AXStaticText depth=8 AXValue=\"a\" AXHelp=\"b\" frame=1,1,1,1\n"
	if got, want := barTexts(help), `"a"`; got != want {
		t.Errorf("help: %q, want %q", got, want)
	}
}

// A failed list must not read as a window with no bar.
func TestSaveWindowFailedListIsNotNone(t *testing.T) {
	b := newRealBed(t, "ok")
	b.Driver = &fakeDriver{listErr: errors.New("list failed")}
	first := errors.New("first")
	err := b.saveWindow(7, "selftest-failure", first)
	if !errors.Is(err, first) {
		t.Errorf("err = %v, want the first failure", err)
	}
	for _, want := range []string{"bars shown: unknown", "no .ax.txt: list failed", "selftest-failure.windows.txt", "selftest-failure.png"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestSelfTestFailedSaveKeepsFailure(t *testing.T) {
	b, d, out := selfTestBed(t)
	d.onPress = func() error { return errors.New("press failed") }
	d.shotErr = errors.New("no window")
	err := b.SelfTest(repoPath(t, stubRel), out, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "press failed") || !strings.Contains(err.Error(), "no .png: no window") {
		t.Fatalf("err = %v", err)
	}
}

// nativeLog writes each body as the stub host logs it: a native frame for each message.
func nativeLog(bodies ...string) []byte {
	var data []byte
	for _, body := range bodies {
		data = proto.AppendNative(data, []byte(body))
	}
	return data
}

// Only a worker line that is the attached line counts, not a line that holds the word.
func TestAttachedLine(t *testing.T) {
	whole := nativeLog(`{"m":"attached"}`)
	for name, c := range map[string]struct {
		data []byte
		want bool
	}{
		"attached":       {whole, true},
		"bar study line": {nativeLog(`{"m":"attached tab=5","t":1}`), true},
		"after startup":  {nativeLog(`{"m":"startup by timer"}`, `{"m":"attached"}`), true},
		"run error": {nativeLog(`{"m":"run error Error: Another debugger is already attached to the tab with id: 7."}`),
			false},
		"detach":  {nativeLog(`{"m":"detach:target_closed"}`), false},
		"cut":     {whole[:len(whole)-2], false},
		"empty":   {nil, false},
		"no json": {nativeLog(`attached`), false},
	} {
		if got := attachedLine(c.data); got != c.want {
			t.Errorf("%s: attachedLine = %v, want %v", name, got, c.want)
		}
	}
}

func TestStartLine(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"stub":       {nativeLog(`{"m":"startup by timer"}`, `{"m":"attached"}`), "startup by timer"},
		"bar study":  {nativeLog(`{"m":"startup by timer","t":1}`, `{"m":"attached tab=5","t":2}`), "startup by timer"},
		"first only": {nativeLog(`{"m":"startup by onStartup"}`, `{"m":"startup by timer"}`), "startup by onStartup"},
		"none":       {nativeLog(`{"m":"attached"}`), "no startup line"},
		"empty":      {nil, "no startup line"},
	} {
		if got := startLine(c.data); got != c.want {
			t.Errorf("%s: startLine = %q, want %q", name, got, c.want)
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

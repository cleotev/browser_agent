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
	"sync/atomic"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

// The lists follow the shapes of the live runs of #62: the bar of the session
// restore alone, with a close button at depth 9 and two tab close buttons at depth 10.
const (
	restoreBar = `[29] role=AXGroup depth=6 AXTitle="Infobar Container" frame=22,139,1200,56
[30] role=AXGroup depth=7 AXTitle="Infobar" frame=22,139,1200,56
[34] role=AXStaticText depth=9 AXValue="Continue where you left off" frame=297,157,627,20
[35] role=AXLink depth=9 AXTitle="Settings" frame=928,157,55,20
[36] role=AXButton depth=9 AXDescription="Close" frame=1178,153,28,28
`
	debuggerBar = `[29] role=AXGroup depth=6 AXTitle="Infobar Container" frame=22,139,1200,56
[30] role=AXGroup depth=7 AXTitle="Infobar" frame=22,139,1200,56
[34] role=AXStaticText depth=9 AXValue=""LBA bar study" started debugging this browser" frame=297,157,335,20
[35] role=AXButton depth=9 AXTitle="Cancel" frame=830,153,68,32
[36] role=AXButton depth=9 AXDescription="Close" frame=1178,153,28,28
`
	tabStrip = `[40] role=AXGroup depth=5 AXTitle="Tab strip"
[41] role=AXTabGroup depth=6 AXTitle="agent · barstudy group" frame=100,40,120,30
[42] role=AXButton depth=10 AXDescription="Close" frame=300,40,16,16
`
)

func TestParseBars(t *testing.T) {
	bars := parseBars(restoreBar + tabStrip)
	if len(bars) != 1 {
		t.Fatalf("bars = %+v", bars)
	}
	b := bars[0]
	if b.debugger || b.cancel || b.frame != (rect{22, 139, 1200, 56}) {
		t.Errorf("bar = %+v", b)
	}
	if !slices.Equal(b.texts, []string{`"Continue where you left off"`}) {
		t.Errorf("texts = %q", b.texts)
	}
	// The tab close button below the bar is not part of it.
	state := readState(restoreBar + tabStrip)
	if got, want := state.String(), `other="Continue where you left off" debugger=hidden cancel=no group=yes`; got != want {
		t.Errorf("state = %s, want %s", got, want)
	}

	state = readState(debuggerBar)
	if len(state.bars) != 1 || !state.bars[0].debugger || !state.bars[0].cancel || len(state.other()) != 0 {
		t.Fatalf("bars = %+v", state.bars)
	}
	if got, want := state.String(), "other=none debugger=shown cancel=yes group=no"; got != want {
		t.Errorf("state = %s, want %s", got, want)
	}

	// Two bars in one list are two entries, in list order.
	both := restoreBar + strings.Replace(debuggerBar, "depth=6", "depth=7", 1)
	if bars := parseBars(both); len(bars) != 2 || bars[0].debugger || !bars[1].debugger {
		t.Errorf("both = %+v", bars)
	}
	if bars := parseBars("[1] role=AXWindow depth=1 AXTitle=\"x\"\n"); len(bars) != 0 {
		t.Errorf("no bar = %+v", bars)
	}
	empty := "[1] role=AXGroup depth=7 AXTitle=\"Infobar\"\n"
	if state := readState(empty); state.String() != "other=1 with no text debugger=hidden cancel=no group=no" {
		t.Errorf("no text = %s", state)
	}
}

func TestLineFrame(t *testing.T) {
	for line, want := range map[string]bool{
		"[1] role=AXButton depth=9 frame=1,2,3,4": true,
		"[1] role=AXButton depth=9 frame=1,2,3":   false,
		"[1] role=AXButton depth=9 frame=a,2,3,4": false,
		"[1] role=AXButton depth=9":               false,
	} {
		if _, ok := lineFrame(line); ok != want {
			t.Errorf("%q: ok = %v", line, ok)
		}
	}
}

// The index counts only the close buttons, in list order, as the select of pressAt
// does: the tab close button comes first here, so the bar's button is match 1.
func TestCloseIndex(t *testing.T) {
	in := rect{22, 139, 1200, 56}
	if got, err := closeIndex(tabStrip+restoreBar, in); err != nil || got != 1 {
		t.Errorf("closeIndex = %d, %v", got, err)
	}
	if got, err := closeIndex(restoreBar+tabStrip, in); err != nil || got != 0 {
		t.Errorf("bar first: closeIndex = %d, %v", got, err)
	}
	if _, err := closeIndex(tabStrip, in); !errors.Is(err, errNoMatch) {
		t.Errorf("no button in the bar: err = %v", err)
	}
	if _, err := closeIndex(restoreBar, rect{}); !errors.Is(err, errNoMatch) {
		t.Errorf("a bar with no frame: err = %v", err)
	}
	// A button of another role, a button with no frame, and a name that only holds
	// the word do not count.
	other := "[1] role=AXButtonX depth=9 AXDescription=\"Close\" frame=1178,153,28,28\n" +
		"[2] role=AXButton depth=9 AXDescription=\"Close\"\n" +
		"[3] role=AXButton depth=9 AXDescription=\"Do not close\" frame=1178,153,28,28\n" +
		"[4] role=AXButton depth=9 AXDescription=\"Close\" frame=1178,153,28,28\n"
	if got, err := closeIndex(other, in); err != nil || got != 1 {
		t.Errorf("other lines: closeIndex = %d, %v", got, err)
	}
}

func TestNativeFrames(t *testing.T) {
	data := proto.AppendNative(nil, []byte(`{"m":"startup","t":1}`))
	data = proto.AppendNative(data, []byte(`{"m":"attached","t":2}`))
	cut := proto.AppendNative(nil, []byte(`{"m":"cut"}`))
	frames := nativeFrames(append(data, cut[:len(cut)-2]...))
	if len(frames) != 2 || string(frames[1]) != `{"m":"attached","t":2}` {
		t.Errorf("frames = %q", frames)
	}
	if frames := nativeFrames(nil); len(frames) != 0 {
		t.Errorf("empty = %q", frames)
	}
}

func TestPrintWorkerTimes(t *testing.T) {
	var w bytes.Buffer
	s := &study{w: &w, out: t.TempDir(), base: time.UnixMilli(1_000_000), o: BarStudyOptions{Restarts: 1}}
	data := proto.AppendNative(nil, []byte(`{"m":"attached tab=5","t":1001500}`))
	data = proto.AppendNative(data, []byte(`{"m":"front tab=1 height=1133","t":999000}`))
	data = proto.AppendNative(data, []byte(`not json`))
	if err := os.WriteFile(s.workerLog(0), data, 0o600); err != nil {
		t.Fatal(err)
	}
	s.printWorker()
	want := "WORKER 0 +1.5s attached tab=5\nWORKER 0 -1.0s front tab=1 height=1133\nWORKER 0 not json\nNOTE no worker log 1: "
	if !strings.HasPrefix(w.String(), want) {
		t.Errorf("output = %q, want the prefix %q", w.String(), want)
	}
}

func TestBarStudyOptionsCheck(t *testing.T) {
	if err := DefaultBarStudy.Check(); err != nil {
		t.Errorf("default: %v", err)
	}
	for name, change := range map[string]func(*BarStudyOptions){
		"every 0":      func(o *BarStudyOptions) { o.Every = 0 },
		"hold -1":      func(o *BarStudyOptions) { o.Hold = -1 },
		"restart hold": func(o *BarStudyOptions) { o.RestartHold = -1 },
		"after -1":     func(o *BarStudyOptions) { o.After = -1 },
		"restarts -1":  func(o *BarStudyOptions) { o.Restarts = -1 },
		"restarts 4":   func(o *BarStudyOptions) { o.Restarts = 4 },
	} {
		o := DefaultBarStudy
		change(&o)
		if o.Check() == nil {
			t.Errorf("%s passed", name)
		}
	}
	o := DefaultBarStudy
	o.Restarts, o.Hold = 3, 0
	if err := o.Check(); err != nil {
		t.Errorf("3 restarts and no hold: %v", err)
	}
}

func TestReadyToPress(t *testing.T) {
	cases := []struct {
		g    Grants
		want string
	}{
		{Grants{accessibility: true}, ""},
		{Grants{accessibility: true, screenRecording: true}, ""},
		{Grants{}, "Accessibility"},
		{Grants{accessibility: true, screenLocked: true}, "unlock"},
	}
	for _, c := range cases {
		err := c.g.ReadyToPress()
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: err = %v, want %q", c.g, err, c.want)
		}
	}
}

// studyBed is the bed of the self-test with the study extension. The list shows the
// bar of the session restore until the press of close, and then the debugger bar.
func studyBed(t *testing.T) (*realBed, *fakeDriver, string) {
	t.Helper()
	b, d, out := selfTestBed(t)
	t.Setenv("FAKECHROME_EXT_ID", extID(t, barStudyRel))
	var closed atomic.Bool
	d.listFn = func() string {
		if closed.Load() {
			return debuggerBar + tabStrip
		}
		return restoreBar + tabStrip
	}
	d.onPressAt = func(int) error {
		closed.Store(true)
		return nil
	}
	return b, d, out
}

var fastStudy = BarStudyOptions{Hold: 100 * time.Millisecond, Every: 20 * time.Millisecond,
	Restarts: 1, RestartHold: 50 * time.Millisecond, After: 50 * time.Millisecond}

func TestBarStudyPass(t *testing.T) {
	b, d, out := studyBed(t)
	var w bytes.Buffer
	if err := b.BarStudy(repoPath(t, barStudyRel), out, fastStudy, &w); err != nil {
		t.Fatalf("%v\n%s", err, w.String())
	}
	text := w.String()
	t.Log(text)
	for _, want := range []string{
		"NOTE no Chrome version: ", "PASS setup run, no seed\n", "PREFS setup ", "EVIDENCE " + out, "START 0 pid=",
		` hold other="Continue where you left off" debugger=hidden cancel=no group=yes` + "\n",
		`close of "Continue where you left off" index=0` + "\n",
		" after-close other=none debugger=shown cancel=yes group=yes\n", "SHOWN ",
		"PASS Cancel press\n", "PASS detach:canceled_by_user\n", " after-cancel other=", "PREFS 0 ",
		"START 1 pid=", "ATTACHED ",
		" restart1 other=", "PREFS 1 ", `WORKER 0 {"m":"startup by onStartup"}` + "\n", `WORKER 0 {"m":"attached"}` + "\n",
		`WORKER 1 {"m":"startup by onStartup"}` + "\n",
		"PASS real pids unchanged\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if exists(b.l.Home) || exists(b.l.Root) {
		t.Error("a pass kept the home or the root")
	}
	// The close comes before Cancel, and each read or press names a started pid.
	pids := gatetest.StartedPids(gatetest.ReadLog(t, b.log))
	pressAt, cancel := -1, -1
	for i, call := range d.calls {
		switch {
		case strings.HasPrefix(call, "pressAt "):
			pressAt = i
		case call == "press AXButton cancel":
			cancel = i
		}
		if fields := strings.Fields(call); len(fields) > 1 && fields[0] != "press" {
			if !slices.Contains(pids, atoi(t, fields[1])) {
				t.Errorf("call %q names no started pid of %v", call, pids)
			}
		}
	}
	if pressAt < 0 || cancel < pressAt {
		t.Errorf("calls = %q", d.calls)
	}
	// One evidence folder, with a list and an image for each change of state.
	runs, err := filepath.Glob(filepath.Join(out, "barstudy-*"))
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %q, %v", runs, err)
	}
	for _, name := range []string{"read-01.ax.txt", "read-01.png", "read-02.ax.txt", "port-0.log", "port-1.log"} {
		if !exists(filepath.Join(runs[0], name)) {
			t.Errorf("no %s", name)
		}
	}
}

func atoi(t *testing.T, text string) int {
	t.Helper()
	var n int
	if _, err := fmt.Sscan(text, &n); err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return n
}

// With no other bar the study presses only Cancel, and that is a result too.
func TestBarStudyNoOtherBar(t *testing.T) {
	b, d, out := studyBed(t)
	d.listFn = func() string { return debuggerBar }
	o := fastStudy
	o.Restarts = 0
	var w bytes.Buffer
	if err := b.BarStudy(repoPath(t, barStudyRel), out, o, &w); err != nil {
		t.Fatalf("%v\n%s", err, w.String())
	}
	if !strings.Contains(w.String(), "NOTE no other bar to close: other=none debugger=shown") {
		t.Errorf("output:\n%s", w.String())
	}
	for _, call := range d.calls {
		if strings.HasPrefix(call, "pressAt") {
			t.Errorf("call %q with no other bar", call)
		}
	}
}

// A bar that goes between the read and the press is a note, not a failure.
func TestBarStudyCloseNoMatchIsNote(t *testing.T) {
	b, d, out := studyBed(t)
	d.onPressAt = func(int) error { return fmt.Errorf("%w: index 1 of 1 matches", errNoMatch) }
	o := fastStudy
	o.Restarts = 0
	var w bytes.Buffer
	if err := b.BarStudy(repoPath(t, barStudyRel), out, o, &w); err != nil {
		t.Fatalf("%v\n%s", err, w.String())
	}
	if !strings.Contains(w.String(), "NOTE no close pressed: ") || strings.Contains(w.String(), "PRESS ") {
		t.Errorf("output:\n%s", w.String())
	}
}

func TestBarStudyFailureKeepsHome(t *testing.T) {
	b, d, out := studyBed(t)
	d.onPress = func() error { return errors.New("press failed") }
	err := b.BarStudy(repoPath(t, barStudyRel), out, fastStudy, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "press failed") || !strings.Contains(err.Error(), b.l.Home) {
		t.Fatalf("err = %v", err)
	}
	// The window files of a study do not read as a failed self-test.
	if want := filepath.Join(b.l.Gate(), "barstudy-failure.ax.txt"); !strings.Contains(err.Error(), want) || !exists(want) {
		t.Errorf("err = %v, want one that names %s", err, want)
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

func TestBarStudyRefusesBeforeChrome(t *testing.T) {
	b, _, out := studyBed(t)
	b.Driver = nil
	if err := b.BarStudy(repoPath(t, barStudyRel), out, fastStudy, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "needs uidrive") {
		t.Fatalf("err = %v", err)
	}
	b.Driver = &fakeDriver{}
	bad := fastStudy
	bad.Every = 0
	if err := b.BarStudy(repoPath(t, barStudyRel), out, bad, &bytes.Buffer{}); err == nil {
		t.Fatal("a zero read time passed")
	}
	if list := gatetest.ReadLog(t, b.log); len(list) != 0 {
		t.Errorf("a Chrome ran: %+v", list)
	}
}

func TestBarStudyLayoutIsApart(t *testing.T) {
	l, out := BarStudyLayout()
	self, selfOut := SelfTestLayout()
	o := PrepareOptions{}.Resolve()
	for _, other := range []string{o.Home, o.Root, o.Out, self.Home, self.Root, selfOut} {
		if l.Home == other || l.Root == other || out == other {
			t.Errorf("study folders %+v, %s overlap %s", l, out, other)
		}
	}
}

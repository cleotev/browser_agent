//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// The bar study shows what Chrome does with the debugger bar while another bar is
// in the window (spec 12.1, issue #72). It runs the worker of test/gate/barstudy on
// a profile with no seed, so the bar of the session restore can show. It reads the
// window and presses two controls of Chrome's own window by the pid it started: the
// close button of the other bar, then Cancel. It sends no key and no click.

const (
	barStudyRel = "test/gate/barstudy"
	// barStudyGroup is a part of the group title that the study worker sets.
	barStudyGroup = "barstudy"
	// barStudyShown bounds the wait for the debugger bar after the press of close.
	barStudyShown = 15 * time.Second
	// barStudyFailure names the window files of a failure, apart from the self-test.
	barStudyFailure = "barstudy-failure"
)

// BarStudyOptions are the waits of a bar study.
type BarStudyOptions struct {
	Hold     time.Duration // How long the first start runs before the press of close.
	Every    time.Duration // The time between two reads of the window.
	Restarts int           // Starts after the first one, each read for RestartHold.
	// RestartHold is how long each later start is read before the presses. It ends
	// before the first step of the worker, so a restart shows the window as Chrome
	// opened it.
	RestartHold time.Duration
	// After is how long each start is read after Cancel, so a bar that waited behind
	// the debugger bar can come forward.
	After time.Duration
}

// DefaultBarStudy holds the waits of the live runs of #72. The steps of the worker
// come at 15, 30, and 45 s, so the hold covers each of them.
var DefaultBarStudy = BarStudyOptions{Hold: 55 * time.Second, Every: 2 * time.Second,
	RestartHold: 6 * time.Second, After: 6 * time.Second}

// Check refuses a read time that is not positive, a negative hold, and more restarts
// than the starts on which Chrome shows the bar of the session restore.
func (o BarStudyOptions) Check() error {
	if o.Every <= 0 || o.Hold < 0 || o.RestartHold < 0 || o.After < 0 || o.Restarts < 0 ||
		o.Restarts > sessionRestoreShown {
		return fmt.Errorf("the bar study needs a positive --every, holds that are not negative, and --restarts 0 to %d",
			sessionRestoreShown)
	}
	return nil
}

// BarStudyLayout returns the folders of the study.
func BarStudyLayout() (Layout, string) { return namedLayout("barstudy") }

// BarStudyDir returns the study extension in the repository.
func BarStudyDir() (string, error) { return repoDir(barStudyRel) }

// barState is what one read of the window shows.
type barState struct {
	list  string // The full uidrive list.
	bars  []bar
	group bool // The tab group of the worker shows in the tab strip.
}

func readState(list string) barState {
	s := barState{list: list, bars: parseBars(list)}
	for _, line := range strings.Split(list, "\n") {
		if strings.Contains(line, "role=AXTabGroup") && strings.Contains(line, barStudyGroup) {
			s.group = true
			break
		}
	}
	return s
}

// other returns the bars that are not the debugger bar, in list order.
func (s barState) other() []bar {
	var other []bar
	for _, b := range s.bars {
		if !b.debugger {
			other = append(other, b)
		}
	}
	return other
}

func (s barState) debugger() bool {
	return len(s.other()) < len(s.bars)
}

func (s barState) cancel() bool {
	for _, b := range s.bars {
		if b.cancel {
			return true
		}
	}
	return false
}

func (s barState) String() string {
	shown := map[bool]string{true: "shown", false: "hidden"}
	yes := map[bool]string{true: "yes", false: "no"}
	return fmt.Sprintf("other=%s debugger=%s cancel=%s group=%s",
		barsText(s.other()), shown[s.debugger()], yes[s.cancel()], yes[s.group])
}

// nativeFrames returns the JSON bodies of a log of native messages. A cut frame at
// the end is left out.
func nativeFrames(data []byte) [][]byte {
	var frames [][]byte
	r := bytes.NewReader(data)
	for {
		body, err := proto.ReadNative(r)
		if err != nil {
			return frames
		}
		frames = append(frames, body)
	}
}

// workerLine is one message of the study worker.
type workerLine struct {
	M string `json:"m"`
	T int64  `json:"t"`
}

// study is one bar study in progress.
type study struct {
	h     *Harness
	o     BarStudyOptions
	w     io.Writer
	out   string // The evidence folder of this run.
	logs  stubLogs
	base  time.Time // The time of the first attached line, the zero of each time.
	last  string    // The state of the last read, so only a change is saved.
	saved int
}

func (s *study) since() string {
	return fmt.Sprintf("+%.1fs", s.h.clock.Now().Sub(s.base).Seconds())
}

// read reads the window once and prints the state. On a change of state it saves the
// list and an image of the window in the evidence folder.
func (s *study) read(pid int, label string) (barState, error) {
	list, err := s.h.Driver.list(pid)
	if err != nil {
		return barState{}, err
	}
	state := readState(list)
	line := state.String()
	fmt.Fprintf(s.w, "READ %s %s %s\n", s.since(), label, line)
	if line != s.last {
		s.last = line
		s.saved++
		name := filepath.Join(s.out, fmt.Sprintf("read-%02d", s.saved))
		if err := os.WriteFile(name+".ax.txt", []byte(list), 0o600); err != nil {
			return state, fmt.Errorf("scratch: save list: %w", err)
		}
		if err := s.h.Driver.shot(pid, name+".png"); err != nil {
			fmt.Fprintf(s.w, "NOTE no image %s.png: %v\n", name, err)
		}
	}
	return state, nil
}

// readFor reads the window every Every, up to limit, and returns the last read.
func (s *study) readFor(pid int, label string, limit time.Duration) (barState, error) {
	end := s.h.clock.Now().Add(limit)
	for {
		state, err := s.read(pid, label)
		if err != nil {
			return state, err
		}
		left := end.Sub(s.h.clock.Now())
		if left <= 0 {
			return state, nil
		}
		s.h.clock.Sleep(min(s.o.Every, left))
	}
}

// BarStudy runs the study and prints one line for each read and step. A failure stops
// the scratch pids, keeps the home, and names it in the error. What the window shows is
// a result and not a failure, so a window with no other bar also passes.
func (h *Harness) BarStudy(ext, out string, o BarStudyOptions, w io.Writer) error {
	return h.keepOnFailure(func() error { return h.barStudy(ext, out, o, w) })
}

func (h *Harness) barStudy(ext, out string, o BarStudyOptions, w io.Writer) error {
	if h.Driver == nil { // Before any Chrome.
		return errors.New("scratch: the bar study needs uidrive")
	}
	if err := o.Check(); err != nil {
		return fmt.Errorf("scratch: %w", err)
	}
	// The rule of the bar can change with Chrome, so each run names its version.
	if version, err := chromeVersion(h.Chrome); err != nil {
		fmt.Fprintf(w, "NOTE no Chrome version: %v\n", err)
	} else {
		fmt.Fprintf(w, "CHROME %s\n", version)
	}
	owner := os.Getpid()
	_, logs, err := h.installStub(ext, out, SetupOptions{Owner: owner, NoSeed: true})
	if err != nil {
		return err
	}
	fmt.Fprintln(w, "PASS setup run, no seed")
	fmt.Fprintf(w, "PREFS setup %s\n", h.restorePrefs())
	// A folder for each run, so no file of an earlier run reads as this one.
	evidence := filepath.Join(out, "barstudy-"+h.clock.Now().UTC().Format("20060102T150405Z"))
	if err := os.MkdirAll(evidence, 0o700); err != nil {
		return fmt.Errorf("scratch: evidence folder: %w", err)
	}
	fmt.Fprintf(w, "EVIDENCE %s\n", evidence)
	s := &study{h: h, o: o, w: w, out: evidence, logs: logs}
	for n := 0; n <= o.Restarts; n++ {
		if err := s.start(n, owner); err != nil {
			return err
		}
	}
	s.printWorker()
	if err := h.Stop(true); err != nil {
		return err
	}
	fmt.Fprintln(w, "PASS real pids unchanged")
	return nil
}

// start runs one start of Chrome, stops it, and keeps its worker log. A failure while
// Chrome runs saves the window, because the window is what the study reads.
func (s *study) start(n, owner int) error {
	h := s.h
	pid, err := h.startStub(s.logs, owner)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.w, "START %d pid=%d\n", n, pid)
	if err := s.observe(n, pid); err != nil {
		return h.saveWindow(pid, barStudyFailure, err)
	}
	if err := h.Stop(false); err != nil {
		return err
	}
	// The host of this start is gone with Chrome, so the log is complete. A pass
	// removes the home, so the log goes to the evidence folder.
	if err := os.Rename(s.logs.port, s.workerLog(n)); err != nil {
		return fmt.Errorf("scratch: keep the port log: %w", err)
	}
	fmt.Fprintf(s.w, "PREFS %d %s\n", n, h.restorePrefs())
	return nil
}

// observe reads, presses the close button of the other bar, presses Cancel, and reads
// again. The first start reads for Hold, through the steps of the worker, and a later
// one for RestartHold.
func (s *study) observe(n, pid int) error {
	h := s.h
	started := h.clock.Now()
	if err := h.waitLog(s.logs.port, "no attached line in the port log", "attached"); err != nil {
		return err
	}
	// The order of the two bars can follow the time of the attach.
	fmt.Fprintf(s.w, "ATTACHED %.1fs after the start\n", h.clock.Now().Sub(started).Seconds())
	label, hold := fmt.Sprintf("restart%d", n), s.o.RestartHold
	if n == 0 {
		s.base = h.clock.Now()
		label, hold = "hold", s.o.Hold
	}
	state, err := s.readFor(pid, label, hold)
	if err != nil {
		return err
	}
	if err := s.closeOther(pid, state); err != nil {
		return err
	}
	if err := h.pressCancel(pid, s.logs.port, func(name string) { fmt.Fprintf(s.w, "PASS %s\n", name) }); err != nil {
		return err
	}
	_, err = s.readFor(pid, "after-cancel", s.o.After)
	return err
}

// closeOther presses the close button of the first bar that is not the debugger bar,
// as a person would, and reads until the debugger bar shows. With no other bar it
// only says so. The index comes from the last read, so the press needs no other walk.
func (s *study) closeOther(pid int, state barState) error {
	other := state.other()
	if len(other) == 0 {
		fmt.Fprintf(s.w, "NOTE no other bar to close: %s\n", state)
		return nil
	}
	index, err := closeIndex(state.list, other[0].frame)
	if err == nil {
		err = s.h.Driver.pressAt(pid, "AXButton", "close", index)
	}
	if errors.Is(err, errNoMatch) {
		// The bar can go between the read and the press. Then nothing was pressed,
		// which is a result too: Cancel still has to show.
		fmt.Fprintf(s.w, "NOTE no close pressed: %v\n", err)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(s.w, "PRESS %s close of %s index=%d\n", s.since(), barsText(other[:1]), index)
	pressed := s.h.clock.Now()
	shown := s.h.waitUntil(barStudyShown, func() bool {
		state, err = s.read(pid, "after-close")
		return err != nil || (state.debugger() && state.cancel())
	})
	if err != nil {
		return err
	}
	if !shown {
		fmt.Fprintf(s.w, "NOTE no debugger bar %s after the close\n", barStudyShown)
		return nil
	}
	fmt.Fprintf(s.w, "SHOWN %.1fs after the close\n", s.h.clock.Now().Sub(pressed).Seconds())
	return nil
}

// restorePrefs reads the values of the profile that the session restore bar depends
// on, after Chrome ended. It reads only the scratch profile.
func (h *Harness) restorePrefs() string {
	data, err := os.ReadFile(filepath.Join(h.l.Data(), DefaultProfile, "Preferences"))
	if errors.Is(err, fs.ErrNotExist) {
		return "no Preferences"
	}
	if err != nil {
		return "unknown: " + err.Error()
	}
	prefs, err := decodePrefs(data)
	if err != nil {
		return "unknown: " + err.Error()
	}
	value := func(group, key string) string {
		if m, ok := prefs[group].(map[string]any); ok {
			if v, ok := m[key]; ok {
				return fmt.Sprint(v)
			}
		}
		return "absent"
	}
	return fmt.Sprintf("times_shown=%s restore_on_startup=%s exit_type=%s",
		value("browser", "session_restore_infobar_times_shown"),
		value("session", "restore_on_startup"), value("profile", "exit_type"))
}

func (s *study) workerLog(n int) string {
	return filepath.Join(s.out, fmt.Sprintf("port-%d.log", n))
}

// printWorker prints the lines of the study worker from each start, with the time
// from the first attached line. A line with no time prints as it came.
func (s *study) printWorker() {
	for n := 0; n <= s.o.Restarts; n++ {
		data, err := os.ReadFile(s.workerLog(n))
		if err != nil {
			fmt.Fprintf(s.w, "NOTE no worker log %d: %v\n", n, err)
			continue
		}
		for _, body := range nativeFrames(data) {
			var line workerLine
			if json.Unmarshal(body, &line) != nil || line.T == 0 {
				fmt.Fprintf(s.w, "WORKER %d %s\n", n, body)
				continue
			}
			at := time.UnixMilli(line.T).Sub(s.base).Seconds()
			fmt.Fprintf(s.w, "WORKER %d %+.1fs %s\n", n, at, line.M)
		}
	}
}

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
	"strconv"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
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
	// debuggerBarText is in the text of the debugger bar, after the extension name.
	debuggerBarText = "started debugging this browser"
	// barStudyShown bounds the wait for the debugger bar after the press of close.
	barStudyShown = 15 * time.Second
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

// Check refuses a read time that is not positive, a negative hold, and more than
// three restarts. Chrome shows the bar of the session restore on three starts at most.
func (o BarStudyOptions) Check() error {
	if o.Every <= 0 || o.Hold < 0 || o.RestartHold < 0 || o.After < 0 || o.Restarts < 0 || o.Restarts > 3 {
		return errors.New("the bar study needs a positive --every, holds that are not negative, and --restarts 0 to 3")
	}
	return nil
}

// BarStudyLayout returns the folders of the study. They are apart from those of a
// script and of the self-test, so the study never touches a run in progress.
func BarStudyLayout() (Layout, string) {
	base := filepath.Join(baseDir(), "barstudy")
	return Layout{Home: filepath.Join(base, "home"), Root: filepath.Join(base, "root")}, filepath.Join(base, "out")
}

// BarStudyDir returns the study extension in the repository.
func BarStudyDir() (string, error) {
	root, err := repo.Root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, barStudyRel), nil
}

// bar is one infobar in a uidrive list.
type bar struct {
	texts    []string
	debugger bool // The text names the debugger bar.
	cancel   bool // It has a Cancel button.
	frame    rect
	framed   bool
}

type rect struct{ x, y, w, h int }

func (r rect) holds(o rect) bool {
	cx, cy := o.x+o.w/2, o.y+o.h/2
	return cx >= r.x && cx < r.x+r.w && cy >= r.y && cy < r.y+r.h
}

// lineFrame reads the frame= field at the end of a uidrive line.
func lineFrame(line string) (rect, bool) {
	i := strings.LastIndex(line, " frame=")
	if i < 0 {
		return rect{}, false
	}
	parts := strings.Split(line[i+len(" frame="):], ",")
	if len(parts) != 4 {
		return rect{}, false
	}
	var n [4]int
	for k, part := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return rect{}, false
		}
		n[k] = v
	}
	return rect{n[0], n[1], n[2], n[3]}, true
}

// lineValue returns the quoted AXValue of a uidrive line. AXHelp and frame are the
// only fields after it.
func lineValue(line string) (string, bool) {
	_, value, ok := strings.Cut(line, "AXValue=")
	if !ok {
		return "", false
	}
	value, _, _ = strings.Cut(value, " frame=")
	value, _, _ = strings.Cut(value, " AXHelp=")
	return value, true
}

// buttonNamed reports whether a line is a button with a text field that starts with
// name, as the --name select of uidrive matches.
func buttonNamed(line, name string) bool {
	return strings.Contains(line, "role=AXButton") && strings.Contains(strings.ToLower(line), `="`+name)
}

// parseBars returns the infobars of a full uidrive list, in list order. A bar is the
// AXGroup with the title Infobar and each line below it.
func parseBars(list string) []bar {
	var bars []bar
	depth := -1
	for _, line := range strings.Split(list, "\n") {
		d := lineDepth(line)
		if depth >= 0 && d <= depth {
			depth = -1
		}
		if strings.Contains(line, `AXTitle="Infobar"`) {
			b := bar{}
			b.frame, b.framed = lineFrame(line)
			bars = append(bars, b)
			depth = d
			continue
		}
		if depth < 0 {
			continue
		}
		b := &bars[len(bars)-1]
		if value, ok := lineValue(line); ok && strings.Contains(line, "role=AXStaticText") {
			b.texts = append(b.texts, value)
			b.debugger = b.debugger || strings.Contains(value, debuggerBarText)
		}
		if buttonNamed(line, "cancel") {
			b.cancel = true
		}
	}
	return bars
}

// barTexts returns the text of each bar in a uidrive list, or "none" if the list has
// no bar. So a failure names a bar that shows in place of the debugger bar.
func barTexts(list string) string {
	var texts []string
	bars := parseBars(list)
	for _, b := range bars {
		texts = append(texts, b.texts...)
	}
	switch {
	case len(texts) > 0:
		return strings.Join(texts, ", ")
	case len(bars) > 0:
		return fmt.Sprintf("%d with no text", len(bars))
	}
	return "none"
}

// closeIndex returns the index of the first match whose frame lies in the frame of
// the bar. The matches are the lines of uidrive list with a select.
func closeIndex(matches string, in rect) (int, error) {
	for _, line := range strings.Split(matches, "\n") {
		rest, ok := strings.CutPrefix(line, "[")
		if !ok {
			continue
		}
		number, _, ok := strings.Cut(rest, "]")
		index, err := strconv.Atoi(number)
		frame, framed := lineFrame(line)
		if ok && err == nil && framed && in.holds(frame) {
			return index, nil
		}
	}
	return 0, fmt.Errorf("%w: no close button in the bar at %v", errNoMatch, in)
}

// barState is what one read of the window shows.
type barState struct {
	other    []string // The texts of the bars that are not the debugger bar.
	debugger bool
	cancel   bool
	group    bool // The tab group of the worker shows in the tab strip.
}

func readState(list string) (barState, []bar) {
	var s barState
	bars := parseBars(list)
	for _, b := range bars {
		if b.debugger {
			s.debugger = true
		} else {
			texts := strings.Join(b.texts, " ")
			if texts == "" {
				texts = "(no text)"
			}
			s.other = append(s.other, texts)
		}
		s.cancel = s.cancel || b.cancel
	}
	for _, line := range strings.Split(list, "\n") {
		if strings.Contains(line, "role=AXTabGroup") && strings.Contains(line, barStudyGroup) {
			s.group = true
		}
	}
	return s, bars
}

func (s barState) String() string {
	other := "none"
	if len(s.other) > 0 {
		other = strings.Join(s.other, " | ")
	}
	shown := map[bool]string{true: "shown", false: "hidden"}
	yes := map[bool]string{true: "yes", false: "no"}
	return fmt.Sprintf("other=%s debugger=%s cancel=%s group=%s", other, shown[s.debugger], yes[s.cancel], yes[s.group])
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
	h       *Harness
	o       BarStudyOptions
	w       io.Writer
	out     string
	base    time.Time // The read of the first attached line.
	last    string    // The state of the last read, to save a change.
	saved   int
	portLog string
}

func (s *study) since() string {
	return fmt.Sprintf("+%.1fs", s.h.clock.Now().Sub(s.base).Seconds())
}

// read reads the window once and prints the state. On a change of state it saves the
// list and an image of the window in out.
func (s *study) read(pid int, label string) (barState, []bar, error) {
	list, err := s.h.Driver.list(pid)
	if err != nil {
		return barState{}, nil, err
	}
	state, bars := readState(list)
	line := state.String()
	fmt.Fprintf(s.w, "READ %s %s %s\n", s.since(), label, line)
	if line != s.last {
		s.last = line
		s.saved++
		name := filepath.Join(s.out, fmt.Sprintf("read-%02d", s.saved))
		if err := os.WriteFile(name+".ax.txt", []byte(list), 0o600); err != nil {
			return state, bars, fmt.Errorf("scratch: save list: %w", err)
		}
		if err := s.h.Driver.shot(pid, name+".png"); err != nil {
			fmt.Fprintf(s.w, "NOTE no image %s.png: %v\n", name, err)
		}
	}
	return state, bars, nil
}

// readFor reads the window every Every, up to limit.
func (s *study) readFor(pid int, label string, limit time.Duration) error {
	end := s.h.clock.Now().Add(limit)
	for {
		if _, _, err := s.read(pid, label); err != nil {
			return err
		}
		left := end.Sub(s.h.clock.Now())
		if left <= 0 {
			return nil
		}
		s.h.clock.Sleep(min(s.o.Every, left))
	}
}

// BarStudy runs the study and prints one line for each read and step. A failure stops
// the scratch pids, keeps the home, and names it in the error. What the window shows is
// a result and not a failure, so a window with no other bar also passes.
func (h *Harness) BarStudy(ext, out string, o BarStudyOptions, w io.Writer) error {
	if err := h.barStudy(ext, out, o, w); err != nil {
		if stopErr := h.stopSettled(everyRecord); stopErr != nil {
			h.logf("stop: %v", stopErr)
		}
		return fmt.Errorf("%w (kept %s)", err, h.l.Home)
	}
	return nil
}

func (h *Harness) barStudy(extSrc, out string, o BarStudyOptions, w io.Writer) error {
	if h.Driver == nil { // Before any Chrome.
		return errors.New("scratch: the bar study needs uidrive")
	}
	if err := o.Check(); err != nil {
		return fmt.Errorf("scratch: %w", err)
	}
	owner := os.Getpid()
	if err := h.Prepare(out); err != nil {
		return err
	}
	ext := filepath.Join(h.l.Gate(), "ext")
	if err := os.CopyFS(ext, os.DirFS(extSrc)); err != nil {
		return fmt.Errorf("scratch: copy the study extension: %w", err)
	}
	id, err := manifestID(ext)
	if err != nil {
		return err
	}
	hostLog, portLog := filepath.Join(h.l.Gate(), "host.log"), filepath.Join(h.l.Gate(), "port.log")
	if err := writeStubHost(h.l, id, hostLog, portLog); err != nil {
		return err
	}
	if _, err := h.Setup(SetupOptions{Ext: ext, Owner: owner, NoSeed: true}); err != nil {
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
	s := &study{h: h, o: o, w: w, out: evidence, portLog: portLog}
	for start := 0; start <= o.Restarts; start++ {
		if err := s.start(start, owner); err != nil {
			return err
		}
	}
	s.printWorker(o.Restarts)
	if err := h.Stop(true); err != nil {
		return err
	}
	fmt.Fprintln(w, "PASS real pids unchanged")
	return nil
}

// start runs one start of Chrome: it reads, presses the close button of the other
// bar, presses Cancel, and reads again. The first start reads for Hold, through the
// steps of the worker, and a later one for RestartHold.
func (s *study) start(n, owner int) error {
	h := s.h
	for _, log := range []string{filepath.Join(h.l.Gate(), "host.log"), s.portLog} {
		if err := os.RemoveAll(log); err != nil {
			return fmt.Errorf("scratch: clear log: %w", err)
		}
	}
	pid, err := h.Start(DefaultProfile, owner)
	if err != nil {
		return err
	}
	if !h.lockNames(pid) {
		return fmt.Errorf("scratch: the lock does not name pid %d", pid)
	}
	started := h.clock.Now()
	fmt.Fprintf(s.w, "START %d pid=%d\n", n, pid)
	// A failure while Chrome runs saves what the window shows, as for Cancel below.
	if err := h.waitLog(s.portLog, "no attached line in the port log", "attached"); err != nil {
		return h.saveWindow(pid, "barstudy-failure", err)
	}
	// The order of the two bars can follow the time of the attach.
	fmt.Fprintf(s.w, "ATTACHED %.1fs after the start\n", h.clock.Now().Sub(started).Seconds())
	label, hold := fmt.Sprintf("restart%d", n), s.o.RestartHold
	if n == 0 {
		s.base = h.clock.Now()
		label, hold = "hold", s.o.Hold
	}
	if err := s.readFor(pid, label, hold); err != nil {
		return err
	}
	if err := s.closeOther(pid); err != nil {
		return h.saveWindow(pid, "barstudy-failure", err)
	}
	if err := h.pressCancel(pid, s.portLog, func(name string) { fmt.Fprintf(s.w, "PASS %s\n", name) }); err != nil {
		return h.saveWindow(pid, "barstudy-failure", err)
	}
	if err := s.readFor(pid, "after-cancel", s.o.After); err != nil {
		return err
	}
	if err := h.Stop(false); err != nil {
		return err
	}
	// The host of this start is gone with Chrome, so the log is complete. A pass
	// removes the home, so the log goes to the evidence folder.
	if err := os.Rename(s.portLog, s.workerLog(n)); err != nil {
		return fmt.Errorf("scratch: keep the port log: %w", err)
	}
	fmt.Fprintf(s.w, "PREFS %d %s\n", n, h.restorePrefs())
	return nil
}

// closeOther presses the close button of the first bar that is not the debugger bar,
// as a person would, and reads until the debugger bar shows. With no other bar it
// only says so.
func (s *study) closeOther(pid int) error {
	state, bars, err := s.read(pid, "before-close")
	if err != nil {
		return err
	}
	var other *bar
	for i := range bars {
		if !bars[i].debugger && bars[i].framed {
			other = &bars[i]
			break
		}
	}
	if other == nil {
		fmt.Fprintf(s.w, "NOTE no other bar to close: %s\n", state)
		return nil
	}
	// The bar can go between the read and the press. Then nothing was pressed, which
	// is a result too: Cancel below still has to show.
	noMatch := func(err error) bool {
		if errors.Is(err, errNoMatch) {
			fmt.Fprintf(s.w, "NOTE no close pressed: %v\n", err)
			return true
		}
		return false
	}
	matches, err := s.h.Driver.match(pid, "AXButton", "close")
	if noMatch(err) {
		return nil
	} else if err != nil {
		return err
	}
	index, err := closeIndex(matches, other.frame)
	if noMatch(err) {
		return nil
	}
	if err := s.h.Driver.pressAt(pid, "AXButton", "close", index); noMatch(err) {
		return nil
	} else if err != nil {
		return err
	}
	fmt.Fprintf(s.w, "PRESS %s close of %q index=%d\n", s.since(), strings.Join(other.texts, " "), index)
	pressed := s.h.clock.Now()
	shown := s.h.waitUntil(barStudyShown, func() bool {
		state, _, err = s.read(pid, "after-close")
		return err != nil || (state.debugger && state.cancel)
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
// from the first attached read.
func (s *study) printWorker(restarts int) {
	for n := 0; n <= restarts; n++ {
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

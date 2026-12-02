//go:build lbatest

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/gate/internal/axtree"
)

// This file holds the answers of a person (#360, decision D7): the watcher that reads
// the window of the scratch Chrome every 500 ms while a client runs (and, after it
// ended, while a click waits for its check: stop), clicks the answers that the task
// lists, and writes answers.jsonl; the reader of the tab group headers of a pair run
// (groups.jsonl); and the cleanup after a run.

const (
	watchPoll    = 500 * time.Millisecond
	goneWait     = 5 * time.Second  // A prompt that still shows this long after a click with exit 0 did not take it.
	clickFails   = 2                // A click that fails or does not take this many times makes the run void.
	settleMax    = 20 * time.Second // The most time of the reads after stop.
	cleanupTries = 5                // The most Decline clicks of the cleanup.
	roleButton   = "AXButton"
	uidriveGuard = 3 // The exit code of uidrive when its focus guard refuses.
	uidriveNone  = 4 // The exit code of uidrive with no match.
	darkEnd      = 3 // After stop, this many reads in a row with no window end the reads.
)

// The kinds of a prompt or an alert, and the full names of the buttons that show
// them. The M2.2 rows use these names (cc3.json, cc6.json, cc2.json, cc9.json).
const (
	kindSite      = "site"
	kindProtected = "protected"
	kindDownload  = "download"
	kindHandover  = "handover"

	nameAllowDownload = "Allow download"
	nameAllowOnce     = "Allow once"
	nameDone          = "Done"
	nameAllow         = "Allow"
	nameDecline       = "Decline"
)

// answerLine is one line of answers.jsonl. Click is nil and Exit is left out for the
// first sight of a prompt that gets no answer. Retry is true for a click on a prompt
// that an earlier click with exit 0 did not take (#437).
type answerLine struct {
	TS      float64 `json:"ts"`
	Prompt  string  `json:"prompt"`
	Click   *string `json:"click"`
	SeenTS  float64 `json:"seen_ts"`
	Exit    *int    `json:"exit,omitempty"`
	Cleanup bool    `json:"cleanup"`
	Retry   bool    `json:"retry"`
}

// groupsLine is one line of groups.jsonl: the tab group headers of one read.
type groupsLine struct {
	TS      float64  `json:"ts"`
	Headers []string `json:"headers"`
}

// epoch is a time in the form of the audit ts, so the times of answers.jsonl and
// groups.jsonl compare with those of the audit file.
func epoch(t time.Time) float64 { return audit.Stamp(t) }

// promptScopes are the scopes of a prompt, the prompt window first: with the side
// panel open, a prompt can show there too.
var promptScopes = []string{"window", "panel"}

// buttonNames returns, for each scope of promptScopes, the full texts of its buttons.
// A text counts as a whole: uidrive selects by a prefix, so the kind compares the
// full text.
func buttonNames(rows []axtree.Row) map[string]map[string]bool {
	scopes := axtree.Scopes(rows)
	names := map[string]map[string]bool{}
	for i, r := range rows {
		if r.Role != roleButton || !slices.Contains(promptScopes, scopes[i]) {
			continue
		}
		if names[scopes[i]] == nil {
			names[scopes[i]] = map[string]bool{}
		}
		for _, text := range r.Texts {
			names[scopes[i]][text] = true
		}
	}
	return names
}

// promptKinds returns the kinds of the prompts that show, each with its scope, the
// prompt window before the panel: "Allow download" is a download prompt, "Allow once"
// a site prompt, "Done" a handover alert, and "Allow" with neither of the first two a
// protected prompt. A protected prompt also has "Decline" in its scope, which a line
// of Categories in the panel, with its own button "Allow", has not.
func promptKinds(rows []axtree.Row) map[string]string {
	names := buttonNames(rows)
	kinds := map[string]string{}
	first := func(kind string, has func(map[string]bool) bool) {
		for _, scope := range promptScopes {
			if has(names[scope]) {
				kinds[kind] = scope
				return
			}
		}
	}
	first(kindDownload, func(n map[string]bool) bool { return n[nameAllowDownload] })
	first(kindSite, func(n map[string]bool) bool { return n[nameAllowOnce] })
	first(kindHandover, func(n map[string]bool) bool { return n[nameDone] })
	if kinds[kindDownload] == "" && kinds[kindSite] == "" {
		first(kindProtected, func(n map[string]bool) bool { return n[nameAllow] && n[nameDecline] })
	}
	return kinds
}

// headerForm finds a tab group title in the text of a header (extension/src/group.ts:
// "agent · <name>" and "disconnected · <name>"). A client name has no space.
var headerForm = regexp.MustCompile(`(agent|disconnected) · ([^ ]+)`)

// groupHeaders returns the tab group headers of a read, sorted, each once. A header
// is an AXTabGroup; on Chrome 158 it is an outer and an inner node with the same text
// (test/gate/README.md, "The group header on Chrome 158"). A tab, whose text says
// "Part of group ...", is no header.
func groupHeaders(rows []axtree.Row) []string {
	headers := []string{}
	for _, r := range rows {
		if r.Role != "AXTabGroup" {
			continue
		}
		for _, text := range r.Texts {
			if m := headerForm.FindStringSubmatch(text); m != nil {
				h := m[1] + " · " + m[2]
				if !slices.Contains(headers, h) {
					headers = append(headers, h)
				}
			}
		}
	}
	slices.Sort(headers)
	return headers
}

// pending is one entry of answers with the count of prompts that it still answers.
type pending struct {
	a     Answer
	left  int
	fails int
}

// showing is the state of one kind: whether it showed in the last read, the time of
// the first sight of this showing, and, after a click with exit 0, the entry of that
// click and the identity of its prompt until a read shows that the prompt went: id
// (promptID) and win (promptWindow). wantGone is the time of that click: a read of the
// same prompt within goneWait takes no click. It is zero after a click again that
// failed, so the next read clicks. readAt is the time of the read on which that click
// was made (newCall).
type showing struct {
	visible  bool
	seen     time.Time
	scope    string
	owed     *pending
	id       string
	win      string
	wantGone time.Time
	readAt   time.Time
}

// watcher reads the window of the scratch Chrome while the clients of a run live, and
// after stop while a click waits for its check. It clicks the answers of the task and
// writes answers.jsonl, and for a pair run the headers of each read to groups.jsonl.
// Only its goroutine touches its state until stop returns.
type watcher struct {
	s       *session
	entries []*pending
	kinds   map[string]*showing
	answers string // answers.jsonl
	groups  string // groups.jsonl, or "" with no group read

	stopCh chan struct{}
	done   chan struct{}
	once   sync.Once
	failed chan struct{} // Closed when an answer failed two times: the clients stop.
	noted  map[string]bool

	failText string // answer failed: ..., after clickFails failed clicks of one entry.
	logged   bool   // A failed write of a line is logged once.
	dark     int    // The reads in a row that gave no window.
}

// newWatcher makes the watcher of a run folder. groups adds groups.jsonl.
func (s *session) newWatcher(dir string, answers []Answer, groups bool) *watcher {
	w := &watcher{s: s, kinds: map[string]*showing{}, answers: filepath.Join(dir, "answers.jsonl"),
		stopCh: make(chan struct{}), done: make(chan struct{}), failed: make(chan struct{}), noted: map[string]bool{}}
	for _, a := range answers {
		w.entries = append(w.entries, &pending{a: a, left: a.times()})
	}
	if groups {
		w.groups = filepath.Join(dir, "groups.jsonl")
	}
	return w
}

// start runs the reads in a goroutine, the first one at once. After stop, a read gives
// no new answer, and the reads end when settled says so.
func (w *watcher) start() {
	go func() {
		defer close(w.done)
		stopCh := w.stopCh
		var stopAt time.Time
		for {
			if !w.poll(stopCh == nil) {
				return
			}
			select {
			case <-stopCh:
				stopCh, stopAt = nil, time.Now()
			case <-time.After(watchPoll):
			}
			if stopCh == nil && w.settled(stopAt) {
				return
			}
		}
	}()
}

// settled reports, after stop at stopAt, whether the reads can end: no prompt waits for
// the check of a click, settleMax passed, the last darkEnd reads gave no window (Chrome
// is gone), or the runner stops.
func (w *watcher) settled(stopAt time.Time) bool {
	if time.Since(stopAt) > settleMax || w.dark >= darkEnd || w.s.r.stopping() {
		return true
	}
	for _, st := range w.kinds {
		if st.owed != nil {
			return false
		}
	}
	return true
}

// cancel is the channel that closes when an answer failed, or nil with no watcher.
func (w *watcher) cancel() <-chan struct{} {
	if w == nil {
		return nil
	}
	return w.failed
}

// stop ends the reads and waits for the goroutine. A click can land as a client ends,
// and its check comes goneWait later (#437): so after stop the reads go on while a
// prompt that got a click with exit 0 still shows, with no new answer, until it goes,
// a click again takes it, or its clicks run out (settled). With no such prompt they
// end after the read that runs. stop can run more than once. The state of the
// watcher, failText too, is the caller's after stop.
func (w *watcher) stop() {
	if w == nil {
		return
	}
	w.once.Do(func() { close(w.stopCh) })
	<-w.done
}

// darkRows: a list of this many rows or less read no window (cc1_dump of
// m1_chrome.sh; gaterun has the same value).
const darkRows = 2

// readWindow reads the window of the scratch Chrome once. out is the text of the read;
// ok is false when the read gives no window.
func (s *session) readWindow() (rows []axtree.Row, out string, ok bool) {
	out, code, err := s.uidrive("list")
	if err != nil || code != 0 {
		return nil, out, false
	}
	rows = axtree.ParseDump(out)
	return rows, out, len(rows) > darkRows
}

// writeHeaders writes the tab group headers of a read to groups.jsonl, if the watcher
// has that file, and returns them.
func (w *watcher) writeHeaders(rows []axtree.Row) []string {
	headers := groupHeaders(rows)
	if w.groups != "" {
		w.appendLine(w.groups, groupsLine{TS: epoch(time.Now()), Headers: headers})
	}
	return headers
}

// poll reads the window once, writes the headers, and answers the prompts that show.
// A prompt that still shows goneWait after a click with exit 0, with the same identity,
// gets the same answer again, with no new use of times (again); that click counts as
// one that did not take, unless a call again after a give-up met it (notTaken).
// settling (after end) gives no new answer. It returns false when the watcher must
// stop: an answer failed two times.
func (w *watcher) poll(settling bool) bool {
	readAt := time.Now()
	rows, _, ok := w.s.readWindow()
	if !ok {
		w.dark++
		return true
	}
	w.dark = 0
	w.writeHeaders(rows)
	shown := promptKinds(rows)
	for _, kind := range answerPrompts {
		st := w.kinds[kind]
		if st == nil {
			st = &showing{}
			w.kinds[kind] = st
		}
		scope, on := shown[kind]
		now := time.Now()
		if !on {
			*st = showing{}
			continue
		}
		if st.owed != nil {
			switch {
			case promptID(rows, scope, st.owed.a.Click) != st.id:
				*st = showing{} // Another prompt of the kind: the answered one went.
			case !st.wantGone.IsZero() && now.Sub(st.wantGone) < goneWait:
				continue // The answered prompt can still show for a moment.
			case w.newWindow(st, rows):
				*st = showing{} // The same texts in a new prompt window: a new prompt.
			default:
				if !w.again(kind, st, rows, readAt) {
					return false
				}
				continue
			}
		}
		if settling {
			continue
		}
		if !st.visible {
			st.visible, st.seen, st.scope = true, now, scope
		}
		e := w.next(kind)
		if e == nil {
			// One line for the first sight of a kind that gets no answer.
			if !w.noted[kind] {
				w.noted[kind] = true
				w.appendLine(w.answers, answerLine{TS: epoch(now), Prompt: kind, SeenTS: epoch(st.seen)})
			}
			continue
		}
		if now.Before(st.seen.Add(time.Duration(e.a.afterMS()) * time.Millisecond)) {
			continue
		}
		win := w.s.promptWindow(rows, st.scope) // Before the click: a click that takes can close the window.
		code, gone := w.press(kind, st, e, rows, false)
		switch {
		case gone:
			st.visible = false // The control went away between the read and the click: a new read decides.
		case code == 0:
			e.left--
			st.owed, st.id, st.win, st.wantGone, st.readAt = e, promptID(rows, st.scope, e.a.Click), win, time.Now(), readAt
		default:
			st.visible = false // A new read decides, with its own wait.
			if !w.miss(e, fmt.Sprintf("uidrive click-on %q in %s exited with %d", e.a.Click, st.scope, code)) {
				return false
			}
		}
	}
	return true
}

// press clicks the answer of e in the scope of st and writes its line, but for a
// button that went away between the read and the click (gone).
func (w *watcher) press(kind string, st *showing, e *pending, rows []axtree.Row, retry bool) (code int, gone bool) {
	code, gone = clickButton(w.s, rows, st.scope, e.a.Click)
	if !gone {
		click := e.a.Click
		w.appendLine(w.answers, answerLine{TS: epoch(time.Now()), Prompt: kind, Click: &click, SeenTS: epoch(st.seen), Exit: &code, Retry: retry})
	}
	return code, gone
}

// miss counts a click of e that failed or did not take. At clickFails of them the
// answer failed: the run is void with the text "answer failed: <why>, <n> times", and
// miss returns false.
func (w *watcher) miss(e *pending, why string) bool {
	e.fails++
	if e.fails < clickFails {
		return true
	}
	w.failText = fmt.Sprintf("answer failed: %s, %d times", why, e.fails)
	close(w.failed)
	return false
}

// again clicks the answer of st.owed one more time on its prompt, which still shows
// (#437): goneWait after a click with exit 0, or at the next read after a click again
// that failed. The answer uses no new times. Each click with exit 0 that did not take
// (notTaken) and each failed click counts in fails, and clickFails of them make the run
// void. readAt is the time of the read of rows. It returns false when the watcher must
// stop.
func (w *watcher) again(kind string, st *showing, rows []axtree.Row, readAt time.Time) bool {
	e := st.owed
	if !st.wantGone.IsZero() && !w.notTaken(kind, st, time.Now()) {
		return false
	}
	st.wantGone = time.Time{}
	code, gone := w.press(kind, st, e, rows, true)
	switch {
	case gone: // The control went away between the read and the click: a new read decides.
	case code == 0:
		st.wantGone, st.readAt = time.Now(), readAt
	default:
		return w.miss(e, fmt.Sprintf("uidrive click-on %q in %s exited with %d", e.a.Click, st.scope, code))
	}
	return true
}

// notTaken counts the click with exit 0 of st.owed, whose prompt still shows at now with
// the same identity, as a click that did not take, unless a call again after a give-up
// met that click (newCall, #453). It returns false when the watcher must stop.
func (w *watcher) notTaken(kind string, st *showing, now time.Time) bool {
	e := st.owed
	if s := w.newCall(kind, st, now); s != nil {
		w.s.logf("answer: the click on %q in %s met the call again %s (audit start at %.3f): no miss", e.a.Click, st.scope, s.ID, s.TS)
		return true
	}
	return w.miss(e, fmt.Sprintf("the %s prompt still showed %s after a click on %q in %s", kind, goneWait, e.a.Click, st.scope))
}

// newCall returns the start line of the live audit file (auditFile) of a call again
// after a give-up of a prompt of kind (retryStart) from pressSettle before the read of
// the click of st to now, or nil with none or with no audit file that reads. Such a
// call joins the open prompt of its key as a new waiter, and the block then takes no
// press for 500 ms again (delayKey and PRESS_DELAY_MS of extension/src/prompt_view.ts),
// or, when the click took the prompt first, it opens a new prompt with the same texts,
// also in the same window. The window cannot tell these apart; the start line can.
func (w *watcher) newCall(kind string, st *showing, now time.Time) *auditRec {
	file, err := auditFile(w.s.root)
	if err != nil {
		return nil
	}
	lines, why := readAuditRecs(file)
	if why != "" {
		return nil
	}
	return retryStart(lines, kind, epoch(st.readAt.Add(-pressSettle)), epoch(now))
}

// retryStart returns the first start line with a ts from from to to of a call that sends
// a call again after a give-up: an earlier start line has its target (sameTarget), and
// the end line of that call is the give-up form (gaveUp) of a prompt of kind (ruleKind)
// and comes before it. It is nil with none.
func retryStart(lines []auditRec, kind string, from, to float64) *auditRec {
	for k := range lines {
		s := &lines[k]
		if s.Event != audit.EventStart || s.TS < from || s.TS > to {
			continue
		}
		for j := range lines[:k] {
			e := &lines[j]
			if e.Event != audit.EventEnd || !gaveUp(e) || ruleKind(e.Rules) != kind || e.TS > s.TS {
				continue
			}
			if first := lineOf(lines, audit.EventStart, e.ID); first != nil && sameTarget(first, s) {
				return s
			}
		}
	}
	return nil
}

// ruleKind returns the kind of the prompt of the rules of an end line: a site prompt has
// the rule site, a download prompt the rule download, a tab_add prompt the rule tab_add,
// and a protected prompt the other rules.
func ruleKind(rules []string) string {
	switch {
	case slices.Contains(rules, proto.RuleSite):
		return kindSite
	case slices.Contains(rules, proto.RuleDownload):
		return kindDownload
	case slices.Contains(rules, proto.RuleTabAdd):
		return proto.PromptTabAdd
	}
	return kindProtected
}

// newWindow reports whether a prompt with the texts of the answered one shows in
// another prompt window than the one that the click had. The window closes when its
// last prompt goes, and the next prompt opens a new one, so two prompts with the same
// texts (a site prompt that asks again at the next call, a second handover alert with
// the same reason) differ by the id of their window, also with no read between. An id
// that a read of the windows cannot give tells nothing.
func (w *watcher) newWindow(st *showing, rows []axtree.Row) bool {
	if st.win == "" {
		return false
	}
	now := w.s.promptWindow(rows, st.scope)
	return now != "" && now != st.win
}

// windowLine is one line of uidrive windows.
var windowLine = regexp.MustCompile(`^id=(\d+) x=(-?[\d.]+) y=(-?[\d.]+) w=(-?[\d.]+) h=(-?[\d.]+) `)

// promptWindow returns the id of the prompt window of a read (uidrive windows,
// windowOf). It is "" for another scope than window, and when uidrive fails.
func (s *session) promptWindow(rows []axtree.Row, scope string) string {
	if scope != "window" {
		return ""
	}
	in := axtree.InScope(rows, "window") // The first row of the scope is its AXWindow.
	if len(in) == 0 {
		return ""
	}
	out, code, err := s.uidrive("windows")
	if err != nil || code != 0 {
		return ""
	}
	return windowOf(rows[in[0]].Frame, out)
}

// windowOf returns the id of the window of a uidrive windows list whose bounds are the
// frame "x,y,w,h" of an AXWindow, within 1 point, or "" with none.
func windowOf(frame, list string) string {
	var want [4]float64
	if n, _ := fmt.Sscanf(frame, "%g,%g,%g,%g", &want[0], &want[1], &want[2], &want[3]); n != 4 {
		return ""
	}
	for _, line := range strings.Split(list, "\n") {
		m := windowLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		same := true
		for k := range want {
			v, _ := strconv.ParseFloat(m[k+2], 64)
			same = same && math.Abs(v-want[k]) <= 1
		}
		if same {
			return m[1]
		}
	}
	return ""
}

// The texts of a prompt block that change while the same prompt shows
// (extension/src/prompt_kinds_view.ts): the mark of a client that ended, which the
// download prompt adds, and the queue line, which comes and goes with other prompts.
const exitedMark = " (exited)"

var queueText = regexp.MustCompile(`^Request \d+ of \d+$`)

// promptID is the identity of the prompt of a button: the scope and the texts of the
// block that holds the first button of the scope with the full text name (firstIndex),
// with exitedMark and queueText left out. The block is the nearest node above the
// button whose rows hold a text of a node that is no button and is in no button, so a
// row of buttons alone is no block. Two prompts of one kind differ by their texts (the
// file, the action, the site), also when the second shows in the place of the first
// with no read between; newWindow tells apart two with the same texts. The ID is ""
// with no such button.
func promptID(rows []axtree.Row, scope, name string) string {
	_, at, ok := firstIndex(rows, scope, roleButton, name)
	if !ok {
		return ""
	}
	scopes := axtree.Scopes(rows)
	// sub returns the rows in the row i: the rows after it with a greater depth.
	sub := func(i int) []axtree.Row {
		end := i + 1
		for end < len(rows) && rows[end].Depth > rows[i].Depth {
			end++
		}
		return rows[i+1 : end]
	}
	// hasText reports whether the rows hold a text of a node that is no button and is
	// not in a button: Chrome can show the label of a button as a text node in it.
	hasText := func(list []axtree.Row) bool {
		in := -1 // The depth of the button that holds the row, or -1.
		for _, r := range list {
			if in >= 0 && r.Depth <= in {
				in = -1
			}
			switch {
			case in >= 0:
			case r.Role == roleButton:
				in = r.Depth
			case len(r.Texts) > 0:
				return true
			}
		}
		return false
	}
	block := at
	for i, depth := at-1, rows[at].Depth; i >= 0 && scopes[i] == scope; i-- {
		if rows[i].Depth >= depth {
			continue
		}
		block, depth = i, rows[i].Depth
		if hasText(sub(i)) {
			break
		}
	}
	var texts []string
	for _, r := range sub(block) {
		for _, text := range r.Texts {
			if !queueText.MatchString(text) {
				texts = append(texts, strings.ReplaceAll(text, exitedMark, ""))
			}
		}
	}
	return scope + "\n" + strings.Join(texts, "\n")
}

// next is the first entry of a kind with prompts left.
func (w *watcher) next(kind string) *pending {
	for _, e := range w.entries {
		if e.a.Prompt == kind && e.left > 0 {
			return e
		}
	}
	return nil
}

// clickButton clicks the button name of one scope, with the index of that button
// among all matches of the select of uidrive on this read (firstIndex). gone is true
// when the scope has no such button, at the read or at the click.
func clickButton(s *session, rows []axtree.Row, scope, name string) (code int, gone bool) {
	index, _, ok := firstIndex(rows, scope, roleButton, name)
	if !ok {
		s.logf("answer: no %s %q in %s", roleButton, name, scope)
		return 0, true
	}
	code, err := s.clickOn("--role", roleButton, "--name", name, "--index", strconv.Itoa(index))
	if err != nil {
		return -1, false
	}
	if code == uidriveNone {
		return code, true
	}
	return code, false
}

// firstIndex returns the --index of the first button of the scope whose text is the
// name, whole, among all rows that the select of uidrive matches, and the number of
// its row. uidrive selects by a prefix with no case, so the count takes each such row
// ("Allow" also selects "Allow once" and a line "Allow <category>"), and the pick
// takes the full text only. axtree.Find counts the same way, but it wants one match in
// the scope, and a queue of prompts can show two buttons of one name.
func firstIndex(rows []axtree.Row, scope, role, name string) (index, row int, ok bool) {
	scopes := axtree.Scopes(rows)
	for i, r := range rows {
		if !axtree.Named(r, role, name) {
			continue
		}
		if scopes[i] == scope && slices.Contains(r.Texts, name) {
			return index, i, true
		}
		index++
	}
	return 0, 0, false
}

// appendLine adds one JSON line to a file of the run.
func (w *watcher) appendLine(file string, v any) {
	if err := appendJSON(file, v); err != nil && !w.logged {
		w.logged = true
		w.s.logf("watcher: %v", err)
	}
}

func appendJSON(file string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readJSONL reads the lines of a JSON-lines file of the run that decode as T. A
// missing file has no line.
func readJSONL[T any](file string) []T {
	var list []T
	for _, raw := range readLines(file) {
		var v T
		if json.Unmarshal([]byte(raw), &v) == nil {
			list = append(list, v)
		}
	}
	return list
}

// readAnswers reads answers.jsonl of a run folder.
func readAnswers(dir string) []answerLine {
	return readJSONL[answerLine](filepath.Join(dir, "answers.jsonl"))
}

// cleanup runs after the clients of a run and their lba mcp ended, and after the file
// checks: while a download prompt shows, it clicks Decline (a download prompt stays
// after its client exits, row CC3-exit of M2.2), with a line of answers.jsonl for
// each click; then it removes each file in $chrome_home/Downloads, so that the file
// check of a later run reads no old file. It returns the count of removed files.
func (s *session) cleanup(dir string) (int, error) {
	if !s.chrome || s.home == "" || s.chromePid <= 0 {
		return 0, nil
	}
	for try := 0; try < cleanupTries; try++ {
		rows, _, ok := s.readWindow()
		if !ok {
			break
		}
		scope, on := promptKinds(rows)[kindDownload]
		if !on {
			break
		}
		seen := time.Now()
		time.Sleep(pressSettle) // A prompt takes no click for 500 ms.
		code, gone := clickButton(s, rows, scope, nameDecline)
		if gone {
			continue
		}
		click := nameDecline
		if err := appendJSON(filepath.Join(dir, "answers.jsonl"), answerLine{TS: epoch(time.Now()), Prompt: kindDownload,
			Click: &click, SeenTS: epoch(seen), Exit: &code, Cleanup: true}); err != nil {
			return 0, err
		}
		time.Sleep(watchPoll)
	}
	downloads := filepath.Join(s.home, "Downloads")
	entries, err := os.ReadDir(downloads)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(downloads, e.Name())); err != nil {
			return 0, err
		}
	}
	if left, err := os.ReadDir(downloads); err != nil || len(left) > 0 {
		return 0, fmt.Errorf("%s is not empty after the cleanup: %d entries, %v", downloads, len(left), err)
	}
	return len(entries), nil
}

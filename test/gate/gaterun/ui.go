//go:build lbatest

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This file holds the one caller of uidrive, the parse of its list, the scopes of a
// control, and each route of a ui step.
//
// uidrive does not tie a pid to the scratch run, so a wrong pid could reach the real
// Chrome. The pid of a ui comes only from takePid, and takePid gets only the output
// of scratch start, or the --pid of the verb seed. The runner sends no signal to a
// Chrome: a Chrome ends through scratch stop, or through its own Quit item.

const (
	uiLimit      = 60 * time.Second       // The limit of one uidrive call.
	uiPoll       = 500 * time.Millisecond // The time between two reads of the tree.
	controlWait  = 40 * time.Second       // The wait for a control before a click, as cc2_find.
	pressSettle  = 600 * time.Millisecond // A prompt takes no press for 500 ms (R8).
	buttonWait   = 15 * time.Second       // CC1_BUTTON_WAIT: the wait for the toolbar button.
	effectWait   = 10 * time.Second       // The wait for the proof of a route.
	quitWait     = 15 * time.Second       // The wait for the end of the pid after Quit.
	darkRows     = 2                      // A list of this many rows or less read no window.
	panelTitle   = "Local Browser Agent"  // The title of extension/panel.html.
	promptTitle  = "LBA"                  // The window title of the extension window.
	toolbarName  = "Local Browser Agent"  // The name of the toolbar button with no client.
	workerPage   = "chrome://serviceworker-internals"
	ungroupItem  = "Ungroup"
	ungroupSheet = "Ungroup Tab Group?"
	roleButton   = "AXButton"
	closePanelAX = "close side panel"
)

// The exit codes of uidrive.
const (
	uiOK      = 0
	uiError   = 1
	uiGuard   = 3
	uiNoMatch = 4
	uiMany    = 5
)

// ui drives the window of one scratch Chrome.
type ui struct {
	bin        string    // The folder of uidrive.
	pid        int       // The scratch Chrome. 0: none.
	log        io.Writer // Each call and its stderr.
	realBefore string    // The file with the real Chrome pids of the home, or "".
	extID      string    // The id of the extension, for worker_stop.
	clients    []string  // The client names of the row, for the toolbar button.
}

var plainPid = regexp.MustCompile(`^[1-9][0-9]*$`)

// takePid is the one place that sets a pid other than 0. It takes a plain pid only,
// and it refuses a pid that prepare recorded as a real Chrome.
func (u *ui) takePid(text string) error {
	text = strings.TrimSpace(text)
	if !plainPid.MatchString(text) {
		return fmt.Errorf("scratch gave no plain pid: %q", text)
	}
	pid, err := strconv.Atoi(text)
	if err != nil {
		return fmt.Errorf("scratch gave no plain pid: %q", text)
	}
	if u.realBefore != "" {
		data, err := os.ReadFile(u.realBefore)
		if err != nil {
			return fmt.Errorf("cannot read the real pids of the home: %w", err)
		}
		if slices.Contains(strings.Fields(string(data)), text) {
			return fmt.Errorf("the pid %s is a real Chrome of %s", text, u.realBefore)
		}
	}
	u.pid = pid
	return nil
}

// dropPid forgets the pid, after the Chrome ended.
func (u *ui) dropPid() { u.pid = 0 }

// uiResult is the result of one uidrive call.
type uiResult struct {
	out  string // stdout
	err  string // stderr
	code int
}

// exitErr is the error of a call that exited with a code that the caller does not
// take. what names the call.
func (r uiResult) exitErr(what string) error {
	return fmt.Errorf("%s exited with %d: %s", what, r.code, strings.TrimSpace(r.err))
}

// run is the one caller of uidrive. It puts the pid after each verb but check, which
// reads the lock of the session and names no pid. It refuses a pid of 0.
func (u *ui) run(verb string, args ...string) (uiResult, error) {
	argv := []string{verb}
	if verb != "check" {
		if u.pid <= 0 {
			return uiResult{}, fmt.Errorf("uidrive %s with no pid of a scratch Chrome", verb)
		}
		argv = append(argv, strconv.Itoa(u.pid))
	}
	argv = append(argv, args...)
	ctx, cancel := context.WithTimeout(context.Background(), uiLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(u.bin, "uidrive"), argv...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := uiResult{out: stdout.String(), err: stderr.String()}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		err = fmt.Errorf("uidrive %s did not end in %s", verb, Duration(uiLimit))
	case errors.As(err, &exit):
		res.code, err = exit.ExitCode(), nil
	case err != nil:
		err = fmt.Errorf("uidrive %s: %w", verb, err)
	}
	if u.log != nil {
		note := fmt.Sprintf("exit %d", res.code)
		if err != nil {
			note = err.Error()
		}
		fmt.Fprintf(u.log, "uidrive %s: %s\n%s", strings.Join(argv, " "), note, res.err)
	}
	return res, err
}

// must runs one uidrive call that has to exit 0.
func (u *ui) must(verb string, args ...string) (string, error) {
	res, err := u.run(verb, args...)
	if err != nil {
		return "", err
	}
	if res.code != uiOK {
		return "", res.exitErr("uidrive " + verb + " " + strings.Join(args, " "))
	}
	return res.out, nil
}

// locked reads the lock of the session. A read that fails is no lock.
func (u *ui) locked() bool {
	res, err := u.run("check")
	return err == nil && strings.Contains(res.out, "screen_locked=true")
}

// axRow is one line of a uidrive list.
type axRow struct {
	role  string
	depth int
	texts []string // AXTitle, AXDescription, AXValue, and AXHelp, those that the node has.
	frame string   // "x,y,w,h", or "".
	raw   string   // The line after its number.
}

var (
	axLine  = regexp.MustCompile(`^\[\d+\] (role=(\S+) depth=(\d+)(.*))$`)
	axFrame = regexp.MustCompile(` frame=(-?\d+,-?\d+,-?\d+,-?\d+)$`)
	// The text fields of a line, in the order of uidrive.
	axFields = []string{` AXTitle="`, ` AXDescription="`, ` AXValue="`, ` AXHelp="`}
)

// parseDump reads a uidrive list. A line has the form
// [n] role=<role> depth=<d> AXTitle="…" AXDescription="…" AXValue="…" AXHelp="…" frame=x,y,w,h,
// with only the fields that the node has. uidrive cuts each text at 200 characters.
func parseDump(out string) []axRow {
	var rows []axRow
	for _, line := range strings.Split(out, "\n") {
		m := axLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		row := axRow{raw: m[1], role: m[2]}
		row.depth, _ = strconv.Atoi(m[3])
		rest := m[4]
		if f := axFrame.FindStringSubmatch(rest); f != nil {
			row.frame = f[1]
			rest = strings.TrimSuffix(rest, f[0])
		}
		// Each field ends at the next field or at the end of the line. A quote
		// inside a text is not escaped, so the end is not the first quote.
		type span struct{ start, end int }
		var spans []span
		at := 0
		for _, field := range axFields {
			i := strings.Index(rest[at:], field)
			if i < 0 {
				continue
			}
			if len(spans) > 0 {
				spans[len(spans)-1].end = at + i
			}
			at += i + len(field)
			spans = append(spans, span{at, len(rest)})
		}
		for _, s := range spans {
			row.texts = append(row.texts, strings.TrimSuffix(rest[s.start:s.end], `"`))
		}
		rows = append(rows, row)
	}
	return rows
}

// isPromptWindow reports whether a row is the extension window. Chrome adds the
// profile name to its title: "LBA - Your Chrome".
func isPromptWindow(r axRow) bool {
	if r.role != "AXWindow" || len(r.texts) == 0 {
		return false
	}
	return r.texts[0] == promptTitle || strings.HasPrefix(r.texts[0], promptTitle+" - ")
}

// scopes returns the scope of each row: window for the extension window and all in
// it, panel for the web area of the side panel and all in it, page for any other web
// area and all in it, and chrome for the rest. The rows in a row are the rows that
// follow it with a greater depth.
func scopes(rows []axRow) []string {
	out := make([]string, len(rows))
	type holder struct {
		depth int
		scope string
	}
	var stack []holder
	for i, r := range rows {
		for len(stack) > 0 && stack[len(stack)-1].depth >= r.depth {
			stack = stack[:len(stack)-1]
		}
		scope := "chrome"
		if len(stack) > 0 {
			scope = stack[len(stack)-1].scope
		}
		switch {
		case scope == "window":
		case isPromptWindow(r):
			scope = "window"
		case r.role == "AXWebArea" && len(r.texts) > 0 && r.texts[0] == panelTitle:
			scope = "panel"
		case r.role == "AXWebArea" && scope == "chrome":
			scope = "page"
		}
		out[i] = scope
		stack = append(stack, holder{r.depth, scope})
	}
	return out
}

// inScope returns the numbers of the rows of one scope.
func inScope(rows []axRow, in string) []int {
	var list []int
	for i, scope := range scopes(rows) {
		if scope == in {
			list = append(list, i)
		}
	}
	return list
}

// scopeTexts returns each text of one scope. ok is false when the list has no row of
// the scope.
func scopeTexts(rows []axRow, in string) (texts []string, ok bool) {
	for _, i := range inScope(rows, in) {
		ok = true
		texts = append(texts, rows[i].texts...)
	}
	return texts, ok
}

// named reports whether a row has the role and a text that starts with name, with no
// case, as the --role and --name select of uidrive matches.
func named(r axRow, role, name string) bool {
	if r.role != role {
		return false
	}
	name = strings.ToLower(name)
	for _, text := range r.texts {
		if strings.HasPrefix(strings.ToLower(text), name) {
			return true
		}
	}
	return false
}

// dump reads the whole tree of the window. A list of 2 rows or less read no window,
// so it is no evidence (cc1_dump of m1_chrome.sh).
func (u *ui) dump() ([]axRow, string, error) {
	out, err := u.must("list")
	if err != nil {
		return nil, "", err
	}
	rows := parseDump(out)
	if len(rows) <= darkRows {
		return nil, out, fmt.Errorf("the list has %d rows: a tree with no window is no evidence", len(rows))
	}
	return rows, out, nil
}

// errNoControl means that the scope has no such control now. A wait goes on.
var errNoControl = errors.New("no such control")

// find wants one row of the scope with the role and the name. It returns the place of
// that row among all rows of the list that match the role and the name. That number
// is the --index of a click or a press, because uidrive counts its matches in the
// order of the list.
func find(rows []axRow, in, role, name string) (index int, row axRow, err error) {
	scope := scopes(rows)
	count, found := 0, 0
	for i, r := range rows {
		if !named(r, role, name) {
			continue
		}
		if scope[i] == in {
			found++
			index, row = count, r
		}
		count++
	}
	switch found {
	case 0:
		return 0, axRow{}, fmt.Errorf("%w: no %s %q in %s", errNoControl, role, name, in)
	case 1:
		return index, row, nil
	}
	return 0, axRow{}, fmt.Errorf("%d controls %s %q in %s", found, role, name, in)
}

// locate reads the tree, finds the control, and checks that the select of uidrive
// gives the same row at that index. The tree can change between the two reads, so it
// reads again, at most three times.
func (u *ui) locate(in, role, name string) (int, error) {
	var last error
	for try := 0; try < 3; try++ {
		rows, _, err := u.dump()
		if err != nil {
			return 0, err
		}
		index, row, err := find(rows, in, role, name)
		if err != nil {
			return 0, err
		}
		res, err := u.run("list", "--role", role, "--name", name, "--index", strconv.Itoa(index))
		if err != nil {
			return 0, err
		}
		if res.code == uiOK && strings.TrimSpace(res.out) == fmt.Sprintf("[%d] %s", index, row.raw) {
			return index, nil
		}
		last = fmt.Errorf("the %s %q moved in the list between two reads", role, name)
		time.Sleep(uiPoll)
	}
	return 0, last
}

// until reads the window every 500 ms until the read is true, at most limit.
func until(limit time.Duration, read func() (bool, error)) (bool, error) {
	return pollEvery(uiPoll, limit, read)
}

// pollEvery runs a read every interval until it is true or fails, at most limit. The
// first read runs at once.
func pollEvery(interval, limit time.Duration, read func() (bool, error)) (bool, error) {
	end := time.Now().Add(limit)
	for {
		ok, err := read()
		if ok || err != nil {
			return ok, err
		}
		if !time.Now().Before(end) {
			return false, nil
		}
		time.Sleep(interval)
	}
}

// waitControl waits until the scope has the control, or with gone until it has none.
func (u *ui) waitControl(in, role, name string, gone bool, limit time.Duration) error {
	var last error
	ok, err := until(limit, func() (bool, error) {
		rows, _, err := u.dump()
		if err != nil {
			last = err
			return false, nil // A new window can have no tree for a moment.
		}
		_, _, err = find(rows, in, role, name)
		last = err
		if gone {
			return errors.Is(err, errNoControl), nil
		}
		return err == nil, nil
	})
	if err != nil {
		return err
	}
	if !ok {
		if gone && last == nil {
			return fmt.Errorf("the %s %q is still in %s after %s", role, name, in, Duration(limit))
		}
		return fmt.Errorf("after %s: %v", Duration(limit), last)
	}
	return nil
}

// activate brings the scratch Chrome to the front. Exit 3 is no failure here: the key
// or the click that comes next has its own guards, and they decide (cc2_activate).
func (u *ui) activate() error {
	res, err := u.run("activate")
	if err != nil {
		return err
	}
	if res.code != uiOK && res.code != uiGuard {
		return res.exitErr("uidrive activate")
	}
	return nil
}

// guarded runs a click or a key. If the focus guard refuses, the usual cause is
// another app in front, so the scratch Chrome comes forward one time and the call
// runs again (cc2_click).
func (u *ui) guarded(verb string, args ...string) (uiResult, error) {
	res, err := u.run(verb, args...)
	if err != nil || res.code != uiGuard {
		return res, err
	}
	if err := u.activate(); err != nil {
		return res, err
	}
	return u.run(verb, args...)
}

// clickFirst clicks one control by its role and name, with no scope. With more than
// one match it clicks the first, and the caller checks the outcome, so a wrong pick
// fails the step (cc2_act). The pairing and the seed use it.
func (u *ui) clickFirst(role, name string) error {
	args := []string{"--role", role, "--name", name}
	res, err := u.guarded("click-on", args...)
	if err == nil && res.code == uiMany {
		res, err = u.guarded("click-on", append(args, "--index", "0")...)
	}
	if err != nil {
		return err
	}
	if res.code != uiOK {
		return res.exitErr("uidrive click-on " + name)
	}
	return nil
}

// clickOn clicks the control of a select that names one control. A button of a web
// page takes no press: AXPress fires no event in the page.
func (u *ui) clickOn(name string, args ...string) error {
	res, err := u.guarded("click-on", args...)
	if err != nil {
		return err
	}
	if res.code != uiOK {
		return res.exitErr("uidrive click-on " + name)
	}
	return nil
}

// shows reports whether a select has a match now.
func (u *ui) shows(args ...string) (bool, error) {
	res, err := u.run("list", args...)
	if err != nil {
		return false, err
	}
	return res.code == uiOK, nil
}

var noMatchNodes = regexp.MustCompile(`uidrive: no match in (\d+) nodes`)

// absent reports whether a select has no match on a tree with a window. A tool error
// and a walk of 2 nodes or less are no evidence that the control is gone.
func (u *ui) absent(args ...string) (bool, error) {
	res, err := u.run("list", args...)
	if err != nil {
		return false, err
	}
	if res.code != uiNoMatch {
		return false, nil
	}
	m := noMatchNodes.FindStringSubmatch(res.err)
	if m == nil {
		return false, nil
	}
	nodes, _ := strconv.Atoi(m[1])
	return nodes > darkRows, nil
}

// click clicks a named control of one scope.
func (u *ui) click(in, role, name string) error {
	role = cmp.Or(role, roleButton)
	switch in {
	case "menu":
		return u.clickMenu(name)
	case "panel", "window":
		// The control can come late, and the buttons of a prompt take no press for
		// 500 ms after the block shows.
		if err := u.waitControl(in, role, name, false, controlWait); err != nil {
			return err
		}
		time.Sleep(pressSettle)
	}
	index, err := u.locate(in, role, name)
	if err != nil {
		return err
	}
	args := []string{"--role", role, "--name", name, "--index", strconv.Itoa(index)}
	if in == "chrome" {
		// A control of Chrome's own window takes a press, and a press needs no guard.
		_, err := u.must("press", args...)
		return err
	}
	return u.clickOn(name, args...)
}

// toolbar runs one action on the toolbar button of the extension. With a client, the
// name of the button holds one line for each client, and else it is the name of the
// extension, so it tries both (cc4_toolbar of test/acceptance/m2/cc4.sh). ok lists
// the exit codes that count as done.
func (u *ui) toolbar(action string, ok ...int) error {
	selects := [][]string{}
	for _, client := range u.clients {
		selects = append(selects, []string{"--contains", client + ":"})
	}
	selects = append(selects, []string{"--name", toolbarName})
	end := time.Now().Add(buttonWait)
	for {
		for _, sel := range selects {
			args := append([]string{"--role", "AXPopUpButton"}, sel...)
			args = append(args, "--index", "0")
			if action != "" {
				args = append(args, "--action", action)
			}
			res, err := u.run("press", args...)
			if err != nil {
				return err
			}
			if res.code == uiNoMatch {
				continue
			}
			if slices.Contains(ok, res.code) {
				return nil
			}
			return res.exitErr("uidrive press on the toolbar button")
		}
		if !time.Now().Before(end) {
			return fmt.Errorf("no toolbar button after %s: the pin or the AX name failed", Duration(buttonWait))
		}
		time.Sleep(time.Second)
	}
}

// clickMenu presses one item of the menu of the toolbar button. AXShowMenu can exit 1
// with AXError -25204 and open the menu all the same, so exit 0 and 1 both go on, and
// the press of the item is the proof (cc4_menu).
func (u *ui) clickMenu(name string) error {
	if err := u.toolbar("AXShowMenu", uiOK, uiError); err != nil {
		return err
	}
	var last uiResult
	ok, err := until(controlWait, func() (bool, error) {
		res, err := u.run("press", "--role", "AXMenuItem", "--name", name)
		last = res
		return err == nil && res.code != uiNoMatch, err
	})
	if err != nil {
		return err
	}
	if !ok || last.code != uiOK {
		return last.exitErr(fmt.Sprintf("uidrive press of the menu item %q", name))
	}
	return nil
}

// key sends one key to the scratch Chrome.
func (u *ui) key(keys string) error {
	if err := u.activate(); err != nil {
		return err
	}
	_, err := u.must("key", keys)
	return err
}

// hasPanel reports whether the tree has the web area of the side panel.
func (u *ui) hasPanel() (bool, error) {
	rows, _, err := u.dump()
	if err != nil {
		return false, nil // A read with no window is no answer yet.
	}
	return len(inScope(rows, "panel")) > 0, nil
}

// panelOpen presses the toolbar button. The proof is the web area of the panel.
func (u *ui) panelOpen() error {
	if err := u.toolbar("", uiOK); err != nil {
		return err
	}
	ok, err := until(effectWait, u.hasPanel)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no web area %q after the press of the toolbar button", panelTitle)
	}
	return nil
}

// panelClose presses the toolbar button again. The panel is gone when no line names
// its close button, and the slide is over when a second read has the same lines and
// frames (cc1_panel_gone).
func (u *ui) panelClose() error {
	if err := u.toolbar("", uiOK); err != nil {
		return err
	}
	before := ""
	ok, err := until(effectWait, func() (bool, error) {
		_, out, err := u.dump()
		if err != nil {
			return false, nil
		}
		same := out == before
		before = out
		return same && !strings.Contains(strings.ToLower(out), closePanelAX), nil
	})
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the side panel did not close after the press of the toolbar button")
	}
	return nil
}

// windowCount returns the count of the windows of the pid that are on the screen.
func (u *ui) windowCount() (int, error) {
	out, err := u.must("windows")
	if err != nil {
		return 0, err
	}
	return strings.Count(out, "layer=0 onscreen=true"), nil
}

// frontWindow returns the id of the front window, which uidrive windows lists first,
// or "".
func (u *ui) frontWindow() (string, error) {
	out, err := u.must("windows")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "layer=0 onscreen=true") {
			id, _, _ := strings.Cut(line, " ")
			return id, nil
		}
	}
	return "", nil
}

// windowClose closes the extension window, or with front the Chrome window in front,
// by the item Close Window of the menu bar. The proof is one window less, and for
// the extension window also no such window in the tree.
func (u *ui) windowClose(front bool) error {
	before, err := u.windowCount()
	if err != nil {
		return err
	}
	if !front {
		// --name is a prefix, so it also takes a Chrome window whose tab has a title
		// that starts with LBA, as each test page has. The index names the one window
		// of the scope.
		index, err := u.locate("window", "AXWindow", promptTitle)
		if err != nil {
			return err
		}
		if _, err := u.must("press", "--role", "AXWindow", "--name", promptTitle, "--index", strconv.Itoa(index), "--action", "AXRaise"); err != nil {
			return err
		}
	}
	if err := u.pressBar("Close Window"); err != nil {
		return err
	}
	ok, err := until(effectWait, func() (bool, error) {
		now, err := u.windowCount()
		if err != nil || now >= before {
			return false, err
		}
		if front {
			return true, nil
		}
		rows, _, err := u.dump()
		if err != nil {
			return false, nil
		}
		return len(inScope(rows, "window")) == 0, nil
	})
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the window did not close after the press of Close Window")
	}
	return nil
}

// The roles of a tab in the strip of Chrome (G3 of M1).
var tabRoles = []string{"AXRadioButton", "AXTab"}

// tabCount returns the count of the tabs in the strips of the Chrome windows.
func (u *ui) tabCount() (int, error) {
	rows, _, err := u.dump()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, i := range inScope(rows, "chrome") {
		if slices.Contains(tabRoles, rows[i].role) {
			count++
		}
	}
	return count, nil
}

// tabClose closes the tab in front, or with a title the tab with that title. The exit
// of a press on a menu of Chrome proves nothing, so the proof is that the tab left
// the strip (close_tab of test/acceptance/m1_lifecycle.sh).
func (u *ui) tabClose(title string) error {
	if title == "" {
		before, err := u.tabCount()
		if err != nil {
			return err
		}
		if err := u.pressBar("Close Tab"); err != nil {
			return err
		}
		ok, err := until(effectWait, func() (bool, error) {
			now, err := u.tabCount()
			if err != nil {
				return false, nil // The last tab takes its window with it.
			}
			return now < before, nil
		})
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("no tab left the strip after the press of Close Tab")
		}
		return nil
	}

	role := ""
	for _, r := range tabRoles {
		if ok, err := u.shows("--role", r, "--name", title); err != nil {
			return err
		} else if ok {
			role = r
			break
		}
	}
	if role == "" {
		return fmt.Errorf("no tab %q in the strip", title)
	}
	gone := func() (bool, error) { return u.absent("--role", role, "--name", title) }

	// The context menu of the tab. AXShowMenu can exit 1 and open the menu all the
	// same. Only the one item with the exact text Close gets a press.
	res, err := u.run("press", "--role", role, "--name", title, "--action", "AXShowMenu")
	if err != nil {
		return err
	}
	if res.code == uiOK || res.code == uiError {
		if index, ok := u.exactItem("Close", false); ok {
			if _, err := u.run("press", "--role", "AXMenuItem", "--name", "Close", "--index", strconv.Itoa(index)); err != nil {
				return err
			}
			if ok, err := until(5*time.Second, gone); err != nil || ok {
				return err
			}
		}
	}
	// The tab stays while the sheet of the last tab of a group is open, so the item of
	// the menu bar could not end this.
	if sheet, _ := u.shows("--role", roleButton, "--name", "Delete Group"); sheet {
		return fmt.Errorf("the tab %q is the last tab of a group, and the sheet of Chrome is open", title)
	}
	// The item of the menu bar closes the tab in front, so this tab comes to the
	// front first, and its window is raised.
	if _, err := u.run("press", "--role", "AXMenu", "--action", "AXCancel"); err != nil {
		return err
	}
	if _, err := u.must("press", "--role", role, "--name", title); err != nil {
		return err
	}
	if err := u.activate(); err != nil {
		return err
	}
	if ok, err := until(3*time.Second, func() (bool, error) { return u.shows("--role", "AXWindow", "--name", title) }); err != nil || !ok {
		return fmt.Errorf("no window shows the tab %q, so the item Close Tab would close another tab", title)
	}
	if _, err := u.must("press", "--role", "AXWindow", "--name", title, "--action", "AXRaise"); err != nil {
		return err
	}
	if err := u.pressBar("Close Tab"); err != nil {
		return err
	}
	if ok, err := until(5*time.Second, gone); err != nil || !ok {
		return fmt.Errorf("the tab %q did not leave the strip", title)
	}
	return nil
}

// exactItem returns the index of the one menu item with this exact text, among the
// items whose text starts with it: the item Close Tab has Close Tabs to the Right
// beside it. With bar it reads the menu bar, and else an open context menu.
func (u *ui) exactItem(text string, bar bool) (int, bool) {
	res, err := u.run("list", menuSelect(text, bar)...)
	if err != nil || res.code != uiOK {
		return 0, false
	}
	index, found := 0, 0
	for i, row := range parseDump(res.out) {
		if slices.Contains(row.texts, text) {
			index = i
			found++
		}
	}
	return index, found == 1
}

// menuSelect is the select of the menu items whose text starts with text.
func menuSelect(text string, bar bool) []string {
	args := []string{"--role", "AXMenuItem", "--name", text}
	if bar {
		args = append([]string{"--menu"}, args...)
	}
	return args
}

// pressBar presses the one item of the menu bar with this exact text. The exit of the
// press proves nothing, so each caller has its own proof.
func (u *ui) pressBar(text string) error {
	index, ok := u.exactItem(text, true)
	if !ok {
		return fmt.Errorf("the menu bar has not one item %q", text)
	}
	_, err := u.must("press", append(menuSelect(text, true), "--index", strconv.Itoa(index))...)
	return err
}

// typeAddress types a URL into the address bar that has the focus, and loads it.
func (u *ui) typeAddress(address string) error {
	if _, err := u.must("type", address); err != nil {
		return err
	}
	_, err := u.must("key", "return")
	return err
}

// userTab opens a URL in a new tab of the person, with a typed address.
func (u *ui) userTab(address string) error {
	if err := u.key("cmd+t"); err != nil {
		return err
	}
	return u.typeAddress(address)
}

// userWindow opens a URL in a new window of the person. The keys of the address wait
// until the new window is in front, because uidrive guards the pid and not the window
// (cc7_new_window of test/acceptance/m2/cc7.sh).
func (u *ui) userWindow(address string) error {
	if err := u.activate(); err != nil {
		return err
	}
	front, err := u.frontWindow()
	if err != nil {
		return err
	}
	if _, err := u.must("key", "cmd+n"); err != nil {
		return err
	}
	ok, err := until(effectWait, func() (bool, error) {
		now, err := u.frontWindow()
		return err == nil && now != "" && now != front, err
	})
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no new window in front after cmd+n")
	}
	if err := u.activate(); err != nil {
		return err
	}
	return u.typeAddress(address)
}

// stopIndex returns the index of the first Stop button after the row that names the
// scope of the extension, counted among the Stop buttons from 0, and whether that
// button has a frame with a height (cc7_sw_index and cc7_sw_shown).
func stopIndex(rows []axRow, extID string) (index int, shown, ok bool) {
	scope := "chrome-extension://" + extID + "/"
	seen := false
	count := 0
	for _, r := range rows {
		if named(r, roleButton, "stop") {
			if seen {
				parts := strings.Split(r.frame, ",")
				return count, len(parts) == 4 && parts[3] != "0", true
			}
			count++
			continue
		}
		seen = seen || strings.Contains(r.raw, scope)
	}
	return 0, false, false
}

// workerStop stops the worker of the extension on chrome://serviceworker-internals,
// in a new window, so that no key reaches a tab of an agent (cc7_sw_stop).
func (u *ui) workerStop() error {
	if u.extID == "" {
		return errors.New("the id of the extension is not known")
	}
	if err := u.userWindow(workerPage); err != nil {
		return err
	}
	index := 0
	read := func(wantShown bool) func() (bool, error) {
		return func() (bool, error) {
			rows, _, err := u.dump()
			if err != nil {
				return false, nil
			}
			i, shown, ok := stopIndex(rows, u.extID)
			index = i
			return ok && (shown || !wantShown), nil
		}
	}
	if ok, err := until(effectWait, read(false)); err != nil || !ok {
		return fmt.Errorf("no Stop button after the scope of the extension on %s", workerPage)
	}
	// The Stop can lie below the scroll area with a frame of height 0, and a click
	// needs a frame.
	args := []string{"--role", roleButton, "--name", "Stop", "--index", strconv.Itoa(index)}
	if _, err := u.must("press", append(args, "--action", "AXScrollToVisible")...); err != nil {
		return err
	}
	if ok, err := until(effectWait, read(true)); err != nil || !ok {
		return fmt.Errorf("the Stop button of the extension on %s has no frame after AXScrollToVisible", workerPage)
	}
	return u.clickOn("Stop", args...)
}

// alive reports whether a pid is a live process. It reads the process table and sends
// no signal.
func alive(pid int) bool {
	return exec.Command("/bin/ps", "-o", "pid=", "-p", strconv.Itoa(pid)).Run() == nil
}

// chromeEnd ends the scratch Chrome as a person does, by the last item of its app
// menu. A press can return 1, because the app can end before it answers, so only the
// end of the pid proves it (the function with the same job in m1_lifecycle.sh).
func (u *ui) chromeEnd() error {
	pid := u.pid
	res, err := u.run("press", "--menu", "--role", "AXMenuItem", "--name", "Quit")
	if err != nil {
		return err
	}
	if res.code != uiOK && res.code != uiError {
		return res.exitErr("uidrive press of the last item of the app menu")
	}
	ok, _ := until(quitWait, func() (bool, error) { return !alive(pid), nil })
	if !ok {
		return fmt.Errorf("the pid %d did not end in %s after the press", pid, Duration(quitWait))
	}
	u.dropPid()
	return nil
}

// ungroup takes the tabs out of the tab group whose title has name: AXShowMenu on the
// header of the group, and then a press of the item Ungroup. On Chrome 158 the header
// has a copy inside it, so the select needs --outer (cc5_header of
// test/acceptance/m2/cc5.sh). Chrome 158.0.8127.37 then asks in a sheet "Ungroup Tab
// Group?", with the buttons Cancel and Ungroup (live run of 2026-11-23), so the route
// presses the Ungroup of the sheet too. The proof is that the header is gone.
func (u *ui) ungroup(name string) error {
	header := []string{"--role", "AXTabGroup", "--contains", name, "--outer"}
	res, err := u.run("press", append(header, "--action", "AXShowMenu")...)
	if err != nil {
		return err
	}
	if res.code != uiOK && res.code != uiError {
		return res.exitErr(fmt.Sprintf("AXShowMenu on the header of the group %q", name))
	}
	item := []string{"--role", roleButton, "--name", ungroupItem}
	press := func(what string) error {
		res, err := u.run("press", item...)
		if err == nil && res.code != uiOK {
			err = res.exitErr(fmt.Sprintf("uidrive press %s of %s", ungroupItem, what))
		}
		return err
	}
	if ok, err := until(5*time.Second, func() (bool, error) { return u.shows(item...) }); err != nil || !ok {
		return fmt.Errorf("no item %s in the bubble of the group %q", ungroupItem, name)
	}
	if err := press("the bubble"); err != nil {
		return err
	}
	confirmed := false
	ok, err := until(effectWait, func() (bool, error) {
		if gone, err := u.absent("--role", "AXTabGroup", "--contains", name); gone || err != nil {
			return gone, err
		}
		if sheet, err := u.shows("--role", "AXSheet", "--name", ungroupSheet); err != nil || !sheet || confirmed {
			return false, err
		}
		confirmed = true
		return false, press("the sheet")
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the header of the group %q is still there after the press of %s", name, ungroupItem)
	}
	return nil
}

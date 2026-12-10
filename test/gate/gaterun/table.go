//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Table is the gate table: each .json file of one folder, in the byte order of the
// file names.
type Table struct {
	Folder string
	Files  []string // The paths of the files, in read order.
	Rows   []*Row   // File order, then the order of the rows in a file.
}

// Row is one gate row. test/README.md has the form.
type Row struct {
	ID      string            `json:"id"`
	Step    string            `json:"step"` // g1 or g2
	UC      []string          `json:"uc"`
	Proves  []string          `json:"proves"`
	Tags    []string          `json:"tags"` // Only "network".
	Title   string            `json:"title"`
	Last    bool              `json:"last"`
	Chrome  ChromeSpec        `json:"chrome"` // An object, or false.
	Clients map[string]Client `json:"clients"`
	Files   []FileSpec        `json:"files"`
	Steps   []Step            `json:"steps"`
	// Cleanup holds the steps that run at the end of the row, also after a failed step
	// (AM12): cmd, call, or ui.
	Cleanup []Step `json:"cleanup"`
	// Sandbox names a profile file of test/gate/sandbox, with no .sb (#493). The daemon of
	// each client of the row and each native host of its home run under that profile.
	// Default: "", no profile.
	Sandbox string `json:"sandbox"`

	file string // The path of the file of the row.
	num  int    // The place of the row in its file, from 1.
}

// label names the row in a message. A row with no id gets its place in the file.
func (r *Row) label() string {
	if r.ID == "" {
		return fmt.Sprintf("row #%d", r.num)
	}
	return "row " + r.ID
}

// clientKeys returns the client keys in the start order of the daemons.
func (r *Row) clientKeys() []string { return slices.Sorted(maps.Keys(r.Clients)) }

// homeSpec returns what the setup of the own home of the row needs.
func (r *Row) homeSpec() homeSpec {
	c := r.Chrome
	return homeSpec{tap: c.Tap, next: c.Ext == extNext, noSeed: !c.seeded(), noRegister: !c.Registered, sandbox: r.Sandbox}
}

// ChromeSpec is the field chrome of a row. The value false gives Off: the row starts
// no Chrome.
type ChromeSpec struct {
	Off         bool   `json:"-"`
	Profile     string `json:"profile"`      // Default: "Default".
	Panel       string `json:"panel"`        // "open" or "closed". Default: "closed".
	Tap         bool   `json:"tap"`          // The row runs on the tap copy of the extension.
	OwnHome     bool   `json:"own_home"`     // The row gets a new scratch home.
	ProfileSeed bool   `json:"profile_seed"` // Default: true. A null keeps it.
	Registered  bool   `json:"registered"`   // Default: true. false: the setup runs no lba register (AM14).
	Link        bool   `json:"link"`         // Default: true. false: the start of the row waits for no host link.
	Ext         string `json:"ext"`          // "plain" or "next". Default: "plain".
}

const (
	defaultProfile = "Default"
	panelOpen      = "open"
	panelClosed    = "closed"
	extPlain       = "plain"
	extNext        = "next" // The copy ext-next, with the next protocol number (#481).
)

// UnmarshalJSON takes false or an object. A row with no chrome key has a Chrome with
// the default values: decodeRow gives this method an empty value then.
func (c *ChromeSpec) UnmarshalJSON(raw []byte) error {
	*c = ChromeSpec{Profile: defaultProfile, Panel: panelClosed, ProfileSeed: true, Registered: true, Link: true, Ext: extPlain}
	text := strings.TrimSpace(string(raw))
	switch {
	case text == "":
		return nil
	case text == "false":
		c.Off = true
		return nil
	case !strings.HasPrefix(text, "{"):
		return errors.New("chrome is false or an object")
	}
	type plain ChromeSpec // No method, so the decode does not come back here.
	p := plain(*c)
	if err := strict(raw, &p); err != nil {
		return fmt.Errorf("chrome: %w", err)
	}
	*c = ChromeSpec(p)
	return nil
}

// seeded reports whether scratch setup seeds the profile of the row.
func (c ChromeSpec) seeded() bool { return c.ProfileSeed }

// links reports whether a start of the Chrome of the row waits for the host link. No
// call can pass on the copy ext-next, so that copy implies link: false.
func (c ChromeSpec) links() bool { return c.Link && c.Ext != extNext }

// bare reports whether the runner never pairs the home of the row: a home with
// profile_seed false and with no registration file, or with no wait for the host link
// (links). Its first start waits for no host link, and a ready loop on it names no
// profile, because the daemons have no pairing record.
func (c ChromeSpec) bare() bool {
	return !c.Off && !c.seeded() && (!c.Registered || !c.links())
}

// Client is one MCP client of a row: the name in initialize, the flags of lba mcp, and
// with Program another program than <bin>/lba (#481).
type Client struct {
	Name    string   `json:"name"`
	Flags   []string `json:"flags"`
	Program string   `json:"program" ref:"y"` // The program in the place of <bin>/lba. Default: "".
	Start   *bool    `json:"start"`           // Default: true. false: the row starts the client with do: start.
}

// starts reports whether the runner starts the client before the first step.
func (c Client) starts() bool { return c.Start == nil || *c.Start }

// FileSpec is one file that the runner writes before the daemons start: below $root, or
// the registration file of the home of the row, $registration (#481).
type FileSpec struct {
	Path string `json:"path" ref:"y"`
	Mode string `json:"mode"` // Octal text. Default: "0600".
	Text string `json:"text" ref:"y"`
}

// perm returns the mode of the file.
func (f FileSpec) perm() os.FileMode {
	if f.Mode == "" {
		return 0o600
	}
	return modeBits(f.Mode)
}

// modeBits returns the permission bits of the octal text of a mode, such as "0600".
// The validator checked the text with octalMode.
func modeBits(text string) os.FileMode {
	n, _ := strconv.ParseUint(text, 8, 32)
	return os.FileMode(n)
}

// The step kinds.
const (
	kindCall  = "call"
	kindUI    = "ui"
	kindWait  = "wait"
	kindCheck = "check"
	kindSave  = "save"
	kindCmd   = "cmd"
)

// Step is one step of a row. Exactly one of the pointers is set, by Kind.
type Step struct {
	Kind  string
	Call  *CallStep
	UI    *UIStep
	Wait  *WaitStep
	Check *CheckStep
	Save  *SaveStep
	Cmd   *CmdStep
}

// UnmarshalJSON reads the key kind, and then decodes the step into the struct of that
// kind. An unknown key of that kind is an error.
func (s *Step) UnmarshalJSON(raw []byte) error {
	var loose struct {
		Kind *string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &loose); err != nil {
		return errors.New("a step is a JSON object with a kind")
	}
	if loose.Kind == nil {
		return errors.New("no kind")
	}
	*s = Step{Kind: *loose.Kind}
	var into any
	switch s.Kind {
	case kindCall:
		s.Call = &CallStep{}
		into = s.Call
	case kindUI:
		s.UI = &UIStep{}
		into = s.UI
	case kindWait:
		s.Wait = &WaitStep{}
		into = s.Wait
	case kindCheck:
		s.Check = &CheckStep{}
		return s.Check.UnmarshalJSON(raw)
	case kindSave:
		s.Save = &SaveStep{}
		into = s.Save
	case kindCmd:
		s.Cmd = &CmdStep{}
		into = s.Cmd
	default:
		return fmt.Errorf("unknown step kind %q", s.Kind)
	}
	return strict(raw, into)
}

// known reports whether the kind of the step is a kind of the table.
func (s *Step) known() bool {
	switch s.Kind {
	case kindCall, kindUI, kindWait, kindCheck, kindSave, kindCmd:
		return true
	}
	return false
}

// inner returns the struct of the step: *CallStep, *UIStep, *WaitStep, *SaveStep,
// *CmdStep, or the struct of the check form. The reference expander and the dry
// printer walk it.
func (s *Step) inner() any {
	switch {
	case s.Call != nil:
		return s.Call
	case s.UI != nil:
		return s.UI
	case s.Wait != nil:
		return s.Wait
	case s.Check != nil:
		return s.Check.inner()
	case s.Save != nil:
		return s.Save
	case s.Cmd != nil:
		return s.Cmd
	}
	return nil
}

// Duration is a time in the form of time.ParseDuration, such as "40s". It must be
// positive.
type Duration time.Duration

func (d *Duration) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return fmt.Errorf("a time is a text such as \"10s\", not %s", raw)
	}
	v, err := time.ParseDuration(text)
	if err != nil {
		return fmt.Errorf("bad time %q", text)
	}
	if v <= 0 {
		return fmt.Errorf("the time %q is not positive", text)
	}
	*d = Duration(v)
	return nil
}

// String gives a form that time.ParseDuration reads again, and that is short for a
// whole count of seconds: "60s" and not "1m0s".
func (d Duration) String() string {
	v := time.Duration(d)
	switch {
	case v%time.Second == 0:
		return strconv.FormatInt(int64(v/time.Second), 10) + "s"
	case v%time.Millisecond == 0:
		return strconv.FormatInt(int64(v/time.Millisecond), 10) + "ms"
	}
	return v.String()
}

// or returns the time, or the default when the step has none.
func (d Duration) or(fallback time.Duration) time.Duration {
	if d > 0 {
		return time.Duration(d)
	}
	return fallback
}

// The default time limits of the steps.
const (
	defaultCallTimeout = 60 * time.Second
	defaultWaitTimeout = 30 * time.Second
	defaultCmdTimeout  = 120 * time.Second
)

// The do values of a call step.
const (
	doSend   = "send"
	doCancel = "cancel"
	doExit   = "exit"
	doKill   = "kill"
	doStart  = "start"
)

// CallStep is one tools/call, or with Do another act on a call or on a daemon.
type CallStep struct {
	Kind     string          `json:"kind"`
	Client   string          `json:"client"`
	Tool     string          `json:"tool"`
	Args     json.RawMessage `json:"args" ref:"y"` // Default: {}.
	As       string          `json:"as"`
	Expect   *Expect         `json:"expect"`
	Events   *[]string       `json:"events"` // nil: not checked. An empty list: no event.
	Progress *Progress       `json:"progress"`
	NoWait   bool            `json:"no_wait"`
	Again    *Again          `json:"again"`
	Timeout  Duration        `json:"timeout"` // Default: 60 s.
	Do       string          `json:"do"`      // send (default), cancel, exit, kill, start.
}

// do returns the do value, with the default.
func (c *CallStep) do() string {
	if c.Do == "" {
		return doSend
	}
	return c.Do
}

// timeout returns the time limit of the call, with the default.
func (c *CallStep) timeout() time.Duration { return c.Timeout.or(defaultCallTimeout) }

// Expect is the wanted result of a call: Code with Source, or Has, Lacks, and
// Contains.
type Expect struct {
	Has   json.RawMessage `json:"has" ref:"y"`
	Lacks []string        `json:"lacks" ref:"y"`
	// Contains maps a path of the result to a list of items, each of which must equal
	// one item of the list there (AM51).
	Contains json.RawMessage `json:"contains" ref:"y"`
	Code     string          `json:"code" ref:"y"`
	Source   string          `json:"source" ref:"y"`
}

// Progress asks for a progress token and for a count of progress notifications.
type Progress struct {
	Token string `json:"token"`
	Min   int    `json:"min"`
}

// Again sends the same call again until its expect holds.
type Again struct {
	Every   Duration `json:"every"`
	Timeout Duration `json:"timeout"`
}

// UIStep is one act of a person on the scratch Chrome.
type UIStep struct {
	Kind string `json:"kind"`
	Do   string `json:"do"`
	In   string `json:"in"`
	Name string `json:"name" ref:"y"`
	Role string `json:"role"`
	Keys string `json:"keys" ref:"y"`
	URL  string `json:"url" ref:"y"`
	As   string `json:"as"`
	Link *bool  `json:"link"` // Only chrome_start. nil: the value of the row.
}

// WaitStep waits for a call, a control, a text, a log line, or a fixed time.
type WaitStep struct {
	Kind     string          `json:"kind"`
	For      string          `json:"for"`
	As       string          `json:"as"`
	In       string          `json:"in"`
	Name     string          `json:"name" ref:"y"`
	Role     string          `json:"role"`
	Gone     bool            `json:"gone"`
	Contains string          `json:"contains" ref:"y"`
	Match    json.RawMessage `json:"match" ref:"y"`
	MS       int             `json:"ms"`
	Timeout  Duration        `json:"timeout"` // Default: 30 s.
}

// timeout returns the time limit of the wait, with the default.
func (w *WaitStep) timeout() time.Duration { return w.Timeout.or(defaultWaitTimeout) }

// SaveStep keeps one value for a later step.
type SaveStep struct {
	Kind  string          `json:"kind"`
	Name  string          `json:"name"`
	From  string          `json:"from"`
	Path  string          `json:"path" ref:"y"`
	Match json.RawMessage `json:"match" ref:"y"`
}

// CmdStep is one command with no Chrome and no shell, from the repository root.
type CmdStep struct {
	Kind    string            `json:"kind"`
	Argv    []string          `json:"argv" ref:"y"`
	Env     map[string]string `json:"env" ref:"y"` // Variables of this command, after the scratch variables.
	As      string            `json:"as"`
	Expect  *CmdExpect        `json:"expect"`
	Timeout Duration          `json:"timeout"` // Default: 120 s.
}

// timeout returns the time limit of the command, with the default.
func (c *CmdStep) timeout() time.Duration { return c.Timeout.or(defaultCmdTimeout) }

// expect returns the wanted result of the command. With no expect it is the exit
// code 0.
func (c *CmdStep) expect() CmdExpect {
	if c.Expect == nil {
		return CmdExpect{}
	}
	return *c.Expect
}

// CmdExpect is the wanted result of a command.
type CmdExpect struct {
	Exit   int      `json:"exit"`
	Out    []string `json:"out" ref:"y"`
	NotOut []string `json:"not_out" ref:"y"`
}

// The check forms.
const (
	ckAudit        = "audit"
	ckReport       = "report"
	ckFile         = "file"
	ckStored       = "stored"
	ckNotification = "notification"
	ckBadge        = "badge"
	ckAX           = "ax"
	ckNoText       = "no_text"
	ckPageOnly     = "page_only"
	ckWithinMS     = "within_ms"
	ckCall         = "call"
	ckInitialize   = "initialize"
	ckCDP          = "cdp"
	ckImage        = "image"
	ckWindows      = "windows"
)

// CheckStep is one check. Exactly one of the pointers is set, by What.
type CheckStep struct {
	What         string
	Audit        *CkAudit
	Report       *CkReport
	File         *CkFile
	Stored       *CkStored
	Notification *CkNotification
	Badge        *CkBadge
	AX           *CkAX
	NoText       *CkNoText
	PageOnly     *CkPageOnly
	WithinMS     *CkWithin
	Call         *CkCall
	Initialize   *CkInitialize
	CDP          *CkCDP
	Image        *CkImage
	Windows      *CkWindows
}

// UnmarshalJSON reads the key what, and then decodes the check into the struct of
// that form. An unknown key of that form is an error.
func (c *CheckStep) UnmarshalJSON(raw []byte) error {
	var loose struct {
		What *string `json:"what"`
	}
	if err := json.Unmarshal(raw, &loose); err != nil {
		return errors.New("a check is a JSON object with a what")
	}
	if loose.What == nil {
		return errors.New("no what")
	}
	*c = CheckStep{What: *loose.What}
	var into any
	switch c.What {
	case ckAudit:
		c.Audit = &CkAudit{}
		into = c.Audit
	case ckReport:
		c.Report = &CkReport{}
		into = c.Report
	case ckFile:
		c.File = &CkFile{}
		into = c.File
	case ckStored:
		c.Stored = &CkStored{}
		into = c.Stored
	case ckNotification:
		c.Notification = &CkNotification{}
		into = c.Notification
	case ckBadge:
		c.Badge = &CkBadge{}
		into = c.Badge
	case ckAX:
		c.AX = &CkAX{}
		into = c.AX
	case ckNoText:
		c.NoText = &CkNoText{}
		into = c.NoText
	case ckPageOnly:
		c.PageOnly = &CkPageOnly{}
		into = c.PageOnly
	case ckWithinMS:
		c.WithinMS = &CkWithin{}
		into = c.WithinMS
	case ckCall:
		c.Call = &CkCall{}
		into = c.Call
	case ckInitialize:
		c.Initialize = &CkInitialize{}
		into = c.Initialize
	case ckCDP:
		c.CDP = &CkCDP{}
		into = c.CDP
	case ckImage:
		c.Image = &CkImage{}
		into = c.Image
	case ckWindows:
		c.Windows = &CkWindows{}
		into = c.Windows
	default:
		return fmt.Errorf("unknown check form %q", c.What)
	}
	return strict(raw, into)
}

// inner returns the struct of the check form.
func (c *CheckStep) inner() any {
	switch {
	case c.Audit != nil:
		return c.Audit
	case c.Report != nil:
		return c.Report
	case c.File != nil:
		return c.File
	case c.Stored != nil:
		return c.Stored
	case c.Notification != nil:
		return c.Notification
	case c.Badge != nil:
		return c.Badge
	case c.AX != nil:
		return c.AX
	case c.NoText != nil:
		return c.NoText
	case c.PageOnly != nil:
		return c.PageOnly
	case c.WithinMS != nil:
		return c.WithinMS
	case c.Call != nil:
		return c.Call
	case c.Initialize != nil:
		return c.Initialize
	case c.CDP != nil:
		return c.CDP
	case c.Image != nil:
		return c.Image
	case c.Windows != nil:
		return c.Windows
	}
	return nil
}

// pairsRun is the one value of pairs: the audit log of the whole run.
const pairsRun = "run"

// CkAudit reads the audit lines of the row, or with Pairs those of the whole run.
type CkAudit struct {
	Kind   string          `json:"kind"`
	What   string          `json:"what"`
	Match  json.RawMessage `json:"match" ref:"y"`
	Absent bool            `json:"absent"`
	Pairs  string          `json:"pairs"` // "run"
}

// CkReport counts the lines of the server log that match. With no Count, one line or
// more passes.
type CkReport struct {
	Kind  string          `json:"kind"`
	What  string          `json:"what"`
	Match json.RawMessage `json:"match" ref:"y"`
	Count *int            `json:"count"`
}

// CkFile wants a file, or no file, at a path or a glob. With Mode each file there has
// exactly that mode.
type CkFile struct {
	Kind  string `json:"kind"`
	What  string `json:"what"`
	Path  string `json:"path" ref:"y"`
	State string `json:"state"` // present or absent
	Mode  string `json:"mode"`  // Octal text such as "0600", only with state present (AM35).
}

// CkStored reads one key of chrome.storage from the tap.
type CkStored struct {
	Kind  string          `json:"kind"`
	What  string          `json:"what"`
	Area  string          `json:"area"` // local or session
	Key   string          `json:"key" ref:"y"`
	Has   json.RawMessage `json:"has" ref:"y"`
	Lacks []string        `json:"lacks" ref:"y"`
}

// CkNotification reads the notification lines of the tap. With no Count, one id or
// more passes.
type CkNotification struct {
	Kind  string `json:"kind"`
	What  string `json:"what"`
	ID    string `json:"id" ref:"y"` // A full id or an id prefix.
	Count *int   `json:"count"`
	Title string `json:"title" ref:"y"`
}

// CkBadge reads the badge text from the tap.
type CkBadge struct {
	Kind string `json:"kind"`
	What string `json:"what"`
	Text string `json:"text" ref:"y"`
}

// CkAX reads the AX text of one scope, with Whole the frames of buttons of it (#464), or
// with Absent wants no row of it (#559).
type CkAX struct {
	Kind     string   `json:"kind"`
	What     string   `json:"what"`
	In       string   `json:"in"` // panel, window, chrome, or page
	Contains string   `json:"contains" ref:"y"`
	Lacks    string   `json:"lacks" ref:"y"`
	Absent   bool     `json:"absent"`
	Whole    []string `json:"whole"` // Button names, each whole in view (#464). No reference.
}

// CkNoText wants a text in none of the places.
type CkNoText struct {
	Kind string   `json:"kind"`
	What string   `json:"what"`
	Text string   `json:"text" ref:"y"`
	In   []string `json:"in"` // results, audit, panel, stored
}

// CkPageOnly wants a text in a saved result, and only inside a page block.
type CkPageOnly struct {
	Kind string `json:"kind"`
	What string `json:"what"`
	Text string `json:"text" ref:"y"`
	In   string `json:"in"` // The as of a call.
}

// CkWithin compares two saved times in epoch milliseconds.
type CkWithin struct {
	Kind string `json:"kind"`
	What string `json:"what"`
	From string `json:"from"`
	To   string `json:"to"`
	MS   int    `json:"ms"`
}

// CkCall reads the state of a call.
type CkCall struct {
	Kind  string `json:"kind"`
	What  string `json:"what"`
	As    string `json:"as"`
	State string `json:"state"` // open or done
}

// CkInitialize reads the initialize result of a client.
type CkInitialize struct {
	Kind   string          `json:"kind"`
	What   string          `json:"what"`
	Client string          `json:"client"`
	Has    json.RawMessage `json:"has" ref:"y"`
}

// CkCDP holds one command list for each tool, with a key such as "navigate" or
// "act click", and the keys that must have an end line in the row. Each key of
// Enables, Paired, and Require is a key of Lists.
type CkCDP struct {
	Kind    string              `json:"kind"`
	What    string              `json:"what"`
	Lists   map[string][]string `json:"lists" ref:"y"`
	Cover   []string            `json:"cover"`
	Enables map[string][]string `json:"enables"` // The .enable commands that a key may send, beside cdpAccepted (D14).
	Paired  []string            `json:"paired"`  // Keys whose end line has an X.disable after each X.enable (D14).
	Require map[string][]string `json:"require"` // Commands that each end line of a key must have (AM39).
}

// CkImage takes one image for gate step IMG: of the window of In, or with no In of the
// front window.
type CkImage struct {
	Kind     string `json:"kind"`
	What     string `json:"what"`
	Name     string `json:"name"`
	In       string `json:"in"` // window or chrome, or "" (#579)
	Question string `json:"question" ref:"y"`
}

// CkWindows counts the windows of the scratch Chrome on the screen: the lines of
// uidrive windows with layer 0 (AM39). A file panel of Chrome is one more.
type CkWindows struct {
	Kind  string `json:"kind"`
	What  string `json:"what"`
	In    string `json:"in"` // chrome
	Count *int   `json:"count"`
}

// unknownKey finds the name in the error of a strict decode. The second word differs
// between the versions of encoding/json.
var unknownKey = regexp.MustCompile(`unknown (?:field|name) "([^"]+)"`)

// strict decodes one JSON value. A key that the struct does not have is an error.
func strict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(into)
	if err == nil {
		return nil
	}
	if m := unknownKey.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("unknown key %q", m[1])
	}
	return errors.New(strings.TrimPrefix(err.Error(), "json: "))
}

// decodeRow decodes one row. The steps and the cleanup steps are decoded one by one,
// so that an error names the step.
func decodeRow(raw json.RawMessage) (*Row, error) {
	type fields Row
	var w struct {
		fields
		Chrome  json.RawMessage   `json:"chrome"`
		Steps   []json.RawMessage `json:"steps"`
		Cleanup []json.RawMessage `json:"cleanup"`
	}
	if err := strict(raw, &w); err != nil {
		return nil, err
	}
	row := Row(w.fields)
	if err := row.Chrome.UnmarshalJSON(w.Chrome); err != nil {
		return nil, err
	}
	var err error
	if row.Steps, err = decodeSteps(w.Steps, "step"); err != nil {
		return nil, err
	}
	if row.Cleanup, err = decodeSteps(w.Cleanup, "cleanup step"); err != nil {
		return nil, err
	}
	return &row, nil
}

// decodeSteps decodes one list of steps of a row. An error names the place of the
// step, its number, and its kind.
func decodeSteps(raws []json.RawMessage, place string) ([]Step, error) {
	steps := make([]Step, len(raws))
	for i, raw := range raws {
		if err := steps[i].UnmarshalJSON(raw); err != nil {
			return nil, placeError(place, i, &steps[i], err)
		}
	}
	return steps, nil
}

// placeError puts the place of a step, its number from 1, and its kind before an
// error.
func placeError(place string, i int, s *Step, err error) error {
	if !s.known() {
		return fmt.Errorf("%s %d: %w", place, i+1, err)
	}
	return fmt.Errorf("%s %d (%s): %w", place, i+1, s.Kind, err)
}

// stepError puts the number of the step, from 1, and its kind before an error.
func stepError(i int, s *Step, err error) error { return placeError("step", i, s, err) }

// cleanupError puts the number of the cleanup step, from 1, and its kind before an
// error.
func cleanupError(i int, s *Step, err error) error { return placeError("cleanup step", i, s, err) }

// loadTable reads each .json file of the folder. It decodes each row with a strict
// decode, and it does not run the validator.
func loadTable(folder string) (*Table, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("%s: cannot read the folder: %v", folder, errors.Unwrap(err))
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s: no .json file", folder)
	}
	sort.Strings(names) // Byte order.

	t := &Table{Folder: folder}
	for _, name := range names {
		file := filepath.Join(folder, name)
		raws, err := readArray(file)
		if err != nil {
			return nil, err
		}
		t.Files = append(t.Files, file)
		for i, raw := range raws {
			var loose struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(raw, &loose) // The strict decode below gives the error.
			named := &Row{ID: loose.ID, num: i + 1}
			row, err := decodeRow(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", file, named.label(), err)
			}
			row.file, row.num = file, i+1
			t.Rows = append(t.Rows, row)
		}
	}
	return t, nil
}

// readArray reads one file that is one JSON array and no more.
func readArray(file string) ([]json.RawMessage, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("%s: cannot read the file: %v", file, errors.Unwrap(err))
	}
	notArray := fmt.Errorf("%s: not a JSON array", file)
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		return nil, notArray
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var raws []json.RawMessage
	if err := dec.Decode(&raws); err != nil {
		return nil, fmt.Errorf("%w: %s", notArray, strings.TrimPrefix(err.Error(), "json: "))
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, notArray
	}
	return raws, nil
}

// stepRows returns the rows of one gate step in run order: file order, then the row
// with last at the end.
func (t *Table) stepRows(step string) []*Row {
	var rows []*Row
	var last *Row
	for _, r := range t.Rows {
		switch {
		case r.Step != step:
		case r.Last:
			last = r
		default:
			rows = append(rows, r)
		}
	}
	if last != nil {
		rows = append(rows, last)
	}
	return rows
}

// pick returns the rows of one run: stepRows, and with only the rows whose id is in
// only, in the same order. An id that is no row of the step is an error.
func (t *Table) pick(step string, only []string) ([]*Row, error) {
	rows := t.stepRows(step)
	if len(only) == 0 {
		return rows, nil
	}
	for _, id := range only {
		if !slices.ContainsFunc(rows, func(r *Row) bool { return r.ID == id }) {
			return nil, fmt.Errorf("--only names %s, which is no row of step %s", id, step)
		}
	}
	return slices.DeleteFunc(rows, func(r *Row) bool { return !slices.Contains(only, r.ID) }), nil
}

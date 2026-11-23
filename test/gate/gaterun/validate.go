//go:build lbatest

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

var (
	// A row id is a folder name of the evidence and a cell of M2.2.md.
	rowIDForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// An image name is a file name, and a cell of images.md.
	imageNameForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// reservedIDs are the names, in lower case, that a row can not have. A row starts with
// the removal of <out>/m22/<id>, so one of the fixed names of that folder as an id
// would remove a file or a folder of the run. END is the last line of M2.2.md.
var reservedIDs = []string{"end", "ext", "ext-tap", "images.md", "gaterun.log", "server.err"}

// The values of in. A click can also be in the menu of the toolbar button.
var (
	axScopes    = []string{"panel", "window", "chrome", "page"}
	clickScopes = []string{"panel", "window", "chrome", "menu", "page"}
	noTextIn    = []string{"results", "audit", "panel", "stored"}
)

// The two values of from that are no call and no command.
const (
	fromTap   = "tap"
	fromAudit = "audit"
)

// validate checks the whole table and returns the first error. Both modes run it on
// each row of each file, also on the rows of the other gate step. The text of the
// error stands after "FAIL table: ".
func validate(t *Table) error {
	// The id is the name of the evidence folder, and the file system of macOS has no
	// case, so two ids that differ only in case are one folder.
	seen := map[string]*Row{}
	for _, r := range t.Rows {
		if r.ID == "" {
			return rowError(r, errors.New("no id"))
		}
		key := strings.ToLower(r.ID)
		if contains(reservedIDs, key) {
			return rowError(r, fmt.Errorf("the id %q is a name that the run uses for its own output", r.ID))
		}
		if old, ok := seen[key]; ok {
			switch {
			case old.ID != r.ID:
				return fmt.Errorf("row %s (%s) and row %s (%s) differ only in case, so they would share one evidence folder", old.ID, old.file, r.ID, r.file)
			case old.file == r.file:
				return fmt.Errorf("row %s is two times in %s", r.ID, r.file)
			}
			return fmt.Errorf("row %s is in %s and in %s", r.ID, old.file, r.file)
		}
		seen[key] = r
	}
	for _, r := range t.Rows {
		if err := validateRow(r); err != nil {
			return rowError(r, err)
		}
	}
	last := map[string]*Row{}
	for _, r := range t.Rows {
		if !r.Last {
			continue
		}
		if old, ok := last[r.Step]; ok {
			return fmt.Errorf("step %s has two rows with last: %s (%s) and %s (%s)", r.Step, old.ID, old.file, r.ID, r.file)
		}
		last[r.Step] = r
	}
	return nil
}

func rowError(r *Row, err error) error {
	return fmt.Errorf("%s: %s: %w", r.file, r.label(), err)
}

// rowCheck holds what the steps before the current step gave.
type rowCheck struct {
	row     *Row
	sources map[string]bool      // The reference names with a source.
	saved   map[string]bool      // The saved names.
	calls   map[string]*CallStep // The sent calls with an as.
	cmds    map[string]bool      // The cmd steps with an as.
	images  map[string]bool      // The names of the image checks.
}

func validateRow(r *Row) error {
	switch {
	case !rowIDForm.MatchString(r.ID):
		return errors.New("the id has a character that is no letter, digit, dot, - or _")
	case r.Step != "g1" && r.Step != "g2":
		return fmt.Errorf("unknown gate step %q, want g1 or g2", r.Step)
	case len(r.UC) == 0:
		return errors.New("no uc")
	case strings.TrimSpace(r.Title) == "":
		return errors.New("no title")
	case strings.ContainsAny(r.Title, "\n|"):
		return errors.New("the title has a | or a line break")
	case len(r.Steps) == 0:
		return errors.New("no steps")
	}
	for _, uc := range r.UC {
		if uc == "" {
			return errors.New("uc has an empty entry")
		}
	}
	for _, tag := range r.Tags {
		if tag != "network" {
			return fmt.Errorf("unknown tag %q", tag)
		}
	}
	if err := validateChrome(r); err != nil {
		return err
	}
	for key, c := range r.Clients {
		switch {
		case !validName(key):
			return fmt.Errorf("the client key %q has a character that is no letter, digit, or _", key)
		case c.Name == "":
			return fmt.Errorf("client %s has no name", key)
		}
	}

	v := &rowCheck{row: r, sources: map[string]bool{}, saved: map[string]bool{}, calls: map[string]*CallStep{}, cmds: map[string]bool{}, images: map[string]bool{}}
	for _, name := range builtinNames {
		v.sources[name] = true
	}
	for i := range r.Files {
		if err := v.file(&r.Files[i]); err != nil {
			return fmt.Errorf("file %d: %w", i+1, err)
		}
	}
	for i := range r.Steps {
		if err := v.step(&r.Steps[i]); err != nil {
			return stepError(i, &r.Steps[i], err)
		}
	}
	return nil
}

func validateChrome(r *Row) error {
	c := r.Chrome
	if c.Off {
		return nil
	}
	onlyCmd := true
	for i := range r.Steps {
		onlyCmd = onlyCmd && r.Steps[i].Kind == kindCmd
	}
	switch {
	case onlyCmd:
		return errors.New("a row with only cmd steps must have chrome: false")
	case c.Profile == "" || strings.ContainsAny(c.Profile, "/\\") || c.Profile == "." || c.Profile == "..":
		return fmt.Errorf("chrome: the profile %q is not one folder name", c.Profile)
	case c.Panel != panelOpen && c.Panel != panelClosed:
		return fmt.Errorf("chrome: unknown panel value %q, want open or closed", c.Panel)
	case !c.seeded() && !c.OwnHome:
		return errors.New("chrome: profile_seed: false needs own_home: true")
	}
	return nil
}

// refs checks each reference of one table struct: the form, and that the name has a
// source at this step.
func (v *rowCheck) refs(inner any) error {
	sc := dryScope()
	sc.allowed = v.sources
	_, err := structTree(reflect.ValueOf(inner).Elem(), sc)
	return err
}

func (v *rowCheck) file(f *FileSpec) error {
	if err := v.refs(f); err != nil {
		return err
	}
	switch {
	case !strings.HasPrefix(f.Path, "$root/") || len(f.Path) == len("$root/"):
		return errors.New("the path must start with $root/")
	case contains(strings.Split(f.Path, "/"), ".."):
		return errors.New("the path has a .. part")
	}
	if f.Mode != "" {
		if n, err := strconv.ParseUint(f.Mode, 8, 32); err != nil || n > 0o777 {
			return fmt.Errorf("the mode %q is no octal file mode", f.Mode)
		}
	}
	return nil
}

func (v *rowCheck) step(s *Step) error {
	if err := v.refs(s.inner()); err != nil {
		return err
	}
	off := v.row.Chrome.Off
	switch s.Kind {
	case kindCall:
		return v.call(s.Call)
	case kindUI:
		if off {
			return errors.New("a row with chrome: false has no ui step")
		}
		return v.ui(s.UI)
	case kindWait:
		return v.wait(s.Wait)
	case kindCheck:
		return v.check(s.Check)
	case kindSave:
		return v.save(s.Save)
	case kindCmd:
		return v.cmd(s.Cmd)
	}
	return nil
}

// needTap is the rule of a step that reads the tap. A row with chrome: false has no
// such rule: it reads the tap lines that the log has.
func (v *rowCheck) needTap(what string) error {
	if !v.row.Chrome.Off && !v.row.Chrome.Tap {
		return fmt.Errorf("%s needs tap: true", what)
	}
	return nil
}

// newAs checks the as of a call or of a cmd step. One row has each as one time.
func (v *rowCheck) newAs(as string) error {
	switch {
	case !validName(as):
		return fmt.Errorf("the as %q has a character that is no letter, digit, or _", as)
	case as == fromTap || as == fromAudit:
		return fmt.Errorf("the as %q is a from value of save", as)
	case v.calls[as] != nil || v.cmds[as]:
		return fmt.Errorf("the as %q is two times in the row", as)
	}
	return nil
}

// newName checks a name that a step saves a value under, and gives it a source.
func (v *rowCheck) newName(name string) error {
	switch {
	case !validName(name):
		return fmt.Errorf("the name %q has a character that is no letter, digit, or _", name)
	case contains(builtinNames, name):
		return fmt.Errorf("the name %q is a built-in name", name)
	}
	v.sources[name], v.saved[name] = true, true
	return nil
}

func (v *rowCheck) client(key string) error {
	if key == "" {
		return errors.New("no client")
	}
	if _, ok := v.row.Clients[key]; !ok {
		return fmt.Errorf("client %q is not in clients", key)
	}
	return nil
}

func isObject(raw json.RawMessage) bool {
	return strings.HasPrefix(strings.TrimSpace(string(raw)), "{")
}

// needMatch wants a match that is a JSON object.
func needMatch(raw json.RawMessage) error {
	switch {
	case len(raw) == 0:
		return errors.New("no match")
	case !isObject(raw):
		return errors.New("match is a JSON object")
	}
	return nil
}

func (v *rowCheck) call(c *CallStep) error {
	bare := c.Tool == "" && c.Args == nil && c.Expect == nil && c.Events == nil && c.Progress == nil && !c.NoWait && c.Again == nil
	switch c.do() {
	case doSend:
		if err := v.client(c.Client); err != nil {
			return err
		}
		switch {
		case c.Tool == "":
			return errors.New("no tool")
		case c.Args != nil && !isObject(c.Args):
			return errors.New("args is a JSON object")
		case c.Expect == nil:
			return errors.New("no expect")
		case c.NoWait && c.As == "":
			return errors.New("no_wait needs as")
		case c.NoWait && c.Again != nil:
			return errors.New("again and no_wait exclude each other")
		case c.Again != nil && (c.Again.Every == 0 || c.Again.Timeout == 0):
			return errors.New("again needs every and timeout")
		case c.Progress != nil && (c.Progress.Token == "" || c.Progress.Min < 0):
			return errors.New("progress needs a token, and a min that is not negative")
		}
		e := c.Expect
		results := e.Has != nil || e.Lacks != nil
		switch {
		case e.Code != "" && results:
			return errors.New("expect has code, or has and lacks, and never both")
		case e.Code == "" && e.Source != "":
			return errors.New("expect has a source with no code")
		case e.Code == "" && !results:
			return errors.New("expect is empty")
		case e.Has != nil && !isObject(e.Has):
			return errors.New("expect: has is a JSON object")
		}
		if c.As != "" {
			if err := v.newAs(c.As); err != nil {
				return err
			}
			v.calls[c.As] = c
		}
	case doCancel:
		switch {
		case !bare || c.Client != "":
			return errors.New("do cancel takes only as")
		case c.As == "":
			return errors.New("do cancel needs as")
		case v.calls[c.As] == nil || !v.calls[c.As].NoWait:
			return fmt.Errorf("as %q names no earlier call with no_wait", c.As)
		}
	case doExit, doKill, doStart:
		if !bare || c.As != "" {
			return fmt.Errorf("do %s takes only client", c.Do)
		}
		return v.client(c.Client)
	default:
		return fmt.Errorf("unknown do value %q", c.Do)
	}
	return nil
}

// fieldRule lists the fields that one do value or one wait form needs and may have.
type fieldRule struct{ need, may []string }

// check compares the fields that a step has with the rule. what names the do value
// or the wait form in the message.
func (r fieldRule) check(what string, has map[string]bool) error {
	for _, name := range r.need {
		if !has[name] {
			return fmt.Errorf("%s needs %s", what, name)
		}
	}
	// The order of the names is fixed, so that the message is the same in each run.
	for _, name := range []string{"as", "in", "name", "role", "keys", "url", "gone", "contains", "match", "ms", "timeout"} {
		if has[name] && !contains(r.need, name) && !contains(r.may, name) {
			return fmt.Errorf("%s takes no %s", what, name)
		}
	}
	return nil
}

var uiRules = map[string]fieldRule{
	"click":        {need: []string{"in", "name"}, may: []string{"role"}},
	"key":          {need: []string{"keys"}},
	"panel_open":   {},
	"panel_close":  {},
	"window_close": {may: []string{"in"}},
	"tab_close":    {may: []string{"name"}},
	"user_tab":     {need: []string{"url"}, may: []string{"as"}},
	"user_window":  {need: []string{"url"}, may: []string{"as"}},
	"worker_stop":  {},
	"chrome_quit":  {},
	"chrome_start": {},
	"ungroup":      {need: []string{"name"}},
}

func (v *rowCheck) ui(u *UIStep) error {
	rule, ok := uiRules[u.Do]
	if !ok {
		return fmt.Errorf("unknown do value %q", u.Do)
	}
	has := map[string]bool{"in": u.In != "", "name": u.Name != "", "role": u.Role != "", "keys": u.Keys != "", "url": u.URL != "", "as": u.As != ""}
	if err := rule.check("do "+u.Do, has); err != nil {
		return err
	}
	switch {
	case u.Do == "click" && !contains(clickScopes, u.In):
		return fmt.Errorf("unknown in value %q, want one of %s", u.In, strings.Join(clickScopes, ", "))
	case u.Do == "window_close" && u.In != "" && u.In != "chrome":
		return fmt.Errorf("do window_close takes no in, or in: \"chrome\", not %q", u.In)
	}
	if u.As != "" {
		if err := v.needTap("as of " + u.Do); err != nil {
			return err
		}
		return v.newName(u.As)
	}
	return nil
}

var waitRules = map[string]fieldRule{
	"call":    {need: []string{"as"}, may: []string{"timeout"}},
	"control": {need: []string{"in", "name"}, may: []string{"role", "gone", "timeout"}},
	"text":    {need: []string{"in", "contains"}, may: []string{"timeout"}},
	"report":  {need: []string{"match"}, may: []string{"timeout"}},
	"audit":   {need: []string{"match"}, may: []string{"timeout"}},
	"ms":      {need: []string{"ms"}},
}

func (v *rowCheck) wait(w *WaitStep) error {
	rule, ok := waitRules[w.For]
	if !ok {
		return fmt.Errorf("unknown wait form %q", w.For)
	}
	has := map[string]bool{
		"as": w.As != "", "in": w.In != "", "name": w.Name != "", "role": w.Role != "", "gone": w.Gone,
		"contains": w.Contains != "", "match": w.Match != nil, "ms": w.MS != 0, "timeout": w.Timeout != 0,
	}
	if err := rule.check("for "+w.For, has); err != nil {
		return err
	}
	switch w.For {
	case "call":
		if v.calls[w.As] == nil {
			return fmt.Errorf("as %q names no earlier call", w.As)
		}
	case "control", "text":
		switch {
		case v.row.Chrome.Off:
			return fmt.Errorf("a row with chrome: false has no wait for %s", w.For)
		case !contains(axScopes, w.In):
			return fmt.Errorf("unknown in value %q, want one of %s", w.In, strings.Join(axScopes, ", "))
		}
	case "report", "audit":
		return needMatch(w.Match)
	case "ms":
		if w.MS < 0 {
			return errors.New("ms is negative")
		}
	}
	return nil
}

func (v *rowCheck) save(s *SaveStep) error {
	switch {
	case s.From == "":
		return errors.New("no from")
	case s.Path == "":
		return errors.New("no path")
	case s.From == fromTap || s.From == fromAudit:
		if err := needMatch(s.Match); err != nil {
			return err
		}
		if s.From == fromTap {
			if err := v.needTap("save from tap"); err != nil {
				return err
			}
		}
	case v.calls[s.From] == nil && !v.cmds[s.From]:
		return fmt.Errorf("from %q names no earlier call or cmd, and is not tap or audit", s.From)
	case s.Match != nil:
		return errors.New("match goes only with from tap or audit")
	}
	return v.newName(s.Name)
}

func (v *rowCheck) cmd(c *CmdStep) error {
	switch {
	case len(c.Argv) == 0 || c.Argv[0] == "":
		return errors.New("no argv")
	case c.Expect != nil && (c.Expect.Exit < 0 || c.Expect.Exit > 255):
		return errors.New("expect: exit is from 0 to 255")
	}
	if c.As != "" {
		if err := v.newAs(c.As); err != nil {
			return err
		}
		v.cmds[c.As] = true
	}
	return nil
}

func oneOf(field, value string, list ...string) error {
	if !contains(list, value) {
		return fmt.Errorf("unknown %s value %q, want one of %s", field, value, strings.Join(list, ", "))
	}
	return nil
}

func notNegative(field string, n *int) error {
	if n != nil && *n < 0 {
		return fmt.Errorf("%s is negative", field)
	}
	return nil
}

func (v *rowCheck) check(c *CheckStep) error {
	off := v.row.Chrome.Off
	switch c.What {
	case ckAudit:
		k := c.Audit
		switch {
		case k.Pairs != "" && k.Pairs != pairsRun:
			return fmt.Errorf("unknown pairs value %q, want run", k.Pairs)
		case k.Pairs != "" && (k.Match != nil || k.Absent):
			return errors.New("pairs goes with no match and no absent")
		case k.Pairs == "":
			return needMatch(k.Match)
		}
	case ckReport:
		k := c.Report
		if err := needMatch(k.Match); err != nil {
			return err
		}
		return notNegative("count", k.Count)
	case ckFile:
		k := c.File
		if k.Path == "" {
			return errors.New("no path")
		}
		return oneOf("state", k.State, "present", "absent")
	case ckStored:
		k := c.Stored
		if err := v.needTap("the check stored"); err != nil {
			return err
		}
		if err := oneOf("area", k.Area, "local", "session"); err != nil {
			return err
		}
		switch {
		case k.Key == "":
			return errors.New("no key")
		case k.Has == nil && k.Lacks == nil:
			return errors.New("stored needs has or lacks")
		}
	case ckNotification:
		k := c.Notification
		if err := v.needTap("the check notification"); err != nil {
			return err
		}
		if k.ID == "" {
			return errors.New("no id")
		}
		return notNegative("count", k.Count)
	case ckBadge:
		return v.needTap("the check badge")
	case ckAX:
		k := c.AX
		if off {
			return errors.New("a row with chrome: false has no ax check")
		}
		if err := oneOf("in", k.In, axScopes...); err != nil {
			return err
		}
		if (k.Contains == "") == (k.Lacks == "") {
			return errors.New("ax needs contains or lacks, and not both")
		}
	case ckNoText:
		k := c.NoText
		switch {
		case k.Text == "":
			return errors.New("no text")
		case len(k.In) == 0:
			return errors.New("no in")
		}
		for _, in := range k.In {
			if err := oneOf("in", in, noTextIn...); err != nil {
				return err
			}
			switch {
			case in == "panel" && off:
				return errors.New("a row with chrome: false has no panel")
			case in == "stored":
				if err := v.needTap("no_text in stored"); err != nil {
					return err
				}
			}
		}
	case ckPageOnly:
		k := c.PageOnly
		switch {
		case k.Text == "":
			return errors.New("no text")
		case v.calls[k.In] == nil:
			return fmt.Errorf("in %q names no earlier call", k.In)
		}
	case ckWithinMS:
		k := c.WithinMS
		switch {
		case !v.saved[k.From]:
			return fmt.Errorf("from %q is no earlier saved name", k.From)
		case !v.saved[k.To]:
			return fmt.Errorf("to %q is no earlier saved name", k.To)
		case k.MS < 0:
			return errors.New("ms is negative")
		}
	case ckCall:
		k := c.Call
		if v.calls[k.As] == nil {
			return fmt.Errorf("as %q names no earlier call", k.As)
		}
		return oneOf("state", k.State, "open", "done")
	case ckInitialize:
		k := c.Initialize
		if err := v.client(k.Client); err != nil {
			return err
		}
		switch {
		case k.Has == nil:
			return errors.New("no has")
		case !isObject(k.Has):
			return errors.New("has is a JSON object")
		}
	case ckCDP:
		k := c.CDP
		if len(k.Lists) == 0 {
			return errors.New("no lists")
		}
		for _, key := range k.Cover {
			if _, ok := k.Lists[key]; !ok {
				return fmt.Errorf("cover has %q, which has no list", key)
			}
		}
	case ckImage:
		k := c.Image
		switch {
		case off:
			return errors.New("a row with chrome: false has no image check")
		case !imageNameForm.MatchString(k.Name):
			return fmt.Errorf("the image name %q must have only a to z, 0 to 9, and -", k.Name)
		case v.images[k.Name]:
			return fmt.Errorf("the image name %q is two times in the row", k.Name)
		case strings.TrimSpace(k.Question) == "":
			return errors.New("no question")
		case strings.ContainsAny(k.Question, "|\n\r"):
			return errors.New("the question has a | or a line break")
		case strings.Contains(k.Question, "PASS") || strings.Contains(k.Question, "FAIL"):
			return errors.New("the question has a result word")
		}
		v.images[k.Name] = true
	}
	return nil
}

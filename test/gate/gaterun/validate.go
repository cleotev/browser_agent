//go:build lbatest

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/cleotev/browser_agent/test/gate/scratch"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

var (
	// A row id is a folder name of the evidence and a cell of the record.
	rowIDForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// An image name is a file name, and a cell of images.md.
	imageNameForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// reservedIDs are the names, in lower case, that a row can not have. A row starts with
// the removal of <out>/<evidence>/<id>, so one of the fixed names of that folder as an
// id would remove a file or a folder of the run. END is the last line of the record.
var reservedIDs = []string{"end", "ext", "ext-tap", "ext-next", "images.md", "gaterun.log", "server.err"}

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
		if slices.Contains(reservedIDs, key) {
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
	// The repository root, found only when a row has the field sandbox.
	root := sync.OnceValues(repo.Root)
	for _, r := range t.Rows {
		if err := validateRow(r); err != nil {
			return rowError(r, err)
		}
		if err := sandboxFile(r, root); err != nil {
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
	// The clients that run at this step: those with no start: false, and those of an
	// earlier do start.
	started map[string]bool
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
	if err := validateSandbox(r); err != nil {
		return err
	}

	v := &rowCheck{
		row: r, sources: map[string]bool{}, saved: map[string]bool{}, calls: map[string]*CallStep{},
		cmds: map[string]bool{}, images: map[string]bool{}, started: map[string]bool{},
	}
	for _, name := range builtinNames {
		// $registration and $ext_id have a value only in a row with a Chrome.
		v.sources[name] = !(r.Chrome.Off && slices.Contains(chromeNames, name))
	}
	// A fixed order gives the same message in each run.
	for _, key := range r.clientKeys() {
		c := r.Clients[key]
		switch {
		case !validName(key):
			return fmt.Errorf("the client key %q has a character that is no letter, digit, or _", key)
		case c.Name == "":
			return fmt.Errorf("client %s has no name", key)
		}
		// A program names only built-in names: no step ran yet when a client starts
		// with the row.
		if err := v.refs(&c); err != nil {
			return fmt.Errorf("client %s: program: %w", key, err)
		}
		v.started[key] = c.starts()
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
	// The cleanup sees each source of the steps. A value that a step did not give, as
	// the steps stopped first, is a NOTE of the live run.
	for i := range r.Cleanup {
		s := &r.Cleanup[i]
		if s.Kind != kindCmd && s.Kind != kindCall && s.Kind != kindUI {
			return cleanupError(i, s, errors.New("a cleanup step is cmd, call, or ui"))
		}
		if err := v.step(s); err != nil {
			return cleanupError(i, s, err)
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
	case c.Ext != extPlain && c.Ext != extNext:
		return fmt.Errorf("chrome: unknown ext value %q, want plain or next", c.Ext)
	// No call can pass on a home with no registration file or with the copy ext-next,
	// so such a home is the home of one row, and the runner never pairs or seeds it.
	case !c.Registered && (!c.OwnHome || c.seeded()):
		return errors.New("chrome: registered: false needs own_home: true and profile_seed: false")
	case c.Ext == extNext && (!c.OwnHome || c.seeded()):
		return errors.New("chrome: ext: \"next\" needs own_home: true and profile_seed: false")
	case c.Ext == extNext && c.Tap:
		return errors.New("chrome: ext: \"next\" excludes tap: true")
	}
	return nil
}

// validateSandbox holds the rules of the row field sandbox that read only the row
// (#493). The setup of the home writes the wrapper of the host into the registration
// file, so the home is the home of this row alone and has that file. The tap copy sends
// requests of its own, so a row with a profile runs on the plain copy.
func validateSandbox(r *Row) error {
	c := r.Chrome
	switch {
	case r.Sandbox == "":
		return nil
	case !sandboxNameForm.MatchString(r.Sandbox):
		return fmt.Errorf("sandbox: the value %q is not a name of small letters, digits, and -", r.Sandbox)
	case c.Off:
		return errors.New("sandbox: needs a Chrome, and the row has chrome: false")
	case !c.OwnHome:
		return errors.New("sandbox: needs own_home: true")
	case c.Tap:
		return errors.New("sandbox: excludes tap: true")
	case !c.Registered:
		return errors.New("sandbox: excludes registered: false")
	}
	for _, key := range r.clientKeys() {
		if r.Clients[key].Program != "" {
			return fmt.Errorf("sandbox: client %s has a program, and a row with sandbox starts only <bin>/lba", key)
		}
	}
	return nil
}

// sandboxFile is the rule of the field sandbox that reads the tree: the value names a
// profile file of test/gate/sandbox. root finds the repository root.
func sandboxFile(r *Row, root func() (string, error)) error {
	if r.Sandbox == "" {
		return nil
	}
	dir, err := root()
	if err != nil {
		return fmt.Errorf("sandbox: %w", err)
	}
	if info, err := os.Stat(sandboxProfile(dir, r.Sandbox)); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("sandbox: no profile file %s/%s.sb", sandboxDir, r.Sandbox)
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
	// The registration file lies below $home, so a row can write one of its own.
	underRoot := strings.HasPrefix(f.Path, "$root/") && len(f.Path) > len("$root/")
	switch {
	case !underRoot && f.Path != "$registration":
		return errors.New("the path must start with $root/, or be $registration")
	case slices.Contains(strings.Split(f.Path, "/"), ".."):
		return errors.New("the path has a .. part")
	}
	if f.Mode != "" {
		return octalMode(f.Mode)
	}
	return nil
}

// octalMode checks the octal text of a file mode, such as "0600".
func octalMode(text string) error {
	if n, err := strconv.ParseUint(text, 8, 32); err != nil || n > 0o777 {
		return fmt.Errorf("the mode %q is no octal file mode", text)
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
	case slices.Contains(builtinNames, name):
		return fmt.Errorf("the name %q is a built-in name", name)
	case strings.HasPrefix(name, clientPrefix):
		return fmt.Errorf("the name %q starts with %s, the prefix of the client ids", name, clientPrefix)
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

// live is the rule of a step that needs the daemon of a client: the client starts with
// the row, or a do start of it comes before the step.
func (v *rowCheck) live(key string) error {
	if !v.started[key] {
		return fmt.Errorf("client %s has start: false, and no do start of it comes before this step", key)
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
		if err := v.live(c.Client); err != nil {
			return err
		}
		switch {
		case c.Tool == "":
			return errors.New("no tool")
		case c.Tool == "browser_launch" && v.row.Sandbox == sandboxNoNetwork:
			return errors.New(`a row with sandbox: "no-network" has no browser_launch call`)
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
		results := e.Has != nil || e.Lacks != nil || e.Contains != nil
		switch {
		case e.Code != "" && results:
			return errors.New("expect has code, or has, lacks, and contains, and never both")
		case e.Code == "" && e.Source != "":
			return errors.New("expect has a source with no code")
		case e.Code == "" && !results:
			return errors.New("expect is empty")
		case e.Has != nil && !isObject(e.Has):
			return errors.New("expect: has is a JSON object")
		case e.Contains != nil:
			if err := containsForm(e.Contains); err != nil {
				return err
			}
		}
		if c.As != "" {
			if err := v.newAs(c.As); err != nil {
				return err
			}
			v.calls[c.As] = c
		}
		v.clientSource(c.Client)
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
		if err := v.client(c.Client); err != nil {
			return err
		}
		if c.do() == doStart {
			v.started[c.Client] = true
		} else if err := v.live(c.Client); err != nil {
			return err
		}
		v.clientSource(c.Client)
	default:
		return fmt.Errorf("unknown do value %q", c.Do)
	}
	return nil
}

// clientSource gives $client_<key> a source: the steps after the first call step that
// names the client (AM49). The runner sets its value when the daemon starts, but a
// files entry or an earlier step can not name it.
func (v *rowCheck) clientSource(key string) { v.sources[clientRef(key)] = true }

// containsForm checks the expect form contains: a JSON object from a path of the
// result to a list of one item or more. An empty list would pass on any result.
func containsForm(raw json.RawMessage) error {
	var paths map[string]json.RawMessage
	if err := json.Unmarshal(raw, &paths); err != nil || paths == nil {
		return errors.New("expect: contains is a JSON object of lists")
	}
	if len(paths) == 0 {
		return errors.New("expect: contains is empty")
	}
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		var items []json.RawMessage
		switch {
		case path == "":
			return errors.New("expect: contains has an empty path")
		case !strings.HasPrefix(strings.TrimSpace(string(paths[path])), "["), json.Unmarshal(paths[path], &items) != nil:
			return fmt.Errorf("expect: contains of %q is no JSON list", path)
		case len(items) == 0:
			return fmt.Errorf("expect: contains of %q is an empty list", path)
		}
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
	for _, name := range []string{"as", "in", "name", "role", "keys", "url", "gone", "contains", "match", "ms", "timeout", "link"} {
		if has[name] && !slices.Contains(r.need, name) && !slices.Contains(r.may, name) {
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
	"chrome_start": {may: []string{"link"}},
	"ungroup":      {need: []string{"name"}},
	"host_term":    {},
}

func (v *rowCheck) ui(u *UIStep) error {
	rule, ok := uiRules[u.Do]
	if !ok {
		return fmt.Errorf("unknown do value %q", u.Do)
	}
	has := map[string]bool{"in": u.In != "", "name": u.Name != "", "role": u.Role != "", "keys": u.Keys != "", "url": u.URL != "", "as": u.As != "", "link": u.Link != nil}
	if err := rule.check("do "+u.Do, has); err != nil {
		return err
	}
	switch {
	case u.Do == "click":
		if err := oneOf("in", u.In, clickScopes...); err != nil {
			return err
		}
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
		if v.row.Chrome.Off {
			return fmt.Errorf("a row with chrome: false has no wait for %s", w.For)
		}
		if err := oneOf("in", w.In, axScopes...); err != nil {
			return err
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
	if err := cmdEnv(c); err != nil {
		return err
	}
	if c.As != "" {
		if err := v.newAs(c.As); err != nil {
			return err
		}
		v.cmds[c.As] = true
	}
	return nil
}

// below reports whether the text of a path lies below one of the references, such as
// $root: it starts with the reference and a /, has more after it, and has no .. part.
func below(value string, refs ...string) bool {
	if slices.Contains(strings.Split(value, "/"), "..") {
		return false
	}
	return slices.ContainsFunc(refs, func(ref string) bool {
		rest, ok := strings.CutPrefix(value, ref+"/")
		return ok && rest != ""
	})
}

// The names that the three rules of cmdEnv read. The rules compare installScript,
// envProgram, and the base name of argv[0] with no case, because the file system of
// macOS has none.
const (
	envHome        = "HOME"
	envInstallBase = "LBA_INSTALL_BASE"
	installScript  = "install.sh"
	envProgram     = "/usr/bin/env"
)

// lbaNames are the base names of a program that is an lba: the tag rule of AM2 holds
// for a cmd step that starts one.
var lbaNames = []string{"lba", "lba-next"}

// isLba reports whether the base name of a program is that of an lba, with no case.
func isLba(base string) bool { return slices.Contains(lbaNames, strings.ToLower(base)) }

// cmdEnv holds the rules of AM2 for one cmd step (#481), so that no command of a row
// reaches the real account of the author. They read the text of the row, before the
// references get values.
//
//  1. A scratch variable in env, or in an item NAME=value of /usr/bin/env, has a value
//     below $root, and none changes the output folder of the run.
//  2. A step that runs the install script gives it a HOME that is $home, or that lies
//     below $home or $root, and it gives /usr/bin/env no option.
//  3. A program with the base name lba or lba-next starts with $bin/, $root/, or
//     $home/. The run checks its tag (rowRun.gateProgram).
//
// Rule 3 reads only argv[0], so it does not see an lba after /usr/bin/env or in the
// text of a shell.
func cmdEnv(c *CmdStep) error {
	// A fixed order gives the same message in each run.
	for _, name := range slices.Sorted(maps.Keys(c.Env)) {
		if name == "" || strings.Contains(name, "=") {
			return fmt.Errorf("env has the name %q, which is empty or has a =", name)
		}
		if err := scratchVar(name, c.Env[name]); err != nil {
			return err
		}
	}
	// An item NAME=value of /usr/bin/env takes the place of the entry of env with that
	// name, so rule 1 holds for it too.
	items, option := envItems(c)
	for _, item := range items {
		name, value, _ := strings.Cut(item, "=")
		if err := scratchVar(name, value); err != nil {
			return err
		}
	}

	_, install := c.Env[envInstallBase]
	for _, item := range c.Argv {
		install = install || strings.Contains(strings.ToLower(item), installScript) || strings.Contains(item, envInstallBase)
	}
	if install {
		// An option of env, such as -i or -u, takes the HOME of env and the scratch
		// variables out of the environment of the script. The lba that the script
		// installs and runs would then write to the real account.
		if option {
			return errors.New("install.sh takes no option of /usr/bin/env")
		}
		homes := envHomes(c, items)
		outside := func(value string) bool { return value != "$home" && !below(value, "$home", "$root") }
		if len(homes) == 0 || slices.ContainsFunc(homes, outside) {
			return errors.New("install.sh needs a HOME below $root or $home")
		}
	}

	if isLba(path.Base(c.Argv[0])) && !below(c.Argv[0], "$bin", "$root", "$home") {
		return fmt.Errorf("the program %s must start with $bin/, $root/, or $home/", c.Argv[0])
	}
	return nil
}

// scratchVar is rule 1 of cmdEnv for one variable that a cmd step gives its command.
func scratchVar(name, value string) error {
	switch {
	case name == scratch.EnvOut:
		return fmt.Errorf("env.%s: a row can not change the output folder of the run", name)
	case (name == scratch.EnvRoot || name == scratch.EnvHome) && !below(value, "$root"):
		return fmt.Errorf("env.%s must be below $root", name)
	}
	return nil
}

// envItems returns the items NAME=value that /usr/bin/env gets before its command, and
// whether an option of env stands among them. The read ends at the first item that is
// no option and no NAME=value. With another argv[0] it returns nothing.
func envItems(c *CmdStep) (items []string, option bool) {
	if !strings.EqualFold(c.Argv[0], envProgram) {
		return nil, false
	}
	for _, item := range c.Argv[1:] {
		switch {
		case strings.HasPrefix(item, "-"):
			option = true
		case strings.Contains(item, "="):
			items = append(items, item)
		default:
			return items, option
		}
	}
	return items, option
}

// envHomes returns each HOME value that a cmd step gives its command: the entry of
// env, and each item HOME=<value> of /usr/bin/env (envItems).
func envHomes(c *CmdStep, items []string) []string {
	var homes []string
	if value, ok := c.Env[envHome]; ok {
		homes = append(homes, value)
	}
	for _, item := range items {
		if value, ok := strings.CutPrefix(item, envHome+"="); ok {
			homes = append(homes, value)
		}
	}
	return homes
}

func oneOf(field, value string, list ...string) error {
	if !slices.Contains(list, value) {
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
		if err := oneOf("state", k.State, "present", "absent"); err != nil {
			return err
		}
		if k.Mode != "" {
			if k.State != "present" {
				return errors.New("mode goes only with state present")
			}
			return octalMode(k.Mode)
		}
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
		forms := 0
		for _, set := range []bool{k.Contains != "", k.Lacks != "", k.Absent, len(k.Whole) > 0} {
			if set {
				forms++
			}
		}
		switch {
		case forms != 1:
			return errors.New("ax needs one of contains, lacks, whole, and absent: true, and only one")
		case k.Absent && k.In == "chrome":
			// The first row of each read, the application, is in the scope chrome.
			return errors.New("ax absent: true takes no in: chrome, which each read has")
		case slices.Contains(k.Whole, ""):
			return errors.New("whole has an empty name")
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
		if err := v.live(k.Client); err != nil {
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
		// No rule ties a command of require to lists: a require that the tool can not
		// meet must reach the live run and fail there.
		for _, part := range []struct {
			name string
			keys []string
		}{
			{"cover", k.Cover},
			{"enables", slices.Sorted(maps.Keys(k.Enables))},
			{"paired", k.Paired},
			{"require", slices.Sorted(maps.Keys(k.Require))},
		} {
			for _, key := range part.keys {
				if _, ok := k.Lists[key]; !ok {
					return fmt.Errorf("%s has %q, which has no list", part.name, key)
				}
			}
		}
		for _, key := range slices.Sorted(maps.Keys(k.Enables)) {
			for _, cmd := range k.Enables[key] {
				if !strings.HasSuffix(cmd, ".enable") {
					return fmt.Errorf("enables of %q has %q, which is no .enable command", key, cmd)
				}
			}
		}
		// An empty require list would ask for nothing.
		for _, key := range slices.Sorted(maps.Keys(k.Require)) {
			if len(k.Require[key]) == 0 {
				return fmt.Errorf("require of %q is an empty list", key)
			}
		}
	case ckWindows:
		k := c.Windows
		switch {
		case off:
			return errors.New("a row with chrome: false has no windows check")
		case k.Count == nil:
			return errors.New("windows needs count")
		}
		if err := oneOf("in", k.In, "chrome"); err != nil {
			return err
		}
		return notNegative("count", k.Count)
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
		case k.In != "" && k.In != "window" && k.In != "chrome":
			return fmt.Errorf("image takes no in, or in: \"window\" or \"chrome\", not %q", k.In)
		}
		v.images[k.Name] = true
	}
	return nil
}

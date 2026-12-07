//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file reads the four kinds of tables of a run: the cell table, the client
// templates, the task files, and the chain rows. Each reader is strict: an unknown
// key, a missing key, an unknown reference, or a value out of its set is a table
// error that names its file.

const (
	modeEager    = "eager"
	modeDeferred = "deferred"
	endpointNone = "none"
	clientProbe  = "probe"
)

// samplingKeys are the six keys of sampling in each cell (ruling R10).
var samplingKeys = []string{"temperature", "top_p", "top_k", "max_tokens", "context_limit", "thinking"}

// Cell is one row of the cell table.
type Cell struct {
	ID            string                     `json:"id"`
	Client        string                     `json:"client"`
	Model         string                     `json:"model"`
	ProviderModel string                     `json:"provider_model,omitempty"`
	ServedExpect  *string                    `json:"served_expect"`
	Endpoint      string                     `json:"endpoint"`
	TimeLimitS    int                        `json:"time_limit_s"`
	DefaultMode   string                     `json:"default_mode"`
	T8Modes       []string                   `json:"t8_modes"`
	T9Task        string                     `json:"t9_task"`
	Chrome        bool                       `json:"chrome"`
	LimitTexts    []string                   `json:"limit_texts"`
	Sampling      map[string]json.RawMessage `json:"sampling"`
	Skip          string                     `json:"skip,omitempty"`
	SkipTasks     map[string]string          `json:"skip_tasks,omitempty"`
}

var cellRequired = []string{"id", "client", "model", "served_expect", "endpoint", "time_limit_s",
	"default_mode", "t8_modes", "t9_task", "chrome", "limit_texts", "sampling"}

// providerModel is the model id in the form of the provider of the client (fact H12):
// provider_model, or else model.
func (c *Cell) providerModel() string {
	if c.ProviderModel != "" {
		return c.ProviderModel
	}
	return c.Model
}

// hasModel reports whether the cell has a model and an endpoint, so that the rules of
// the served model and of the endpoint apply. The baseline has neither.
func (c *Cell) hasModel() bool { return c.Endpoint != endpointNone }

// skipOf returns the skip cause of a task in the cell: skip of the cell, then
// skip_tasks of the task.
func (c *Cell) skipOf(task string) string {
	if c.Skip != "" {
		return c.Skip
	}
	return c.SkipTasks[task]
}

// Block is a part of a template: the base, a mode, an endpoint, or tool_timeout.
type Block struct {
	Argv    []string          `json:"argv,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	PassEnv []string          `json:"pass_env,omitempty"`
	Files   []FileSpec        `json:"files,omitempty"`
}

// FileSpec is one file that the runner writes into the run folder before the start.
// A later entry with the same path is added to the end of the file. raw copies the
// bytes with no reference.
type FileSpec struct {
	Path string `json:"path"`
	From string `json:"from"`
	Mode string `json:"mode,omitempty"`
	Raw  bool   `json:"raw,omitempty"`
}

// Endpoint is the block of one endpoint of a template, with the log of the endpoint
// and the sources of its request lines and refusal lines. keep names files of the
// home of the runner (each starts with ~/) that a run must not change: a client of
// the endpoint that uses the default home of the person (#384, K14).
type Endpoint struct {
	Block
	Log     string   `json:"log,omitempty"`
	Request []Source `json:"request,omitempty"`
	Refusal []Source `json:"refusal,omitempty"`
	Keep    []string `json:"keep,omitempty"`
}

// Source names lines of client.log or of endpoint.log. A text source has match, a
// regular expression: for an answer its group 1 is the served model, and for a
// refusal its group 1 is the HTTP status, or fixed_status gives it. A JSON source has
// json, the keys that a JSON line must have: model and status are paths in the line,
// and not drops a model value. connection makes a refusal with no status a refusal of
// the connection (status 0). A lookup source reads file, a path in the client home
// $run/home ("from": "home"): group 1 of the first line that match fits is an id,
// and lookup gives the served model from an HTTP reply for that id (#384, H13). Its
// endpoint has no request source, and its refusal sources read client.log (#470).
type Source struct {
	From        string         `json:"from"`
	File        string         `json:"file,omitempty"`
	Lookup      *Lookup        `json:"lookup,omitempty"`
	Match       string         `json:"match,omitempty"`
	JSON        map[string]any `json:"json,omitempty"`
	Model       string         `json:"model,omitempty"`
	Status      string         `json:"status,omitempty"`
	FixedStatus int            `json:"fixed_status,omitempty"`
	Not         []string       `json:"not,omitempty"`
	Connection  bool           `json:"connection,omitempty"`
	re          *regexp.Regexp
}

const (
	fromClient   = "client"
	fromEndpoint = "endpoint"
	fromHome     = "home"
)

// isLookup reports whether the served sources of an endpoint are one lookup source.
func isLookup(list []Source) bool { return len(list) == 1 && list[0].Lookup != nil }

// Lookup is the HTTP part of a lookup source: url with the reference $id, the
// variable of the runner whose value goes in the header Authorization as a bearer
// key, and model, the path of the served model in the JSON reply.
type Lookup struct {
	URL    string `json:"url"`
	KeyEnv string `json:"key_env"`
	Model  string `json:"model"`
}

// Calls tells how the tool calls of the model are read from client.log (D9, plan 5.2,
// rule 4). A line that has the keys of select holds calls: the line itself, or each
// element of the list at items that has the keys of item. name is the path of the
// tool name, and an LBA tool has the name prefix. error is the path of an error flag
// in the call itself, and result names the lines of the results. No client needs a
// rule for a bridge tool: the Hermes stream names the LBA tool of a tool_call that
// passed, and has no line for one that Hermes refused (facts H6 and H14, #384).
type Calls struct {
	Select map[string]any `json:"select"`
	Items  string         `json:"items,omitempty"`
	Item   map[string]any `json:"item,omitempty"`
	Name   string         `json:"name"`
	ID     string         `json:"id,omitempty"`
	Prefix string         `json:"prefix"`
	Error  string         `json:"error,omitempty"`
	Result *ResultLines   `json:"result,omitempty"`
}

// ResultLines names the result lines of the calls, linked by id.
type ResultLines struct {
	Select map[string]any `json:"select"`
	Items  string         `json:"items,omitempty"`
	Item   map[string]any `json:"item,omitempty"`
	ID     string         `json:"id"`
	Error  string         `json:"error"`
}

// SizeSource names the lines of one file of a run that hold the prompt size of one
// model request, in tokens (#361, UC20). from is client (client.log) or endpoint
// (endpoint.log). A text source has match, whose group 1 is the size. A JSON source
// reads client.log: json has the keys that a line must have, and tokens the paths of
// the numbers whose sum is the size.
type SizeSource struct {
	From   string         `json:"from"`
	Match  string         `json:"match,omitempty"`
	JSON   map[string]any `json:"json,omitempty"`
	Tokens []string       `json:"tokens,omitempty"`
	re     *regexp.Regexp
}

// Template is the client template of one client (D24), clients/<client>/client.json.
type Template struct {
	Block
	Modes       map[string]Block    `json:"modes"`
	Endpoints   map[string]Endpoint `json:"endpoints"`
	Version     []string            `json:"version"`
	Stop        []string            `json:"stop"`
	Served      map[string][]Source `json:"served"`
	Calls       *Calls              `json:"calls"`
	ToolTimeout *Block              `json:"tool_timeout"`
	PromptSize  []SizeSource        `json:"prompt_size"`
	// RealProfile holds files that replace the base file of the same path in a run with
	// --real-profile (#368): a client config with the release lba, the client name
	// m3c-<cell>, and no scratch variable.
	RealProfile *Block `json:"real_profile,omitempty"`

	dir  string          // The template folder.
	file string          // client.json, for the errors.
	raw  []byte          // The text of client.json.
	refs map[string]bool // Each reference name of the template and of its files that are not raw.
}

// allFiles returns the file entries of each block of the template.
func (tpl *Template) allFiles() []FileSpec {
	files := slices.Clone(tpl.Files)
	for _, b := range tpl.Modes {
		files = append(files, b.Files...)
	}
	for _, ep := range tpl.Endpoints {
		files = append(files, ep.Files...)
	}
	if tpl.ToolTimeout != nil {
		files = append(files, tpl.ToolTimeout.Files...)
	}
	if tpl.RealProfile != nil {
		files = append(files, tpl.RealProfile.Files...)
	}
	return files
}

var templateRequired = []string{"argv", "env", "pass_env", "files", "modes", "endpoints", "version", "stop", "served", "calls", "tool_timeout", "prompt_size"}

// Answer is one entry of the task key answers of #360.
type Answer struct {
	Prompt  string `json:"prompt"`
	Click   string `json:"click"`
	AfterMS *int   `json:"after_ms,omitempty"`
	Times   *int   `json:"times,omitempty"`
}

const answerAfterMS = 600 // The default and the least wait before a click (#360).

func (a Answer) afterMS() int {
	if a.AfterMS == nil {
		return answerAfterMS
	}
	return *a.AfterMS
}

func (a Answer) times() int {
	if a.Times == nil {
		return 1
	}
	return *a.Times
}

// Task is one task of a task file of #350.
type Task struct {
	ID           string          `json:"id"`
	Test         string          `json:"test"`
	Category     string          `json:"category"`
	Page         string          `json:"page"`
	Prompt       string          `json:"prompt"`
	Check        json.RawMessage `json:"check"`
	Needs        []string        `json:"needs"`
	TimeLimitS   *int            `json:"time_limit_s,omitempty"`
	Answers      []Answer        `json:"answers,omitempty"`
	ToolTimeoutS *int            `json:"tool_timeout_s,omitempty"`

	checks []Check
	file   string
}

var taskRequired = []string{"id", "test", "category", "page", "prompt", "check", "needs"}

// The three check forms of #350.
const (
	formReport = "report"
	formT9     = "t9"
	formFile   = "file"
)

// Check is one check of a task, after readChecks read its form.
type Check struct {
	What  string         `json:"what"`
	Match map[string]any `json:"match,omitempty"`
	Count *int           `json:"count,omitempty"`
	Tool  string         `json:"tool,omitempty"`
	Path  string         `json:"path,omitempty"`
}

// Row is one chain row of chains/<claim>.json.
type Row struct {
	ID       string `json:"id"`
	Claim    string `json:"claim"`
	Test     string `json:"test"`
	Cell     string `json:"cell"`
	Task     string `json:"task"`
	Mode     string `json:"mode"`
	Need     string `json:"need"`
	Expect   Expect `json:"expect"`
	Accepted string `json:"accepted,omitempty"`
	file     string
}

var rowRequired = []string{"id", "claim", "test", "cell", "task", "mode", "need", "expect"}

// Expect is what the selected runs of a chain row must meet.
type Expect struct {
	Record   map[string]any `json:"record,omitempty"`
	Served   bool           `json:"served,omitempty"`
	Report   RowReports     `json:"report,omitempty"`
	T9       *RowT9         `json:"t9,omitempty"`
	MinCalls *int           `json:"min_calls,omitempty"`
}

// RowReport is the check form report of a chain row, with no what.
type RowReport struct {
	Match map[string]any `json:"match"`
	Count *int           `json:"count,omitempty"`
}

// RowReports is the key report of a chain row: one RowReport, or a list of them
// that a run must each meet (#384 step R6: CC3 wants the load of its page and no
// click report).
type RowReports []RowReport

func (r *RowReports) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*r = nil // as the pointer form of before: null is no report check
		return nil
	}
	raw := []json.RawMessage{data}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		if len(raw) == 0 {
			return errors.New("report is an empty list")
		}
	}
	*r = nil
	for _, item := range raw {
		var one RowReport
		if err := strictDecode(item, &one, nil); err != nil {
			return err
		}
		*r = append(*r, one)
	}
	return nil
}

// RowT9 is the check form t9 of a chain row, with no what.
type RowT9 struct {
	Tool string `json:"tool"`
}

// tables are all the tables of one call.
type tables struct {
	dir       string // The folder of the cell table.
	cellsFile string
	cells     map[string]*Cell
	order     []string // The cell ids in the order of the file.
	templates map[string]*Template
	tasks     map[string]*Task   // Each task of each task file, by id.
	fileTasks map[string][]*Task // The tasks of each task file, in the order of the file.
	rows      []*Row             // Each chain row, in the order of the files.
}

// tableError is an error of a table. It names the file.
type tableError struct {
	file string
	err  error
}

func (e *tableError) Error() string { return e.file + ": " + e.err.Error() }

func tableErr(file string, format string, args ...any) error {
	return &tableError{file, fmt.Errorf(format, args...)}
}

// strictDecode decodes raw into v with no unknown key, and wants each required key.
func strictDecode(raw []byte, v any, required []string) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return err
	}
	if keys == nil {
		return errors.New("not an object")
	}
	for _, k := range required {
		if _, ok := keys[k]; !ok {
			return fmt.Errorf("no key %q", k)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// readArray reads a file that holds one JSON array of objects.
func readArray(file string) ([]json.RawMessage, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var list []json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("not a JSON array: %v", err)
	}
	return list, nil
}

var idForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// loadTables reads the cell table at cellsFile and the folders beside it: clients/,
// tasks/, and chains/.
func loadTables(cellsFile string) (*tables, error) {
	abs, err := filepath.Abs(cellsFile)
	if err != nil {
		return nil, err
	}
	t := &tables{dir: filepath.Dir(abs), cellsFile: abs, cells: map[string]*Cell{},
		templates: map[string]*Template{}, tasks: map[string]*Task{}, fileTasks: map[string][]*Task{}}
	if err := t.loadTasks(); err != nil {
		return nil, err
	}
	if err := t.loadCells(); err != nil {
		return nil, err
	}
	if err := t.loadRows(); err != nil {
		return nil, err
	}
	if err := t.checkCellsOfRows(); err != nil {
		return nil, err
	}
	return t, nil
}

func (t *tables) loadCells() error {
	data, err := os.ReadFile(t.cellsFile)
	if err != nil {
		return tableErr(t.cellsFile, "%v", errors.Unwrap(err))
	}
	var top struct {
		Cells []json.RawMessage `json:"cells"`
	}
	if err := strictDecode(data, &top, []string{"cells"}); err != nil {
		return tableErr(t.cellsFile, "%v", err)
	}
	for i, raw := range top.Cells {
		c := &Cell{}
		if err := strictDecode(raw, c, cellRequired); err != nil {
			return tableErr(t.cellsFile, "cell %d: %v", i+1, err)
		}
		if err := t.checkCell(c); err != nil {
			if te := (*tableError)(nil); errors.As(err, &te) {
				return err // The error of a template names its own file.
			}
			return tableErr(t.cellsFile, "cell %s: %v", c.ID, err)
		}
		t.cells[c.ID] = c
		t.order = append(t.order, c.ID)
	}
	if len(t.order) == 0 {
		return tableErr(t.cellsFile, "no cell")
	}
	return nil
}

func (t *tables) checkCell(c *Cell) error {
	switch {
	case !idForm.MatchString(c.ID):
		return fmt.Errorf("the id must have lower-case letters, digits, and '-'")
	case t.cells[c.ID] != nil:
		return fmt.Errorf("the id is in the table two times")
	case c.TimeLimitS < 1:
		return fmt.Errorf("time_limit_s must be 1 or more")
	case c.DefaultMode != modeEager && c.DefaultMode != modeDeferred:
		return fmt.Errorf("default_mode must be eager or deferred")
	case c.Endpoint == endpointNone && (c.Model != "" || c.ServedExpect == nil || *c.ServedExpect != "" || c.ProviderModel != ""):
		return fmt.Errorf("a cell with the endpoint none has an empty model and served_expect, and no provider_model")
	case c.Endpoint != endpointNone && c.Model == "":
		return fmt.Errorf("a cell with an endpoint has a model")
	case c.Endpoint != endpointNone && c.ServedExpect != nil && *c.ServedExpect == "":
		return fmt.Errorf("served_expect is null (not known yet) or the served text, not empty")
	case c.SkipTasks != nil && len(c.SkipTasks) == 0:
		return fmt.Errorf("skip_tasks is empty")
	}
	for _, m := range c.T8Modes {
		if m != modeEager && m != modeDeferred {
			return fmt.Errorf("t8_modes has %q", m)
		}
	}
	if slices.Contains(c.LimitTexts, "") {
		return fmt.Errorf("limit_texts has an empty text")
	}
	keys := slices.Sorted(maps.Keys(c.Sampling))
	want := slices.Sorted(slices.Values(samplingKeys))
	if !slices.Equal(keys, want) {
		return fmt.Errorf("sampling must have the six keys %s, it has %s", strings.Join(want, ", "), strings.Join(keys, ", "))
	}
	for task, cause := range c.SkipTasks {
		if t.tasks[task] == nil {
			return fmt.Errorf("skip_tasks names the unknown task id %q", task)
		}
		if cause == "" {
			return fmt.Errorf("skip_tasks has no cause for %s", task)
		}
	}
	if t.tasks[c.T9Task] == nil || t.tasks[c.T9Task].Test != "T9" {
		return fmt.Errorf("t9_task %q is no task of T9", c.T9Task)
	}
	tpl, err := t.template(c.Client)
	if err != nil {
		return err
	}
	if c.Endpoint != endpointNone {
		if _, ok := tpl.Endpoints[c.Endpoint]; !ok {
			return fmt.Errorf("the template %s has no endpoint %q", tpl.file, c.Endpoint)
		}
	}
	return nil
}

// template returns the template of a client, and reads it first if needed.
func (t *tables) template(client string) (*Template, error) {
	if tpl, ok := t.templates[client]; ok {
		return tpl, nil
	}
	if !idForm.MatchString(client) {
		return nil, fmt.Errorf("the client %q is no folder name", client)
	}
	dir := filepath.Join(t.dir, "clients", client)
	file := filepath.Join(dir, "client.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, tableErr(file, "no template of the client %s: %v", client, errors.Unwrap(err))
	}
	tpl := &Template{dir: dir, file: file, raw: data}
	if err := strictDecode(data, tpl, templateRequired); err != nil {
		return nil, tableErr(file, "%v", err)
	}
	if err := t.checkTemplate(tpl); err != nil {
		return nil, tableErr(file, "%v", err)
	}
	t.templates[client] = tpl
	return tpl, nil
}

// templateRefs are the references of a template (test/README.md, "test/gate/clientrun").
var templateRefs = []string{"prompt", "run", "home", "lba", "root", "chrome_home", "bin", "cell",
	"model", "provider_model", "base", "limit_s", "work"}

// knownTemplateRef reports whether name is a reference of a template. toolTimeout
// adds the two references of the block tool_timeout (#360).
func knownTemplateRef(name string, toolTimeout bool) bool {
	if slices.Contains(templateRefs, name) {
		return true
	}
	if key, ok := strings.CutPrefix(name, "sampling_"); ok && slices.Contains(samplingKeys, key) {
		return true
	}
	return toolTimeout && (name == "tool_timeout_s" || name == "tool_timeout_ms")
}

func (t *tables) checkTemplate(tpl *Template) error {
	if len(tpl.Argv) == 0 {
		return errors.New("argv is empty")
	}
	for mode := range tpl.Modes {
		if mode != modeEager && mode != modeDeferred {
			return fmt.Errorf("modes has %q", mode)
		}
	}
	tpl.refs = map[string]bool{}
	check := func(where string, b Block, toolTimeout bool) error {
		known := func(name string) bool {
			tpl.refs[name] = true
			return knownTemplateRef(name, toolTimeout)
		}
		for _, s := range b.Argv {
			if err := checkRefs(s, known); err != nil {
				return fmt.Errorf("%s argv: %v", where, err)
			}
		}
		for name, v := range b.Env {
			if !envName.MatchString(name) {
				return fmt.Errorf("%s env: %q is no variable name", where, name)
			}
			if err := checkRefs(v, known); err != nil {
				return fmt.Errorf("%s env %s: %v", where, name, err)
			}
		}
		for _, name := range b.PassEnv {
			if !envName.MatchString(name) {
				return fmt.Errorf("%s pass_env: %q is no variable name", where, name)
			}
		}
		for _, f := range b.Files {
			if err := t.checkFile(tpl, f, known); err != nil {
				return fmt.Errorf("%s files: %v", where, err)
			}
		}
		return nil
	}
	if err := check("the base", tpl.Block, false); err != nil {
		return err
	}
	for name, b := range tpl.Modes {
		if err := check("modes."+name, b, false); err != nil {
			return err
		}
	}
	for name, ep := range tpl.Endpoints {
		if name == endpointNone || !idForm.MatchString(name) {
			return fmt.Errorf("endpoints has the name %q", name)
		}
		if err := check("endpoints."+name, ep.Block, false); err != nil {
			return err
		}
		if err := checkSources(ep.Request, false, false); err != nil {
			return fmt.Errorf("endpoints.%s request: %v", name, err)
		}
		if err := checkSources(ep.Refusal, true, false); err != nil {
			return fmt.Errorf("endpoints.%s refusal: %v", name, err)
		}
		from := map[string]bool{}
		for _, s := range slices.Concat(ep.Request, ep.Refusal, tpl.Served[name]) {
			from[s.From] = true
		}
		switch {
		case isLookup(tpl.Served[name]):
			// The one exception (#470): a lookup gives one answer with no line, so the
			// refusals of client.log come after it, in line order.
			if len(ep.Request) > 0 {
				return fmt.Errorf("endpoints.%s request: an endpoint with a lookup source has no request source", name)
			}
			if slices.ContainsFunc(ep.Refusal, func(s Source) bool { return s.From != fromClient }) {
				return fmt.Errorf(`endpoints.%s refusal: an endpoint with a lookup source reads its refusals in client.log ("from": "client")`, name)
			}
		case len(from) > 1:
			return fmt.Errorf("the sources of the endpoint %s read two files: each source of one endpoint reads client, endpoint, or home", name)
		}
		if from[fromEndpoint] && ep.Log == "" {
			return fmt.Errorf("the endpoint %s has sources in its log and no log", name)
		}
		for _, k := range ep.Keep {
			if rest, ok := strings.CutPrefix(k, "~/"); !ok || rest == "" || !filepath.IsLocal(rest) {
				return fmt.Errorf("endpoints.%s keep: %q is no file of the home of the runner (~/<path>)", name, k)
			}
		}
	}
	for name, list := range tpl.Served {
		if _, ok := tpl.Endpoints[name]; !ok {
			return fmt.Errorf("served names the endpoint %q, which endpoints has not", name)
		}
		if err := checkSources(list, false, true); err != nil {
			return fmt.Errorf("served.%s: %v", name, err)
		}
		if len(list) > 1 && slices.ContainsFunc(list, func(s Source) bool { return s.Lookup != nil }) {
			return fmt.Errorf("served.%s: a lookup source is the only source of its endpoint", name)
		}
	}
	if tpl.ToolTimeout != nil {
		if err := check("tool_timeout", *tpl.ToolTimeout, true); err != nil {
			return err
		}
	}
	if rp := tpl.RealProfile; rp != nil {
		if len(rp.Argv) > 0 || len(rp.Env) > 0 || len(rp.PassEnv) > 0 || len(rp.Files) == 0 {
			return errors.New("real_profile has only files")
		}
		for _, f := range rp.Files {
			if !slices.ContainsFunc(tpl.Files, func(b FileSpec) bool { return b.Path == f.Path }) {
				return fmt.Errorf("real_profile files: %q is no path of a file of the base", f.Path)
			}
		}
		if err := check("real_profile", *rp, false); err != nil {
			return err
		}
	}
	if c := tpl.Calls; c != nil {
		switch {
		case len(c.Select) == 0 || c.Name == "":
			return errors.New("calls needs select and name")
		case c.Result != nil && (len(c.Result.Select) == 0 || c.Result.ID == "" || c.Result.Error == "" || c.ID == ""):
			return errors.New("calls.result needs select, id, and error, and calls needs id")
		}
	}
	return checkSizeSources(tpl.PromptSize)
}

// checkSizeSources checks the sources of prompt_size (#361).
func checkSizeSources(list []SizeSource) error {
	for i := range list {
		s := &list[i]
		switch {
		case s.From != fromClient && s.From != fromEndpoint:
			return fmt.Errorf("prompt_size source %d: from must be client or endpoint", i+1)
		case (s.Match == "") == (s.JSON == nil):
			return fmt.Errorf("prompt_size source %d: one of match and json", i+1)
		case s.Match != "" && s.Tokens != nil:
			return fmt.Errorf("prompt_size source %d: a match source has no tokens: its group gives the size", i+1)
		case s.JSON != nil && s.From != fromClient:
			return fmt.Errorf("prompt_size source %d: a json source reads client.log", i+1)
		case s.JSON != nil && (len(s.Tokens) == 0 || slices.Contains(s.Tokens, "")):
			return fmt.Errorf("prompt_size source %d: a json source needs tokens, the paths of the numbers of the size", i+1)
		}
		if s.Match != "" {
			re, err := regexp.Compile(s.Match)
			if err != nil {
				return fmt.Errorf("prompt_size source %d: %v", i+1, err)
			}
			if re.NumSubexp() != 1 {
				return fmt.Errorf("prompt_size source %d: match needs one group, the size", i+1)
			}
			s.re = re
		}
	}
	return nil
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// checkFile checks one file entry of a template. Its from must be a file below the
// folder of the cell table.
func (t *tables) checkFile(tpl *Template, f FileSpec, known func(string) bool) error {
	if f.Path == "" || f.From == "" {
		return errors.New("a file needs path and from")
	}
	if !strings.HasPrefix(f.Path, "$run/") && !strings.HasPrefix(f.Path, "$home/") && !strings.HasPrefix(f.Path, "$work/") {
		return fmt.Errorf("the path %q is not in the run folder: it starts with $run/, $home/, or $work/", f.Path)
	}
	if err := checkRefs(f.Path, known); err != nil {
		return err
	}
	if _, err := fileMode(f.Mode); err != nil {
		return err
	}
	src := filepath.Join(tpl.dir, f.From)
	if rel, err := filepath.Rel(t.dir, src); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return fmt.Errorf("from %q is outside the folder of the cell table", f.From)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("from %q: %v", f.From, errors.Unwrap(err))
	}
	if !f.Raw {
		if err := checkRefs(string(data), known); err != nil {
			return fmt.Errorf("from %q: %v", f.From, err)
		}
	}
	return nil
}

// fileMode reads the mode of a file entry: an octal text such as 0600. Empty is 0600.
func fileMode(text string) (os.FileMode, error) {
	if text == "" {
		return 0o600, nil
	}
	n, err := strconv.ParseUint(text, 8, 32)
	if err != nil || n > 0o777 || n&0o600 != 0o600 {
		return 0, fmt.Errorf("the mode %q is no octal mode with read and write for the user", text)
	}
	return os.FileMode(n), nil
}

func checkSources(list []Source, refusal, served bool) error {
	for i := range list {
		s := &list[i]
		if s.From == fromHome || s.Lookup != nil || s.File != "" {
			if err := checkLookup(s, served); err != nil {
				return fmt.Errorf("source %d: %v", i+1, err)
			}
			continue
		}
		switch {
		case s.From != fromClient && s.From != fromEndpoint:
			return fmt.Errorf("source %d: from must be client, endpoint, or home", i+1)
		case (s.Match == "") == (s.JSON == nil):
			return fmt.Errorf("source %d: one of match and json", i+1)
		case s.Match != "" && (s.Model != "" || s.Status != "" || s.Not != nil):
			return fmt.Errorf("source %d: a match source has no model, status, or not: its group gives the value", i+1)
		case s.JSON != nil && s.From != fromClient:
			return fmt.Errorf("source %d: a json source reads client.log", i+1)
		case s.JSON != nil && s.FixedStatus != 0:
			return fmt.Errorf("source %d: a json source has no fixed_status", i+1)
		case !refusal && (s.Status != "" || s.FixedStatus != 0 || s.Connection):
			return fmt.Errorf("source %d: status, fixed_status, and connection are for a refusal", i+1)
		case refusal && (s.Model != "" || s.Not != nil):
			return fmt.Errorf("source %d: model and not are for an answer", i+1)
		}
		if s.Match != "" {
			re, err := regexp.Compile(s.Match)
			if err != nil {
				return fmt.Errorf("source %d: %v", i+1, err)
			}
			if re.NumSubexp() > 1 {
				return fmt.Errorf("source %d: match has more than one group", i+1)
			}
			if refusal && re.NumSubexp() == 0 && s.FixedStatus == 0 && !s.Connection {
				return fmt.Errorf("source %d: a refusal match needs a group for the status, fixed_status, or connection", i+1)
			}
			s.re = re
		}
	}
	return nil
}

// checkLookup checks a lookup source: only in served, from home, a file in the
// home, a match with one group (the id), and a lookup with url ($id in it), key_env,
// and model.
func checkLookup(s *Source, served bool) error {
	switch {
	case !served:
		return errors.New("a lookup source (from home) is for served only")
	case s.From != fromHome || s.Lookup == nil:
		return errors.New("a source with from home needs lookup, and lookup needs from home")
	case s.File == "" || !filepath.IsLocal(s.File):
		return errors.New("a lookup source needs file, a path in the client home")
	case s.JSON != nil || s.Model != "" || s.Not != nil || s.Status != "" || s.FixedStatus != 0 || s.Connection:
		return errors.New("a lookup source has file, match, and lookup only")
	case !strings.HasPrefix(s.Lookup.URL, "https://") || !strings.Contains(s.Lookup.URL, "$id"):
		return errors.New("lookup.url needs https:// and the reference $id: the key goes in its header")
	case !envName.MatchString(s.Lookup.KeyEnv):
		return errors.New("lookup.key_env needs a variable name")
	case s.Lookup.Model == "":
		return errors.New("lookup.model needs the path of the model in the reply")
	}
	re, err := regexp.Compile(s.Match)
	if err != nil {
		return err
	}
	if s.Match == "" || re.NumSubexp() != 1 {
		return errors.New("a lookup source needs match with one group, the id")
	}
	s.re = re
	return nil
}

// taskRefs are the references of a task (#350).
var taskRefs = []string{"base", "port", "pages", "chrome_home"}

func knownTaskRef(name string) bool { return slices.Contains(taskRefs, name) }

// answerPrompts are the prompt kinds of an answer (#360).
var answerPrompts = []string{kindSite, kindProtected, kindDownload, kindHandover}

func (t *tables) loadTasks() error {
	dir := filepath.Join(t.dir, "tasks")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return tableErr(dir, "no folder tasks")
	}
	if err != nil {
		return tableErr(dir, "%v", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		file := filepath.Join(dir, e.Name())
		list, err := readArray(file)
		if err != nil {
			return tableErr(file, "%v", err)
		}
		for i, raw := range list {
			task := &Task{file: file}
			if err := strictDecode(raw, task, taskRequired); err != nil {
				return tableErr(file, "task %d: %v", i+1, err)
			}
			if err := t.checkTask(task); err != nil {
				return tableErr(file, "task %s: %v", task.ID, err)
			}
			t.tasks[task.ID] = task
			t.fileTasks[file] = append(t.fileTasks[file], task)
		}
	}
	return nil
}

func (t *tables) checkTask(task *Task) error {
	switch {
	case !idForm.MatchString(task.ID):
		return errors.New("the id must have lower-case letters, digits, and '-'")
	case t.tasks[task.ID] != nil:
		return fmt.Errorf("the id is also in %s", t.tasks[task.ID].file)
	case testRuns[task.Test] == 0:
		return fmt.Errorf("test %q is none of T8, T9, T23, HARD, T25, RETRY", task.Test)
	case task.Prompt == "":
		return errors.New("the prompt is empty")
	case task.TimeLimitS != nil && *task.TimeLimitS < 1:
		return errors.New("time_limit_s must be 1 or more")
	case task.ToolTimeoutS != nil && *task.ToolTimeoutS < 1:
		return errors.New("tool_timeout_s must be 1 or more")
	case task.Answers != nil && len(task.Answers) == 0:
		return errors.New("answers is empty")
	}
	for _, s := range []string{task.Prompt, task.Page} {
		if err := checkRefs(s, knownTaskRef); err != nil {
			return err
		}
	}
	for i, a := range task.Answers {
		switch {
		case !slices.Contains(answerPrompts, a.Prompt):
			return fmt.Errorf("answer %d: prompt must be one of %s", i+1, strings.Join(answerPrompts, ", "))
		case a.Click == "":
			return fmt.Errorf("answer %d: click is empty", i+1)
		case a.AfterMS != nil && *a.AfterMS < answerAfterMS:
			return fmt.Errorf("answer %d: after_ms must be %d or more", i+1, answerAfterMS)
		case a.Times != nil && *a.Times < 1:
			return fmt.Errorf("answer %d: times must be 1 or more", i+1)
		}
	}
	checks, err := readChecks(task.Check)
	if err != nil {
		return err
	}
	for _, c := range checks {
		for _, s := range checkTexts(c) {
			if err := checkRefs(s, knownTaskRef); err != nil {
				return fmt.Errorf("check %s: %v", c.What, err)
			}
		}
	}
	task.checks = checks
	return nil
}

// readChecks reads the check of a task: one object or a list of objects.
func readChecks(raw json.RawMessage) ([]Check, error) {
	var list []json.RawMessage
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("check: %v", err)
		}
	} else {
		list = []json.RawMessage{raw}
	}
	if len(list) == 0 {
		return nil, errors.New("check is empty")
	}
	var checks []Check
	for i, item := range list {
		var head struct {
			What string `json:"what"`
		}
		if err := json.Unmarshal(item, &head); err != nil {
			return nil, fmt.Errorf("check %d: %v", i+1, err)
		}
		var c Check
		var err error
		switch head.What {
		case formReport:
			var k struct {
				What  string         `json:"what"`
				Match map[string]any `json:"match"`
				Count *int           `json:"count,omitempty"`
			}
			if err = strictDecode(item, &k, []string{"what", "match"}); err == nil {
				c = Check{What: k.What, Match: k.Match, Count: k.Count}
				err = checkMatch(k.Match, k.Count)
			}
		case formT9:
			var k struct {
				What string `json:"what"`
				Tool string `json:"tool"`
			}
			if err = strictDecode(item, &k, []string{"what", "tool"}); err == nil {
				c = Check{What: k.What, Tool: k.Tool}
				if k.Tool == "" {
					err = errors.New("tool is empty")
				}
			}
		case formFile:
			var k struct {
				What string `json:"what"`
				Path string `json:"path"`
			}
			if err = strictDecode(item, &k, []string{"what", "path"}); err == nil {
				c = Check{What: k.What, Path: k.Path}
				if k.Path == "" {
					err = errors.New("path is empty")
				}
			}
		default:
			err = fmt.Errorf("the check form %q is none of report, t9, file", head.What)
		}
		if err != nil {
			return nil, fmt.Errorf("check %d: %v", i+1, err)
		}
		checks = append(checks, c)
	}
	return checks, nil
}

func checkMatch(match map[string]any, count *int) error {
	if len(match) == 0 {
		return errors.New("match is empty")
	}
	for k, v := range match {
		switch v.(type) {
		case string, float64, bool:
		default:
			return fmt.Errorf("match %s is no text, number, or true or false", k)
		}
	}
	if count != nil && *count < 0 {
		return errors.New("count must be 0 or more")
	}
	return nil
}

// checkTexts returns the strings of a check that take references: the values of
// match and the path.
func checkTexts(c Check) []string {
	var list []string
	for _, v := range c.Match {
		if s, ok := v.(string); ok {
			list = append(list, s)
		}
	}
	if c.Path != "" {
		list = append(list, c.Path)
	}
	return list
}

func (t *tables) loadRows() error {
	dir := filepath.Join(t.dir, "chains")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // No chain row yet.
	}
	if err != nil {
		return tableErr(dir, "%v", err)
	}
	seen := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		file := filepath.Join(dir, e.Name())
		list, err := readArray(file)
		if err != nil {
			return tableErr(file, "%v", err)
		}
		for i, raw := range list {
			r := &Row{file: file}
			if err := strictDecode(raw, r, rowRequired); err != nil {
				return tableErr(file, "row %d: %v", i+1, err)
			}
			if err := t.checkRow(r); err != nil {
				return tableErr(file, "row %s: %v", r.ID, err)
			}
			if other, ok := seen[r.ID]; ok {
				return tableErr(file, "row %s: the id is also in %s", r.ID, other)
			}
			seen[r.ID] = file
			t.rows = append(t.rows, r)
		}
	}
	return nil
}

var rowIDForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// checkRow checks a chain row. Its expect is read again with no unknown key at each
// level, because an object of an unknown key would else pass.
func (t *tables) checkRow(r *Row) error {
	switch {
	case !rowIDForm.MatchString(r.ID):
		return errors.New("the id must have letters, digits, '.', '_', and '-'")
	case testRuns[r.Test] == 0:
		return fmt.Errorf("test %q is none of T8, T9, T23, HARD, T25, RETRY", r.Test)
	case r.Need != "one" && r.Need != "each":
		return errors.New("need must be one or each")
	case r.Mode != "" && r.Mode != modeEager && r.Mode != modeDeferred:
		return errors.New("mode must be empty, eager, or deferred")
	case r.Task != "" && t.tasks[r.Task] == nil:
		return fmt.Errorf("task %q is no task id", r.Task)
	case r.Accepted != "" && !acceptedForm.MatchString(r.Accepted):
		return errors.New("accepted must have the form <date>: <cause>")
	}
	if r.Cell == "" {
		return errors.New("cell is empty")
	}
	for _, rep := range r.Expect.Report {
		if err := checkMatch(rep.Match, rep.Count); err != nil {
			return fmt.Errorf("expect.report: %v", err)
		}
	}
	if r.Expect.T9 != nil && r.Expect.T9.Tool == "" {
		return errors.New("expect.t9: tool is empty")
	}
	if r.Expect.MinCalls != nil && *r.Expect.MinCalls < 0 {
		return errors.New("expect.min_calls must be 0 or more")
	}
	for key := range r.Expect.Record {
		if !slices.Contains(recordKeys(), key) {
			return fmt.Errorf("expect.record has %q, which is no key of the record", key)
		}
	}
	return nil
}

var acceptedForm = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}: \S`)

// checkCellsOfRows checks that the cell of each row is in the cell table. It runs
// after loadCells, because the rows are read first.
func (t *tables) checkCellsOfRows() error {
	for _, r := range t.rows {
		if t.cells[r.Cell] == nil {
			return tableErr(r.file, "row %s: cell %q is not in %s", r.ID, r.Cell, t.cellsFile)
		}
	}
	return nil
}

// testTasks returns the tasks of the task file of a test, in the order of the file.
func (t *tables) testTasks(test string) ([]*Task, error) {
	file := filepath.Join(t.dir, "tasks", strings.ToLower(test)+".json")
	if _, err := os.Stat(file); err != nil {
		return nil, tableErr(file, "no task file of the test %s", test)
	}
	list := t.fileTasks[file]
	for _, task := range list {
		if task.Test != test {
			return nil, tableErr(file, "task %s has the test %s, not %s", task.ID, task.Test, test)
		}
	}
	return list, nil
}

// refName is the name of a reference: the longest run of letters, digits, and _.
var refName = regexp.MustCompile(`^[A-Za-z0-9_]+`)

// checkRefs fails on a reference that known does not know, and on a lone $.
func checkRefs(s string, known func(string) bool) error {
	_, err := expand(s, func(name string) (string, bool, error) {
		if !known(name) {
			return "", false, fmt.Errorf("unknown reference $%s", name)
		}
		return "$" + name, true, nil
	})
	return err
}

// expand puts the value of each reference in its place, in one pass, so a value
// that holds a $ is not read again. $$ gives one $. value returns the text of a
// name, and false to keep the reference as it is.
func expand(s string, value func(name string) (string, bool, error)) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '$' {
			b.WriteByte('$')
			i++
			continue
		}
		name := refName.FindString(s[i+1:])
		if name == "" {
			return "", fmt.Errorf("a $ with no name at byte %d", i)
		}
		v, ok, err := value(name)
		if err != nil {
			return "", err
		}
		if ok {
			b.WriteString(v)
		} else {
			b.WriteString("$" + name)
		}
		i += len(name)
	}
	return b.String(), nil
}

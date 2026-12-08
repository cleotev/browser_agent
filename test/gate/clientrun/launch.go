//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// This file builds the client command of one run from its template: the argv, the
// env, the pass_env names, the files, the version and stop commands, with each
// reference filled. The dry run prints it, and the live run starts it.

// planned is one planned run: the one run of run, or one entry of a grid.
type planned struct {
	cell  *Cell
	task  *Task
	mode  string
	n     int
	entry *listRun // The entry of the list file; nil for run.

	// A pair run of T25 (#360): peer is the other run of the pair, and actor marks
	// the run of the actor, which comes first.
	peer  *planned
	actor bool
}

// fileOut is one file of the run, with its text.
type fileOut struct {
	path string
	mode os.FileMode
	data []byte
	raw  bool
	from []string
}

// launch is the client command of one run.
type launch struct {
	argv     []string
	env      map[string]string // The env of the template, with no value of pass_env.
	passEnv  []string
	files    []*fileOut
	version  []string
	stop     []string
	limit    int // Seconds.
	endpoint *Endpoint
	served   []Source // nil: the template has no source of the served model for the endpoint.
	prompt   string
	page     string
	checks   []Check
}

// session values that a run fills: with no session (a dry run) they stay references.
type values struct {
	run, lba, bin, root, chromeHome string
	port                            int // 0: no server yet.
	pages                           string
	real                            bool // --real-profile: the files of real_profile replace those of the base (#368).
}

// base returns http://127.0.0.1:<port>, or "" with no server.
func (v values) base() string {
	if v.port == 0 {
		return ""
	}
	return "http://127.0.0.1:" + strconv.Itoa(v.port)
}

// taskValue fills a reference of a task (#350). A value that the call does not have
// yet keeps the reference.
func (v values) taskValue(name string) (string, bool, error) {
	var s string
	switch name {
	case "base":
		s = v.base()
	case "port":
		if v.port != 0 {
			s = strconv.Itoa(v.port)
		}
	case "pages":
		s = v.pages
	case "chrome_home":
		s = v.chromeHome
	default:
		return "", false, fmt.Errorf("unknown reference $%s", name)
	}
	return s, s != "", nil
}

// samplingText is the text of one sampling value, and false for null.
func samplingText(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	var compact bytes.Buffer
	if json.Compact(&compact, raw) == nil {
		return compact.String(), true
	}
	return string(raw), true
}

// buildLaunch makes the client command of one run. dry keeps the references of the
// session values that a dry run does not have.
func (t *tables) buildLaunch(p *planned, v values, dry bool) (*launch, error) {
	tpl, err := t.template(p.cell.Client)
	if err != nil {
		return nil, err
	}
	l := &launch{env: map[string]string{}}
	l.limit = p.cell.TimeLimitS
	if p.task.TimeLimitS != nil {
		l.limit = *p.task.TimeLimitS
	}

	// The task: prompt, page, and check.
	fill := func(s string) (string, error) { return expand(s, v.taskValue) }
	if l.prompt, err = fill(p.task.Prompt); err != nil {
		return nil, tableErr(p.task.file, "task %s: %v", p.task.ID, err)
	}
	if l.page, err = fill(p.task.Page); err != nil {
		return nil, tableErr(p.task.file, "task %s: %v", p.task.ID, err)
	}
	for _, c := range p.task.checks {
		c2 := c
		if c.Match != nil {
			c2.Match = map[string]any{}
			for k, mv := range c.Match {
				if s, ok := mv.(string); ok {
					if mv, err = fill(s); err != nil {
						return nil, tableErr(p.task.file, "task %s: %v", p.task.ID, err)
					}
				}
				c2.Match[k] = mv
			}
		}
		if c.Path != "" {
			if c2.Path, err = fill(c.Path); err != nil {
				return nil, tableErr(p.task.file, "task %s: %v", p.task.ID, err)
			}
		}
		l.checks = append(l.checks, c2)
	}

	// The references of the template.
	home, work := filepath.Join(v.run, "home"), filepath.Join(v.run, "work")
	ref := func(name string) (string, bool, error) {
		var s string
		switch name {
		case "prompt":
			s = l.prompt
		case "run":
			s = v.run
		case "home":
			s = home
		case "work":
			s = work
		case "lba":
			s = v.lba
		case "bin":
			s = v.bin
		case "root":
			s = v.root
		case "chrome_home":
			s = v.chromeHome
			if s == "" && !dry {
				return "", true, nil // A session with no Chrome home: the empty text.
			}
		case "cell":
			s = p.cell.ID
		case "model":
			s = p.cell.Model
		case "provider_model":
			s = p.cell.providerModel()
		case "base":
			s = v.base()
		case "limit_s":
			s = strconv.Itoa(l.limit)
		case "tool_timeout_s", "tool_timeout_ms":
			// Only the block tool_timeout names them, and only a task with
			// tool_timeout_s adds that block (#360).
			if n := p.task.ToolTimeoutS; n != nil {
				s = strconv.Itoa(*n)
				if name == "tool_timeout_ms" {
					s = strconv.Itoa(*n * 1000)
				}
			}
		default:
			key, ok := strings.CutPrefix(name, "sampling_")
			if !ok || !slices.Contains(samplingKeys, key) {
				return "", false, fmt.Errorf("unknown reference $%s", name)
			}
			text, set := samplingText(p.cell.Sampling[key])
			if !set {
				return "", false, fmt.Errorf("$%s is null in the cell %s", name, p.cell.ID)
			}
			return text, true, nil
		}
		if s == "" {
			if dry {
				return "", false, nil
			}
			return "", false, fmt.Errorf("$%s has no value", name)
		}
		return s, true, nil
	}
	tplErr := func(err error) error { return tableErr(tpl.file, "cell %s: %v", p.cell.ID, err) }

	// The blocks in the order base, tool_timeout, mode, endpoint. tool_timeout comes
	// right after the base, so a line that it adds to a file of the base continues the
	// last mapping of that file: the timeout key under mcp_servers.lba of the Hermes
	// config.yaml (#360).
	base := tpl.Block
	if v.real && tpl.RealProfile != nil {
		base.Files = slices.Clone(base.Files)
		for i, f := range base.Files {
			if j := slices.IndexFunc(tpl.RealProfile.Files, func(rf FileSpec) bool { return rf.Path == f.Path }); j >= 0 {
				base.Files[i] = tpl.RealProfile.Files[j]
			}
		}
	}
	blocks := []Block{base}
	if p.task.ToolTimeoutS != nil && tpl.ToolTimeout != nil {
		blocks = append(blocks, *tpl.ToolTimeout)
	}
	if b, ok := tpl.Modes[p.mode]; ok {
		blocks = append(blocks, b)
	}
	if p.cell.Endpoint != endpointNone {
		ep := tpl.Endpoints[p.cell.Endpoint]
		l.endpoint = &ep
		blocks = append(blocks, ep.Block)
		if list, ok := tpl.Served[p.cell.Endpoint]; ok && len(list) > 0 {
			l.served = list
		}
	}
	// words fills the references of a word list of argv, version, or stop. A word of
	// the template that starts with ~/ is below the home of the runner, as log and keep
	// are, so no template holds a home path. The value of a reference stays as it is.
	words := func(list []string) ([]string, error) {
		var out []string
		for _, s := range list {
			word, err := expand(homePath(s), ref)
			if err != nil {
				return nil, tplErr(err)
			}
			out = append(out, word)
		}
		return out, nil
	}
	seen := map[string]*fileOut{}
	for _, b := range blocks {
		argv, err := words(b.Argv)
		if err != nil {
			return nil, err
		}
		l.argv = append(l.argv, argv...)
		for name, s := range b.Env {
			// A variable whose whole value is a sampling reference with null is not set.
			if key, ok := strings.CutPrefix(s, "$sampling_"); ok && slices.Contains(samplingKeys, key) {
				if _, set := samplingText(p.cell.Sampling[key]); !set {
					delete(l.env, name)
					continue
				}
			}
			val, err := expand(s, ref)
			if err != nil {
				return nil, tplErr(fmt.Errorf("env %s: %v", name, err))
			}
			l.env[name] = val
		}
		for _, name := range b.PassEnv {
			if !slices.Contains(l.passEnv, name) {
				l.passEnv = append(l.passEnv, name)
			}
		}
		for _, f := range b.Files {
			path, err := expand(f.Path, ref)
			if err != nil {
				return nil, tplErr(err)
			}
			path = filepath.Clean(path)
			if !dry && !strings.HasPrefix(path, v.run+string(filepath.Separator)) {
				return nil, tplErr(fmt.Errorf("the file %s is not in the run folder", path))
			}
			data, err := os.ReadFile(filepath.Join(tpl.dir, f.From))
			if err != nil {
				return nil, tplErr(err)
			}
			if !f.Raw {
				text, err := expand(string(data), ref)
				if err != nil {
					return nil, tplErr(fmt.Errorf("from %s: %v", f.From, err))
				}
				data = []byte(text)
			}
			mode, _ := fileMode(f.Mode)
			if out, ok := seen[path]; ok {
				// A later entry with the same path is added to the end of the file.
				out.data = append(out.data, data...)
				out.from = append(out.from, f.From)
				out.raw = out.raw && f.Raw
				continue
			}
			out := &fileOut{path: path, mode: mode, data: data, raw: f.Raw, from: []string{f.From}}
			seen[path] = out
			l.files = append(l.files, out)
		}
	}
	for _, f := range l.files {
		if strings.HasSuffix(f.path, ".json") && !json.Valid(f.data) {
			return nil, tplErr(fmt.Errorf("the file %s is no valid JSON after the references", f.path))
		}
	}
	if l.version, err = words(tpl.Version); err != nil {
		return nil, err
	}
	if l.stop, err = words(tpl.Stop); err != nil {
		return nil, err
	}
	return l, nil
}

// clientEnv is the environment of the client: PATH, HOME, TMPDIR, the env of the
// template, and each pass_env name that the runner has. No other variable.
func (l *launch) clientEnv() []string {
	env := envOf(l.env)
	for _, name := range l.passEnv {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// writeFiles writes the files of the run.
func (l *launch) writeFiles() error {
	for _, f := range l.files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, f.data, f.mode); err != nil {
			return err
		}
		if err := os.Chmod(f.path, f.mode); err != nil {
			return err
		}
	}
	return nil
}

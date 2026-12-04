//go:build lbatest

package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/test/gate/scratch"
)

// This file holds the run in the real Chrome profile of the person, with the release
// build (#368, gate step G-C): the refusals of the rules 1 to 6, the fixed address of
// the test server, the check of a daemon that stays among the daemons of the person,
// the audit cut, and the guard lines of the real audit file and of the config folder.
// The runner starts no scratch tool, seeds nothing, and clicks nothing: the person
// answers each prompt by hand.

const (
	realAddr   = "127.0.0.1:8765" // defaultAddr of test/server: the site answer of the person is for one host and port.
	realPort   = 8765
	realPrefix = "m3c-" // The client name of a run is m3c-<cell>.
)

// The variables that no client and no lba mcp of the real profile gets (rule 2). The
// tools/list helper sets LBA_TEST_ROOT for its own lba mcp only (rule 8).
var scratchVars = []string{scratch.EnvRoot, scratch.EnvHome, "CFFIXED_USER_HOME"}

// realName is the client name of a cell in the real profile.
func realName(cell string) string { return realPrefix + cell }

// realRule is the refusal line of one rule.
func realRule(n int, name, format string, args ...any) string {
	return fmt.Sprintf("FAIL real-profile: rule %d, %s: %s", n, name, fmt.Sprintf(format, args...))
}

// realRefusal checks the planned runs against the rules of the real profile (#368)
// and returns the first refusal line, or "". It starts no program but go version.
func (r *runner) realRefusal(plan []*planned) string {
	for _, name := range scratchVars {
		if _, ok := os.LookupEnv(name); ok {
			return realRule(2, "no scratch variable", "the environment of clientrun has %s", name)
		}
	}
	for _, p := range plan {
		t := p.task
		if line := r.realPage(t); line != "" {
			return line
		}
		for _, need := range t.Needs {
			switch need {
			case "act:type_secret", "type_secret":
				return realRule(5, "no secrets file", "task %s needs %s", t.ID, need)
			case "browser_launch":
				return realRule(6, "no change of the config", "task %s needs browser_launch: Chrome is open before the run", t.ID)
			}
		}
		if len(t.Answers) > 0 {
			return realRule(1, "no seed", "task %s has answers, and the runner clicks no prompt: the person answers by hand", t.ID)
		}
		if p.peer != nil {
			return realRule(1, "no seed", "a pair run of T25 needs a scratch Chrome")
		}
		vals := values{run: filepath.Join(os.TempDir(), "m3c"), lba: r.lba, bin: r.bin, port: realPort,
			pages: filepath.Join(r.repo, "test", "pages"), real: true}
		l, err := r.t.buildLaunch(p, vals, true)
		if err != nil {
			return "FAIL table: " + err.Error()
		}
		if name := l.scratchVar(); name != "" {
			return realRule(2, "no scratch variable", "the client config of %s %s names %s: the template needs a real_profile block", p.cell.ID, t.ID, name)
		}
	}
	if line := realBuild(r.lba); line != "" {
		return line
	}
	return ""
}

// realPage is rule 4: the page of a task is a file under test/pages/, as a valid
// relative path of the test server's file system (#423; M3 allowed test/pages/m3/t8/
// only), whose text names no host but 127.0.0.1 and localhost (some pages under
// test/pages/ load scripts or frames of other hosts into the real profile), and the
// prompt opens it on $base, which is http://127.0.0.1:8765, and names no other URL.
func (r *runner) realPage(t *Task) string {
	page := t.Page
	refuse := func(format string, args ...any) string {
		return realRule(4, "no page outside the local test pages", format, args...)
	}
	// The path check comes first, so no file outside test/pages/ is opened.
	if !fs.ValidPath(page) {
		return refuse("task %s has the page %q, not one under test/pages/", t.ID, page)
	}
	file := filepath.Join(r.repo, "test", "pages", filepath.FromSlash(page))
	if !fileIs(file) {
		return refuse("task %s: no file test/pages/%s", t.ID, page)
	}
	if host := foreignHost(file); host != "" {
		return refuse("task %s: the page test/pages/%s names %s, and only the test server may load in the real profile", t.ID, page, host)
	}
	switch {
	case !strings.Contains(t.Prompt, "$base/"+page):
		return refuse("the prompt of task %s does not open $base/%s", t.ID, page)
	case strings.Contains(t.Prompt, "://"):
		return refuse("the prompt of task %s names a URL that is not on $base", t.ID)
	}
	return ""
}

// urlHostRE finds the host of each absolute URL (scheme://host) and of each
// scheme-relative URL in a quote ("//host) of a page.
var urlHostRE = regexp.MustCompile(`(?:://|["']//)([^/:?#"'\s<>)\\]*)`)

// foreignHost returns the first host other than 127.0.0.1 and localhost, the hosts of
// the test server, that the page file names in a URL, quoted, or "". It fails closed:
// a URL whose host the page builds at run time ("http://" + host) and a file that
// cannot be read count as foreign. It reads the page file only, so it does not follow
// the frames or scripts of the page, and it cannot see a URL that a script builds from
// the query of the page; the task files of the real profile name no such page.
func foreignHost(file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return "no host that can be read: " + err.Error()
	}
	for _, m := range urlHostRE.FindAllSubmatch(data, -1) {
		switch host := string(m[1]); host {
		case "127.0.0.1", "localhost":
		case "":
			return "a host that it builds at run time"
		default:
			return fmt.Sprintf("the host %q", host)
		}
	}
	return ""
}

func fileIs(file string) bool {
	info, err := os.Stat(file)
	return err == nil && info.Mode().IsRegular()
}

// scratchVar returns the first scratch variable that the client command or a file of
// the run names, or "".
func (l *launch) scratchVar() string {
	for _, name := range scratchVars {
		if _, ok := l.env[name]; ok || slices.Contains(l.passEnv, name) {
			return name
		}
		for _, word := range l.argv {
			if strings.Contains(word, name) {
				return name
			}
		}
		for _, f := range l.files {
			if bytes.Contains(f.data, []byte(name)) {
				return name
			}
		}
	}
	return ""
}

// realBuild is rule 3: the lba of the clients is the release build of make build. go
// version -m must read it and must print no -tags=lbatest, and the program must not
// hold the name of a scratch variable (needTag).
func realBuild(lba string) string {
	out, err := exec.Command("go", "version", "-m", lba).CombinedOutput()
	if err != nil {
		return realRule(3, "no tagged build", "go version -m %s: %s: run make build", lba, oneLine(string(out)+" "+err.Error()))
	}
	if strings.Contains(string(out), "-tags=lbatest") {
		return realRule(3, "no tagged build", "go version -m %s has -tags=lbatest: run make build", lba)
	}
	if needTag(lba) == nil {
		return realRule(3, "no tagged build", "%s holds the name %s of a tagged build", lba, scratch.EnvHome)
	}
	return ""
}

// buildLine is the vcs.revision and vcs.modified of go version -m, for the lines of a
// call.
func buildLine(lba string) string {
	out, _ := exec.Command("go", "version", "-m", lba).Output()
	rev, mod := "none", "none"
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "build" {
			if v, ok := strings.CutPrefix(f[1], "vcs.revision="); ok {
				rev = v
			}
			if v, ok := strings.CutPrefix(f[1], "vcs.modified="); ok {
				mod = v
			}
		}
	}
	return fmt.Sprintf("vcs.revision=%s vcs.modified=%s", rev, mod)
}

// realOut checks the output folder of a call in the real profile: an absolute path
// outside the repository, and for a new grid a folder with nothing in it but an empty
// m3 folder (a new, empty folder for each step run).
func (r *runner) realOut(m3 string) error {
	out := filepath.Dir(m3)
	if !filepath.IsAbs(out) {
		return fmt.Errorf("the output folder %s is no absolute path", out)
	}
	if rel, err := filepath.Rel(r.repo, out); err == nil && !strings.HasPrefix(rel, "..") {
		return fmt.Errorf("the output folder %s is inside the repository", out)
	}
	if r.o.verb == "run" || r.o.resume != "" {
		// A resume goes on in the folder of its list file, and a run adds one run folder
		// to the folder of its step (a repeat of one run, #368).
		return nil
	}
	for _, dir := range []string{out, m3} {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			if dir == out && e.Name() == "m3" {
				continue
			}
			return fmt.Errorf("the output folder %s is not new: it has %s (use a new folder ~/lba-gate-evidence/m3/g-c-<UTC>/)", out, filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

// realState is the state folder of the release build: ~/Library/Application
// Support/lba of the current user. It never reads LBA_TEST_ROOT.
func realState() (string, error) {
	home, err := paths.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "lba"), nil
}

// realSockets returns the names of the sockets in the real socket folder whose pid
// lives, before the client of a run starts. The daemons of the person are among them.
func realSockets() map[string]bool {
	state, err := realState()
	if err != nil {
		return nil
	}
	names := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Join(state, "sock"))
	for _, e := range entries {
		if pid, ok := paths.SocketPID(e.Name()); ok {
			if _, alive := (scratch.RealProcs{}).Info(pid); alive {
				names[e.Name()] = true
			}
		}
	}
	return names
}

// realDaemons returns the pids of the live lba mcp of the run in the real socket
// folder: a socket that was not in before, whose process runs lba with --client-name
// m3c-<cell>. A socket of before, and a new one of another client, does not count, and
// gets no signal.
func realDaemons(before map[string]bool, lba, name string) []int {
	state, err := realState()
	if err != nil {
		return nil
	}
	return liveDaemonsIn(filepath.Join(state, "sock"), lba, name, before)
}

// realAudit is the audit file of the release build (internal/paths, AuditPath).
func realAudit() (string, error) {
	state, err := realState()
	if err != nil {
		return "", err
	}
	return filepath.Join(state, "audit.jsonl"), nil
}

// realProcs returns the pids of the live processes that run lba mcp with
// --client-name name. A daemon removes its socket first when it ends, and then writes
// the end lines of its open calls, so the audit cut waits for these processes too.
func realProcs(lba, name string) []int {
	out, err := exec.Command("/bin/ps", "-axo", "pid=,command=").Output()
	if err != nil {
		return nil
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		pidText, command, ok := strings.Cut(strings.TrimSpace(line), " ")
		command = strings.TrimSpace(command)
		if !ok || !strings.HasPrefix(command, lba+" mcp") || !hasClientName(command, name) {
			continue
		}
		var pid int
		if _, err := fmt.Sscan(pidText, &pid); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// cutAudit writes to dest each line of the audit file src whose client is name and
// whose ts is from from to to (rule 8). It opens src only to read it. With no src it
// writes an empty dest.
func cutAudit(src, dest, name string, from, to time.Time) error {
	var kept bytes.Buffer
	f, err := os.Open(src)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		defer f.Close()
		lo, hi := float64(from.UnixNano())/1e9, float64(to.UnixNano())/1e9
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			var head struct {
				Client string  `json:"client"`
				TS     float64 `json:"ts"`
			}
			if json.Unmarshal(sc.Bytes(), &head) == nil && head.Client == name && head.TS >= lo && head.TS <= hi {
				kept.Write(sc.Bytes())
				kept.WriteByte('\n')
			}
		}
		if err := sc.Err(); err != nil {
			return err
		}
	}
	return os.WriteFile(dest, kept.Bytes(), 0o600)
}

// auditMark is the state of the real audit file at one time: its line count, the
// sha256 of its bytes, and its inode.
type auditMark struct {
	lines int
	sum   string
	inode uint64
}

// markAudit reads an audit file. The sum is of its first n lines, and of all lines for
// n < 0. A missing file gives 0 lines, the sum of no byte, and inode 0.
func markAudit(file string, n int) (auditMark, error) {
	f, err := os.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return auditMark{sum: fmt.Sprintf("%x", sha256.Sum256(nil))}, nil
	}
	if err != nil {
		return auditMark{}, err
	}
	defer f.Close()
	var m auditMark
	if info, err := f.Stat(); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			m.inode = st.Ino
		}
	}
	h := sha256.New()
	rd := bufio.NewReader(f)
	for {
		line, err := rd.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			if n < 0 || m.lines < n {
				h.Write(line)
			}
			m.lines++
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return auditMark{}, err
		}
	}
	m.sum = fmt.Sprintf("%x", h.Sum(nil))
	return m, nil
}

// configList is the list of the config folder ~/.config/lba: the name, the size, and
// the time of each entry. It reads no file (rules 5 and 6).
func configList() string {
	home, err := paths.Home()
	if err != nil {
		return "error: " + err.Error()
	}
	entries, err := os.ReadDir(filepath.Join(home, ".config", "lba"))
	if errors.Is(err, fs.ErrNotExist) {
		return "no folder"
	}
	if err != nil {
		return "error: " + err.Error()
	}
	var list []string
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			list = append(list, e.Name()+" (no stat)")
			continue
		}
		list = append(list, fmt.Sprintf("%s %d %s", e.Name(), info.Size(), info.ModTime().UTC().Format(time.RFC3339)))
	}
	if len(list) == 0 {
		return "empty"
	}
	return strings.Join(list, ", ")
}

// realGuard holds the marks of the real profile before the first run of a call.
type realGuard struct {
	file   string // The real audit file.
	audit  auditMark
	config string
}

// realBefore takes the marks before the first run and prints them.
func (s *session) realBefore() error {
	file, err := realAudit()
	if err != nil {
		return err
	}
	m, err := markAudit(file, -1)
	if err != nil {
		return fmt.Errorf("the real audit file: %v", err)
	}
	s.guard = &realGuard{file: file, audit: m, config: configList()}
	s.r.printf("AUDIT before: lines=%d sha256=%s inode=%d", m.lines, m.sum, m.inode)
	s.r.printf("CONFIG before: %s", s.guard.config)
	return nil
}

// realAfter reads the marks again after the last run, also after a signal, and
// prints them with one PASS or FAIL line each. It reports whether both held: the
// audit file has each line of before, in the same order and in the same inode, and
// the list of the config folder did not change.
func (s *session) realAfter() bool {
	g := s.guard
	if g == nil {
		return true
	}
	ok := true
	m, err := markAudit(g.file, g.audit.lines)
	switch {
	case err != nil:
		ok = false
		s.r.printf("FAIL AUDIT after: %v", err)
	default:
		s.r.printf("AUDIT after: lines=%d sha256-of-first-%d=%s inode=%d", m.lines, g.audit.lines, m.sum, m.inode)
		// With no audit file before (inode 0), the run makes the file: no line was lost.
		if m.lines < g.audit.lines || m.sum != g.audit.sum || g.audit.inode != 0 && m.inode != g.audit.inode {
			ok = false
			s.r.printf("FAIL AUDIT: the real audit file lost or changed a line of before, or has another inode (rule 8)")
		} else {
			s.r.printf("PASS AUDIT: the real audit file has each line of before, in the same order, plus %d new lines", m.lines-g.audit.lines)
		}
	}
	after := configList()
	s.r.printf("CONFIG after: %s", after)
	if after != g.config {
		ok = false
		s.r.printf("FAIL CONFIG: the list of ~/.config/lba changed (rules 5 and 6)")
	} else {
		s.r.printf("PASS CONFIG: the list of ~/.config/lba is the same")
	}
	return ok
}

// realSetup is the session of the real profile: the marks, the check of the fixed
// port, and the test server on it. No scratch tool, no register, no pairing, no seed.
func (s *session) realSetup() error {
	if err := s.realBefore(); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", realAddr)
	if err != nil {
		return fmt.Errorf("the port %s is taken: %v", realAddr, err)
	}
	if err := ln.Close(); err != nil {
		return err
	}
	if err := s.startServer(); err != nil {
		return err
	}
	if s.port != realPort {
		return fmt.Errorf("the test server listens on port %d, not %d", s.port, realPort)
	}
	s.r.printf("PERSON: at the first call of the first run, Chrome shows the site prompt for %s: select \"Always allow\". A task of T8 has no protected action: select \"Decline\" in any other prompt, and the record of that run gets a note.", realAddr)
	return nil
}

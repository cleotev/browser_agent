//go:build lbatest

// Command m3base checks the base of M3 (#347, plan D27) one time: it compares the tree
// and the built programs with each fact of plan section 6 that the M3 issues cite. It
// starts no Chrome and needs no swiftc. It reports and does not repair, and it writes no
// file. Only a build with the tag lbatest has the command.
//
// Usage:
//
//	m3base --bin <dir> [--root <dir>]
//
// --bin is the folder with lba (tagged), probe, investigate, and gaterun. --root is the
// tree that the text checks read, by default the repository root. The checks tools-off,
// tools-on, toolsize, and seed-verb run the programs of --bin, and audit-keys reads the
// compiled-in audit.End, so --root does not change them.
//
// Each check prints BASE <id> PASS <detail> or BASE <id> FAIL <detail>. Each spec anchor
// prints ANCHOR <name> line=<n>, or ANCHOR <name> FAIL <detail>.
//
// Exit codes: 0 when no line has FAIL, 1 when one line or more has FAIL or when the
// command finds no repository root or no absolute path of --bin (then it prints no
// line), 2 bad usage.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const usage = "usage: m3base --bin <dir> [--root <dir>]"

const (
	specFile       = "BROWSER_AGENT_SPEC.md"
	budgetTokens   = 3000 // Rule R5: the list stays under 3,000 tokens.
	screenshotTool = "screenshot"
)

// offTools is the default list of M2.2: each tool but the screenshot tool.
var offTools = []string{"act", "browser_launch", "browser_status", "find", "hand_over",
	"navigate", "page_text", "read_page", "tab_add", "tab_close", "tab_list", "tab_open", "wait_for"}

// promptKeys are the five prompt keys of an audit end line (spec 17.4, Audit).
var promptKeys = []string{"rules", "source", "answer", "joined", "site"}

// The usage line of gaterun seed starts with seedStart and names each of seedFlags.
const seedStart = "gaterun seed --bin <dir> --port <n>"

var seedFlags = []string{"--lba", "--pid", "--profile", "--site"}

// contractHeading starts the heading of spec section 17.4, for the check spec-17.4 and
// the anchor m2.2-contract.
const contractHeading = "### 17.4 M2.2 contract"

// m22Pages are the pages of test/pages/m22 that #358 and #363 use.
var m22Pages = []string{"download.html", "captcha-turnstile.html", "captcha-recaptcha.html", "buy.html"}

// recordLine is the run line of a gate record, in the form of test/acceptance/M2.1.md.
var recordLine = regexp.MustCompile(`^## Run of record: commit [0-9a-f]{7,}, 20[0-9]{2}-[0-9]{2}-[0-9]{2}`)

// In test/server/main.go, formTag is the key form of the log line, and routeText is the
// route /204.
var (
	formTag   = regexp.MustCompile(`json:"form[",]`)
	routeText = `case "/204"`
)

// The lines of investigate toolsize that the tool checks read.
var (
	measuredLine   = regexp.MustCompile(`^measured screenshot=(on|off) tools=(\d+) `)
	projectionLine = regexp.MustCompile(`^projection screenshot=(on|off) (tools=\d+ bytes=\d+ tokens=(\d+) over_budget=(true|false))$`)
)

// check is one BASE line.
type check struct {
	id  string
	run func(*base) result
}

// checks are the BASE lines, in the order of the table of #347.
var checks = []check{
	{"tools-off", (*base).toolsOff},
	{"tools-on", (*base).toolsOn},
	{"toolsize", (*base).toolsize},
	{"audit-keys", (*base).auditKeys},
	{"seed-verb", (*base).seedVerb},
	{"const-KEEP_MS", constCheck("extension/src/grants.ts", "KEEP_MS", 120_000)},
	{"const-ACT_ITEMS", constCheck("extension/src/tools/act.ts", "ACT_ITEMS", 20)},
	{"const-MOVE_STEPS", constCheck("extension/src/input.ts", "MOVE_STEPS", 5)},
	{"const-MOVE_MS", constCheck("extension/src/input.ts", "MOVE_MS", 75)},
	{"const-PRESS_MS", constCheck("extension/src/input.ts", "PRESS_MS", 60)},
	{"const-QUIET_PERIOD_MS", constCheck("extension/src/quiet.ts", "QUIET_PERIOD_MS", 300)},
	{"spec-17.4", lineCheck(specFile, func(l string) bool { return strings.HasPrefix(l, contractHeading) })},
	{"record-m2.2", lineCheck("test/acceptance/M2.2.md", recordLine.MatchString)},
	{"server-form", (*base).serverForm},
	{"pages-m22", (*base).pagesM22},
}

// anchor is one spec line that the M3 issues cite. A line matches when it starts with
// start after its leading spaces. keys are names that the line must have in backticks.
type anchor struct {
	name, start string
	keys        []string
}

// anchors are the ANCHOR lines, in the order of the table of #347 (TBD-8).
var anchors = []anchor{
	{name: "T8", start: "| T8 |"},
	{name: "T9", start: "| T9 |"},
	{name: "T23", start: "| T23 |"},
	{name: "T25", start: "| T25 |"},
	{name: "pass-bars", start: "First pass bars"},
	{name: "test-levels", start: "### 10.1 Test levels"},
	{name: "hermes-names", start: "Hermes as a client (verified 2026-10-28"},
	{name: "m3", start: "3. M3, client and model conformance"},
	{name: "loop-breaker", start: "**Loop breaker.**"},
	{name: "audit-17.1", start: "**Audit.** Two lines for each"},
	{name: "pointer-d12", start: "4. **First values (D12).**"},
	{name: "quiet-d17", start: "**Quiet wait (D17).**"},
	{name: "audit-17.3", start: "**Audit (D29, D30).**"},
	{name: "m2.2-contract", start: contractHeading},
	{name: "real-clients", start: "10. The gate starts two daemons"},
	{name: "wait-progress", start: "1. The daemon waits with no time limit."},
	{name: "audit-17.4", start: "**Audit.** The ", keys: promptKeys},
	{name: "join-window", start: "1. **Join window.**"},
	{name: "act-items-cap", start: "Decision of 2026-11-15 (section 12.6, item 3)."},
}

// result is the outcome of one check and the text after PASS or FAIL.
type result struct {
	pass   bool
	detail string
}

func passf(format string, a ...any) result { return result{true, fmt.Sprintf(format, a...)} }
func failf(format string, a ...any) result { return result{false, fmt.Sprintf(format, a...)} }

// base holds the flags and the one run of investigate toolsize.
type base struct {
	bin, root string
	size      sizeRun
}

// sizeRun is the parsed report of investigate toolsize. fault is set when investigate did
// not start or did not exit 0, and then each tool check fails with it.
type sizeRun struct {
	fault     string
	tools     []string
	measured  map[string]int
	projected map[string]projection
}

// projection is one projection line: its text from tools= on, its tokens, and its
// over_budget value.
type projection struct {
	text   string
	tokens int
	over   bool
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	var b base
	f := newFlags(stderr)
	f.StringVar(&b.bin, "bin", "", "folder of lba, probe, investigate, and gaterun")
	f.StringVar(&b.root, "root", "", "tree of the text checks, by default the repository root")
	if err := f.Parse(args); err != nil {
		return 2
	}
	switch {
	case f.NArg() > 0:
		return badUsage(stderr, "stray argument "+f.Arg(0))
	case b.bin == "":
		return badUsage(stderr, "--bin is required")
	}
	// An absolute bin keeps exec from a search of PATH: --bin . would else run the
	// investigate or the gaterun that PATH finds first.
	bin, err := filepath.Abs(b.bin)
	if err != nil {
		fmt.Fprintf(stderr, "m3base: %v\n", err)
		return 1
	}
	b.bin = bin
	if b.root == "" {
		root, err := repo.Root()
		if err != nil {
			fmt.Fprintf(stderr, "m3base: %v\n", err)
			return 1
		}
		b.root = root
	}

	b.size = runToolsize(b.bin)
	failed := false
	for _, c := range checks {
		r := c.run(&b)
		word := "PASS"
		if !r.pass {
			word, failed = "FAIL", true
		}
		fmt.Fprintf(stdout, "BASE %s %s %s\n", c.id, word, r.detail)
	}
	if !b.printAnchors(stdout) {
		failed = true
	}
	if failed {
		return 1
	}
	return 0
}

// newFlags returns a flag set that prints the usage of the command.
func newFlags(stderr io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet("m3base", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, usage) }
	return f
}

// badUsage prints one usage fault and returns the exit code 2.
func badUsage(stderr io.Writer, text string) int {
	fmt.Fprintf(stderr, "m3base: %s\n%s\n", text, usage)
	return 2
}

// runTool runs the program at path with no shell. err is set only when the program did
// not start: a program that ran returns its exit code.
func runTool(path string, args ...string) (stdout, stderr string, code int, err error) {
	var out, errOut strings.Builder
	cmd := exec.Command(path, args...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code, err = exit.ExitCode(), nil
	}
	return out.String(), errOut.String(), code, err
}

// runToolsize runs investigate toolsize once and parses the tool, measured, and
// projection lines. investigate exits 0 only when the list with the screenshots on is
// the full list and the list with them off is the same list without the screenshot
// tool, so the tool lines without that tool are the default list.
func runToolsize(bin string) sizeRun {
	stdout, stderr, code, err := runTool(filepath.Join(bin, "investigate"), "toolsize",
		"--lba", filepath.Join(bin, "lba"), "--probe", filepath.Join(bin, "probe"))
	switch {
	case err != nil:
		return sizeRun{fault: "investigate: " + err.Error()}
	case code != 0:
		return sizeRun{fault: fmt.Sprintf("investigate exit %d: %s", code, strings.TrimSpace(stderr))}
	}
	s := sizeRun{measured: map[string]int{}, projected: map[string]projection{}}
	for line := range strings.SplitSeq(stdout, "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "tool" {
			s.tools = append(s.tools, f[1])
		}
		if m := measuredLine.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[2]) // \d+, and the count is compared later.
			s.measured[m[1]] = n
		}
		if m := projectionLine.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[3])
			s.projected[m[1]] = projection{text: m[2], tokens: n, over: m[4] == "true"}
		}
	}
	return s
}

// toolsOff checks the default list: the tool lines without the screenshot tool, and
// the count of the line measured screenshot=off.
func (b *base) toolsOff() result {
	names := slices.DeleteFunc(slices.Clone(b.size.tools), func(name string) bool { return name == screenshotTool })
	return b.size.list("off", names, offTools)
}

// toolsOn checks the list with the screenshots on: each tool line, and the count of the
// line measured screenshot=on.
func (b *base) toolsOn() result {
	return b.size.list("on", b.size.tools, append(slices.Clone(offTools), screenshotTool))
}

// list compares the count of the measured line of label and the sorted names with want.
func (s sizeRun) list(label string, names, want []string) result {
	if s.fault != "" {
		return failf("%s", s.fault)
	}
	names = slices.Sorted(slices.Values(names))
	want = slices.Sorted(slices.Values(want))
	got := fmt.Sprintf("tools=%d %s", s.measured[label], strings.Join(names, ","))
	if s.measured[label] != len(want) || !slices.Equal(names, want) {
		return failf("%s, want tools=%d %s", got, len(want), strings.Join(want, ","))
	}
	return passf("%s", got)
}

// toolsize checks the two projection lines: each under the budget of rule R5.
func (b *base) toolsize() result {
	if b.size.fault != "" {
		return failf("%s", b.size.fault)
	}
	var parts []string
	ok := true
	for _, label := range []string{"off", "on"} {
		p, has := b.size.projected[label]
		if !has {
			return failf("no projection screenshot=%s line", label)
		}
		parts = append(parts, label+" "+p.text)
		ok = ok && !p.over && p.tokens < budgetTokens
	}
	return result{ok, strings.Join(parts, "; ")}
}

// auditKeys encodes one audit end line with a value in each prompt field and reads its
// keys.
func (*base) auditKeys() result {
	data, err := json.Marshal(audit.End{Rules: []string{"pattern"}, Source: "builtin", Answer: "once", Joined: true, Site: "http://127.0.0.1"})
	if err != nil {
		return failf("%v", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return failf("%v", err)
	}
	if lacks := lacking(promptKeys, func(k string) bool { _, has := keys[k]; return has }); len(lacks) > 0 {
		return failf("lacks=%s", strings.Join(lacks, ","))
	}
	return passf("keys=%s", strings.Join(promptKeys, ","))
}

// seedVerb runs gaterun with no argument and reads the usage line of the verb seed.
func (b *base) seedVerb() result {
	_, stderr, code, err := runTool(filepath.Join(b.bin, "gaterun"))
	switch {
	case err != nil:
		return failf("gaterun: %v", err)
	case code != 2:
		return failf("exit=%d", code)
	}
	for line := range strings.SplitSeq(stderr, "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "usage: ")
		if !strings.HasPrefix(line, "gaterun seed ") {
			continue
		}
		if !strings.HasPrefix(line, seedStart) {
			return failf("exit=2 %s", line)
		}
		words := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '[' || r == ']' || r == '=' })
		if lacks := lacking(seedFlags, func(name string) bool { return slices.Contains(words, name) }); len(lacks) > 0 {
			return failf("exit=2 lacks=%s", strings.Join(lacks, ","))
		}
		return passf("exit=2 %s", line)
	}
	return failf("exit=2 no usage line of gaterun seed")
}

// constCheck returns the check of one exported constant of the extension: exactly one
// line declares its name with const, let, or var, and that line is
// export const <name> = <number>; with want as the number. A comment after the semicolon
// is allowed.
func constCheck(rel, name string, want int) func(*base) result {
	decl := regexp.MustCompile(`^\s*(export\s+)?(const|let|var)\s+` + regexp.QuoteMeta(name) + `\b`)
	pattern := regexp.MustCompile(`^export const ` + regexp.QuoteMeta(name) + ` = ([0-9][0-9_]*);`)
	return func(b *base) result {
		lines, err := readLines(b.root, rel)
		if err != nil {
			return failf("%v", err)
		}
		n, fault := one(lines, decl.MatchString)
		if fault != "" {
			return failf("%s %s", rel, fault)
		}
		m := pattern.FindStringSubmatch(lines[n-1])
		if m == nil {
			return failf("%s:%d not the form export const %s = <number>;", rel, n, name)
		}
		if v, err := strconv.Atoi(strings.ReplaceAll(m[1], "_", "")); err != nil || v != want {
			return failf("%s:%d value=%s, want %d", rel, n, m[1], want)
		}
		return passf("%s:%d value=%s", rel, n, m[1])
	}
}

// lineCheck returns the check of one file: exactly one line matches.
func lineCheck(rel string, match func(string) bool) func(*base) result {
	return func(b *base) result {
		lines, err := readLines(b.root, rel)
		if err != nil {
			return failf("%v", err)
		}
		n, fault := one(lines, match)
		if fault != "" {
			return failf("%s %s", rel, fault)
		}
		return passf("%s:%d %s", rel, n, lines[n-1])
	}
}

// serverForm checks test/server/main.go: one line with the key form, and one with the
// route /204.
func (b *base) serverForm() result {
	const rel = "test/server/main.go"
	lines, err := readLines(b.root, rel)
	if err != nil {
		return failf("%v", err)
	}
	ok := true
	part := func(what string, match func(string) bool) string {
		n, fault := one(lines, match)
		if fault != "" {
			ok = false
			return fmt.Sprintf("%s %s %s", rel, what, fault)
		}
		return fmt.Sprintf("%s:%d %s", rel, n, what)
	}
	detail := part("key form", formTag.MatchString) + ", " +
		part("route /204", func(l string) bool { return strings.Contains(l, routeText) })
	return result{ok, detail}
}

// pagesM22 checks that each page of m22Pages exists as a regular file.
func (b *base) pagesM22() result {
	const dir = "test/pages/m22"
	lacks := lacking(m22Pages, func(page string) bool {
		info, err := os.Stat(filepath.Join(b.root, filepath.FromSlash(dir), page))
		return err == nil && info.Mode().IsRegular()
	})
	if len(lacks) > 0 {
		return failf("%s lacks %s", dir, strings.Join(lacks, " "))
	}
	return passf("%s: %s", dir, strings.Join(m22Pages, " "))
}

// printAnchors reads the spec once, prints one ANCHOR line for each anchor, and reports
// whether each one passed.
func (b *base) printAnchors(stdout io.Writer) bool {
	lines, err := readLines(b.root, specFile)
	ok := true
	for _, a := range anchors {
		r := failf("%v", err)
		if err == nil {
			r = anchorLine(lines, a)
		}
		detail := r.detail
		if !r.pass {
			detail, ok = "FAIL "+detail, false
		}
		fmt.Fprintf(stdout, "ANCHOR %s %s\n", a.name, detail)
	}
	return ok
}

// anchorLine returns the outcome of a, with the text after FAIL or after the name.
func anchorLine(lines []string, a anchor) result {
	n, fault := one(lines, func(l string) bool { return strings.HasPrefix(strings.TrimLeft(l, " "), a.start) })
	if fault != "" {
		return failf("%s", fault)
	}
	if lacks := lacking(a.keys, func(k string) bool { return strings.Contains(lines[n-1], "`"+k+"`") }); len(lacks) > 0 {
		return failf("line=%d lacks=%s", n, strings.Join(lacks, ","))
	}
	return passf("line=%d", n)
}

// readLines returns the lines of the file rel under root.
func readLines(root, rel string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	return strings.Split(string(data), "\n"), nil
}

// one returns the 1-based number of the only line that matches, or, when no line or more
// than one line matches, a fault with the count and the numbers.
func one(lines []string, match func(string) bool) (int, string) {
	var at []string
	n := 0
	for i, line := range lines {
		if match(line) {
			n = i + 1
			at = append(at, strconv.Itoa(n))
		}
	}
	switch len(at) {
	case 1:
		return n, ""
	case 0:
		return 0, "found=0"
	}
	return 0, fmt.Sprintf("found=%d lines=%s", len(at), strings.Join(at, ","))
}

// lacking returns the names of want that has does not hold for.
func lacking(want []string, has func(string) bool) []string {
	return slices.DeleteFunc(slices.Clone(want), has)
}

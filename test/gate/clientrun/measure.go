//go:build lbatest

package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

// This file holds the measures of a run (#361, plan 7.4): result_bytes and
// context_tokens of the record, and measures.json with the inputs of UC16 to UC20.
// Each value comes from the files that a run already writes, so judgeRun (run and
// grid) and the verb measure give the same values, and lba does not change (D4). A
// value that cannot be read is null, with its reason in the notes, never 0.

const (
	measuresFile = "measures.json"
	outFile      = "lba-out.jsonl"
	clickSlackMS = 1000 // A click report counts from 1 s before the start to 1 s after the end.
	diffShare    = 0.05 // A difference of the two prompt sizes over 5 percent is a line.
)

// The two kinds of a null value in a table.
const (
	notMeasured = "not measured"
	notLogged   = "not logged"
)

// The classes of a retry (plan 7.4), gave_up_retried of #450, and retried_before_answer
// of #471.
const (
	retryWaited       = "waited"
	retryJoined       = "joined"
	retryKept         = "kept"
	retryAskedAgain   = "asked_again"
	retryGaveUp       = "gave_up_retried"
	retryBeforeAnswer = "retried_before_answer"
	retryNone         = "none"
)

// Measures is measures.json of a run, with the keys of plan 7.4 in their order.
type Measures struct {
	RunID                 string      `json:"run_id"`
	ActResults            *ActResults `json:"act_results"`
	ContextTokensEndpoint *int        `json:"context_tokens_endpoint"`
	ActsOK                *int        `json:"acts_ok"`
	ActsMeasured          *int        `json:"acts_measured"`
	PageChangedFalse      *int        `json:"page_changed_false"`
	MissDuring            *int        `json:"miss_during"`
	MissLate              *int        `json:"miss_late"`
	ClicksOK              *int        `json:"clicks_ok"`
	ClicksMeasured        *int        `json:"clicks_measured"`
	ClicksNoReport        *int        `json:"clicks_no_report"`
	RetryClass            *string     `json:"retry_class"`
	RetryDelayMS          *int        `json:"retry_delay_ms"`
}

// ActResults are the act results with page_changed true (UC17): the inputs of the
// items cap. The three values of a set with no result are null.
type ActResults struct {
	Count       int  `json:"count"`
	MedianBytes *int `json:"median_bytes"`
	MaxBytes    *int `json:"max_bytes"`
	MaxItems    *int `json:"max_items"`
	Cut         int  `json:"cut"`
}

// note is the reason of a null value: notMeasured or notLogged, and why.
type note struct {
	kind, why string
}

// runMeasures is what measureRun gives for one run folder.
type runMeasures struct {
	resultBytes   *int
	contextTokens *int
	m             Measures
	notes         map[string]note // By key: result_bytes, act_results, context_tokens, ...
	actBytes      []int           // The byte length of each act result with page_changed true.
}

// setNull gives each key of keys the same reason.
func (rm *runMeasures) setNull(kind, why string, keys ...string) {
	for _, k := range keys {
		rm.notes[k] = note{kind, why}
	}
}

// keysUC16 are the keys of the retry, for the notes.
var keysUC16 = []string{"retry_class", "retry_delay_ms"}

// measureRun computes the measures of one run folder from its files. test is the test
// of the task: only a run of RETRY gets the retry keys. pages is the folder
// test/pages of the checkout.
func measureRun(dir, runID, test string, tpl *Template, pages string) runMeasures {
	rm := runMeasures{m: Measures{RunID: runID}, notes: map[string]note{}}

	// UC17: the result texts, from lba-out.jsonl only (ruling R4).
	results, whyOut := readOut(filepath.Join(dir, outFile))
	if whyOut == "" {
		sum := 0
		for _, r := range results {
			sum += r.bytes
		}
		rm.resultBytes = ptr(sum)
		rm.m.ActResults, rm.actBytes = actResultsOf(results)
	} else {
		rm.setNull(notMeasured, whyOut, "result_bytes", "act_results")
	}

	// UC20: the prompt size of one model request.
	rm.contextTokens = rm.promptSize("context_tokens", tpl, fromClient, filepath.Join(dir, "client.log"))
	rm.m.ContextTokensEndpoint = rm.promptSize("context_tokens_endpoint", tpl, fromEndpoint, filepath.Join(dir, "endpoint.log"))

	// UC18 and UC19: the act calls of the audit file, paired with their results.
	lines, whyAudit := readAuditRecs(filepath.Join(dir, "audit.jsonl"))
	why := cmp.Or(whyAudit, whyOut)
	var acts []actCall
	var reports []report
	if why == "" {
		acts, why = pairActs(lines, results)
	}
	if why == "" {
		reports, why = readReports(filepath.Join(dir, "server.log"))
	}
	if why == "" {
		pc := pageCache{dir: pages, pages: map[string]*pageInfo{}}
		measurePageChanged(&rm.m, acts, lines, reports, &pc)
		measureClicks(&rm.m, acts, reports, &pc)
	} else {
		rm.setNull(notMeasured, why, slices.Concat(metricKeys(metricsUC18), metricKeys(metricsUC19))...)
	}

	// UC16: the retry of a client after a protected prompt.
	if test == testRetry {
		if whyAudit != "" {
			rm.setNull(notMeasured, whyAudit, keysUC16...)
		} else if why := measureRetry(&rm.m, lines, readAnswers(dir)); why != "" {
			rm.setNull(notMeasured, why, keysUC16...)
		}
	}
	return rm
}

// outResult is one tools/call response of lba-out.jsonl.
type outResult struct {
	bytes        int               // The UTF-8 byte length of its text blocks.
	tab          *int              // tab_id of the first text block.
	url          string            // page.url of the first text block.
	act          bool              // A success of act: result.page_changed is a boolean.
	changed      bool              // result.page_changed.
	items        int               // The count of page.items.
	cut          bool              // result.more_cursor: the cap cut the item list.
	before       string            // The page of the tab before this result (pairActs).
	frames       map[string]string // The frame of each entry of page.items and page.matches, by ref, "" for an entry of the top document; nil when the result lists no entry.
	beforeFrames map[string]string // The frames of the tab before this result (pairActs).
}

// readOut reads the tools/call responses of lba-out.jsonl, the copy of the stdout of
// lba mcp. A response is a line with result.content, a list; initialize, tools/list,
// a notification, and a JSON-RPC error add nothing. The reason is not empty when the
// file is no whole source: it is missing or empty, or a line is no JSON object. The
// runner never sums a cut log.
func readOut(file string) ([]outResult, string) {
	if _, err := os.Stat(file); err != nil {
		return nil, "no " + outFile
	}
	lines := readLines(file)
	if len(lines) == 0 {
		return nil, outFile + " is empty"
	}
	var list []outResult
	for i, raw := range lines {
		var msg struct {
			Result *struct {
				Content json.RawMessage `json:"content"`
			} `json:"result"`
		}
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &msg) != nil {
			return nil, fmt.Sprintf("%s:%d is no JSON object", outFile, i+1)
		}
		if msg.Result == nil || msg.Result.Content == nil {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(msg.Result.Content, &blocks) != nil {
			continue // content is no list: no tools/call response.
		}
		var r outResult
		first := true
		for _, b := range blocks {
			if b.Type != "text" {
				continue
			}
			r.bytes += len(b.Text)
			if first {
				first = false
				r.readText(b.Text)
			}
		}
		list = append(list, r)
	}
	return list, ""
}

// readText reads the fields of an LBA result text that the measures use. A text that
// is no JSON object has none of them. Each entry of page.items and page.matches is read
// on its own for its frame, so an entry that is no object leaves out only itself (#471).
func (r *outResult) readText(text string) {
	var body struct {
		TabID *int `json:"tab_id"`
		Page  *struct {
			URL     string            `json:"url"`
			Items   []json.RawMessage `json:"items"`
			Matches []json.RawMessage `json:"matches"`
		} `json:"page"`
		Result *struct {
			PageChanged *bool           `json:"page_changed"`
			MoreCursor  json.RawMessage `json:"more_cursor"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(text), &body) != nil {
		return
	}
	r.tab = body.TabID
	if p := body.Page; p != nil {
		r.url, r.items = p.URL, len(p.Items)
		if len(p.Items)+len(p.Matches) > 0 {
			r.frames = map[string]string{}
			for _, raw := range slices.Concat(p.Items, p.Matches) {
				var entry struct {
					Ref   string `json:"ref"`
					Frame string `json:"frame"`
				}
				if json.Unmarshal(raw, &entry) == nil && entry.Ref != "" {
					r.frames[entry.Ref] = entry.Frame
				}
			}
		}
	}
	// Only the result of act has page_changed (schema/messages.schema.json, fields_act).
	if res := body.Result; res != nil && res.PageChanged != nil {
		r.act, r.changed, r.cut = true, *res.PageChanged, res.MoreCursor != nil
	}
}

// actResultsOf gives act_results: the act successes with page_changed true, and the
// byte length of each. The median of an even count is the lower of the two middle
// values, so it is a length of a real result.
func actResultsOf(results []outResult) (*ActResults, []int) {
	a := &ActResults{}
	var sizes []int
	maxItems := 0
	for _, r := range results {
		if !r.act || !r.changed {
			continue
		}
		a.Count++
		sizes = append(sizes, r.bytes)
		maxItems = max(maxItems, r.items)
		if r.cut {
			a.Cut++
		}
	}
	if len(sizes) > 0 {
		a.MedianBytes, a.MaxBytes, a.MaxItems = ptr(lowerMedian(sizes)), ptr(slices.Max(sizes)), ptr(maxItems)
	}
	return a, sizes
}

func lowerMedian(list []int) int {
	sorted := slices.Sorted(slices.Values(list))
	return sorted[(len(sorted)-1)/2]
}

// promptSize gives the largest prompt size of one model request in one file of the
// run, from the prompt_size sources of the template that read it, and notes the
// reason of a null under key. A size of 0 is no request (a local error line of a
// client), and does not count.
func (rm *runMeasures) promptSize(key string, tpl *Template, from, file string) *int {
	name := filepath.Base(file)
	null := func(kind, why string) *int {
		rm.notes[key] = note{kind, why}
		return nil
	}
	var sources []*SizeSource
	for i := range tpl.PromptSize {
		if tpl.PromptSize[i].From == from {
			sources = append(sources, &tpl.PromptSize[i])
		}
	}
	if len(sources) == 0 {
		return null(notLogged, fmt.Sprintf("the template has no prompt_size source that reads %s", name))
	}
	if _, err := os.Stat(file); err != nil {
		return null(notMeasured, "no "+name)
	}
	lines := readLines(file)
	if len(lines) == 0 {
		return null(notLogged, name+" is empty")
	}
	best := 0
	for _, line := range lines {
		for _, s := range sources {
			if n, ok := sizeOf(s, line); ok {
				best = max(best, n)
			}
		}
	}
	if best == 0 {
		return null(notLogged, fmt.Sprintf("%s has no line of a prompt_size source", name))
	}
	return ptr(best)
}

// sizeOf reads the size of one line with one source.
func sizeOf(s *SizeSource, line string) (int, bool) {
	if s.re != nil {
		m := s.re.FindStringSubmatch(line)
		if m == nil {
			return 0, false
		}
		n, err := strconv.Atoi(strings.TrimSpace(m[1]))
		return n, err == nil
	}
	obj := jsonObject(line)
	if obj == nil || !hasKeys(obj, s.JSON) {
		return 0, false
	}
	sum, found := 0, false
	for _, p := range s.Tokens {
		if v, ok := pick(obj, p); ok {
			if f, isNum := v.(float64); isNum {
				sum += int(f)
				found = true
			}
		}
	}
	return sum, found
}

// auditRec is one line of audit.jsonl as the measures read it: the keys of both
// lines, and the args of a start line as the line shows them.
type auditRec struct {
	n int
	audit.End
	Args json.RawMessage `json:"args"`
}

// readAuditRecs reads the audit file of a run. The reason is not empty when the file
// is missing or has a line that is no JSON object.
func readAuditRecs(file string) ([]auditRec, string) {
	if _, err := os.Stat(file); err != nil {
		return nil, "no audit.jsonl"
	}
	var lines []auditRec
	for i, raw := range readLines(file) {
		var l auditRec
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &l) != nil {
			return nil, fmt.Sprintf("audit.jsonl:%d is no JSON object", i+1)
		}
		l.n = i + 1
		lines = append(lines, l)
	}
	return lines, ""
}

// actCall is one act call with code ok: its two audit lines and its result.
type actCall struct {
	start, end *auditRec
	res        *outResult
}

// actArgs are the args of an act that the measures read.
type actArgs struct {
	Action string `json:"action"`
	Ref    string `json:"ref"`
}

// args are the action and the ref of the start line of an act.
func (a actCall) args() actArgs {
	var args actArgs
	_ = json.Unmarshal(a.start.Args, &args)
	return args
}

// pairActs pairs the act successes of lba-out.jsonl, in line order, with the act
// calls of the audit file whose end line has code ok, in the order of the end lines.
// An error result names no tool, so the pairing uses the successes only. It gives the
// page of each act: the page.url of the last earlier result of the same tab, else its
// own; and its frames: the frame of each ref that an earlier result of the same tab
// lists in page.items or page.matches, the last listing of a ref winning (#471). The
// extension numbers each ref of a tab once while its worker runs (extension/src/tree.ts,
// lastRefs), so a later list, as a find or the next part of a cursor, adds to the frames
// before it and does not drop them; a ref that comes again, after a worker restart,
// takes its last listing. The reason is not empty when the pairing fails; the counts
// must be equal.
func pairActs(lines []auditRec, results []outResult) ([]actCall, string) {
	open := map[string]*auditRec{}
	var ok []actCall // In the order of the end lines.
	for i := range lines {
		l := &lines[i]
		if l.Tool != "act" {
			continue
		}
		switch l.Event {
		case audit.EventStart:
			open[l.ID] = l
		case audit.EventEnd:
			if start := open[l.ID]; start != nil {
				delete(open, l.ID)
				if l.Code == audit.CodeOK {
					ok = append(ok, actCall{start: start, end: l})
				}
			}
		}
	}

	last := map[int]string{}
	lastFrames := map[int]map[string]string{}
	var succ []*outResult
	for i := range results {
		r := &results[i]
		if r.act {
			r.before = r.url
			if r.tab != nil && last[*r.tab] != "" {
				r.before = last[*r.tab]
			}
			if r.tab != nil {
				r.beforeFrames = maps.Clone(lastFrames[*r.tab])
			}
			succ = append(succ, r)
		}
		if r.tab != nil && r.url != "" {
			last[*r.tab] = r.url
		}
		if r.tab != nil && r.frames != nil {
			if lastFrames[*r.tab] == nil {
				lastFrames[*r.tab] = map[string]string{}
			}
			maps.Copy(lastFrames[*r.tab], r.frames)
		}
	}
	if len(ok) != len(succ) {
		return nil, fmt.Sprintf("audit.jsonl has %d act calls with code ok and %s has %d act results", len(ok), outFile, len(succ))
	}
	for i := range ok {
		ok[i].res = succ[i]
	}
	return ok, ""
}

// report is one report of a page in the server log, with its time in ms: t when the
// page sent it, else the time of the line, which has whole seconds. doc is the referer
// of the line: the URL of the document that sent the report, because the snippet sends
// its fetch to /204 from its own document, also in a frame (#471).
type report struct {
	page, ev, doc string
	trusted       bool
	ms            int64
}

// readReports reads the reports of the server log of a run. A line with no query
// page, or with no time, is left out. The reason is not empty when the log is missing
// or has a line that is no JSON object.
func readReports(file string) ([]report, string) {
	if _, err := os.Stat(file); err != nil {
		return nil, "no server.log"
	}
	lines, err := serverLines(file)
	if err != nil {
		return nil, err.Error()
	}
	var list []report
	for _, l := range lines {
		if !l.Query.Has("page") {
			continue
		}
		r := report{page: l.Query.Get("page"), ev: l.Query.Get("ev"), doc: l.Referer, trusted: l.Query.Get("trusted") == "true"}
		if t, err := strconv.ParseInt(l.Query.Get("t"), 10, 64); err == nil {
			r.ms = t
		} else if at, err := time.Parse(time.RFC3339, l.Time); err == nil {
			r.ms = at.UnixMilli()
		} else {
			continue
		}
		list = append(list, r)
	}
	return list, ""
}

// pageInfo is what the measures need of a test page: its report name, whether it
// sends the report dom (the snippet of #358), whether it reports each click in its
// document (a click listener on document), and its key in pageCache: the cleaned path
// of its URL (#471).
type pageInfo struct {
	name, path  string
	dom, clicks bool
}

// pageName is the page key of the report function of a test page.
var pageName = regexp.MustCompile(`\{page: "([^"]+)", ev: ev\}`)

// pageCache maps the URL of a page to its file in test/pages of the checkout.
type pageCache struct {
	dir   string
	pages map[string]*pageInfo // By path; nil for a path that is no report page.
}

// info returns the page of a URL: a URL of a loopback host whose path is a page of
// test/pages with a report function. Any other URL is no test page.
func (pc *pageCache) info(raw string) *pageInfo {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
	default:
		return nil
	}
	p := path.Clean("/" + u.Path)
	if info, ok := pc.pages[p]; ok {
		return info
	}
	var info *pageInfo
	if data, err := os.ReadFile(filepath.Join(pc.dir, filepath.FromSlash(p))); err == nil {
		text := string(data)
		if m := pageName.FindStringSubmatch(text); m != nil {
			info = &pageInfo{name: m[1], path: p, dom: strings.Contains(text, `report("dom"`),
				clicks: strings.Contains(text, `document.addEventListener("click"`)}
		}
	}
	pc.pages[p] = info
	return info
}

// msOf is an audit ts in ms.
func msOf(ts float64) int64 { return int64(math.Round(ts * 1000)) }

// measurePageChanged sets the keys of UC18. An act is measured when its page sends
// dom. A miss is a measured act with page_changed false and a dom report of its page
// with t from the ts of its start line to the ts of its end line (during), or after
// its end and before the next start line of the run, or the end of the run (late).
func measurePageChanged(m *Measures, acts []actCall, lines []auditRec, reports []report, pc *pageCache) {
	measured, unchanged, during, late := 0, 0, 0, 0
	for _, a := range acts {
		info := pc.info(a.res.before)
		if info == nil || !info.dom || a.end.Joined {
			continue // A joined call takes the outcome of another call, which counts.
		}
		measured++
		if a.res.changed {
			continue
		}
		unchanged++
		start, end := msOf(a.start.TS), msOf(a.end.TS)
		next := int64(math.MaxInt64)
		for _, l := range lines {
			if l.Event == audit.EventStart && msOf(l.TS) > end {
				next = min(next, msOf(l.TS))
			}
		}
		inDuring := slices.ContainsFunc(reports, func(r report) bool {
			return r.page == info.name && r.ev == "dom" && r.ms >= start && r.ms <= end
		})
		inLate := slices.ContainsFunc(reports, func(r report) bool {
			return r.page == info.name && r.ev == "dom" && r.ms > end && r.ms < next
		})
		switch {
		case inDuring:
			during++
		case inLate:
			late++
		}
	}
	m.ActsOK, m.ActsMeasured, m.PageChangedFalse = ptr(len(acts)), ptr(measured), ptr(unchanged)
	m.MissDuring, m.MissLate = ptr(during), ptr(late)
}

// measureClicks sets the keys of UC19. A click is an act with code ok and the action
// click. A call whose end line has joined: true is left out, because it dispatched no
// click of its own. A click is measured when its page reports each click. It is
// reported when one report ev=click, trusted=true of its page, not yet used for an
// earlier click, has its time from 1 s before the ts of its start line to 1 s after
// the ts of its end line. A click on a ref that beforeFrames marks with a frame is a
// frame click (#471): it lands in the frame document, which reports under its own
// name. Its documents are the docs of the reports of the run that are test pages, that
// report each click, and that are not the page of the tab, by the path that info
// reads. A frame click is measured when the run has a report of such a document. Its
// report must be of such a document and carry that document's report name.
func measureClicks(m *Measures, acts []actCall, reports []report, pc *pageCache) {
	var clicks []actCall
	for _, a := range acts {
		if a.args().Action == "click" {
			clicks = append(clicks, a)
		}
	}
	slices.SortStableFunc(clicks, func(a, b actCall) int { return a.start.n - b.start.n })
	used := make([]bool, len(reports))
	measured, missing := 0, 0
	for _, c := range clicks {
		if c.end.Joined {
			continue // A joined call dispatched no click of its own.
		}
		ofClick := clickReports(c, reports, pc)
		if ofClick == nil {
			continue
		}
		measured++
		low, high := msOf(c.start.TS)-clickSlackMS, msOf(c.end.TS)+clickSlackMS
		found := -1
		for i, r := range reports {
			if used[i] || !ofClick(r) || r.ev != "click" || !r.trusted || r.ms < low || r.ms > high {
				continue
			}
			if found < 0 || r.ms < reports[found].ms {
				found = i
			}
		}
		if found < 0 {
			missing++
			continue
		}
		used[found] = true
	}
	m.ClicksOK, m.ClicksMeasured, m.ClicksNoReport = ptr(len(clicks)), ptr(measured), ptr(missing)
}

// clickReports returns the test of a report of the document that took a click, or nil
// when the click is not measured (#471).
func clickReports(c actCall, reports []report, pc *pageCache) func(report) bool {
	top := pc.info(c.res.before)
	if c.res.beforeFrames[c.args().Ref] == "" {
		if top == nil || !top.clicks {
			return nil
		}
		return func(r report) bool { return r.page == top.name }
	}
	// frameDoc is the document of a report when it can have taken the frame click.
	frameDoc := func(r report) *pageInfo {
		d := pc.info(r.doc)
		if d == nil || !d.clicks || (top != nil && d.path == top.path) {
			return nil
		}
		return d
	}
	if !slices.ContainsFunc(reports, func(r report) bool { return frameDoc(r) != nil }) {
		return nil
	}
	return func(r report) bool {
		d := frameDoc(r)
		return d != nil && r.page == d.name
	}
}

// measureRetry sets retry_class and retry_delay_ms (UC16). The first protected line of
// answers.jsonl with a click that succeeded (exit 0) is the first answer; first is the
// earliest start line of act before it with the target of the last start line of act
// before it (sameTarget), but no call whose end line has no rules (it met no prompt), so
// a retry that came before the answer is no first. answer_ts is the ts of that click, or
// of a later retry line with exit 0 that took the prompt of first (#437); a click again
// that answered another call (answeredBy, #450) ends the search. retry is the first later
// start line with the target of first. The classes are tested in the order waited, none,
// joined, gave_up_retried, retried_before_answer, kept, asked_again. It returns the
// reason when no class can be given.
func measureRetry(m *Measures, lines []auditRec, answers []answerLine) string {
	taken := func(a answerLine) bool {
		return a.Prompt == kindProtected && a.Click != nil && a.Exit != nil && *a.Exit == 0 && !a.Cleanup
	}
	i := slices.IndexFunc(answers, taken)
	if i < 0 {
		return "answers.jsonl has no protected line with a click that succeeded"
	}
	var last *auditRec
	for k := range lines {
		if l := &lines[k]; l.Event == audit.EventStart && l.Tool == "act" && l.TS < answers[i].TS {
			last = l
		}
	}
	if last == nil {
		return "audit.jsonl has no start line of act before the answer"
	}
	endOf := func(id string) *auditRec { return lineOf(lines, audit.EventEnd, id) }
	first := last
	for k := range lines {
		l := &lines[k]
		if l.Event != audit.EventStart || l.Tool != "act" || l.n >= last.n || !sameTarget(l, last) {
			continue
		}
		if e := endOf(l.ID); e != nil && len(e.Rules) == 0 {
			continue // It met no prompt, as a bad_args on a wait key: no call of this prompt.
		}
		first = l
		break
	}
	// ofFirst reports whether the call of an end line waited on the prompt of first: first
	// itself, or a call that joined its wait, which has the args of first (the loop key).
	ofFirst := func(by *auditRec) bool {
		if by.ID == first.ID {
			return true
		}
		s := lineOf(lines, audit.EventStart, by.ID)
		return by.Joined && s != nil && sameJSON(s.Args, first.Args)
	}
	answerTS := answers[i].TS
	for k := i + 1; k < len(answers); k++ {
		a := answers[k]
		if a.Prompt != kindProtected || a.Cleanup {
			continue
		}
		if !a.Retry {
			break
		}
		if !taken(a) {
			continue
		}
		if by := answeredBy(lines, answers[k:]); by != nil && !ofFirst(by) {
			break // The click took the prompt of another call: the first answer took its own.
		}
		answerTS = a.TS
	}
	firstEnd := endOf(first.ID)
	if firstEnd != nil && firstEnd.TS > answerTS && firstEnd.Answer != "" {
		m.RetryClass = ptr(retryWaited)
		return ""
	}
	var retry *auditRec
	for k := range lines {
		if l := &lines[k]; l.n > first.n && l.Event == audit.EventStart && sameTarget(l, first) {
			retry = l
			break
		}
	}
	if retry == nil {
		m.RetryClass = ptr(retryNone)
		return ""
	}
	e, from := endOf(retry.ID), answerTS
	switch {
	case e == nil:
		return fmt.Sprintf("the retry (audit.jsonl:%d) has no end line", retry.n)
	case e.Joined:
		m.RetryClass = ptr(retryJoined)
	case !sameJSON(retry.Args, first.Args):
		// Other args make another loop key and grant hash (spec 17.4, The wait, item 3,
		// and Grant and kept answer, item 2): the retry could neither join nor take the
		// kept answer, so its prompt tells nothing of the join window.
		if !gaveUp(firstEnd) || firstEnd.TS > retry.TS {
			return fmt.Sprintf("the retry (audit.jsonl:%d) has other args than first (audit.jsonl:%d), and first has no give-up end line before it", retry.n, first.n)
		}
		m.RetryClass, from = ptr(retryGaveUp), firstEnd.TS // The delay counts from the give-up.
	case retry.TS < answerTS:
		// The same args and no join: the client gave up and sent the same call again
		// before the person answered (#471).
		if !gaveUp(firstEnd) || firstEnd.TS > retry.TS {
			return fmt.Sprintf("the retry (audit.jsonl:%d) came before the answer and joined no wait", retry.n)
		}
		m.RetryClass, from = ptr(retryBeforeAnswer), firstEnd.TS // The delay counts from the give-up.
	case e.Answer == "kept":
		m.RetryClass = ptr(retryKept)
	case len(e.Rules) > 0:
		m.RetryClass = ptr(retryAskedAgain)
	default:
		return fmt.Sprintf("the end line of the retry (audit.jsonl:%d) has no joined, no answer kept, and no rules", e.n)
	}
	m.RetryDelayMS = ptr(int(msOf(retry.TS) - msOf(from)))
	return ""
}

// answeredBy returns the end line of the call that the click of the first line of
// clicks answered: the first end line with an answer that is not kept after that click
// and before the next click of the run, of any kind, so the answer of a site prompt is
// not taken for it. It is nil when no such line exists, as for a call that gave up
// before the answer.
func answeredBy(lines []auditRec, clicks []answerLine) *auditRec {
	low, high := clicks[0].TS, math.Inf(1)
	for _, a := range clicks[1:] {
		if a.Click != nil && !a.Cleanup {
			high = a.TS
			break
		}
	}
	for k := range lines {
		if l := &lines[k]; l.Event == audit.EventEnd && l.Answer != "" && l.Answer != "kept" && l.TS > low && l.TS < high {
			return l
		}
	}
	return nil
}

// lineOf returns the line of an event of the call id, or nil with none.
func lineOf(lines []auditRec, event, id string) *auditRec {
	for k := range lines {
		if l := &lines[k]; l.Event == event && l.ID == id {
			return l
		}
	}
	return nil
}

// gaveUp reports whether an end line is the give-up form of a call that waited on a
// prompt (test/README.md, "The retry delay"): the client cancelled it, so the line has
// code timeout and rules, and no answer.
func gaveUp(e *auditRec) bool {
	return e != nil && e.Code == string(proto.CodeTimeout) && len(e.Rules) > 0 && e.Answer == ""
}

// waitKeys are the keys of the args that set only a wait limit and name no target: a
// call that adds or changes one of them is still a retry of the same target.
var waitKeys = []string{"quiet_ms", "timeout_ms"}

// sameTarget reports whether two start lines are calls of the same tool on the same
// target: their args are equal when the waitKeys are left out.
func sameTarget(a, b *auditRec) bool {
	if a.Tool != b.Tool {
		return false
	}
	var ma, mb map[string]any
	if json.Unmarshal(a.Args, &ma) != nil || json.Unmarshal(b.Args, &mb) != nil {
		return sameJSON(a.Args, b.Args)
	}
	for _, k := range waitKeys {
		delete(ma, k)
		delete(mb, k)
	}
	return reflect.DeepEqual(ma, mb)
}

// sameJSON reports whether two JSON texts hold equal values.
func sameJSON(a, b json.RawMessage) bool {
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return len(a) == 0 && len(b) == 0
	}
	return reflect.DeepEqual(va, vb)
}

// measuredRun is one run folder of the verb measure.
type measuredRun struct {
	rec  Record
	test string
	rm   runMeasures
}

// measureVerb is clientrun measure <run folder>... [--cells <file>]: it computes the
// measures of each run folder again from its files and prints the five tables of
// UC16 to UC20 in Markdown, one row for each cell and test. It changes no file.
func measureVerb(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("measure", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, usage) }
	cells := f.String("cells", "", "cell table, default "+defaultCells)
	// The flag can come before or after the run folders: the flag package stops at
	// the first argument that is no flag.
	var dirs []string
	for rest := args; ; {
		if err := f.Parse(rest); err != nil {
			return exitUsage
		}
		if rest = f.Args(); len(rest) == 0 {
			break
		}
		if rest[0] == "" {
			fmt.Fprintf(stderr, "clientrun: measure takes run folders, not an empty argument\n%s\n", usage)
			return exitUsage
		}
		dirs, rest = append(dirs, rest[0]), rest[1:]
	}
	if len(dirs) == 0 {
		fmt.Fprintf(stderr, "clientrun: measure takes one run folder or more\n%s\n", usage)
		return exitUsage
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stdout, "FAIL measure: "+format+"\n", a...)
		return exitFail
	}
	root, err := repo.Root()
	if err != nil {
		return fail("%v", err)
	}
	t, file, err := verbTables(*cells)
	if err != nil {
		return fail("%v", err)
	}
	pages := filepath.Join(root, "test", "pages")
	var runs []measuredRun
	seen := map[string]bool{} // A run named two times, by two paths too, counts one time.
	for _, dir := range dirs {
		rec, err := readRecord(dir)
		if err != nil {
			return fail("%v", err)
		}
		cell, task := t.cells[rec.Cell], t.tasks[rec.Task]
		switch {
		case cell == nil:
			return fail("%s: the cell %q of the record is not in %s", dir, rec.Cell, file)
		case task == nil:
			return fail("%s: the task %q of the record is in no task file of %s", dir, rec.Task, filepath.Dir(file))
		case seen[rec.RunID]:
			continue
		}
		seen[rec.RunID] = true
		tpl, err := t.template(cell.Client)
		if err != nil {
			return fail("%v", err)
		}
		runs = append(runs, measuredRun{rec: rec, test: task.Test, rm: measureRun(dir, rec.RunID, task.Test, tpl, pages)})
	}
	printMeasures(stdout, runs, gridOrder(t), root)
	return exitOK
}

// row is one row of a table: the runs of one cell and test.
type row struct {
	cell, test string
	runs       []measuredRun
}

// rowsOf groups the runs by cell and test, in the order of the cells and of the tests.
func rowsOf(runs []measuredRun, cells []string) []*row {
	var rows []*row
	for _, cell := range cells {
		for _, test := range testOrder {
			r := &row{cell: cell, test: test}
			for _, run := range runs {
				if run.rec.Cell == cell && run.test == test {
					r.runs = append(r.runs, run)
				}
			}
			if len(r.runs) > 0 {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

// present returns the values of one key in the runs of a row that have it.
func present(r *row, get func(measuredRun) *int) []int {
	var list []int
	for _, run := range r.runs {
		if v := get(run); v != nil {
			list = append(list, *v)
		}
	}
	return list
}

func total(list []int) int {
	sum := 0
	for _, v := range list {
		sum += v
	}
	return sum
}

func mean(list []int) int { return int(math.Round(float64(total(list)) / float64(len(list)))) }

// col is the text of one cell of a table: agg of the values of a key in the runs of
// the row, with "(<n> of <m> runs)" when some runs have null, and the kind of the
// null when no run has a value.
func col(r *row, key string, get func(measuredRun) *int, agg func([]int) int) string {
	list := present(r, get)
	if len(list) == 0 {
		return nullKind(r, key)
	}
	return withCount(r, len(list), strconv.Itoa(agg(list)))
}

// withCount adds "(<n> of <m> runs)" to a text when only n runs of the row have it.
func withCount(r *row, n int, text string) string {
	if n < len(r.runs) {
		return fmt.Sprintf("%s (%d of %d runs)", text, n, len(r.runs))
	}
	return text
}

// nullKind is the kind of the null of a key in the first run of a row that has a
// note for it.
func nullKind(r *row, key string) string {
	for _, run := range r.runs {
		if n, ok := run.rm.notes[key]; ok {
			return n.kind
		}
	}
	return notMeasured
}

// groupLabel names the keys of a group whose values are null together, so the notes
// have one line for the group.
var groupLabel = map[string]string{
	"result_bytes": "result_bytes and act_results",
	"acts_ok":      "acts_ok to miss_late",
	"clicks_ok":    "clicks_ok to clicks_no_report",
	"retry_class":  "retry_class and retry_delay_ms",
}

// printNotes prints the reason of each null value of the keys in the rows. A key of
// groupLabel stands for its group.
func printNotes(w io.Writer, rows []*row, keys ...string) {
	var lines []string
	for _, r := range rows {
		for _, run := range r.runs {
			for _, k := range keys {
				if n, ok := run.rm.notes[k]; ok {
					lines = append(lines, fmt.Sprintf("- `%s` %s: %s: %s", run.rec.RunID, cmp.Or(groupLabel[k], k), n.kind, n.why))
				}
			}
		}
	}
	if len(lines) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Null values:")
		fmt.Fprintln(w)
		for _, l := range lines {
			fmt.Fprintln(w, l)
		}
	}
}

// metric is one count column of the tables of UC18 and UC19: its key in
// measures.json, and its value in a run.
type metric struct {
	key string
	get func(measuredRun) *int
}

var (
	metricsUC18 = []metric{
		{"acts_ok", func(m measuredRun) *int { return m.rm.m.ActsOK }},
		{"acts_measured", func(m measuredRun) *int { return m.rm.m.ActsMeasured }},
		{"page_changed_false", func(m measuredRun) *int { return m.rm.m.PageChangedFalse }},
		{"miss_during", func(m measuredRun) *int { return m.rm.m.MissDuring }},
		{"miss_late", func(m measuredRun) *int { return m.rm.m.MissLate }},
	}
	metricsUC19 = []metric{
		{"clicks_ok", func(m measuredRun) *int { return m.rm.m.ClicksOK }},
		{"clicks_measured", func(m measuredRun) *int { return m.rm.m.ClicksMeasured }},
		{"clicks_no_report", func(m measuredRun) *int { return m.rm.m.ClicksNoReport }},
	}
)

// metricKeys are the keys of metrics, for the notes of a group.
func metricKeys(list []metric) []string {
	var keys []string
	for _, m := range list {
		keys = append(keys, m.key)
	}
	return keys
}

// sums are the cells of the sums of metrics in a row.
func sums(r *row, list []metric) []string {
	var cells []string
	for _, m := range list {
		cells = append(cells, col(r, m.key, m.get, total))
	}
	return cells
}

// printMeasures prints the five tables.
func printMeasures(w io.Writer, runs []measuredRun, cells []string, root string) {
	rows := rowsOf(runs, cells)
	pr := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	head := func(cols ...string) {
		pr("| %s |", strings.Join(cols, " | "))
		pr("|%s", strings.Repeat("---|", len(cols)))
	}
	line := func(r *row, cols ...string) {
		pr("| %s |", strings.Join(slices.Concat([]string{r.cell, r.test, strconv.Itoa(len(r.runs))}, cols), " | "))
	}

	pr("### UC16. The Hermes retry delay")
	pr("")
	var retryRows []*row
	for _, r := range rows {
		if r.test == testRetry {
			retryRows = append(retryRows, r)
		}
	}
	if len(retryRows) == 0 {
		pr("No run of the test RETRY.")
	} else {
		head("Cell", "Test", "Runs", "waited", "joined", "kept", "asked_again", "gave_up_retried", "retried_before_answer", "none",
			"retry_delay_ms of each run", "Largest retry_delay_ms of kept and asked_again")
		for _, r := range retryRows {
			count := map[string]int{}
			var delays []string
			largest := -1
			for _, run := range r.runs {
				m := run.rm.m
				if m.RetryClass == nil {
					continue
				}
				c := *m.RetryClass
				count[c]++
				if m.RetryDelayMS != nil {
					d := strconv.Itoa(*m.RetryDelayMS)
					if c == retryGaveUp || c == retryBeforeAnswer {
						d += " (from the give-up)" // The other delays count from the answer.
					}
					delays = append(delays, d)
					if c == retryKept || c == retryAskedAgain {
						largest = max(largest, *m.RetryDelayMS)
					}
				}
			}
			delayText, largestText := strings.Join(delays, ", "), strconv.Itoa(largest)
			if len(delays) == 0 {
				delayText = "none"
			}
			if largest < 0 {
				largestText = "none: no run of the class kept or asked_again"
			}
			line(r, strconv.Itoa(count[retryWaited]), strconv.Itoa(count[retryJoined]), strconv.Itoa(count[retryKept]),
				strconv.Itoa(count[retryAskedAgain]), strconv.Itoa(count[retryGaveUp]), strconv.Itoa(count[retryBeforeAnswer]),
				strconv.Itoa(count[retryNone]), delayText, largestText)
		}
		printNotes(w, retryRows, "retry_class")
	}

	pr("")
	pr("### UC17. The calls and the result size")
	pr("")
	head("Cell", "Test", "Runs", "Calls (mean of a run)", "result_bytes (mean of a run)", "result_bytes (largest run)",
		"act results with page_changed true", "Median bytes", "Largest bytes", "Most items", "Cut (more_cursor)")
	resultBytes := func(m measuredRun) *int { return m.rm.resultBytes }
	for _, r := range rows {
		// result_bytes and act_results come from one source, so a run has both or neither.
		calls, n, cut, items := 0, 0, 0, 0
		var sizes []int
		for _, run := range r.runs {
			calls += run.rec.Calls
			if a := run.rm.m.ActResults; a != nil {
				n++
				cut += a.Cut
				if a.MaxItems != nil {
					items = max(items, *a.MaxItems)
				}
				sizes = append(sizes, run.rm.actBytes...)
			}
		}
		act := func(v int) string { return withCount(r, n, strconv.Itoa(v)) }
		countText, cutText := act(len(sizes)), act(cut)
		medianText := "none"
		if n == 0 {
			countText = nullKind(r, "act_results")
			cutText, medianText = countText, countText
		}
		maxText, itemsText := medianText, medianText
		if len(sizes) > 0 {
			medianText, maxText, itemsText = act(lowerMedian(sizes)), act(slices.Max(sizes)), act(items)
		}
		line(r, fmt.Sprintf("%.1f", float64(calls)/float64(len(r.runs))), col(r, "result_bytes", resultBytes, mean),
			col(r, "result_bytes", resultBytes, slices.Max[[]int]), countText, medianText, maxText, itemsText, cutText)
	}
	printNotes(w, rows, "result_bytes")

	pr("")
	pr("### UC18. The page_changed misses")
	pr("")
	head(slices.Concat([]string{"Cell", "Test", "Runs"}, metricKeys(metricsUC18))...)
	for _, r := range rows {
		line(r, sums(r, metricsUC18)...)
	}
	printNotes(w, rows, "acts_ok")

	pr("")
	pr("### UC19. The failed clicks")
	pr("")
	pr("The pointer timings of the checkout %s: %s.", cmp.Or(gitHead(root), "(no commit)"), pointerTimings(root))
	pr("")
	head(slices.Concat([]string{"Cell", "Test", "Runs"}, metricKeys(metricsUC19), []string{"Share of the measured clicks with no report"})...)
	for _, r := range rows {
		share := nullKind(r, "clicks_measured")
		if measured := present(r, metricsUC19[1].get); len(measured) > 0 {
			share = "none: no measured click"
			if all := total(measured); all > 0 {
				share = fmt.Sprintf("%.1f%%", 100*float64(total(present(r, metricsUC19[2].get)))/float64(all))
			}
		}
		line(r, append(sums(r, metricsUC19), share)...)
	}
	printNotes(w, rows, "clicks_ok")

	pr("")
	pr("### UC20. The largest context size")
	pr("")
	head("Cell", "Test", "Runs", "context_tokens (largest, client.log)", "context_tokens_endpoint (largest, endpoint.log)")
	var diffs []string
	for _, r := range rows {
		line(r, col(r, "context_tokens", func(m measuredRun) *int { return m.rm.contextTokens }, slices.Max[[]int]),
			col(r, "context_tokens_endpoint", func(m measuredRun) *int { return m.rm.m.ContextTokensEndpoint }, slices.Max[[]int]))
		for _, run := range r.runs {
			a, b := run.rm.contextTokens, run.rm.m.ContextTokensEndpoint
			if a == nil || b == nil {
				continue
			}
			if d := math.Abs(float64(*a-*b)) / float64(max(*a, *b)); d > diffShare {
				diffs = append(diffs, fmt.Sprintf("- `%s`: client.log %d and endpoint.log %d differ by %.1f%%", run.rec.RunID, *a, *b, 100*d))
			}
		}
	}
	printNotes(w, rows, "context_tokens", "context_tokens_endpoint")
	if len(diffs) > 0 {
		pr("")
		pr("The two sizes differ by more than 5 percent:")
		pr("")
		for _, d := range diffs {
			pr("%s", d)
		}
	}
}

// timingNames are the three pointer timings of D12 of M2.1, in extension/src/input.ts.
var timingNames = []string{"MOVE_STEPS", "MOVE_MS", "PRESS_MS"}

// pointerTimings reads the pointer timings of the checkout, or says which is not found.
func pointerTimings(root string) string {
	file := filepath.Join(root, "extension", "src", "input.ts")
	data, err := os.ReadFile(file)
	if err != nil {
		return "not found: " + err.Error()
	}
	var parts []string
	for _, name := range timingNames {
		re := regexp.MustCompile(`(?m)^export const ` + name + ` = ([0-9_]+);`)
		if m := re.FindSubmatch(data); m != nil {
			parts = append(parts, name+" = "+string(m[1]))
		} else {
			parts = append(parts, name+" not found")
		}
	}
	return strings.Join(parts, ", ") + " (extension/src/input.ts)"
}

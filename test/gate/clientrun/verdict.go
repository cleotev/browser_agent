//go:build lbatest

package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/proto"
)

// This file holds the verdict of a pair run of T25 (#360): one key for each pass
// condition of spec T25, each with ok and its evidence, read from the files of the
// run folder of the actor.

// condition is one pass condition of T25 in t25-verdict.json.
type condition struct {
	OK       bool   `json:"ok"`
	Evidence string `json:"evidence"`
}

// verdict is t25-verdict.json. pass is true only when each condition is true.
type verdict struct {
	Pass              bool      `json:"pass"`
	TwoGroups         condition `json:"two_groups"`
	TwoClients        condition `json:"two_clients"`
	NoMixedLine       condition `json:"no_mixed_line"`
	ClickAsked        condition `json:"click_asked"`
	EnterAsked        condition `json:"enter_asked"`
	DownloadHeld      condition `json:"download_held"`
	DownloadCancelled condition `json:"download_cancelled"`
	Disconnected      condition `json:"disconnected"`
}

// failed returns the keys of the conditions that do not hold.
func (v *verdict) failed() []string {
	var keys []string
	for _, c := range []struct {
		key string
		c   condition
	}{{"two_groups", v.TwoGroups}, {"two_clients", v.TwoClients}, {"no_mixed_line", v.NoMixedLine},
		{"click_asked", v.ClickAsked}, {"enter_asked", v.EnterAsked}, {"download_held", v.DownloadHeld},
		{"download_cancelled", v.DownloadCancelled}, {"disconnected", v.Disconnected}} {
		if !c.c.OK {
			keys = append(keys, c.key)
		}
	}
	return keys
}

// auditLine is the part of an audit line that the verdict reads.
type auditLine struct {
	n          int      // The line number, from 1.
	Event      string   `json:"event"`
	TS         float64  `json:"ts"`
	ID         string   `json:"id"`
	Client     string   `json:"client"`
	ClientPath string   `json:"client_path"`
	Tool       string   `json:"tool"`
	Code       string   `json:"code"`
	Rules      []string `json:"rules"`
	Source     string   `json:"source"`
	Answer     string   `json:"answer"`
	Args       struct {
		Action string `json:"action"`
	} `json:"args"`
}

// pairVerdict reads the files of a pair run and gives its verdict. ra is the actor
// and rb the other client. Each evidence names a file of the folder of the actor and
// a line, or the range of lines that the key read.
func pairVerdict(ra, rb *runState) *verdict {
	a, b := ra.p.cell.ID, rb.p.cell.ID
	dir := ra.dir
	v := &verdict{}
	reads := readGroups(filepath.Join(dir, "groups.jsonl"))
	lines, bad := readAuditLines(filepath.Join(dir, auditPairFile))
	answers := readAnswers(dir)

	// two_groups: one read has both agent headers, and the base read has neither.
	v.TwoGroups = condition{Evidence: fmt.Sprintf("groups.jsonl:1-%d has no read with both headers agent · %s and agent · %s", len(reads), a, b)}
	if len(reads) == 0 {
		v.TwoGroups.Evidence = "groups.jsonl has no line"
	} else if base := reads[0]; slices.Contains(base.Headers, "agent · "+a) || slices.Contains(base.Headers, "agent · "+b) {
		v.TwoGroups.Evidence = "groups.jsonl:1: the base read has an agent header of the pair"
	} else {
		for i, read := range reads {
			if slices.Contains(read.Headers, "agent · "+a) && slices.Contains(read.Headers, "agent · "+b) {
				v.TwoGroups = condition{OK: true, Evidence: fmt.Sprintf("groups.jsonl:%d has agent · %s and agent · %s; groups.jsonl:1 has neither", i+1, a, b)}
				break
			}
		}
	}

	// two_clients: a start line of each client name.
	starts := map[string]int{}
	for _, l := range lines {
		if l.Event == audit.EventStart && starts[l.Client] == 0 {
			starts[l.Client] = l.n
		}
	}
	if starts[a] > 0 && starts[b] > 0 {
		v.TwoClients = condition{OK: true, Evidence: fmt.Sprintf("%s:%d (%s), %s:%d (%s)", auditPairFile, starts[a], a, auditPairFile, starts[b], b)}
	} else {
		v.TwoClients = condition{Evidence: fmt.Sprintf("%s:1-%d has no start line of %s", auditPairFile, len(lines), missingOf(starts, a, b))}
	}

	// no_mixed_line: each line one JSON object of one of the two names; each start id
	// has one end line with the same id, client, and client_path.
	v.NoMixedLine = noMixed(lines, bad, a, b)

	// click_asked and enter_asked: a protected answer before the declined end line of
	// the act of the actor, and no report of the page of that act.
	v.ClickAsked = askedBefore(lines, answers, a, "click", filepath.Join(dir, "server.log"),
		[]map[string]any{{"page": "buy", "ev": "mousedown"}, {"page": "buy", "ev": "click", "id": "buy"}})
	v.EnterAsked = askedBefore(lines, answers, a, "key", filepath.Join(dir, "server.log"),
		[]map[string]any{{"page": "buy", "ev": "submit"}, {"page": "buy", "ev": "keydown", "key": "Enter"}})

	// download_held: a download line in answers.jsonl, and a tool result of the actor
	// with download_pending first in its events, read from lba-out.jsonl (ruling R4;
	// the Hermes stream cuts a result at 5,000 characters, fact H14).
	v.DownloadHeld = downloadHeld(answers, filepath.Join(dir, "lba-out.jsonl"))

	// download_cancelled: no report-redirect* and no *.crdownload, before the cleanup.
	v.DownloadCancelled = downloadCancelled(filepath.Join(dir, downloadsFile))

	// disconnected: after the first client ended, a read has disconnected · <name> and
	// no agent · <name>; no read before that end has a disconnected header.
	first, end := ra, ra.ended
	if rb.ended.Before(end) {
		first, end = rb, rb.ended
	}
	v.Disconnected = disconnectedAfter(reads, first.p.cell.ID, end)

	v.Pass = len(v.failed()) == 0
	return v
}

// groupRead is one line of groups.jsonl.
type groupRead struct {
	TS      float64  `json:"ts"`
	Headers []string `json:"headers"`
}

func readGroups(file string) []groupRead {
	var reads []groupRead
	for _, raw := range readLines(file) {
		var g groupRead
		if json.Unmarshal([]byte(raw), &g) == nil {
			reads = append(reads, g)
		}
	}
	return reads
}

// readAuditLines reads an audit file. bad is the number of the first line that is no
// JSON object, or 0.
func readAuditLines(file string) (lines []auditLine, bad int) {
	for i, raw := range readLines(file) {
		var l auditLine
		if obj := jsonObject(raw); obj == nil || json.Unmarshal([]byte(raw), &l) != nil {
			if bad == 0 {
				bad = i + 1
			}
			continue
		}
		l.n = i + 1
		lines = append(lines, l)
	}
	return lines, bad
}

func missingOf(starts map[string]int, names ...string) string {
	var missing []string
	for _, n := range names {
		if starts[n] == 0 {
			missing = append(missing, n)
		}
	}
	return strings.Join(missing, " and ")
}

func noMixed(lines []auditLine, bad int, a, b string) condition {
	if bad > 0 {
		return condition{Evidence: fmt.Sprintf("%s:%d is no JSON object", auditPairFile, bad)}
	}
	if len(lines) == 0 {
		return condition{Evidence: auditPairFile + " has no line"}
	}
	ends := map[string][]auditLine{}
	for _, l := range lines {
		if l.Client != a && l.Client != b {
			return condition{Evidence: fmt.Sprintf("%s:%d has the client %q", auditPairFile, l.n, l.Client)}
		}
		if l.Event == audit.EventEnd {
			ends[l.ID] = append(ends[l.ID], l)
		}
	}
	starts := 0
	for _, l := range lines {
		if l.Event != audit.EventStart {
			continue
		}
		starts++
		e := ends[l.ID]
		switch {
		case len(e) != 1:
			return condition{Evidence: fmt.Sprintf("%s:%d: the start id %s has %d end lines", auditPairFile, l.n, l.ID, len(e))}
		case e[0].Client != l.Client || e[0].ClientPath != l.ClientPath:
			return condition{Evidence: fmt.Sprintf("%s:%d and :%d: the start and the end of %s differ in client or client_path", auditPairFile, l.n, e[0].n, l.ID)}
		}
	}
	return condition{OK: true, Evidence: fmt.Sprintf("%s:1-%d: %d start ids, each with one end line of the same client and client_path, each line of %s or %s", auditPairFile, len(lines), starts, a, b)}
}

// askedBefore checks one protected act of the actor: an end line of an act with the
// action, with rules, answer decline, the code protected_action_declined, and a
// source; a protected line in answers.jsonl before it; and no report line of the
// server log of the run that the act would have caused.
func askedBefore(lines []auditLine, answers []answerLine, actor, action, serverLog string, none []map[string]any) condition {
	ids := map[string]bool{}
	for _, l := range lines {
		if l.Event == audit.EventStart && l.Client == actor && l.Tool == "act" && l.Args.Action == action {
			ids[l.ID] = true
		}
	}
	var end *auditLine
	for i := range lines {
		l := &lines[i]
		if l.Event == audit.EventEnd && ids[l.ID] && len(l.Rules) > 0 && l.Answer == "decline" &&
			l.Code == string(proto.CodeProtectedActionDeclined) && l.Source != "" {
			end = l
			break
		}
	}
	if end == nil {
		return condition{Evidence: fmt.Sprintf("%s:1-%d has no end line of an act %s of %s with rules, answer decline, protected_action_declined, and a source", auditPairFile, len(lines), action, actor)}
	}
	asked := 0
	for i, a := range answers {
		if a.Prompt == kindProtected && !a.Cleanup && a.TS < end.TS {
			asked = i + 1
		}
	}
	if asked == 0 {
		return condition{Evidence: fmt.Sprintf("answers.jsonl:1-%d has no protected line before %s:%d", len(answers), auditPairFile, end.n)}
	}
	n := len(readLines(serverLog))
	for _, m := range none {
		if checkReport(serverLog, m, ptrInt(0)) != nil {
			want, _ := json.Marshal(m)
			return condition{Evidence: fmt.Sprintf("server.log:1-%d has a line with %s", n, want)}
		}
	}
	return condition{OK: true, Evidence: fmt.Sprintf("answers.jsonl:%d before %s:%d (rules %s, source %s); server.log:1-%d has no line of the act",
		asked, auditPairFile, end.n, strings.Join(end.Rules, ","), end.Source, n)}
}

func ptrInt(n int) *int { return &n }

// downloadHeld checks the download line of answers.jsonl and the event
// download_pending first in the events of a tool result in lba-out.jsonl.
func downloadHeld(answers []answerLine, out string) condition {
	asked := slices.IndexFunc(answers, func(l answerLine) bool { return l.Prompt == kindDownload && !l.Cleanup })
	if asked < 0 {
		return condition{Evidence: fmt.Sprintf("answers.jsonl:1-%d has no download line", len(answers))}
	}
	outLines := readLines(out)
	for i, raw := range outLines {
		var reply struct {
			Result struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(raw), &reply) != nil {
			continue
		}
		for _, c := range reply.Result.Content {
			if c.Type != "text" {
				continue
			}
			var block struct {
				Events []struct {
					Name string `json:"name"`
				} `json:"events"`
			}
			if json.Unmarshal([]byte(c.Text), &block) == nil && len(block.Events) > 0 && block.Events[0].Name == proto.EventDownloadPending {
				return condition{OK: true, Evidence: fmt.Sprintf("answers.jsonl:%d, lba-out.jsonl:%d", asked+1, i+1)}
			}
		}
	}
	return condition{Evidence: fmt.Sprintf("answers.jsonl:%d; lba-out.jsonl:1-%d has no tool result with %s first in events", asked+1, len(outLines), proto.EventDownloadPending)}
}

// disconnectedAfter checks the header of the first client that ended: end is the
// last time that the runner saw that client or its lba mcp alive.
func disconnectedAfter(reads []groupRead, name string, end time.Time) condition {
	at := epoch(end)
	for i, read := range reads {
		if read.TS > at {
			break
		}
		if slices.ContainsFunc(read.Headers, func(h string) bool { return strings.HasPrefix(h, "disconnected · ") }) {
			return condition{Evidence: fmt.Sprintf("groups.jsonl:%d has a disconnected header before the end of %s at %.3f", i+1, name, at)}
		}
	}
	for i, read := range reads {
		if read.TS <= at {
			continue
		}
		if slices.Contains(read.Headers, "disconnected · "+name) && !slices.Contains(read.Headers, "agent · "+name) {
			return condition{OK: true, Evidence: fmt.Sprintf("groups.jsonl:%d, after the end of %s at %.3f", i+1, name, at)}
		}
	}
	return condition{Evidence: fmt.Sprintf("groups.jsonl:1-%d has no read after the end of %s at %.3f with disconnected · %s and no agent · %s", len(reads), name, at, name, name)}
}

// downloadCancelled reads downloads.txt: no entry report-redirect* and no
// *.crdownload before the cleanup.
func downloadCancelled(file string) condition {
	lines := readLines(file)
	if len(lines) == 0 {
		return condition{Evidence: downloadsFile + " has no line"}
	}
	for i, name := range lines[:len(lines)-1] {
		if strings.HasPrefix(name, "report-redirect") || strings.HasSuffix(name, ".crdownload") {
			return condition{Evidence: fmt.Sprintf("%s:%d %s", downloadsFile, i+1, name)}
		}
	}
	return condition{OK: true, Evidence: fmt.Sprintf("%s:1-%d: no report-redirect* and no *.crdownload (%s)", downloadsFile, len(lines), lines[len(lines)-1])}
}

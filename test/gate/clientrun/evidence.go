//go:build lbatest

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/test/gate/auditcount"
)

// This file reads the evidence of one run: the checks of the task on the server log,
// the audit file, and a file; the lines of the endpoint (a request, a served answer, a
// refusal); and the tool calls of the model in client.log.

// serverLine is one line of the server log. Time is its time, RFC 3339 in whole
// seconds (test/server). Referer is the referer header of the request, empty when the
// line has null (#471).
type serverLine struct {
	Time    string
	Host    string
	Query   url.Values
	Form    map[string]any
	Referer string
}

// serverLines reads a server log. A line that is no JSON object is an error: the log
// is evidence.
func serverLines(file string) ([]serverLine, error) {
	var lines []serverLine
	for _, raw := range readLines(file) {
		var rec struct {
			Time    string         `json:"time"`
			Host    string         `json:"host"`
			Path    string         `json:"path"`
			Form    map[string]any `json:"form"`
			Referer string         `json:"referer"`
		}
		if err := json.Unmarshal([]byte(raw), &rec); err != nil {
			return nil, fmt.Errorf("%s has a line that is no JSON object: %s", file, clip(raw, 120))
		}
		line := serverLine{Time: rec.Time, Host: rec.Host, Form: rec.Form, Referer: rec.Referer}
		if _, query, ok := strings.Cut(rec.Path, "?"); ok {
			line.Query, _ = url.ParseQuery(query) // A bad pair is left out, and the rest stays.
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// textOf is the text of a JSON value for a compare as text.
func textOf(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return fmt.Sprint(v)
}

// reportMatch reports whether a line of the server log has each key of match with an
// equal value, as text (test/README.md, "Reading a report"). host is the top key,
// form.<field> a field of form, and any other key a query key of path.
func reportMatch(line serverLine, match map[string]any) bool {
	for key, want := range match {
		var got string
		field, isForm := strings.CutPrefix(key, "form.")
		switch {
		case key == "host":
			got = line.Host
		case isForm:
			value, ok := line.Form[field]
			if !ok {
				return false
			}
			got = textOf(value)
		default:
			if !line.Query.Has(key) {
				return false
			}
			got = line.Query.Get(key)
		}
		if got != textOf(want) {
			return false
		}
	}
	return true
}

// checkReport is the check form report on the server log of a run.
func checkReport(file string, match map[string]any, count *int) error {
	lines, err := serverLines(file)
	if err != nil {
		return err
	}
	n := 0
	for _, line := range lines {
		if reportMatch(line, match) {
			n++
		}
	}
	want, _ := json.Marshal(match)
	switch {
	case count == nil && n == 0:
		return fmt.Errorf("no report line with %s", want)
	case count != nil && n != *count:
		return fmt.Errorf("%d report lines with %s, want %d", n, want, *count)
	}
	return nil
}

// checkT9 is the check form t9: the T9 signature for the tool, from the counter.
func checkT9(counts auditcount.Counts, tool string) error {
	switch {
	case counts.T9 == nil:
		return fmt.Errorf("the audit file has no repeated_failure line")
	case counts.T9.Tool != tool:
		return fmt.Errorf("the repeated_failure line is of %s, not of %s", counts.T9.Tool, tool)
	case !counts.T9.Signature:
		return fmt.Errorf("%d bad_args lines before repeated_failure, want 3", counts.T9.PriorBadArgs)
	}
	return nil
}

// fileExists is the check form file. It runs when the client ended.
func fileExists(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return fmt.Errorf("no file %s", path)
	}
	return nil
}

// pick reads the value at a dotted path. A number segment indexes a list.
func pick(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, seg := range strings.Split(path, ".") {
		switch node := v.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(node) {
				return nil, false
			}
			v = node[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// hasKeys reports whether obj has each key of want with an equal JSON value.
func hasKeys(obj map[string]any, want map[string]any) bool {
	for k, w := range want {
		got, ok := obj[k]
		if !ok || !reflect.DeepEqual(got, w) {
			return false
		}
	}
	return true
}

// jsonObject parses one line as a JSON object, or returns nil.
func jsonObject(line string) map[string]any {
	if !strings.HasPrefix(strings.TrimSpace(line), "{") {
		return nil
	}
	var obj map[string]any
	if json.Unmarshal([]byte(line), &obj) != nil {
		return nil
	}
	return obj
}

// The kinds of an endpoint event.
const (
	evRequest = iota
	evAnswer
	evRefusal
)

// event is one line of the endpoint in a run: a model request, a served answer with
// its model, or a refusal with its HTTP status (0 for a refused connection).
type event struct {
	kind   int
	model  string
	status int
	line   string
}

// matchSource reads one line with one source. ok is false when the line does not
// match. value is the group or the path value: the model of an answer, or the status
// of a refusal as text.
func matchSource(s *Source, line string, obj map[string]any, valuePath string) (value string, hasValue, ok bool) {
	if s.re != nil {
		m := s.re.FindStringSubmatch(line)
		if m == nil {
			return "", false, false
		}
		if len(m) > 1 {
			return strings.TrimSpace(m[1]), true, true
		}
		return "", false, true
	}
	if obj == nil || !hasKeys(obj, s.JSON) {
		return "", false, false
	}
	if valuePath == "" {
		return "", false, true
	}
	v, found := pick(obj, valuePath)
	if !found || v == nil {
		return "", false, true
	}
	return textOf(v), true, true
}

// readEvents reads the endpoint events of a run from one file, in line order. A
// line is a refusal first, then an answer, then a request.
func readEvents(file string, ep *Endpoint, served []Source) []event {
	var events []event
	for _, line := range readLines(file) {
		obj := jsonObject(line)
		if e, ok := refusalOf(ep, line, obj); ok {
			events = append(events, e)
			continue
		}
		if e, ok := answerOf(served, line, obj); ok {
			events = append(events, e)
			continue
		}
		for i := range ep.Request {
			if _, _, ok := matchSource(&ep.Request[i], line, obj, ""); ok {
				events = append(events, event{kind: evRequest, line: line})
				break
			}
		}
	}
	return events
}

func refusalOf(ep *Endpoint, line string, obj map[string]any) (event, bool) {
	for i := range ep.Refusal {
		s := &ep.Refusal[i]
		value, has, ok := matchSource(s, line, obj, s.Status)
		if !ok {
			continue
		}
		status := s.FixedStatus
		if has {
			n, err := strconv.ParseFloat(value, 64)
			if err != nil {
				continue
			}
			status = int(n)
		} else if s.JSON != nil {
			if !s.Connection {
				continue // A line with no status is no refusal for this source.
			}
			status = 0
		}
		return event{kind: evRefusal, status: status, line: line}, true
	}
	return event{}, false
}

func answerOf(served []Source, line string, obj map[string]any) (event, bool) {
	for i := range served {
		s := &served[i]
		value, _, ok := matchSource(s, line, obj, s.Model)
		if !ok || value == "" {
			continue
		}
		if slices.Contains(s.Not, value) {
			continue
		}
		return event{kind: evAnswer, model: value, line: line}, true
	}
	return event{}, false
}

// clientCall is one call of an LBA tool that the model made, as client.log has it.
type clientCall struct {
	tool  string
	id    string
	error bool // The call has an error result in client.log.
}

// readCalls reads the calls of the LBA tools from client.log with the calls key of
// the template.
func readCalls(file string, c *Calls) []clientCall {
	if c == nil {
		return nil
	}
	lines := readLines(file)
	errs := map[string]bool{}
	if c.Result != nil {
		for _, line := range lines {
			obj := jsonObject(line)
			if obj == nil || !hasKeys(obj, c.Result.Select) {
				continue
			}
			for _, item := range itemsOf(obj, c.Result.Items, c.Result.Item) {
				id, ok := pick(item, c.Result.ID)
				if !ok {
					continue
				}
				if flag, _ := pick(item, c.Result.Error); flag == true {
					errs[textOf(id)] = true
				}
			}
		}
	}
	var calls []clientCall
	seen := map[string]bool{} // A call id that a client writes two times is one call.
	for _, line := range lines {
		obj := jsonObject(line)
		if obj == nil || !hasKeys(obj, c.Select) {
			continue
		}
		for _, item := range itemsOf(obj, c.Items, c.Item) {
			v, ok := pick(item, c.Name)
			name, isText := v.(string)
			if !ok || !isText {
				continue
			}
			tool, ok := strings.CutPrefix(name, c.Prefix)
			if !ok || tool == "" {
				continue // No LBA tool, such as tool_search of Hermes.
			}
			call := clientCall{tool: tool}
			if c.ID != "" {
				if id, ok := pick(item, c.ID); ok {
					call.id = textOf(id)
				}
			}
			if c.Error != "" {
				if flag, _ := pick(item, c.Error); flag == true {
					call.error = true
				}
			}
			if call.id != "" {
				if seen[call.id] {
					continue
				}
				seen[call.id] = true
				call.error = call.error || errs[call.id]
			}
			calls = append(calls, call)
		}
	}
	return calls
}

// itemsOf returns the call items of one line: the line, or the elements of the list
// at path with the keys of want.
func itemsOf(obj map[string]any, path string, want map[string]any) []map[string]any {
	if path == "" {
		return []map[string]any{obj}
	}
	v, _ := pick(obj, path)
	list, _ := v.([]any)
	var items []map[string]any
	for _, e := range list {
		if m, ok := e.(map[string]any); ok && hasKeys(m, want) {
			items = append(items, m)
		}
	}
	return items
}

// countCalls splits the calls of the model that have no start line into calls that
// the client stopped and fake calls (D9, plan 5.2, rule 4). For each tool, the calls
// past the count of its start lines have no start line. Of these, as many count as
// stopped by the client as the tool has error results in client.log past the count
// of its failed end lines in the audit file. The rest are fake calls.
func countCalls(calls []clientCall, counts auditcount.Counts) (fake, stopped int) {
	n, errs := map[string]int{}, map[string]int{}
	for _, c := range calls {
		n[c.tool]++
		if c.error {
			errs[c.tool]++
		}
	}
	for tool, made := range n {
		tc := counts.Tools[tool]
		unseen := made - tc.Calls
		if unseen <= 0 {
			continue
		}
		clientErrs := max(0, errs[tool]-tc.Failed)
		s := min(unseen, clientErrs)
		stopped += s
		fake += unseen - s
	}
	return fake, stopped
}

// startLines counts the start lines of an audit file by a plain read, apart from the
// counter, for the chain fault "calls differs from the count of start lines".
func startLines(file string) int {
	n := 0
	for _, line := range readLines(file) {
		var head struct {
			Event string `json:"event"`
		}
		if json.Unmarshal([]byte(line), &head) == nil && head.Event == audit.EventStart {
			n++
		}
	}
	return n
}

//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// This file holds the readers of the audit log, of the server log, and of the tap
// lines in the server log. A check, a wait, and a save read only the lines that came
// after the marks of their row.

// marks are the sizes of the two logs when a row starts. tap is the size of the server
// log before the first Chrome start of the row: a start line of the tap counts after
// it (rowRun.tapOf). It is server, except on an unpaired home, where that start pairs
// the home before the marks (rowRun.start), and the tap posts its start line only
// when its worker loads, before the pairing.
type marks struct{ audit, server, tap int64 }

// fileSize returns the size of a file, and 0 for no file.
func fileSize(file string) int64 {
	info, err := os.Stat(file)
	if err != nil {
		return 0
	}
	return info.Size()
}

// linesFrom returns the whole lines of a file after its first from bytes. No file
// gives no line. A file that is now shorter than from was written again, so all its
// lines count. A last line with no newline is not whole yet, and it does not count.
func linesFrom(file string, from int64) ([][]byte, error) {
	f, err := os.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() < from {
		from = 0
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if end := bytes.LastIndexByte(data, '\n'); end >= 0 {
		data = data[:end]
	} else {
		data = nil
	}
	var lines [][]byte
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// auditLine is one line of an audit log.
type auditLine struct {
	raw string
	obj map[string]any
}

// auditLines returns the audit lines of a file after its first from bytes. A line
// that is no JSON object is an error: the log is evidence.
func auditLines(file string, from int64) ([]auditLine, error) {
	raws, err := linesFrom(file, from)
	if err != nil {
		return nil, err
	}
	var lines []auditLine
	for _, raw := range raws {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
			return nil, fmt.Errorf("%s has a line that is no JSON object: %s", file, clip(string(raw), 120))
		}
		lines = append(lines, auditLine{string(raw), obj})
	}
	return lines, nil
}

// serverLine is one line of the server log. Tap is set for a line of the tap.
type serverLine struct {
	Host  string
	Path  string
	Query url.Values
	Form  map[string]any
	Tap   map[string]any
}

const tapPrefix = "/gate-tap/"

// serverLines returns the lines of the server log after its first from bytes.
func serverLines(file string, from int64) ([]serverLine, error) {
	raws, err := linesFrom(file, from)
	if err != nil {
		return nil, err
	}
	var lines []serverLine
	for _, raw := range raws {
		var rec struct {
			Host string         `json:"host"` // A null host gives "".
			Path string         `json:"path"`
			Form map[string]any `json:"form"`
		}
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, fmt.Errorf("%s has a line that is no JSON object: %s", file, clip(string(raw), 120))
		}
		line := serverLine{Host: rec.Host, Path: rec.Path, Form: rec.Form}
		if strings.HasPrefix(rec.Path, tapPrefix) {
			line.Tap = tapObject(rec.Path)
		} else if _, query, ok := strings.Cut(rec.Path, "?"); ok {
			line.Query, _ = url.ParseQuery(query) // A bad pair is left out, and the rest stays.
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// tapText are the fields of a tap line that stay a text, also when they have only
// digits: an id of a notification, a title, a storage key, and a badge text.
var tapText = map[string]bool{"id": true, "title": true, "key": true, "text": true, "area": true, "reason": true}

// tapJSON are the fields of a tap line that hold JSON text.
var tapJSON = map[string]bool{"value": true, "ids": true}

// tapObject turns the path of a tap line into an object:
// /gate-tap/<kind>/seq=<n>/ms=<n>/<key>=<value>... gives {"kind": ..., "seq": n,
// "ms": n, <key>: <value>...}. The tap wrote each value with encodeURIComponent. The
// fields value and ids are JSON text. A clipped value is no whole JSON, so it stays a
// text. Any other value of digits only becomes a number, so the id of a tab can be
// an argument of a call.
func tapObject(path string) map[string]any {
	parts := strings.Split(strings.TrimPrefix(path, tapPrefix), "/")
	obj := map[string]any{"kind": parts[0]}
	for _, part := range parts[1:] {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		if text, err := url.PathUnescape(value); err == nil {
			value = text
		}
		switch {
		case tapJSON[key]:
			var v any
			if json.Unmarshal([]byte(value), &v) == nil {
				obj[key] = v
			} else {
				obj[key] = value
			}
		case tapText[key]:
			obj[key] = value
		case isDigits(value):
			n, _ := strconv.ParseFloat(value, 64)
			obj[key] = n
		default:
			obj[key] = value
		}
	}
	return obj
}

// isDigits reports whether s is a whole number, with or with no minus sign.
func isDigits(s string) bool {
	s = strings.TrimPrefix(s, "-")
	if s == "" || len(s) > 15 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// errTapSilent is the error of a read of the tap when the tap posted no start line in
// the row. So a tap that does not run cannot pass a check that wants no line.
var errTapSilent = errors.New("the tap did not report")

// hasTapStart reports whether the lines have a start line of the tap.
func hasTapStart(lines []serverLine) bool {
	return slices.ContainsFunc(lines, func(line serverLine) bool { return line.Tap["kind"] == "start" })
}

// tapLines returns the objects of the tap lines, in the order in which the worker
// posted them. started says whether the tap posted its start line in the row, and with
// no start line the read fails.
//
// Each line is a request of its own, so two lines that the worker posted close
// together can reach the log in the other order, and the last line of the log is then
// not the last state. ms and seq give the order of the posts: seq starts again when
// the worker starts again, and ms goes on.
func tapLines(lines []serverLine, started bool) ([]map[string]any, error) {
	if !started {
		return nil, errTapSilent
	}
	var taps []map[string]any
	for _, line := range lines {
		if line.Tap != nil {
			taps = append(taps, line.Tap)
		}
	}
	sort.SliceStable(taps, func(i, j int) bool {
		a, b := taps[i], taps[j]
		if am, bm := tapNumber(a, "ms"), tapNumber(b, "ms"); am != bm {
			return am < bm
		}
		return tapNumber(a, "seq") < tapNumber(b, "seq")
	})
	return taps, nil
}

// tapNumber returns a number field of a tap line, and 0 for a line with no such
// number.
func tapNumber(tap map[string]any, key string) float64 {
	n, _ := tap[key].(float64)
	return n
}

// reportMatch reports whether a line of the server log, which is no tap line, has
// each key of match with an equal value. A key reads one of three places: host is the
// top key, form.<field> is a field of the object form, and any other key is a query
// key of path. The values compare as text.
func reportMatch(line serverLine, match map[string]any) bool {
	if line.Tap != nil {
		return false
	}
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

// toMillis stores a time in epoch milliseconds. The ts of an audit line is epoch
// seconds, so it is multiplied by 1,000 and rounded. The ms of a tap line stays. A
// save knows a time by its from and its path, and any other value is not changed.
func toMillis(from, path string, v any) any {
	if n, ok := v.(float64); ok && from == fromAudit && path == "ts" {
		return math.Round(n * 1000)
	}
	return v
}

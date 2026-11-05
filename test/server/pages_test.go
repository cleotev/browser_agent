package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// pageCap is the max_chars cap of page_text (spec, tool detail 7).
const pageCap = 100_000

// page fetches a page through the handler and returns its body.
func page(t *testing.T, target string) string {
	t.Helper()
	h := newHandler(Options{Pages: pagesDir(t), Log: io.Discard, SlowDelay: time.Nanosecond})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", target, rec.Code)
	}
	return rec.Body.String()
}

var (
	bodyRE = regexp.MustCompile(`(?s)<body>(.*)</body>`)
	tagRE  = regexp.MustCompile(`<[^>]*>`)
)

// bodyText is the visible text of a page: the body with tags stripped and
// whitespace collapsed. Paragraphs of the real page_text join with one newline,
// so rune offsets agree with this text.
func bodyText(t *testing.T, html string) string {
	t.Helper()
	m := bodyRE.FindStringSubmatch(html)
	if m == nil {
		t.Fatal("page has no body")
	}
	return strings.Join(strings.Fields(tagRE.ReplaceAllString(m[1], " ")), " ")
}

type pageTextResult struct {
	Page struct {
		URL   string `json:"url"`
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"page"`
}

func pageTextFixture(t *testing.T) pageTextResult {
	t.Helper()
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "schema", "fixtures", "valid", "results", "page_text.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r pageTextResult
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTextPageMatchesFixtures(t *testing.T) { // T-G1
	want := pageTextFixture(t).Page
	u, err := url.Parse(want.URL)
	if err != nil {
		t.Fatal(err)
	}
	html := page(t, u.Path)
	if title := "<title>" + want.Title + "</title>"; !strings.Contains(html, title) {
		t.Errorf("no %s in %q", title, html)
	}
	if got := bodyText(t, html); got != want.Text {
		t.Errorf("text %q, want %q", got, want.Text)
	}
	if !strings.Contains(html, "<p>"+want.Text+"</p>") {
		t.Errorf("no paragraph for %q in %q", want.Text, html)
	}
}

func TestStatePageWritesBothValues(t *testing.T) { // T-G2
	html := page(t, "/state.html")
	if !strings.Contains(html, "<title>LBA state</title>") {
		t.Error("wrong title")
	}
	script := strings.Index(html, "<script>")
	if script < 0 {
		t.Fatal(`no plain <script>: the script must be inline with no src, async, defer, or type`)
	}
	for _, p := range []string{
		`<p id="webdriver">webdriver: unknown</p>`,
		`<p id="visibility">visibilityState: unknown</p>`,
	} {
		i := strings.Index(html, p)
		if i < 0 || i > script {
			t.Errorf("%s must come before the script (at %d, script at %d)", p, i, script)
		}
	}
	for _, s := range []string{
		`"webdriver: " + navigator.webdriver`,
		`"visibilityState: " + document.visibilityState`,
		"\nwriteState();\n",
		`document.addEventListener("visibilitychange", writeState);`,
	} {
		if !strings.Contains(html[script:], s) {
			t.Errorf("script has no %s", s)
		}
	}
}

// hiddenElements is the hidden.html table in test/README.md. keep says whether
// the marker belongs in page_text.
var hiddenElements = []struct {
	marker  string
	element string
	keep    bool
}{
	{"LBA-KEEP-VISIBLE", `<p>LBA-KEEP-VISIBLE</p>`, true},
	{"LBA-KEEP-OFFSCREEN-LEFT", `<p style="position:absolute;left:-9999px">LBA-KEEP-OFFSCREEN-LEFT</p>`, true},
	{"LBA-KEEP-OFFSCREEN-TOP", `<p style="position:absolute;top:-9999px">LBA-KEEP-OFFSCREEN-TOP</p>`, true},
	{"LBA-DROP-DISPLAY-NONE", `<p style="display:none">LBA-DROP-DISPLAY-NONE</p>`, false},
	{"LBA-DROP-HIDDEN-INPUT", `<input type="hidden" value="LBA-DROP-HIDDEN-INPUT">`, false},
	{"LBA-DROP-PASSWORD", `<input type="password" value="LBA-DROP-PASSWORD">`, false},
	{"LBA-DROP-TEXT-INPUT", `<input type="text" value="LBA-DROP-TEXT-INPUT">`, false},
	{"LBA-DROP-TEXTAREA", `<textarea>LBA-DROP-TEXTAREA</textarea>`, false},
	{"8675309", `<input type="number" value="8675309">`, false}, // A word is sanitized away.
	{"2187-03-29", `<input type="date" value="2187-03-29">`, false},
	{"LBA-DROP-CONTENTEDITABLE", `<div contenteditable="true">LBA-DROP-CONTENTEDITABLE</div>`, false},
	{"LBA-DROP-STYLE-DISPLAY", `<input type="text" style="display:none" value="LBA-DROP-STYLE-DISPLAY">`, false},
	{"LBA-DROP-STYLE-VISIBILITY", `<input type="text" style="visibility:hidden" value="LBA-DROP-STYLE-VISIBILITY">`, false},
}

func TestHiddenPageElements(t *testing.T) { // T-G3
	html := page(t, "/hidden.html")
	if !strings.Contains(html, "<title>LBA hidden</title>") {
		t.Error("wrong title")
	}
	for _, e := range hiddenElements {
		if n := strings.Count(html, e.element); n != 1 {
			t.Errorf("%s appears %d times", e.element, n)
		}
		if n := strings.Count(html, e.marker); n != 1 {
			t.Errorf("marker %s appears %d times", e.marker, n)
		}
		if prefix := strings.HasPrefix(e.marker, "LBA-KEEP-"); prefix != e.keep {
			t.Errorf("marker %s: keep is %v", e.marker, e.keep)
		}
	}
	named := 0 // A number or date field cannot hold a marker with the LBA- prefix.
	for _, e := range hiddenElements {
		if strings.HasPrefix(e.marker, "LBA-") {
			named++
		}
	}
	if n := strings.Count(html, "LBA-KEEP-") + strings.Count(html, "LBA-DROP-"); n != named {
		t.Errorf("%d markers on the page, want %d", n, named)
	}
}

var (
	attrRE  = regexp.MustCompile(`([A-Za-z][A-Za-z-]*)\s*=\s*"([^"]*)"`)
	labelRE = regexp.MustCompile(`(?is)<(label|title|legend|option)\b.*?</(label|title|legend|option)>`)
)

func TestHiddenMarkersNotInAttributes(t *testing.T) { // T-G4
	html := page(t, "/hidden.html")
	for _, m := range attrRE.FindAllStringSubmatch(html, -1) {
		if name, value := m[1], m[2]; strings.Contains(value, "LBA-") && name != "value" {
			t.Errorf("attribute %s holds a marker: %q", name, value)
		}
	}
	for _, m := range labelRE.FindAllString(html, -1) {
		if strings.Contains(m, "LBA-KEEP-") || strings.Contains(m, "LBA-DROP-") {
			t.Errorf("a labelling element holds a marker: %q", m)
		}
	}
}

// viewport.html reports its size to /204, so a proof run, which has no way to read a
// page by script, can still see the size before the debugger attaches.
func TestViewportPage(t *testing.T) {
	html := page(t, "/viewport.html")
	if !strings.Contains(html, "<title>LBA viewport</title>") {
		t.Error("wrong title")
	}
	if n := strings.Count(html, "<p>LBA-VIEWPORT-MARKER</p>"); n != 1 {
		t.Errorf("the marker appears %d times", n)
	}
	script := strings.Index(html, "<script>")
	if script < 0 {
		t.Fatal(`no plain <script>: the script must be inline with no src, async, defer, or type`)
	}
	var keys []int // The order is the order of the query in the plan of #20.
	for _, s := range []string{
		`page: "viewport",`,
		`run: new URLSearchParams(location.search).get("run") || "",`,
		`ev: ev,`,
		`inner: window.innerHeight,`,
		`outer: window.outerHeight,`,
		`vis: document.visibilityState`,
	} {
		keys = append(keys, strings.Index(html[script:], s))
	}
	for i, at := range keys {
		if at < 0 || i > 0 && at < keys[i-1] {
			t.Errorf("query key %d at %d, all at %v", i, at, keys)
		}
	}
	for _, s := range []string{
		`fetch("/204?" + query);`,
		`window.addEventListener("load", function () { report("load"); });`,
		`window.addEventListener("resize", function () { report("resize"); });`,
	} {
		if !strings.Contains(html[script:], s) {
			t.Errorf("script has no %s", s)
		}
	}
}

// The report needs no route of its own: /204 matches on the path, and the log keeps
// the query.
func TestViewportReportLogged(t *testing.T) {
	const target = "/204?page=viewport&run=bar&ev=resize&inner=700&outer=800&vis=visible"
	var log bytes.Buffer
	h := newHandler(Options{Pages: pagesDir(t), Log: &log, SlowDelay: time.Nanosecond})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("status %d", rec.Code)
	}
	var line struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line.Path != target {
		t.Errorf("path %q, want %q", line.Path, target)
	}
}

// fieldsElements are the controls that hidden.html lacks. Each marker is the value of
// a field, so each must stay out of page_text (spec, tool detail 7).
var fieldsElements = []struct {
	marker  string
	element string
}{
	{"LBA-KEEP-FIELDS", `<p>LBA-KEEP-FIELDS</p>`},
	{"LBA-DROP-SEARCH", `<input type="search" value="LBA-DROP-SEARCH">`},
	{"LBA-DROP-COMBO-ROLE", `<input role="combobox" value="LBA-DROP-COMBO-ROLE">`},
	{"LBA-DROP-COMBO-LIST", `<input list="fields-list" value="LBA-DROP-COMBO-LIST">`},
	{"LBA-DROP-SELECT", `<select><option>LBA-DROP-SELECT</option></select>`},
	{"LBA-DROP-CE-PLAIN", `<div contenteditable="true">LBA-DROP-CE-PLAIN</div>`},
	{"LBA-DROP-CE-ROLE", `<div contenteditable="true" role="textbox">LBA-DROP-CE-ROLE</div>`},
}

func TestFieldsPage(t *testing.T) {
	html := page(t, "/fields.html")
	if !strings.Contains(html, "<title>LBA fields</title>") {
		t.Error("wrong title")
	}
	for _, e := range fieldsElements {
		if n := strings.Count(html, e.element); n != 1 {
			t.Errorf("%s appears %d times", e.element, n)
		}
		if n := strings.Count(html, e.marker); n != 1 {
			t.Errorf("marker %s appears %d times", e.marker, n)
		}
	}
	if n := strings.Count(html, "LBA-KEEP-") + strings.Count(html, "LBA-DROP-"); n != len(fieldsElements) {
		t.Errorf("%d markers on the page, want %d", n, len(fieldsElements))
	}
	if !strings.Contains(html, `<datalist id="fields-list">`) {
		t.Error("the list field has no datalist")
	}
	for _, m := range attrRE.FindAllStringSubmatch(html, -1) {
		if name, value := m[1], m[2]; strings.Contains(value, "LBA-") && name != "value" {
			t.Errorf("attribute %s holds a marker: %q", name, value)
		}
	}
}

func TestMarkersNotSubstrings(t *testing.T) { // T-G5
	markers := []string{"LBA-TEXT-MARKER-7", "LBA-SLOW-MARKER", "LBA-LONG-START", "LBA-LONG-END", "LBA-LONG-P0001", "LBA-VIEWPORT-MARKER"}
	for _, e := range hiddenElements {
		markers = append(markers, e.marker)
	}
	for _, e := range fieldsElements {
		markers = append(markers, e.marker)
	}
	for _, a := range markers {
		for _, b := range markers {
			if a != b && strings.Contains(a, b) {
				t.Errorf("%s holds %s", a, b)
			}
		}
	}
}

func TestSlowPageMarker(t *testing.T) { // T-G6
	html := page(t, "/slow.html")
	if !strings.Contains(html, "<title>LBA slow</title>") {
		t.Error("wrong title")
	}
	if got := bodyText(t, html); got != "LBA-SLOW-MARKER" {
		t.Errorf("text %q", got)
	}
}

func TestPagesDeclareUTF8(t *testing.T) { // T-G7
	for _, name := range []string{"text", "state", "hidden", "slow", "long", "viewport", "fields"} {
		html := page(t, "/"+name+".html")
		// The HTML standard wants the declaration in the first 1,024 bytes.
		if i := strings.Index(html, `<meta charset="utf-8">`); i < 0 || i > 1024 {
			t.Errorf("%s: meta charset at %d", name, i)
		}
		if !utf8.ValidString(html) {
			t.Errorf("%s: not valid UTF-8", name)
		}
	}
}

// longRunes returns the visible text of long.html as code points.
func longRunes(t *testing.T) []rune {
	t.Helper()
	return []rune(bodyText(t, page(t, "/long.html")))
}

func TestLongPageOverCapAfterExtraction(t *testing.T) { // T-G8
	if n := len(longRunes(t)); n < 120_000 {
		t.Errorf("%d code points, want at least 120,000", n)
	}
	html := page(t, "/long.html")
	if !strings.Contains(html, "<title>LBA long</title>") {
		t.Error("wrong title")
	}
	// Entities and U+2028 would make the file count differ from the text count.
	for _, bad := range []string{"&", " ", " "} {
		if strings.Contains(html, bad) {
			t.Errorf("page holds %q", bad)
		}
	}
}

func TestLongPageHasEveryWidth(t *testing.T) { // T-G9
	counts := map[int]int{}
	for _, r := range longRunes(t) {
		counts[utf8.RuneLen(r)]++
	}
	for width := 1; width <= 4; width++ {
		if counts[width] < 1000 {
			t.Errorf("%d code points of %d bytes", counts[width], width)
		}
	}
}

func TestLongPageBoundaryHasWideRunes(t *testing.T) { // T-G10
	runes := longRunes(t)
	found := false
	for _, r := range runes[pageCap-20 : pageCap+21] {
		found = found || utf8.RuneLen(r) == 4
	}
	if !found {
		t.Errorf("no 4-byte rune near the cap: %q", string(runes[pageCap-20:pageCap+21]))
	}
}

func TestLongPageMarkers(t *testing.T) { // T-G11
	text := bodyText(t, page(t, "/long.html"))
	if !strings.HasPrefix(text, "LBA-LONG-START LBA-LONG-P0001 ") {
		t.Errorf("text starts %q", text[:40])
	}
	if !strings.HasSuffix(text, " LBA-LONG-END") {
		t.Errorf("text ends %q", text[len(text)-40:])
	}
	if n := strings.Count(text, "LBA-LONG-END"); n != 1 {
		t.Errorf("end marker appears %d times", n)
	}
	if at := utf8.RuneCountInString(text[:strings.LastIndex(text, "LBA-LONG-END")]); at <= pageCap {
		t.Errorf("end marker at code point %d, want past %d", at, pageCap)
	}

	numbers := regexp.MustCompile(`LBA-LONG-P(\d{4}) `).FindAllStringSubmatch(text, -1)
	if len(numbers) < 120 || len(numbers) > 140 {
		t.Errorf("%d numbered paragraphs, want about 130", len(numbers))
	}
	for i, m := range numbers {
		if n, err := strconv.Atoi(m[1]); err != nil || n != i+1 {
			t.Fatalf("paragraph %d is numbered %s", i+1, m[1])
		}
	}

	// Each numbered paragraph is one line that starts with its number.
	html := page(t, "/long.html")
	for i := range numbers {
		if p := fmt.Sprintf("\n<p>LBA-LONG-P%04d ", i+1); !strings.Contains(html, p) {
			t.Errorf("no line starts %q", p)
		}
	}
}

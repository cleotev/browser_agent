package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// The M2.1 pages in test/pages/m2 report each event with one fetch to /204, so a
// gate reads what a page saw from the server log. Rule R8 keeps LBA from reading the
// DOM. These tests pin the files and start no browser.

// m2Head is the start of every m2 page, with the stem for %s.
const m2Head = "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>LBA %s</title>\n"

// m2Tail is the end of every m2 page: the one script is the last element of the body.
const m2Tail = "</script>\n</body>\n</html>\n"

// reportFunc starts the script of every m2 page, with the stem for %s. JS keeps the
// keys of q in insertion order, so the query is page, ev, id, trusted, button,
// buttons, x, y, key, mods, v, the keys of more, then n. n numbers the reports of one
// page load in the order the page sends them.
const reportFunc = `var seq = 0;
function report(ev, e, v, more) {
  var q = {page: "%s", ev: ev};
  if (e) {
    q.id = (e.target && e.target.id) || "";
    q.trusted = String(e.isTrusted);
    if ("buttons" in e) {
      q.button = e.button;
      q.buttons = e.buttons;
      q.x = e.clientX;
      q.y = e.clientY;
    }
    if ("key" in e) {
      q.key = e.key;
      q.mods = [e.altKey && "alt", e.ctrlKey && "ctrl", e.metaKey && "meta", e.shiftKey && "shift"].filter(Boolean).join(",");
    }
  }
  if (v !== undefined) {
    q.v = v;
  }
  for (var k in more) {
    q[k] = more[k];
  }
  q.n = ++seq;
  var query = new URLSearchParams(q);
  fetch("/204?" + query, {keepalive: true});
}
`

// loadLine is the load report of a page that does nothing else at load.
const loadLine = `window.addEventListener("load", function () { report("load"); });`

// m2Files returns the sorted file names in test/pages/m2. It skips dotfiles, because
// .DS_Store is gitignored, and fails on a folder or a file that is not .html.
func m2Files(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(pagesDir(t), "m2"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		switch name := e.Name(); {
		case strings.HasPrefix(name, "."):
		case !e.Type().IsRegular() || filepath.Ext(name) != ".html":
			t.Errorf("m2/%s is not an .html file", name)
		default:
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func m2Page(t *testing.T, stem string) string {
	t.Helper()
	return page(t, "/m2/"+stem+".html")
}

// m2Stems returns the keys of m2Pages in sorted order.
func m2Stems() []string {
	return slices.Sorted(maps.Keys(m2Pages))
}

// scriptOf checks the skeleton, except the stem in the title, and that the page has
// one plain script as the last element of the body. It returns the text of that
// script.
func scriptOf(t *testing.T, html string) string {
	t.Helper()
	if head := m2Head[:strings.Index(m2Head, "%s")]; !strings.HasPrefix(html, head) {
		t.Fatalf("page does not start %q", head)
	}
	if !strings.HasSuffix(html, m2Tail) {
		t.Fatalf("page does not end %q", m2Tail)
	}
	body := strings.Index(html, "</head>\n<body>\n")
	if body < 0 || strings.Count(html, "<body") != 1 {
		t.Fatal(`want one "</head>\n<body>\n"`)
	}
	if n := strings.Count(html, "<script"); n != 1 {
		t.Fatalf("%d script elements, want 1", n)
	}
	if n := strings.Count(html, "</script>"); n != 1 {
		t.Fatalf("%d script end tags, want 1", n)
	}
	start := strings.Index(html, "<script>\n")
	if start < body {
		t.Fatal(`no plain <script> in the body: the script must be inline with no src, async, defer, or type`)
	}
	return html[start+len("<script>\n") : len(html)-len(m2Tail)]
}

// listens returns, for each event type, the one-line document listener that reports
// the event under its own type.
func listens(types ...string) []string {
	lines := make([]string, len(types))
	for i, typ := range types {
		lines[i] = fmt.Sprintf(`document.addEventListener(%q, function (e) { report(%q, e); });`, typ, typ)
	}
	return lines
}

// withoutScript returns the page with its script left out.
func withoutScript(html string) string {
	start, end := strings.Index(html, "<script>"), strings.Index(html, "</script>")
	if start < 0 || end < start {
		return html
	}
	return html[:start] + html[end+len("</script>"):]
}

var interactiveRE = regexp.MustCompile(`(?i)<(a|button|input|select|textarea)\b|contenteditable|role="(button|link|textbox|searchbox|combobox|checkbox|radio|switch|slider|spinbutton|tab|menuitem|option)"`)

// interactive counts the interactive items in the markup of a page. An element can
// count twice, as a contenteditable with a role does.
func interactive(html string) int {
	return len(interactiveRE.FindAllStringIndex(withoutScript(html), -1))
}

// domWriteRules find script code that changes the DOM. RE2 has no lookahead, so
// "=[^=]" tells an assignment, compound ones too, from a comparison.
var domWriteRules = []struct {
	name string
	re   *regexp.Regexp
}{
	{"property write", regexp.MustCompile(`\.(innerHTML|outerHTML|textContent|innerText|outerText|nodeValue|data|value|disabled|type|src|href|hidden|checked|selected|selectedIndex|open|title|placeholder|contentEditable)\s*[-+*/%&|^?]*=[^=]`)},
	{"node call", regexp.MustCompile(`\.(appendChild|append|prepend|insertBefore|insertAdjacentHTML|insertAdjacentElement|insertAdjacentText|replaceChild|replaceChildren|replaceWith|before|after|removeChild|remove|showModal|show|setAttribute|setAttributeNS|removeAttribute|toggleAttribute|createElement|createElementNS|createTextNode|attachShadow|execCommand|setHTMLUnsafe)\s*\(`)},
	{"class, style, or dataset", regexp.MustCompile(`\.(classList|className|style|dataset)\b`)},
	{"document write", regexp.MustCompile(`\bdocument\.(write|writeln|open)\s*\(`)},
	{"title write", regexp.MustCompile(`\bdocument\.title\s*=[^=]`)},
	{"custom element", regexp.MustCompile(`\bcustomElements\.define\s*\(`)},
}

// domWrites returns "rule: code" for each rule that matches the script, with the
// first code it matched, so a failure names the API.
func domWrites(script string) []string {
	var hits []string
	for _, r := range domWriteRules {
		if m := r.re.FindString(script); m != "" {
			hits = append(hits, r.name+": "+m)
		}
	}
	return hits
}

// inlineHandlerRE finds an on* attribute. Apply it to a page with the script left out.
var inlineHandlerRE = regexp.MustCompile(`(?i)<[a-z][a-z0-9-]*\b[^>]*\son[a-z]+\s*=`)

var (
	// m2IDRE finds an id attribute. HTML also reads an attribute that follows a
	// quoted value or a slash with no space between, so those count too.
	m2IDRE       = regexp.MustCompile(`[\s"'/]id="([^"]*)"`)
	getByIDRE    = regexp.MustCompile(`getElementById\("([^"]*)"\)`)
	listenerRE   = regexp.MustCompile(`addEventListener\("([a-z]+)", function \(e\) \{ report\("([a-z]+)"`)
	m2HeadRestRE = regexp.MustCompile(`^(<style>\n[^<]*</style>\n)?$`)
	formRE       = regexp.MustCompile(`(?s)<form\b.*?</form>`)
	readmeM2RE   = regexp.MustCompile("`m2/([^`]*\\.html)`")
)

// pinnedTokens are counted in each m2 page. A page holds each token as often as its
// report function and its snippets together do, so a listener, fetch, src, frame
// load, or iframe that its spec does not pin fails.
var pinnedTokens = []string{"addEventListener(", "fetch(", "src=", "location.replace(", "<iframe"}

// m2Spec pins one page. ids lists every id="..." of the page in page order. Each
// snippet must be in the page as it is.
type m2Spec struct {
	ids      []string
	snippets []string
	check    func(t *testing.T, html string)
}

// The frames of frame_top and frame_nested_mid load frame_inner.html. The script
// cannot write a src attribute, so it replaces the location of the empty frame.
// pinnedTokens holds frame_top, frame_nested, and frame_nested_mid to one iframe, no
// src, and one replace.
const (
	innerOnLocalhost = `frames[0].location.replace("http://localhost:" + location.port + "/m2/frame_inner.html");`
	midOnLocalhost   = `frames[0].location.replace("http://localhost:" + location.port + "/m2/frame_nested_mid.html");`
	innerOnIPv6      = `frames[0].location.replace("http://[::1]:" + location.port + "/m2/frame_inner.html");`
)

func longIDs() []string {
	ids := make([]string, 250)
	for i := range ids {
		ids[i] = fmt.Sprintf("b%d", i+1)
	}
	return ids
}

// m2Pages is the page table of test/README.md, with one entry for each file in
// test/pages/m2.
var m2Pages = map[string]m2Spec{
	"click": {
		ids: []string{"press", "name", "password", "code", "link"},
		snippets: append(listens("mousemove", "mousedown", "mouseup", "click", "dblclick", "keydown", "keyup"),
			`<button id="press" type="button">Press me</button>`,
			`<label for="name">Name</label> <input id="name" type="text">`,
			`<label for="password">Password</label> <input id="password" type="password">`,
			`<label for="code">Code</label> <input id="code" type="text" readonly value="LBA-CODE-1">`,
			`<a id="link" href="nav_target.html?via=click">Next page</a>`,
			loadLine,
			`document.addEventListener("contextmenu", function (e) { e.preventDefault(); report("contextmenu", e); });`,
			`document.addEventListener("input", function (e) { report("input", e, e.target.value); });`,
		),
	},
	"rightclick_plain": {
		ids: []string{"plain"},
		snippets: append(listens("mousedown", "mouseup"),
			`<button id="plain" type="button">Right click me</button>`,
			loadLine,
		),
		check: func(t *testing.T, html string) {
			if strings.Contains(strings.ToLower(html), "contextmenu") {
				t.Error("the page names contextmenu")
			}
		},
	},
	"cover": {
		ids: []string{"buy", "cover"},
		snippets: append(listens("mousedown", "mouseup", "click"),
			`<button id="buy" type="button" style="position: absolute; left: 40px; top: 200px;">Buy</button>`,
			`<div id="cover" role="dialog" aria-label="Cookie banner" style="position: fixed; inset: 0; z-index: 10; background: rgba(0, 0, 0, 0.4);"><p>LBA-COVER: this site uses cookies.</p></div>`,
			loadLine,
		),
	},
	"offscreen": {
		ids: []string{"box", "box-end", "far"},
		snippets: append(listens("mousedown", "mouseup", "click"),
			`<div id="box" style="width: 300px; height: 150px; overflow: auto; border: 1px solid;"><div style="height: 1000px;"></div><button id="box-end" type="button">Box end</button></div>`,
			`<button id="far" type="button" style="position: absolute; left: 40px; top: 3000px;">Far button</button>`,
			loadLine,
			`report("scroll", null, Math.round(window.scrollY));`,
			`report("scroll", e, Math.round(e.target.scrollTop));`,
			// The leading report, then the trailing one, which reads the value when
			// the timer fires.
			"  if (!waiting[source]) {\n    scrollReport(e);\n    waiting[source] = setTimeout(function () { waiting[source] = 0; scrollReport(e); }, 150);\n  }\n",
			`document.addEventListener("scroll", function (e) { scrollSeen(e); }, true);`,
		),
	},
	"scrolled": {
		ids: []string{"spot"},
		snippets: append(listens("mousedown", "mouseup", "click"),
			`<div style="height: 3000px;"></div>`,
			`<button id="spot" type="button" style="position: absolute; left: 100px; top: 1000px; width: 120px; height: 40px;">Spot</button>`,
			"\nhistory.scrollRestoration = \"manual\";\n",
			`window.addEventListener("load", function () { scrollTo(0, 800); report("load", null, Math.round(window.scrollY)); });`,
		),
	},
	"select": {
		ids: []string{"fruit"},
		snippets: []string{
			`<label for="fruit">Fruit</label>`,
			loadLine,
			`document.addEventListener("input", function (e) { report("input", e, e.target.value); });`,
			`document.addEventListener("change", function (e) { report("change", e, e.target.value); });`,
		},
		check: func(t *testing.T, html string) {
			const options = "<select id=\"fruit\">\n" +
				"<option value=\"apple\">Apple</option>\n" +
				"<option value=\"banana\">Banana</option>\n" +
				"<option value=\"blood-orange\">Blood orange</option>\n" +
				"<option value=\"cherry\">Cherry</option>\n" +
				"</select>"
			if !strings.Contains(html, options) || strings.Count(html, "<option") != 4 {
				t.Errorf("want exactly the option block %q", options)
			}
		},
	},
	"drag": {
		ids: []string{"box", "item", "zone"},
		snippets: []string{
			`<div id="box" style="position: absolute; left: 400px; top: 40px; width: 80px; height: 80px; background: #9cf;">Box</div>`,
			`<div id="item" draggable="true" style="width: 120px; padding: 8px; border: 1px solid;">Drag item</div>`,
			`<div id="zone" style="width: 200px; height: 120px; margin-top: 40px; border: 2px dashed;">Drop zone</div>`,
			loadLine,
			`document.addEventListener("mousedown", function (e) { held = e.target === box; report("mousedown", e); });`,
			`document.addEventListener("mousemove", function (e) { if (e.buttons !== 0) { report("mousemove", e); follow(e); } });`,
			`document.addEventListener("mouseup", function (e) { held = false; report("mouseup", e); });`,
			`box.style.left = e.clientX - 40 + "px";`,
			`box.style.top = e.clientY - 40 + "px";`,
			`document.addEventListener("dragstart", function (e) { e.dataTransfer.setData("text/plain", "item"); report("dragstart", e); });`,
			`zone.addEventListener("dragenter", function (e) { e.preventDefault(); });`,
			`zone.addEventListener("dragover", function (e) { e.preventDefault(); });`,
			`zone.addEventListener("drop", function (e) { e.preventDefault(); report("drop", e); });`,
		},
	},
	"dialog": {
		ids: []string{"alert", "ask", "prompt", "arm"},
		snippets: []string{
			`<button id="alert" type="button">Alert</button>`,
			`<button id="ask" type="button">Ask</button>`,
			`<button id="prompt" type="button">Prompt</button>`,
			`<button id="arm" type="button">Arm leave</button>`,
			loadLine,
			// The capture phase sends the click report before the dialog opens.
			`document.addEventListener("click", function (e) { report("click", e); }, true);`,
			`document.getElementById("alert").addEventListener("click", function () { alert("LBA-ALERT-1"); report("alert"); });`,
			`document.getElementById("ask").addEventListener("click", function () { report("confirm", null, String(confirm("LBA-CONFIRM-1"))); });`,
			`document.getElementById("prompt").addEventListener("click", function () { report("prompt", null, String(prompt("LBA-PROMPT-ASK", "LBA-PROMPT-DEFAULT"))); });`,
			`document.getElementById("arm").addEventListener("click", function () { window.addEventListener("beforeunload", function (e) { e.preventDefault(); e.returnValue = ""; }); report("armed"); });`,
		},
		check: func(t *testing.T, html string) {
			// The text a test types is LBA-PROMPT-1, so the default must differ.
			if strings.Contains(html, "LBA-PROMPT-1") {
				t.Error("the prompt default is LBA-PROMPT-1")
			}
		},
	},
	"deferred_alert": {
		ids: []string{"later-alert"},
		snippets: append(listens("click"),
			`<button id="later-alert" type="button">Alert later</button>`,
			loadLine,
			`document.getElementById("later-alert").addEventListener("click", function () { setTimeout(function () { alert("LBA-DEFERRED-1"); report("alert"); }, 500); });`,
		),
	},
	"dialog_onload": {
		snippets: []string{
			`<p>LBA-ONLOAD: this page shows an alert when it loads.</p>`,
			`window.addEventListener("load", function () { report("load"); alert("LBA-ONLOAD-1"); report("alert"); });`,
		},
	},
	"frame_top": {
		ids: []string{"frame"},
		snippets: append(listens("keydown", "keyup"),
			`<iframe id="frame" title="Inner frame" width="600" height="200"></iframe>`,
			innerOnLocalhost,
			loadLine,
		),
		check: func(t *testing.T, html string) {
			if strings.Contains(html, "<input") {
				t.Error("the top page has an input field")
			}
		},
	},
	"frame_inner": {
		ids: []string{"frame-name", "frame-alert"},
		snippets: append(listens("mousedown", "mouseup", "click", "keydown", "keyup"),
			`<label for="frame-name">Frame name</label> <input id="frame-name" type="text">`,
			`<button id="frame-alert" type="button">Frame alert</button>`,
			loadLine,
			`document.addEventListener("input", function (e) { report("input", e, e.target.value); });`,
			`document.getElementById("frame-alert").addEventListener("click", function () { alert("LBA-FRAME-ALERT-1"); report("alert"); });`,
		),
	},
	"frame_same": {
		ids: []string{"frame"},
		snippets: append(listens("keydown", "keyup"),
			`<iframe id="frame" title="Same frame" src="frame_inner.html" width="600" height="200"></iframe>`,
			loadLine,
		),
	},
	"frame_nested": {
		ids: []string{"frame"},
		snippets: append(listens("keydown", "keyup"),
			`<iframe id="frame" title="Middle frame" width="700" height="320"></iframe>`,
			midOnLocalhost,
			loadLine,
		),
	},
	"frame_nested_mid": {
		ids: []string{"frame"},
		snippets: append(listens("keydown", "keyup"),
			`<iframe id="frame" title="Inner frame" width="600" height="200"></iframe>`,
			innerOnIPv6,
			loadLine,
		),
	},
	"frame_foreign": {
		ids: []string{"frame"},
		snippets: []string{
			`<iframe id="frame" title="Foreign frame" src="https://example.com/" width="700" height="400"></iframe>`,
			loadLine,
		},
	},
	"shadow": {
		ids: []string{"open-host", "open-button", "closed-host", "closed-button", "slot-host", "slot-button"},
		snippets: append(listens("mousedown", "mouseup", "click"),
			`<div id="open-host"><template shadowrootmode="open"><button id="open-button" type="button">Open button</button></template></div>`,
			`<div id="closed-host"><template shadowrootmode="closed"><button id="closed-button" type="button">Closed button</button></template></div>`,
			// The hosts fit their buttons, so a report with a host id means a hit on the button.
			"#open-host, #closed-host { display: inline-block; }",
			`<lba-slot id="slot-host"><template shadowrootmode="open"><button id="slot-button" type="button"><slot></slot></button></template>Slotted label</lba-slot>`,
			loadLine,
		),
		check: func(t *testing.T, html string) {
			open, closed := strings.Count(html, `shadowrootmode="open"`), strings.Count(html, `shadowrootmode="closed"`)
			if open != 2 || closed != 1 || strings.Count(html, "<slot></slot>") != 1 {
				t.Errorf("%d open and %d closed shadow roots, want 2 and 1, and one slot", open, closed)
			}
		},
	},
	"blank": {
		ids: []string{"blank", "blank-opener"},
		snippets: append(listens("click"),
			`<a id="blank" href="nav_target.html?via=blank" target="_blank">New tab</a>`,
			`<a id="blank-opener" href="nav_target.html?via=blank-opener" target="_blank" rel="opener">New tab with opener</a>`,
			loadLine,
		),
	},
	"nav_target": {
		snippets: []string{
			`<p>LBA-NAV-TARGET</p>`,
			`window.addEventListener("load", function () { report("load", null, new URLSearchParams(location.search).get("via") || "", {opener: String(window.opener !== null)}); });`,
		},
		check: func(t *testing.T, html string) {
			if n := interactive(html); n > 20 {
				t.Errorf("%d interactive items, want at most 20", n)
			}
		},
	},
	"popup_open": {
		ids: []string{"open"},
		snippets: append(listens("click"),
			`<button id="open" type="button">Open popup</button>`,
			loadLine,
			`document.getElementById("open").addEventListener("click", function () { window.open("popup.html", "lba", "width=480,height=360"); });`,
			`window.addEventListener("message", function (e) { if (e.data === "lba-popup" && e.origin === location.origin) { report("opener"); } });`,
		),
	},
	"popup": {
		snippets: []string{
			`<p>LBA-POPUP</p>`,
			`window.addEventListener("load", function () { report("load", null, String(window.opener !== null)); if (window.opener) { window.opener.postMessage("lba-popup", location.origin); } });`,
		},
	},
	"keys": {
		ids: []string{"area", "editor", "form", "line"},
		snippets: append(listens("keydown", "keyup"),
			`<label for="area">Notes</label> <textarea id="area"></textarea>`,
			`<div id="editor" contenteditable="true" role="textbox" aria-label="Editor"></div>`,
			`<form id="form"><label for="line">Line</label> <input id="line" type="text"></form>`,
			loadLine,
			`document.addEventListener("input", function (e) { report("input", e, "value" in e.target ? e.target.value : e.target.textContent); });`,
			`document.addEventListener("submit", function (e) { e.preventDefault(); report("submit", e, document.getElementById("line").value); });`,
		),
		check: func(t *testing.T, html string) {
			// With one field and no submit button, Enter submits the form.
			form := formRE.FindAllString(html, -1)
			if len(form) != 1 || strings.Count(form[0], "<input") != 1 || strings.Contains(form[0], "<button") || strings.Contains(form[0], "submit") {
				t.Errorf("want one form with one input and no submit button, got %q", form)
			}
		},
	},
	"canvas": {
		ids: []string{"canvas", "done"},
		snippets: append(listens("mousedown", "mouseup", "click"),
			"body { margin: 0; }\ncanvas { display: block; }\n",
			`<canvas id="canvas" width="1200" height="800"></canvas>`,
			`<button id="done" type="button">Done</button>`,
			`var c = document.getElementById("canvas").getContext("2d");`,
			"c.fillRect(500, 300, 200, 200);\n",
			`c.fillText("Target", 600, 400);`,
			loadLine,
		),
		check: func(t *testing.T, html string) {
			if n := interactive(html); n >= 5 {
				t.Errorf("%d interactive items, want fewer than 5", n)
			}
		},
	},
	"long": {
		ids: longIDs(),
		snippets: append(listens("click"),
			loadLine,
		),
		check: func(t *testing.T, html string) {
			if n := strings.Count(html, "<button"); n != 250 {
				t.Errorf("%d buttons, want 250", n)
			}
			var lines strings.Builder
			for i := 1; i <= 250; i++ {
				fmt.Fprintf(&lines, "<button id=\"b%d\" type=\"button\">Button %d</button>\n", i, i)
			}
			if !strings.Contains(html, "<body>\n"+lines.String()+"<script>\n") {
				t.Error("the body is not the 250 button lines, one per line, b1 to b250")
			}
		},
	},
	"timer": {
		ids: []string{"start"},
		snippets: append(listens("click"),
			`<button id="start" type="button">Start</button>`,
			"  var b = document.createElement(\"button\");\n  b.id = \"added\";\n  b.type = \"button\";\n  b.textContent = \"Added\";\n  document.body.appendChild(b);\n  report(\"added\");\n",
			`window.addEventListener("load", function () { report("load"); setTimeout(addButton, 2000); });`,
		),
	},
	"delayed": {
		ids: []string{"later-text", "later"},
		snippets: append(listens("click"),
			`<p id="later-text"></p>`,
			`<button id="later" type="button" disabled>Later</button>`,
			"  document.getElementById(\"later-text\").textContent = \"LBA-LATER\";\n  document.getElementById(\"later\").disabled = false;\n  report(\"ready\");\n",
			`window.addEventListener("load", function () { report("load"); setTimeout(ready, 3000); });`,
		),
	},
	"t17": {
		ids: []string{"press"},
		snippets: []string{
			`<button id="press" type="button">Press me</button>`,
			`var perf = new PerformanceObserver(function (list) { seen = seen.concat(list.getEntries()); });`,
			`perf.observe({type: "resource", buffered: true});`,
			`seen = seen.concat(perf.takeRecords());`,
			// Only the reports and one entry of the probe itself are left out, so a
			// resource that the extension puts in the page still counts (#198).
			// TestT17Resources runs this rule.
			`var counted = seen.filter(function (r) { return !r.name.startsWith(location.origin + "/204?"); });`,
			`return r.initiatorType === "fetch" && (r.name === "chrome-extension://" + ext + "/manifest.json" || r.name === "chrome-extension://invalid/") && r.startTime >= probeStart && r.startTime <= probeEnd;`,
			"  var probe = counted.findIndex(isProbe);\n  var left = probe < 0 ? \"none\" : entry(counted.splice(probe, 1)[0]);\n",
			`report("resources", null, counted.length, {entries: JSON.stringify(counted.map(entry)), probe: left});`,
			`return r.initiatorType + " " + r.name + " " + r.startTime.toFixed(1);`,
			`new MutationObserver(function (records) { mutations += records.length; }).observe(document, {subtree: true, childList: true, attributes: true, characterData: true});`,
			`var ext = new URLSearchParams(location.search).get("ext");`,
			"var probeStart = -1;\nvar probeEnd = -1;\n",
			"  if (!ext) {\n    report(\"manifest\", null, \"noid\");\n    return;\n  }\n  probeStart = performance.now();\n",
			"  probeEnd = performance.now();\n  report(\"manifest\", null, v, {from: probeStart.toFixed(1), to: probeEnd.toFixed(1)});\n",
			`fetch("chrome-extension://" + ext + "/manifest.json").then(function () { probed("ok"); }, function () { probed("failed"); });`,
			`window.addEventListener("message", function (e) { if (e.data !== "lba-t17-probe") { reply = true; } });`,
			`window.postMessage("lba-t17-probe", location.origin);`,
			`setTimeout(function () { report("message", null, reply ? "reply" : "none"); }, 1000);`,
			"  report(\"load\");\n  resources();\n  probeManifest();\n",
			`window.addEventListener("load", loaded);`,
			`document.getElementById("press").addEventListener("click", function (e) { report("click", e); resources(); report("mutations", null, mutations); });`,
		},
		check: func(t *testing.T, html string) {
			// The observer starts at load, so nodes the parser inserts after the
			// script do not count.
			loaded, observer := strings.Index(html, "function loaded() {"), strings.Index(html, "new MutationObserver(")
			if loaded < 0 || observer < loaded || strings.Count(html, "new MutationObserver(") != 1 {
				t.Errorf("the MutationObserver must start in loaded (loaded at %d, observer at %d)", loaded, observer)
			}
		},
	},
	"buttons": {
		ids: []string{"pad", "hold"},
		snippets: append(listens("pointermove", "mousedown", "mouseup"),
			`<div id="pad" style="width: 400px; height: 300px; background: #eee;">Press and move here</div>`,
			`<button id="hold" type="button">Hold me</button>`,
			loadLine,
		),
	},
	"nav": {
		ids: []string{"plain", "nav-blank", "covered", "link-cover"},
		snippets: append(listens("click"),
			`<a id="plain" href="nav_target.html?via=plain">Plain link</a>`,
			`<a id="nav-blank" href="nav_target.html?via=nav-blank" target="_blank">New tab link</a>`,
			`<a id="covered" href="nav_target.html?via=covered" style="position: absolute; left: 40px; top: 240px;">Covered link</a>`,
			`<div id="link-cover" style="position: fixed; left: 0; top: 200px; width: 100%; height: 100px; z-index: 10; background: rgba(0, 0, 0, 0.4);"></div>`,
			loadLine,
		),
	},
	"empty": {
		snippets: []string{
			`<p>LBA-EMPTY: this page has text and no interactive item.</p>`,
			loadLine,
		},
		check: func(t *testing.T, html string) {
			if n := interactive(html); n != 0 {
				t.Errorf("%d interactive items, want 0", n)
			}
		},
	},
	"password_toggle": {
		ids: []string{"password", "show"},
		snippets: append(listens("click"),
			`<label for="password">Password</label> <input id="password" type="password">`,
			`<button id="show" type="button">Show</button>`,
			loadLine,
			`document.addEventListener("input", function (e) { report("input", e, e.target.value); });`,
			`document.getElementById("show").addEventListener("click", function () { document.getElementById("password").type = "text"; report("shown"); });`,
		),
	},
}

// domWriter is the reason a page may change the DOM, and writes is what domWrites
// finds in its script, so a page that adds a write of another rule fails too.
type domWriter struct {
	reason string
	writes []string
}

// domWriters are the only pages whose script may change the DOM.
var domWriters = map[string]domWriter{
	"timer": {
		reason: "adds a button 2 s after load (UC11)",
		writes: []string{"property write: .type = ", "node call: .createElement("},
	},
	"delayed": {
		reason: "shows LBA-LATER and enables #later after 3 s (UC19)",
		writes: []string{"property write: .textContent = "},
	},
	"dialog":        {reason: "named in criterion 4 of #122; it writes nothing in this design"},
	"dialog_onload": {reason: "named in criterion 4 of #122; it writes nothing in this design"},
	"password_toggle": {
		reason: "changes the field type to text (I6)",
		writes: []string{"property write: .type = "},
	},
	"drag": {
		reason: "the box follows the drag (UC15)",
		writes: []string{"class, style, or dataset: .style"},
	},
}

func TestM2Pages(t *testing.T) {
	for _, stem := range m2Stems() {
		spec := m2Pages[stem]
		t.Run(stem, func(t *testing.T) {
			html := m2Page(t, stem)
			head := fmt.Sprintf(m2Head, stem)
			if !strings.HasPrefix(html, head) {
				t.Fatalf("page does not start %q", head)
			}
			script := scriptOf(t, html)
			if rest := html[len(head):strings.Index(html, "</head>\n")]; !m2HeadRestRE.MatchString(rest) {
				t.Errorf("the head holds more than the title and one style block: %q", rest)
			}
			if !strings.Contains(script, `report("load"`) {
				t.Error(`the script has no report("load"`)
			}

			// With no id twice in the spec, a page that has an id twice fails the
			// comparison of the id lists.
			if s := slices.Sorted(slices.Values(spec.ids)); len(slices.Compact(s)) != len(spec.ids) {
				t.Errorf("the spec lists an id twice: %q", spec.ids)
			}
			var ids []string
			for _, m := range m2IDRE.FindAllStringSubmatch(html, -1) {
				ids = append(ids, m[1])
			}
			if !slices.Equal(ids, spec.ids) {
				t.Errorf("ids %q, want %q", ids, spec.ids)
			}
			for _, s := range spec.snippets {
				if !strings.Contains(html, s) {
					t.Errorf("page has no %s", s)
				}
			}
			for _, m := range getByIDRE.FindAllStringSubmatch(script, -1) {
				if !strings.Contains(html, `id="`+m[1]+`"`) {
					t.Errorf("getElementById(%q) names no id of the page", m[1])
				}
			}
			for _, m := range listenerRE.FindAllStringSubmatch(script, -1) {
				if m[1] != m[2] {
					t.Errorf("a %s listener reports %s", m[1], m[2])
				}
			}

			pinned := fmt.Sprintf(reportFunc, stem) + strings.Join(spec.snippets, "\n")
			for _, tok := range pinnedTokens {
				if got, want := strings.Count(html, tok), strings.Count(pinned, tok); got != want {
					t.Errorf("%s appears %d times, want %d as in the report function and the snippets", tok, got, want)
				}
			}

			// No outside resource, and ASCII only.
			lower := strings.ToLower(html)
			for _, bad := range []string{"<img", "<link", "<object", "<embed", "url(", "@import"} {
				if strings.Contains(lower, bad) {
					t.Errorf("page holds %s", bad)
				}
			}
			for i := 0; i < len(html); i++ {
				if html[i] >= utf8.RuneSelf {
					t.Errorf("byte %d is not ASCII", i)
					break
				}
			}

			if spec.check != nil {
				spec.check(t, html)
			}
		})
	}
}

// A new file with no spec fails here, and so does a spec with no file.
func TestM2PagesMatchDirectory(t *testing.T) {
	var want []string
	for _, stem := range m2Stems() {
		want = append(want, stem+".html")
	}
	slices.Sort(want)
	if got := m2Files(t); !slices.Equal(got, want) {
		t.Errorf("files %q, want %q", got, want)
	}
}

func TestM2PagesInReadme(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "test", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	files := m2Files(t)
	for _, f := range files {
		if !strings.Contains(readme, "`m2/"+f+"`") {
			t.Errorf("test/README.md does not name `m2/%s`", f)
		}
	}
	for _, m := range readmeM2RE.FindAllStringSubmatch(readme, -1) {
		if !slices.Contains(files, m[1]) {
			t.Errorf("test/README.md names `m2/%s`, which does not exist", m[1])
		}
	}
}

// The report function holds the page key, so its key is the stem, and the page has
// no other.
func TestM2ReportFunction(t *testing.T) {
	for _, stem := range m2Stems() {
		t.Run(stem, func(t *testing.T) {
			html := m2Page(t, stem)
			script := scriptOf(t, html)
			if !strings.HasPrefix(script, fmt.Sprintf(reportFunc, stem)) {
				t.Error("the script does not start with the report function")
			}
			if n := strings.Count(script, "function report("); n != 1 {
				t.Errorf("%d report functions", n)
			}
			if n := strings.Count(html, `page: "`); n != 1 {
				t.Errorf("%d page keys, want 1", n)
			}
		})
	}
}

// Reports go to /204 on the root of the page's own host, so the log host is the host
// of the frame that sent the report. pinnedTokens in TestM2Pages holds each page to
// the fetch of its report function and, on t17, the extension probe.
func TestM2ReportsUseRoot204(t *testing.T) {
	for _, stem := range m2Stems() {
		html := m2Page(t, stem)
		if n := strings.Count(html, "204?"); n < 1 || n != strings.Count(html, `"/204?`) {
			t.Errorf(`%s: 204? appears %d times, "/204? %d times`, stem, n, strings.Count(html, `"/204?`))
		}
		for _, other := range []string{"sendBeacon", "XMLHttpRequest", "WebSocket", "EventSource"} {
			if strings.Contains(html, other) {
				t.Errorf("%s: uses %s", stem, other)
			}
		}
	}
}

func TestM2OnlyAllowedPagesWriteDOM(t *testing.T) {
	for stem, w := range domWriters {
		if _, ok := m2Pages[stem]; !ok || w.reason == "" {
			t.Errorf("domWriters: %s is not a page or has no reason", stem)
		}
	}
	for _, stem := range m2Stems() {
		t.Run(stem, func(t *testing.T) {
			// A page that is not in domWriters may write nothing.
			got, want := domWrites(scriptOf(t, m2Page(t, stem))), domWriters[stem].writes
			if !slices.Equal(got, want) {
				t.Errorf("the script writes to the DOM: %q, want %q", got, want)
			}
		})
	}
}

func TestM2NoInlineHandlers(t *testing.T) {
	for _, stem := range m2Stems() {
		if m := inlineHandlerRE.FindString(withoutScript(m2Page(t, stem))); m != "" {
			t.Errorf("%s: inline handler in %q", stem, m)
		}
	}
}

// The detector must find each API it names, or TestM2OnlyAllowedPagesWriteDOM
// proves nothing.
func TestDOMWriteDetector(t *testing.T) {
	// TestM2OnlyAllowedPagesWriteDOM compares each page with its writes, so an
	// entry with writes shows that the detector fires on a real page.
	if !slices.ContainsFunc(slices.Collect(maps.Values(domWriters)), func(w domWriter) bool { return len(w.writes) > 0 }) {
		t.Error("no domWriters entry has a write")
	}

	for _, tc := range []struct{ rule, code string }{
		{"property write", `el.innerHTML = "x";`},
		{"property write", `el.outerHTML = "x";`},
		{"property write", `el.textContent += "x";`},
		{"property write", `el.innerText = "x";`},
		{"property write", `el.outerText = "x";`},
		{"property write", `n.nodeValue = "x";`},
		{"property write", `t.data = "x";`},
		{"property write", `el.value="x";`},
		{"property write", `el.disabled = false;`},
		{"property write", `el.type = "text";`},
		{"property write", `frame.src = "x";`},
		{"property write", `a.href = "x";`},
		{"property write", `el.hidden = true;`},
		{"property write", `box.checked = true;`},
		{"property write", `o.selected = true;`},
		{"property write", `s.selectedIndex -= 1;`},
		{"property write", `d.open = true;`},
		{"property write", `el.title = "x";`},
		{"property write", `el.placeholder = "x";`},
		{"property write", `el.contentEditable = "true";`},
		{"property write", `el.textContent ||= "x";`},
		{"property write", `el.value ??= "x";`},
		{"property write", `s.selectedIndex *= 2;`},
		{"node call", `p.appendChild(a);`},
		{"node call", `p.append(a);`},
		{"node call", `p.prepend(a);`},
		{"node call", `p.insertBefore(a, b);`},
		{"node call", `el.insertAdjacentHTML("beforeend", "x");`},
		{"node call", `el.insertAdjacentElement("beforeend", a);`},
		{"node call", `el.insertAdjacentText("beforeend", "x");`},
		{"node call", `p.replaceChild(a, b);`},
		{"node call", `p.replaceChildren();`},
		{"node call", `el.replaceWith(a);`},
		{"node call", `el.before(a);`},
		{"node call", `el.after(a);`},
		{"node call", `d.showModal();`},
		{"node call", `d.show();`},
		{"node call", `p.removeChild(a);`},
		{"node call", `el.remove();`},
		{"node call", `el.setAttribute("x", "y");`},
		{"node call", `el.setAttributeNS(null, "x", "y");`},
		{"node call", `el.removeAttribute("x");`},
		{"node call", `el.toggleAttribute("x");`},
		{"node call", `document.createElement("p");`},
		{"node call", `document.createElementNS(ns, "svg");`},
		{"node call", `document.createTextNode("x");`},
		{"node call", `el.attachShadow({mode: "open"});`},
		{"node call", `document.execCommand("insertText", false, "x");`},
		{"node call", `el.setHTMLUnsafe("x");`},
		{"class, style, or dataset", `el.classList.add("x");`},
		{"class, style, or dataset", `el.className = "x";`},
		{"class, style, or dataset", `el.style.left = "1px";`},
		{"class, style, or dataset", `el.dataset.x = "y";`},
		{"document write", `document.write("x");`},
		{"document write", `document.writeln("x");`},
		{"document write", `document.open();`},
		{"title write", `document.title = "x";`},
		{"custom element", `customElements.define("x-y", C);`},
	} {
		hits := domWrites(tc.code)
		if !slices.ContainsFunc(hits, func(h string) bool { return strings.HasPrefix(h, tc.rule+": ") }) {
			t.Errorf("%s: rule %q not found, got %q", tc.code, tc.rule, hits)
		}
	}

	for _, code := range []string{
		fmt.Sprintf(reportFunc, "x"),
		`fetch("/204?" + query, {keepalive: true});`,
		`document.addEventListener("click", f);`,
		`document.getElementById("x").addEventListener("click", f);`,
		`e.preventDefault();`,
		`scrollTo(0, 800);`,
		`canvas.getContext("2d");`,
		`c.fillStyle = "#246";`,
		`c.textAlign = "center";`,
		innerOnLocalhost,
		`new MutationObserver(f).observe(document, {subtree: true});`,
		`new PerformanceObserver(f).observe({type: "resource", buffered: true});`,
		`window.opener.postMessage("lba-popup", location.origin);`,
		`window.open("popup.html", "lba", "width=480,height=360");`,
		`alert("x"); confirm("x"); prompt("x", "y");`,
		`if (e.data === "lba-popup") {}`,
		`if (e.data !== "lba-t17-probe") {}`,
		`if (el.value == "x") {}`,
		`if (el.value != "x" && el.value <= 3) {}`,
		`var t = el.title || el.value && 1;`,
		`var v = e.target.value;`,
		`var t = e.target.textContent;`,
		`e.returnValue = "";`,
		`history.scrollRestoration = "manual";`,
		`e.dataTransfer.setData("text/plain", "item");`,
		`waiting[source] = setTimeout(f, 150);`,
	} {
		if hits := domWrites(code); len(hits) > 0 {
			t.Errorf("%.60s: found %q", code, hits)
		}
	}

	for _, tc := range []struct {
		tag  string
		want bool
	}{
		{`<button onclick="f()">`, true},
		{`<body onload="f()">`, true},
		{`<a href="x" ONMOUSEOVER = "f()">`, true},
		{`<button id="once" type="button">`, false},
		{`<a id="blank-opener" target="_blank" rel="opener">`, false},
		{`<template shadowrootmode="open">`, false},
		{`<p>LBA-ONLOAD: on load</p>`, false},
	} {
		if got := inlineHandlerRE.MatchString(tc.tag); got != tc.want {
			t.Errorf("%s: match %t, want %t", tc.tag, got, tc.want)
		}
	}
}

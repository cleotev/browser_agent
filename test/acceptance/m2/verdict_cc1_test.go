package m2

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The parser test of the CC1 verdict: one PASS sample, the three FAIL samples of the
// claim, and the FAIL sample of the chord in testdata/cc1, then one row for each other
// reason. Each row changes one part of the PASS sample, so each check can fail on its
// own.

// cc1Sample reads the four files of a sample folder.
func cc1Sample(t *testing.T, sample string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range cc1Files {
		data, err := os.ReadFile(filepath.Join("testdata", "cc1", sample, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	return files
}

// The blocks that the rows put in place of a step.
const (
	cc1Browser = `"browser":{"name":"Google Chrome","label":null,"os":"macOS","host":"[host]","profile":null,"chrome_version":"157.0.0.0"}`
	cc1Acted   = `{"events":[],` + cc1Browser + `,"tab_id":12,"page":{"untrusted":true,"url":"http://127.0.0.1:43210/m2/click.html","title":"LBA click"},` +
		`"result":{"ok":true,"page_changed":false,"generation":1}}`
)

// cc1Failure returns a failure block with a code.
func cc1Failure(code string) string {
	return `{"events":[],"code":"` + code + `","message":"...","fix":"...","source":"builtin",` + cc1Browser + `}`
}

func TestCC1VerdictSamples(t *testing.T) {
	for _, c := range []struct{ sample, want string }{
		{"pass", ""},
		{"untrusted", "the server log has events with trusted other than true: mousedown of press, mouseup of press, click of press"},
		{"no-event", "the server log has no mousedown, mouseup, click from page=click for the button id press"},
		{"password-key", "the server log has events of the password field (id password): keydown, input, keyup"},
		{"no-chord", "the server log has no page=click&ev=input&id=name&v=LBA-CHORD-1, so Meta+A did not select all of LBA-TYPED-1"},
	} {
		t.Run(c.sample, func(t *testing.T) {
			line, pass := CC1Verdict(filepath.Join("testdata", "cc1", c.sample))
			if c.want == "" {
				if line != CC1Pass || !pass {
					t.Errorf("line %q, pass %t, want %s", line, pass, CC1Pass)
				}
				return
			}
			if line != "CC1 FAIL "+c.want || pass {
				t.Errorf("line %q, pass %t, want CC1 FAIL %s", line, pass, c.want)
			}
		})
	}
}

func TestCC1Reasons(t *testing.T) {
	const (
		pressRef    = `"ref":"$read.page.items.0.ref"`
		nameRef     = `"ref":"$read_name.page.items.1.ref"`
		passwordRef = `"ref":"$read_password.page.items.2.ref"`
		chordRef    = `"ref":"$read_chord.page.items.1.ref"`
		replaceRef  = `"ref":"$read_replace.page.items.1.ref"`
		clickPath   = `/204?page=click&ev=click&id=press&trusted=true&button=0&buttons=0&x=46&y=21&n=9"`
		secretArgs  = `{"action":"type","ref":"e8","tab_id":12,"text":"***"}`
		secretEnd   = `"code":"use_type_secret","method":"","masked":true`
	)
	const pressOnPassword = `{"time":"2026-11-17T10:00:03Z","method":"GET","host":"127.0.0.1:43210",` +
		`"path":"/204?page=click&ev=mousedown&id=password&trusted=true&button=0&buttons=1&x=60&y=80&n=90","sec_fetch_user":null,` +
		`"sec_fetch_site":"same-origin","referer":"http://127.0.0.1:43210/m2/click.html"}` + "\n"
	for _, c := range []struct {
		name     string
		file     string // The file that the row changes: each old becomes new.
		old, new string
		drop     string // Else each line of file with this text goes.
		extra    string // Else this line goes at the end of file.
		step     int    // Else the probe line of this step becomes line.
		line     string
		want     string // In the one reason. Empty is a PASS.
	}{
		// The click on Press me: a ref from read_page, the minimal payload, and a success.
		{name: "click ref not from a read", file: CC1CallsFile, old: pressRef, new: `"ref":"e1"`,
			want: `the click on Press me takes the ref "e1", want $<save>.page.items.<n>.ref of a read_page`},
		{name: "click ref of the tab_open", file: CC1CallsFile, old: pressRef, new: `"ref":"$tab.page.items.0.ref"`,
			want: `the click on Press me takes the ref "$tab.page.items.0.ref"`},
		{name: "click ref of a find", file: CC1CallsFile, old: pressRef, new: `"ref":"$read.page.matches.0.ref"`,
			want: "want $<save>.page.items.<n>.ref of a read_page"},
		{name: "click ref escaped", file: CC1CallsFile, old: pressRef, new: `"ref":"$$read.page.items.0.ref"`,
			want: "want $<save>.page.items.<n>.ref of a read_page"},
		{name: "click ref with no index", file: CC1CallsFile, old: pressRef, new: `"ref":"$read.page.items.x.ref"`,
			want: "the click on Press me takes the ref"},
		{name: "click on item 1", file: CC1CallsFile, old: pressRef, new: `"ref":"$read.page.items.1.ref"`,
			want: `item 1 of the read_page before the click on Press me is "Name", want Press me`},
		{name: "click on item -1", file: CC1CallsFile, old: pressRef, new: `"ref":"$read.page.items.-1.ref"`,
			want: "has 5 items, so no item -1"},
		{name: "click on item 9", file: CC1CallsFile, old: pressRef, new: `"ref":"$read.page.items.9.ref"`,
			want: "the read_page before the click on Press me has 5 items, so no item 9"},
		{name: "read before the click failed", step: 2, line: callLine(2, "read_page", cc1Failure("timeout")),
			want: "the read_page before the click on Press me failed with timeout"},
		{name: "read before the click with no line", step: 2, want: "the read_page before the click on Press me: no line at step 2"},
		{name: "click with quiet_ms", file: CC1CallsFile, old: pressRef + `}`, new: pressRef + `,"quiet_ms":0}`,
			want: "want act with only tab_id, action click, and ref"},
		{name: "double_click", file: CC1CallsFile, old: `"action":"click"`, new: `"action":"double_click"`,
			want: "the click on Press me sends act"},
		{name: "click covered", step: 3, line: callLine(3, "act", cc1Failure("covered")), want: "the click on Press me ended with covered"},
		{name: "click with no ok", step: 3, line: callLine(3, "act", `{"events":[],"result":{}}`), want: "the click on Press me returned no ok: true"},
		{name: "click with no reply", step: 3, line: `{"step":3,"kind":"call","name":"act","id":4,"status":"no_reply","detail":"timed out"}`,
			want: "the click on Press me: status no_reply at step 3"},
		{name: "no click in the list", file: CC1CallsFile, old: `"save":"press"`, new: `"save":"click"`,
			want: "the click on Press me: no step press in the call list"},
		// The three events of the button, each trusted.
		{name: "no mousedown", file: CC1ServerFile, drop: "ev=mousedown&id=press",
			want: "the server log has no mousedown from page=click for the button id press"},
		{name: "click of another page", file: CC1ServerFile, old: "page=click&ev=click&id=press", new: "page=nav_target&ev=click&id=press",
			want: "the server log has no click from page=click"},
		{name: "click of another id", file: CC1ServerFile, old: "ev=click&id=press", new: "ev=click&id=name", want: "the server log has no click from"},
		{name: "click only in a page path", file: CC1ServerFile, old: `"path":"/204?page=click&ev=click`, new: `"path":"/m2/click.html?page=click&ev=click`,
			want: "the server log has no click from"},
		{name: "click in another key order", file: CC1ServerFile, old: clickPath,
			new: `/204?n=9&trusted=true&id=press&ev=click&page=click&button=0&buttons=0&x=46&y=21"`},
		{name: "untrusted mousemove", file: CC1ServerFile, old: "mousemove&id=press&trusted=true&button=0&buttons=0&x=37",
			new: "mousemove&id=press&trusted=false&button=0&buttons=0&x=37", want: "with trusted other than true: mousemove of press"},
		{name: "untrusted mousemove on the body", file: CC1ServerFile, old: "mousemove&id=&trusted=true&button=0&buttons=0&x=9&",
			new: "mousemove&id=&trusted=false&button=0&buttons=0&x=9&", want: "with trusted other than true: mousemove of "},
		{name: "click with no trusted", file: CC1ServerFile, old: "ev=click&id=press&trusted=true&", new: "ev=click&id=press&",
			want: "with trusted other than true: click of press"},
		{name: "untrusted key in Name", file: CC1ServerFile, old: `keydown&id=name&trusted=true&key=L&mods=shift&n=10"`,
			new: `keydown&id=name&trusted=false&key=L&mods=shift&n=10"`, want: "with trusted other than true: keydown of name"},
		// The type in Name.
		{name: "type in Name on item 2", file: CC1CallsFile, old: nameRef, new: `"ref":"$read_name.page.items.2.ref"`,
			want: `item 2 of the read_page before the type in Name is "Password", want Name`},
		{name: "type in Name failed", step: 5, line: callLine(5, "act", cc1Failure("stale_ref")), want: "the type in Name ended with stale_ref"},
		{name: "a missing keydown", file: CC1ServerFile, drop: `key=T&mods=shift&n=22"`,
			want: `the key events of the Name field (id name) with no meta have the keydown keys "LBA-YPED-1LBA-CHORD-1" and the keyup keys ` +
				`"LBA-TYPED-1LBA-CHORD-1", want LBA-TYPED-1 then LBA-CHORD-1 in each`},
		{name: "a missing keyup", file: CC1ServerFile, drop: `ev=keyup&id=name&trusted=true&key=1&mods=&n=42"`,
			want: `and the keyup keys "LBA-TYPED-LBA-CHORD-1"`},
		{name: "a keyup on another field", file: CC1ServerFile, old: `ev=keyup&id=name&trusted=true&key=1&mods=&n=42"`,
			new: `ev=keyup&id=code&trusted=true&key=1&mods=&n=42"`, want: `and the keyup keys "LBA-TYPED-LBA-CHORD-1"`},
		{name: "a keydown out of order", file: CC1ServerFile, old: `key=L&mods=shift&n=10"`, new: `key=L&mods=shift&n=99"`,
			want: `the keydown keys "BA-TYPED-1LBA-CHORD-1L"`},
		{name: "two keydowns swapped in n", file: CC1ServerFile, old: `key=B&mods=shift&n=13"`, new: `key=B&mods=shift&n=17"`,
			want: `the keydown keys "LAB-TYPED-1LBA-CHORD-1"`},
		// The type in Name sends the keys and no chord: the chord keydown with no meta
		// counts as a key of Name, and the chord did not reach the page.
		{name: "chord keydown with meta among other mods", file: CC1ServerFile, old: "keydown&id=name&trusted=true&key=a&mods=meta",
			new: "keydown&id=name&trusted=true&key=a&mods=ctrl,meta", want: "the server log has no keydown of a with mods meta in Name"},
		{name: "chord keyup dropped", file: CC1ServerFile, drop: "keyup&id=name&trusted=true&key=a&mods=meta"},
		{name: "no input of the whole text", file: CC1ServerFile, old: "v=LBA-TYPED-1&", new: "v=LBA-TYPED-&",
			want: "the server log has no page=click&ev=input&id=name&v=LBA-TYPED-1"},
		{name: "the whole text in another field", file: CC1ServerFile, old: "id=name&trusted=true&v=LBA-TYPED-1&",
			new: "id=code&trusted=true&v=LBA-TYPED-1&", want: "the server log has no page=click&ev=input&id=name&v=LBA-TYPED-1"},
		// The type in Password.
		{name: "a press on the password field", file: CC1ServerFile, extra: pressOnPassword,
			want: "the server log has events of the password field (id password): mousedown"},
		{name: "type in Password with a result", step: 7, line: callLine(7, "act", cc1Acted),
			want: "the type in Password returned a result, want use_type_secret"},
		{name: "type in Password with bad_args", step: 7, line: callLine(7, "act", cc1Failure("bad_args")),
			want: "the type in Password returned bad_args, want use_type_secret"},
		{name: "type in Password with no line", step: 7, want: "the type in Password: no line at step 7"},
		{name: "type in Password with no reply", step: 7, line: `{"step":7,"kind":"call","name":"act","id":8,"status":"no_reply","detail":"timed out"}`,
			want: "the type in Password: status no_reply at step 7"},
		{name: "type in Password on item 3", file: CC1CallsFile, old: passwordRef, new: `"ref":"$read_password.page.items.3.ref"`,
			want: `item 3 of the read_page before the type in Password is "Code", want Password`},
		{name: "a mousemove on the password field", file: CC1ServerFile, old: "mousemove&id=press&trusted=true&button=0&buttons=0&x=37",
			new: "mousemove&id=password&trusted=true&button=0&buttons=0&x=37", want: "events of the password field (id password): mousemove"},
		{name: "an input in the password field", file: CC1ServerFile, old: "ev=input&id=name&trusted=true&v=L&",
			new: "ev=input&id=password&trusted=true&v=L&", want: "events of the password field (id password): input"},
		{name: "no type in Password in the list", file: CC1CallsFile, old: `"save":"password"`, new: `"save":"secret"`,
			want: "the type in Password: no step password in the call list"},
		// The audit lines of the type in Password.
		{name: "start text in clear", file: CC1AuditFile, old: secretArgs, new: strings.Replace(secretArgs, `"***"`, `"x"`, 1),
			want: `the audit start line of the type in Password has the text "x", want ***`},
		{name: "args masked whole", file: CC1AuditFile, old: secretArgs, new: `"***"`, want: "no audit line of the type in Password (e8)"},
		{name: "end with masked false", file: CC1AuditFile, old: secretEnd, new: strings.Replace(secretEnd, "true", "false", 1),
			want: "the audit end line of the type in Password has masked false, want true"},
		{name: "no audit end line", file: CC1AuditFile, drop: secretEnd, want: "no audit end line of the type in Password"},
		{name: "audit of another client", file: CC1AuditFile, old: `"client":"cc1-input"`, new: `"client":"cc1-ready"`,
			want: "no audit line of the type in Password (e8)"},
		{name: "no audit lines", file: CC1AuditFile, drop: `"event"`, want: "no audit line of the type in Password (e8)"},
		{name: "audit of another ref", file: CC1AuditFile, old: `"ref":"e8"`, new: `"ref":"e3"`, want: "no audit line of the type in Password (e8)"},
		// The chord and the type after it.
		{name: "chord with Control", file: CC1CallsFile, old: `"modifiers":["Meta"]`, new: `"modifiers":["Control"]`,
			want: `the chord sends act`},
		{name: "chord with Meta and Shift", file: CC1CallsFile, old: `"modifiers":["Meta"]`, new: `"modifiers":["Meta","Shift"]`,
			want: `want act key a with the modifiers ["Meta"]`},
		{name: "chord with another key", file: CC1CallsFile, old: `"key":"a"`, new: `"key":"b"`, want: "the chord sends act"},
		{name: "chord modifiers with spaces", file: CC1CallsFile, old: `"modifiers":["Meta"]`, new: `"modifiers":[ "Meta" ]`},
		{name: "chord modifiers not a list", file: CC1CallsFile, old: `"modifiers":["Meta"]`, new: `"modifiers":"Meta"`,
			want: `want act key a with the modifiers ["Meta"]`},
		{name: "chord on item 2", file: CC1CallsFile, old: chordRef, new: `"ref":"$read_chord.page.items.2.ref"`,
			want: `item 2 of the read_page before the chord in Name is "Password", want Name`},
		{name: "chord failed", step: 9, line: callLine(9, "act", cc1Failure("bad_args")), want: "the chord in Name ended with bad_args"},
		{name: "no chord in the list", file: CC1CallsFile, old: `"save":"chord"`, new: `"save":"meta"`,
			want: "the chord in Name: no step chord in the call list"},
		{name: "type after the chord on item 0", file: CC1CallsFile, old: replaceRef, new: `"ref":"$read_replace.page.items.0.ref"`,
			want: `item 0 of the read_page before the type after the chord is "Press me", want Name`},
		{name: "type after the chord failed", step: 11, line: callLine(11, "act", cc1Failure("stale_ref")),
			want: "the type after the chord ended with stale_ref"},
		{name: "no chord keydown", file: CC1ServerFile, drop: "keydown&id=name&trusted=true&key=a&mods=meta",
			want: "the server log has no keydown of a with mods meta in Name, so the chord did not reach the page"},
		{name: "text after LBA-TYPED-1", file: CC1ServerFile, old: "v=LBA-CHORD-1&", new: "v=LBA-TYPED-1LBA-CHORD-1&",
			want: "the server log has no page=click&ev=input&id=name&v=LBA-CHORD-1, so Meta+A did not select all of LBA-TYPED-1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := cc1Sample(t, "pass")
			switch {
			case c.drop != "":
				var kept []byte
				for line := range bytes.Lines(files[c.file]) {
					if !bytes.Contains(line, []byte(c.drop)) {
						kept = append(kept, line...)
					}
				}
				if len(kept) == len(files[c.file]) {
					t.Fatalf("%s has no line with %q", c.file, c.drop)
				}
				files[c.file] = kept
			case c.extra != "":
				files[c.file] = append(files[c.file], c.extra...)
			case c.file != "":
				if !bytes.Contains(files[c.file], []byte(c.old)) {
					t.Fatalf("%s has no %q", c.file, c.old)
				}
				files[c.file] = bytes.ReplaceAll(files[c.file], []byte(c.old), []byte(c.new))
			default:
				files[CC1ProbeFile] = swapStep(t, files[CC1ProbeFile], c.step, c.line)
			}
			wantOneReason(t, cc1Reasons(files), c.want)
		})
	}
}

// The server log has the order in which the requests arrived, and the verdict reads
// the order of the page from n, so a log in the reverse order passes too.
func TestCC1ReportOrder(t *testing.T) {
	files := cc1Sample(t, "pass")
	lines := slices.Collect(bytes.Lines(files[CC1ServerFile]))
	slices.Reverse(lines)
	files[CC1ServerFile] = bytes.Join(lines, nil)
	wantOneReason(t, cc1Reasons(files), "")
}

// A list that does not parse is one reason, and the other reads do not run.
func TestCC1ReasonsBadList(t *testing.T) {
	files := cc1Sample(t, "pass")
	files[CC1CallsFile] = []byte("[{")
	if reasons := cc1Reasons(files); len(reasons) != 1 || !strings.HasPrefix(reasons[0], "the call list cannot be read: ") {
		t.Errorf("reasons %q", reasons)
	}
}

// A missing file names its base name only, and the reads of the content do not run.
func TestCC1VerdictMissingFile(t *testing.T) {
	dir := t.TempDir()
	for name, data := range cc1Sample(t, "untrusted") {
		if name == CC1AuditFile {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if line, pass := CC1Verdict(dir); line != "CC1 FAIL no file audit.jsonl" || pass {
		t.Errorf("line %q, pass %t", line, pass)
	}
}

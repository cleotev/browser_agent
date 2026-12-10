//go:build lbatest

package acceptance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// These tests run the proof of each window route of m1_lifecycle.sh on a stub uidrive
// that keeps a small model of the tab strip. The stub can press with no effect, as a press
// of Close did on G3 of 7fa3a6c (issue 67). They prove what the script accepts. A live run
// is what proves the routes.

const lcStubPid = "1000001"

// lcStubUI is the stub uidrive. Its files in $STUB: tabs has one title on each line, menu
// holds the tab of an open menu, groupmenu marks an open bubble of the group header, front
// holds the tab in front, page marks the extensions page, dragged marks a drag that ended,
// and windows.before and windows.after are the window lists. mode has the words that change
// what a press does, and four more: dark makes each no match a walk of 2 nodes, as after the
// lock of G3 on 2026-11-07, locked makes check read a locked screen, and activate_limit and
// activate_err make activate exit 3 at the limit of its wait or 1 for an AX error (#113).
// Any other list answers no match, and any other call exits 0. The group header has a copy
// inside it, as on Chrome 158 (test/gate/README.md): a header select with no --outer lists
// both, and its press exits 5.
const lcStubUI = `#!/bin/bash
printf '%s\n' "$*" >> "$STUB/calls"
has() { grep -qw "$1" "$STUB/mode" 2> /dev/null; }
# miss is a no match, with the text of the real tool. A dark tree has the application and
# its menu bar.
miss() {
  if has dark; then echo 'uidrive: no match in 2 nodes' >&2; else echo 'uidrive: no match in 140 nodes' >&2; fi
  exit 4
}
if [ "$1" = check ]; then
  if has locked; then echo screen_locked=true; else echo screen_locked=false; fi
  exit 0
fi
verb=$1
shift 2
args="$*"
drop() { grep -vx "$1" "$STUB/tabs" > "$STUB/tabs.new"; mv "$STUB/tabs.new" "$STUB/tabs"; }
case "$verb $args" in
  activate*)
    has activate_limit && exit 3
    has activate_err && exit 1
    exit 0
    ;;
  shot*) exit 0 ;;
  key* | type*) has typed && touch "$STUB/page"; exit 0 ;;
  windows*)
    if [ -e "$STUB/dragged" ]; then cat "$STUB/windows.after"; else cat "$STUB/windows.before"; fi
    exit 0
    ;;
  drag*) touch "$STUB/dragged"; echo "held 1,2"; echo released; exit 0 ;;
  "list --role AXRadioButton --name "*)
    t=${args#*--name }
    grep -qx "$t" "$STUB/tabs" 2> /dev/null || miss
    echo "[0] role=AXRadioButton depth=5 AXTitle=\"$t\" frame=10,20,30,40"
    exit 0
    ;;
  "list --role AXMenuItem --name Close") [ -e "$STUB/menu" ] || miss; echo '[0] role=AXMenuItem depth=3 AXTitle="Close"'; exit 0 ;;
  "list --role AXWindow --name "*)
    t=${args#*--name }
    has shown && exit 0
    [ "$(cat "$STUB/front" 2> /dev/null)" = "$t" ] || miss
    echo "[0] role=AXWindow depth=1 AXTitle=\"$t - Google Chrome\""
    exit 0
    ;;
  "press --role AXRadioButton --name "*"--action AXShowMenu")
    t=${args#*--name }
    t=${t% --action AXShowMenu}
    echo "$t" > "$STUB/menu"
    has show_err && exit 1
    exit 0
    ;;
  "press --role AXRadioButton --name "*)
    has noselect || echo "${args#*--name }" > "$STUB/front"
    exit 0
    ;;
  "press --role AXMenuItem --name Close")
    has sheet && touch "$STUB/sheet"
    has stale || has sheet || drop "$(cat "$STUB/menu")"
    has stale || rm -f "$STUB/menu"
    has press_err && exit 1
    exit 0
    ;;
  "list --role AXButton --name Delete Group") [ -e "$STUB/sheet" ] || miss; exit 0 ;;
  "press --role AXMenu --action AXCancel") rm -f "$STUB/menu"; exit 0 ;;
  "press --menu --role AXMenuItem --name Close Tab") has no_bar_item || drop "$(cat "$STUB/front")"; exit 0 ;;
  "list --role AXTabGroup --contains lba-uc15"*)
    has no_header && miss
    has header_stays && exit 0
    [ -s "$STUB/tabs" ] || miss
    echo '[0] role=AXTabGroup depth=5 AXDescription=" group agent · lba-uc15 - 2 Tabs" frame=10,20,30,40'
    [ "$args" = "--role AXTabGroup --contains lba-uc15 --outer" ] ||
      echo '[1] role=AXTabGroup depth=6 AXDescription=" group agent · lba-uc15 - 2 Tabs" frame=14,25,22,30'
    exit 0
    ;;
  "press --role AXTabGroup --contains lba-uc15 --action AXShowMenu")
    has no_header && miss
    echo 'uidrive: 2 matches, use --index' >&2
    exit 5
    ;;
  "press --role AXTabGroup --contains lba-uc15 --outer --action AXShowMenu")
    has no_header && miss
    touch "$STUB/groupmenu"
    has show_err && exit 1
    exit 0
    ;;
  "list --role AXButton --name Close group")
    [ -e "$STUB/groupmenu" ] || miss
    echo '[0] role=AXButton depth=7 AXTitle="Close group ⌃⌘W"'
    exit 0
    ;;
  "press --role AXButton --name Close group")
    has group_stale || : > "$STUB/tabs"
    exit 0
    ;;
  "list --contains right view") has split && exit 0; miss ;;
  "press --menu --role AXMenuItem --name Extensions")
    echo '2 matches' >&2
    exit 5
    ;;
  "list --menu --role AXMenuItem --name Extensions")
    echo '[0] role=AXMenuItem depth=5 AXTitle="Extensions" frame=0,1080,0,0'
    echo '[1] role=AXMenuItem depth=3 AXTitle="Extensions" frame=0,1080,0,0'
    exit 0
    ;;
  "press --menu --role AXMenuItem --name Extensions --index 1") has menu_shallow && touch "$STUB/page"; exit 0 ;;
  "press --menu --role AXMenuItem --name Extensions --index 0") has menu_deep && touch "$STUB/page"; exit 0 ;;
  "list --role AXButton --name Reload")
    echo '[0] role=AXButton depth=8 AXTitle="Reload"'
    [ -e "$STUB/page" ] && echo '[1] role=AXButton depth=13 AXTitle="Reload"'
    exit 0
    ;;
  list*) miss ;;
esac
exit 0
`

// lcStub is one script run on the stub tools.
type lcStub struct {
	mode string
	tabs []string
	// files are more files in $STUB, by name.
	files map[string]string
}

// run replaces the main call of the script with body, and returns stdout and the exit.
func (s lcStub) run(t *testing.T, body string) (string, int) {
	t.Helper()
	root := t.TempDir()
	stubs := filepath.Join(root, "bin")
	cc2Write(t, filepath.Join(stubs, "scratch"), "#!/bin/bash\necho "+lcStubPid+"\n", 0o700)
	cc2Write(t, filepath.Join(stubs, "uidrive"), lcStubUI, 0o700)
	cc2Write(t, filepath.Join(stubs, "probe"), `#!/bin/bash
cat "$STUB/probe.out"
printf '{"path":"/slow.html"}\n' >> "$STUB/out/server.log"
`, 0o700)
	lcWrite(t, filepath.Join(root, "home", "gate", "real-before"), "1\n")
	lcWrite(t, filepath.Join(root, "mode"), s.mode+"\n")
	lines := ""
	for _, tab := range s.tabs {
		lines += tab + "\n"
	}
	lcWrite(t, filepath.Join(root, "tabs"), lines)
	lcWrite(t, filepath.Join(root, "out", "server.log"), "")
	lcWrite(t, filepath.Join(root, "probe.out"), "")
	for name, text := range s.files {
		lcWrite(t, filepath.Join(root, name), text)
	}
	if err := os.MkdirAll(filepath.Join(root, "gates"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, path := lcScriptPath(t)
	script := strings.Replace(cc2Read(t, path), `main "$@"`,
		`SCRATCH_PID=`+lcStubPid+`; OUT=$STUB/out; LOG=$OUT/log; GATES=$STUB/gates; LBA=$STUB/bin/uidrive; PROBE=$STUB/bin/probe
TAB_ROLE=AXRadioButton
`+body, 1)
	if script == cc2Read(t, path) {
		t.Fatal("the script has no main call")
	}
	file := filepath.Join(root, "test", "acceptance", "m1_lifecycle.sh")
	cc2Write(t, file, script, 0o700)
	stdout, _, code := lcRunScriptAt(t, file, []string{
		"PATH=/usr/bin:/bin", "STUB=" + root, "GATE_BIN=" + stubs, "LBA_TEST_CHROME_HOME=" + filepath.Join(root, "home"),
	})
	return stdout, code
}

// lcScriptEffects is the row of TestLifecycle/script for the tests in this file.
func lcScriptEffects(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"only", lcScriptOnly},
		{"close_tab", lcEffectCloseTab},
		{"close_group", lcEffectCloseGroup},
		{"uc15_group", lcEffectUC15Group},
		{"extensions", lcEffectExtensions},
		{"menu_proofs", lcEffectMenuProofs},
		{"constants", lcEffectConstants},
		{"tap_readers", lcEffectTapReaders},
		{"tap_install", lcEffectTapInstall},
		{"pulled", lcEffectPulled},
		{"cancel_close", lcEffectCancelClose},
		{"cancel_order", lcEffectCancelOrder},
		{"dark_tree", lcEffectDarkTree},
		{"find_tab_miss", lcEffectFindTabMiss},
		{"lock", lcEffectLock},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.run(t)
		})
	}
}

// lcWantAll wants each text in stdout.
func lcWantAll(t *testing.T, stdout string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %q in:\n%s", want, stdout)
		}
	}
}

// lcScriptOnly needs no tool, so a bad list starts nothing.
func lcScriptOnly(t *testing.T) {
	env := []string{"PATH=/nonexistent", "GATE_BIN=" + t.TempDir(), "HOME=" + t.TempDir(), "TMPDIR=" + t.TempDir()}
	for _, c := range []struct {
		list string
		want []string
	}{
		{"UC17", []string{"UC17"}},
		{"UC15-GROUP", []string{"UC15-TAB", "UC15-GROUP"}},
		{"UC15-TAB", []string{"UC15-TAB", "UC15-GROUP"}},
		{"UC13", []string{"T3", "UC13"}},
		{"T3", []string{"T3", "UC13"}},
		{"PULLED-TAB,CANCEL-ORDER", []string{"CANCEL-ORDER", "PULLED-TAB"}},
	} {
		stdout, stderr, code := lcRunScript(t, env, "--only", c.list, "--dry-run")
		if code != 0 || stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", c.list, code, stderr)
		}
		var steps []string
		for line := range strings.Lines(stdout) {
			if rest, ok := strings.CutPrefix(line, "STEP "); ok {
				id, _, _ := strings.Cut(rest, ":")
				steps = append(steps, id)
			}
		}
		if !slices.Equal(steps, c.want) {
			t.Errorf("%s: steps %q, want %q", c.list, steps, c.want)
		}
	}
	for _, args := range [][]string{
		{"--only"},
		{"--only", "NOPE", "--dry-run"},
		{"--only", "UC17,NOPE", "--dry-run"},
		{"--only", ",", "--dry-run"},
		{"--only", "UC17", "--parse"},
	} {
		if _, _, code := lcRunScript(t, env, args...); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
	}
}

// lcEffectCloseTab holds the rule of the issue: a press that exits 0 with no effect does
// not pass, and an error of a press that had its effect does not fail.
func lcEffectCloseTab(t *testing.T) {
	const barItem = "press " + lcStubPid + " --menu --role AXMenuItem --name Close Tab"
	for _, c := range []struct {
		name, mode string
		code       string
		bar        bool
	}{
		{"the menu closes it", "", "0", false},
		{"AXShowMenu gives an error and the menu opens", "show_err", "0", false},
		{"the press gives an error after its effect", "press_err", "0", false},
		{"a stale menu, and the menu bar closes it", "stale", "0", true},
		// The menu bar route activates first. At its limit the presses still go (#113).
		{"a stale menu, and activate ends at its limit", "stale activate_limit", "0", true},
		{"a stale menu, and activate fails", "stale activate_err", "1", false},
		{"a stale menu, and no route has an effect", "stale no_bar_item", "1", true},
		{"a stale menu, and the tab does not come to the front", "stale noselect", "1", false},
		{"the sheet of the last tab of a group", "sheet", "1", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{mode: c.mode, tabs: []string{"LBA text", "LBA hidden"}}
			stdout, _ := s.run(t, `close_tab "LBA hidden"; printf 'rc=%s\n' "$?"; printf 'calls:\n'; cat "$STUB/calls"; printf 'tabs:\n'; cat "$STUB/tabs"`)
			if !strings.Contains(stdout, "rc="+c.code+"\n") {
				t.Errorf("want rc=%s:\n%s", c.code, stdout)
			}
			if got := strings.Contains(stdout, barItem); got != c.bar {
				t.Errorf("menu bar press %v, want %v:\n%s", got, c.bar, stdout)
			}
			_, tabs, _ := strings.Cut(stdout, "tabs:\n")
			if !strings.Contains(tabs, "LBA text") {
				t.Errorf("the other tab went:\n%s", tabs)
			}
			if gone := !strings.Contains(tabs, "LBA hidden"); gone != (c.code == "0") {
				t.Errorf("rc=%s with the tab list:\n%s", c.code, tabs)
			}
		})
	}
}

func lcEffectCloseGroup(t *testing.T) {
	for _, c := range []struct {
		name, mode, want string
	}{
		{"the header closes it", "", "rc=0"},
		{"AXShowMenu gives an error and the bubble opens", "show_err", "rc=0"},
		{"no header row", "no_header", "rc=1"},
		{"the item has no effect", "group_stale", "rc=1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{mode: c.mode, tabs: []string{"LBA text", "LBA hidden"}}
			stdout, _ := s.run(t, `close_group; printf 'rc=%s\n' "$?"; cat "$STUB/calls"`)
			// The press of the header adds --outer, as cc5_header of m2/cc5.sh does.
			lcWantAll(t, stdout, []string{c.want + "\n", "press " + lcStubPid + " --role AXTabGroup --contains lba-uc15 --outer --action AXShowMenu\n"})
		})
	}
}

// lcEffectUC15Group runs the step on a canned probe, so the proof by the tab and group
// state has a row with each part wrong.
func lcEffectUC15Group(t *testing.T) {
	status := func(group int) string {
		return fmt.Sprintf(`{"events":[],"result":{"group":[{"id":%d,"tab_ids":[103]}]}}`, group)
	}
	for _, c := range []struct {
		name, mode string
		list, last string
		want       []string
	}{
		{"the group goes", "", lcListBlock(), status(8),
			[]string{"PASS UC15-GROUP: route=header tabs=0 group_before=7 group_after=8"}},
		{"the next tab joins the old id", "", lcListBlock(), status(7),
			[]string{"FAIL UC15-GROUP: ", "group ids 7 and 7, want two"}},
		{"a tab is still listed", "", lcListBlock(102), status(8),
			[]string{"FAIL UC15-GROUP: ", "step 10 lists: 102"}},
		{"the header stays", "header_stays", lcListBlock(), status(8),
			[]string{"FAIL UC15-GROUP: ", "the group header is still there"}},
		{"the item has no effect", "group_stale", lcListBlock(102), status(7),
			[]string{"FAIL UC15-GROUP: the header route did not close the group"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			probe := lcProbeOut([]int{9}, map[int]string{10: c.list, 11: lcTabBlock(103), 12: c.last, 13: lcTabBlock(103)})
			s := lcStub{mode: c.mode, tabs: []string{"LBA text", "LBA hidden"}, files: map[string]string{"out/uc15.out": probe}}
			stdout, _ := s.run(t, `UC15_READY=1; UC15_GROUP=7; step_UC15_GROUP`)
			lcWantAll(t, stdout, c.want)
		})
	}
}

func lcEffectExtensions(t *testing.T) {
	for _, c := range []struct {
		name, mode, want string
		typed            bool
	}{
		{"the upper row opens the page", "menu_shallow", "rc=0", false},
		{"the lower row opens the page", "menu_deep", "rc=0", false},
		{"no row has an effect, and the address works", "typed", "rc=0", true},
		{"no route has an effect", "", "rc=1", true},
		{"activate ends at its limit", "menu_shallow activate_limit", "rc=0", false},
		{"activate fails", "menu_shallow activate_err", "rc=1", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			stdout, _ := lcStub{mode: c.mode}.run(t, `open_extensions; printf 'rc=%s\n' "$?"; cat "$STUB/calls"`)
			if !strings.Contains(stdout, c.want+"\n") {
				t.Errorf("want %q:\n%s", c.want, stdout)
			}
			if got := strings.Contains(stdout, "key "+lcStubPid+" cmd+l"); got != c.typed {
				t.Errorf("typed %v, want %v:\n%s", got, c.typed, stdout)
			}
		})
	}
}

// lcEffectMenuProofs fails closed: each press in the script is on the list of presses that
// need no proof of their own, or its function has the proof after the press.
func lcEffectMenuProofs(t *testing.T) {
	proofs := map[string]string{
		"quit_chrome":     "wait_until 15 0.2 pid_gone",
		"close_tab":       "wait_tab_absent",
		"open_extensions": "wait_reload_rows",
		"close_group":     "group_tabs_absent",
	}
	noMenu := []string{
		"same:Cancel",                        // The bar: the row reads debugger_detached.
		"--role AXMenu --action AXCancel",    // It only ends a menu.
		`--role "$TAB_ROLE" --name "$title"`, // It selects the tab.
		"--action AXRaise",                   // It raises the window.
	}
	code := lcScriptCode(t)
	seen := map[string]bool{}
	for i, l := range code {
		if !strings.Contains(l.text, "ui_press ") ||
			slices.ContainsFunc(noMenu, func(s string) bool { return strings.Contains(l.text, s) }) {
			continue
		}
		proof, ok := proofs[l.fn]
		if !ok {
			t.Errorf("a press with no known proof: %q in %q", l.text, l.fn)
			continue
		}
		seen[l.fn] = true
		if !slices.ContainsFunc(code[i+1:], func(after lcShellLine) bool {
			return after.fn == l.fn && strings.Contains(after.text, proof)
		}) {
			t.Errorf("%q in %s has no %q after it", l.text, l.fn, proof)
		}
	}
	for fn := range proofs {
		if !seen[fn] {
			t.Errorf("%s presses no menu", fn)
		}
	}
}

// lcEffectConstants ties the times of the script to the code that they stand for, as a
// comment alone cannot.
func lcEffectConstants(t *testing.T) {
	root, path := lcScriptPath(t)
	script := cc2Read(t, path)
	number := func(text, pattern string) float64 {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(text)
		if m == nil {
			t.Fatalf("no %q", pattern)
		}
		value, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	batch := number(cc2Read(t, filepath.Join(root, "extension", "src", "cdp.ts")), `DETACH_BATCH_MS = (\d+)`)
	settle := number(cc2Read(t, filepath.Join(root, "test", "gate", "tap", "gate_tap.js")), `SETTLE_MS = (\d+)`)
	first := number(script, `(?m)^CLOSE_FIRST_MS=(\d+)`)
	flush := number(script, `(?m)^FLUSH_FIRST_MS=(\d+)`)
	if first >= batch || flush <= batch {
		t.Errorf("CLOSE_FIRST_MS %v and FLUSH_FIRST_MS %v must lie on each side of the batch of %v", first, flush, batch)
	}
	if wait := number(script, `(?m)^BATCH_WAIT=([\d.]+)`) * 1000; wait <= batch {
		t.Errorf("BATCH_WAIT is %v ms, not past the batch of %v", wait, batch)
	}
	if wait := number(script, `(?m)^TAP_SETTLE=([\d.]+)`) * 1000; wait <= settle {
		t.Errorf("TAP_SETTLE is %v ms, not past the %v of the tap", wait, settle)
	}
}

// lcTapLog makes a page server log from rows of the tap.
func lcTapLog(rows ...string) string {
	lines := []string{invLine("/text.html", nil, "none", nil)}
	for _, row := range rows {
		lines = append(lines, invLine("/gate-tap/"+row, nil, "cross-site", nil))
	}
	return strings.Join(lines, "\n") + "\n"
}

func lcEffectTapReaders(t *testing.T) {
	s := lcStub{files: map[string]string{"out/server.log": lcTapLog(
		"start/seq=1/ms=5",
		"tabs_get/seq=2/ms=10/tab=12/window=3/group=7",
		"tabs_get/seq=3/ms=11/tab=123/window=9/group=9",
		"sample/seq=4/ms=12/tab=12/window=-1/group=-1",
		"tabs_get/seq=5/ms=13/tab=12/window=-1/group=7",
		"tabs_get/seq=6/ms=14/tab=12/gone=1",
		"badge/seq=7/ms=20/text=ON",
		"badge/seq=8/ms=21/text=none",
	)}}
	stdout, code := s.run(t, `tap_seen && echo seen
tap_badge
tap_tab tabs_get 12 | wc -l | tr -d ' '
read_counts 12
printf '\n'
tap_value "tabs_get/seq=2/ms=10/tab=12" tab
tap_value "tabs_get/seq=2/ms=10/tab=12" window || echo no_field`)
	want := "seen\nnone\n3\ntabs_get=2 samples=1 window_minus1=2 group_minus1=1 adopt_case=1\n12\nno_field\n"
	if code != 0 || stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", code, stdout, want)
	}
	if out, _ := (lcStub{}).run(t, `tap_seen || echo unseen; [ -z "$(tap_badge)" ] && echo empty`); out != "unseen\nempty\n" {
		t.Errorf("an empty log: %q", out)
	}
}

// lcEffectTapInstall runs the seam on a copy, and it holds the rule that the seam is
// not in the extension of the repository.
func lcEffectTapInstall(t *testing.T) {
	root, _ := lcScriptPath(t)
	dest := t.TempDir()
	lcWrite(t, filepath.Join(dest, "dist", "worker.js"), "import \"./native.js\";\n")
	lcWrite(t, filepath.Join(dest, "manifest.json"), `{"name":"x","key":"k","content_security_policy":{"extension_pages":"connect-src 'none'"}}`)
	s := lcStub{}
	stdout, code := s.run(t, `REPO='`+root+`'; tap_install '`+dest+`'; echo rc=$?`)
	if code != 0 || stdout != "rc=0\n" {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
	if got := cc2Read(t, filepath.Join(dest, "dist", "worker.js")); got != "import \"./gate_tap.js\";\nimport \"./native.js\";\n" {
		t.Errorf("worker.js %q", got)
	}
	tap := cc2Read(t, filepath.Join(root, "test", "gate", "tap", "gate_tap.js"))
	if got := cc2Read(t, filepath.Join(dest, "dist", "gate_tap.js")); got != tap {
		t.Errorf("the copy of the tap differs")
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(cc2Read(t, filepath.Join(dest, "manifest.json"))), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["key"] != "k" || fmt.Sprint(manifest["host_permissions"]) != "[http://127.0.0.1:8765/*]" {
		t.Errorf("manifest %v", manifest)
	}
	// The key stops the fetch of the tap (#493, row K7 of INV of M5), so the copy has none.
	if _, has := manifest["content_security_policy"]; has {
		t.Errorf("the copy still has content_security_policy: %v", manifest)
	}

	if !strings.Contains(tap, `"http://`+lcAddr(t)+`/gate-tap/"`) {
		t.Errorf("the tap does not post to the page server of the script, %s", lcAddr(t))
	}
	real := cc2Read(t, filepath.Join(root, "extension", "manifest.json"))
	if strings.Contains(real, "host_permissions") {
		t.Error("the manifest of the repository has host_permissions")
	}
	err := filepath.WalkDir(filepath.Join(root, "extension", "src"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.Contains(cc2Read(t, path), "gate_tap") || strings.Contains(cc2Read(t, path), "gate-tap") {
			t.Errorf("%s names the tap", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

var lcAddrLine = regexp.MustCompile(`(?m)^ADDR=(\S+)$`)

func lcAddr(t *testing.T) string {
	t.Helper()
	_, path := lcScriptPath(t)
	m := lcAddrLine.FindStringSubmatch(cc2Read(t, path))
	if m == nil {
		t.Fatal("no ADDR line")
	}
	return m[1]
}

// Blocks for probe lines.
const (
	lcOKBlock = `{"events":[]}`
	lcEvent   = `{"name":"debugger_detached","tab_ids":[101,102],"reason":"canceled_by_user"}`
)

func lcTabBlock(tab int) string { return fmt.Sprintf(`{"events":[],"tab_id":%d}`, tab) }

func lcListBlock(tabs ...int) string {
	items := make([]string, len(tabs))
	for i, tab := range tabs {
		items[i] = fmt.Sprintf(`{"tab_id":%d}`, tab)
	}
	return `{"events":[],"result":{"tabs":[` + strings.Join(items, ",") + `]}}`
}

func lcCodeBlock(code, events string) string {
	return fmt.Sprintf(`{"events":[%s],"code":%q,"message":"m","fix":"tab_open","source":"builtin"}`, events, code)
}

func lcWaitLine(step int) string {
	return fmt.Sprintf(`{"step":%d,"kind":"wait","name":"g","status":"waiting","detail":"g"}`, step)
}

// lcProbeOut joins step blocks into the output of a probe. A key of the map is a step.
func lcProbeOut(pause []int, blocks map[int]string) string {
	var lines []string
	for step := 1; step < 40; step++ {
		if slices.Contains(pause, step) {
			lines = append(lines, lcWaitLine(step))
		}
		if block, ok := blocks[step]; ok {
			lines = append(lines, cc2Reply(step, block))
		}
	}
	lines = append(lines, `{"kind":"end","steps":1,"answered":1,"missing":0,"exit_code":0}`)
	return strings.Join(lines, "\n") + "\n"
}

// lcEffectPulled runs step_PULLED_TAB on a canned probe. The drag of the stub moves the
// window list from before to after.
func lcEffectPulled(t *testing.T) {
	const (
		one  = "id=1 x=22.0 y=52.0 w=1200.0 h=923.0 scale=1.0 layer=0 onscreen=true\nid=2 x=0.0 y=0.0 w=1920.0 h=30.0 scale=1.0 layer=0 onscreen=false\nid=3 x=9.0 y=9.0 w=300.0 h=40.0 scale=1.0 layer=0 onscreen=true\n"
		two  = one + "id=9 x=500.0 y=400.0 w=1200.0 h=923.0 scale=1.0 layer=0 onscreen=true\n"
		rowA = "snap/seq=9/ms=100/tab=101/window=5/group=-1/split=none"
		rowB = "snap/seq=10/ms=100/tab=102/window=3/group=7/split=none"
		get  = "tabs_get/seq=3/ms=50/tab=101/window=3/group=-1"
	)
	probe := lcProbeOut([]int{6, 10}, map[int]string{
		1: lcTabBlock(101), 2: lcTabBlock(102), 3: lcTabBlock(101), 4: lcTabBlock(102),
		5:  `{"events":[],"result":{"group":[{"id":7,"tab_ids":[101,102]}]}}`,
		7:  `{"events":[],"result":{"group":[{"id":7,"tab_ids":[102]}]}}`,
		8:  lcListBlock(102),
		9:  lcTabBlock(103),
		11: lcCodeBlock("unknown_tab", ""),
		12: lcListBlock(102, 103),
		13: lcTabBlock(104),
		14: `{"events":[],"result":{"group":[{"id":7,"tab_ids":[102,103,104]}]}}`,
		15: lcTabBlock(102),
		16: lcTabBlock(102),
	})
	for _, c := range []struct {
		name, mode, after string
		rows              []string
		want              []string
	}{
		{"a tear-off", "shown", two, []string{get, rowA, rowB},
			[]string{"PASS PULLED-TAB: ", "windows=1->2 new_window=9 split=no a_window=5 a_group=-1 b_window=3", "tabs_get=1 samples=0 window_minus1=0 group_minus1=1 adopt_case=0"}},
		// At its limit activate exits 3, and the drag still goes with its own guards (#113).
		{"a tear-off after activate ends at its limit", "shown activate_limit", two, []string{get, rowA, rowB},
			[]string{"PASS PULLED-TAB: ", "windows=1->2 new_window=9"}},
		{"activate fails", "shown activate_err", two, []string{get, rowA, rowB},
			[]string{"FAIL PULLED-TAB: no frame for the tab LBA state"}},
		{"a read with window -1 and a known group", "shown", two, []string{"tabs_get/seq=3/ms=50/tab=101/window=-1/group=7", rowA, rowB},
			[]string{"PASS PULLED-TAB: ", "tabs_get=1 samples=0 window_minus1=1 group_minus1=0 adopt_case=1"}},
		{"a split view with the same windows", "shown split", one, []string{get, "snap/seq=9/ms=100/tab=101/window=3/group=-1/split=4", rowB},
			[]string{"FAIL PULLED-TAB: ", "no new window", "a split view", "the same as the other tab", "split view 4"}},
		{"a new window that is not the tab's", "shown", two, []string{get, "snap/seq=9/ms=100/tab=101/window=3/group=-1/split=none", rowB},
			[]string{"FAIL PULLED-TAB: ", "the pulled tab has window 3, the same as the other tab"}},
		{"no window shows the tab", "", two, []string{get, rowA, rowB},
			[]string{"FAIL PULLED-TAB: ", "no window shows the pulled tab"}},
		{"no tap", "shown", two, nil,
			[]string{"FAIL PULLED-TAB: ", "no windowId read of the pulled tab", "no tabs.get read"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{mode: c.mode, tabs: []string{"LBA state"}, files: map[string]string{
				"probe.out": probe, "windows.before": one, "windows.after": c.after, "out/server.log": lcTapLog(c.rows...),
			}}
			stdout, _ := s.run(t, `step_PULLED_TAB; cat "$STUB/calls"`)
			lcWantAll(t, stdout, c.want)
			if strings.Contains(c.want[0], "PASS") && !strings.Contains(stdout, "--name Close\n") {
				t.Errorf("the window of the pull stayed:\n%s", stdout)
			}
		})
	}
}

func lcEffectCancelClose(t *testing.T) {
	removed := func(tab, ms int) string { return fmt.Sprintf("removed/seq=5/ms=%d/tab=%d", ms, tab) }
	detach := []string{
		"detach/seq=1/ms=1000/tab=101/reason=canceled_by_user",
		"detach/seq=2/ms=1001/tab=102/reason=canceled_by_user",
	}
	base := func(c6, c7, list string) map[int]string {
		return map[int]string{
			1: lcTabBlock(101), 2: lcTabBlock(102), 3: lcTabBlock(101), 4: lcTabBlock(102),
			6: c6, 7: c7, 9: list, 10: lcOKBlock, 11: lcOKBlock, 12: lcListBlock(),
		}
	}
	refused := lcCodeBlock("debugger_detached", "")
	for _, c := range []struct {
		name   string
		blocks map[int]string
		rows   []string
		want   []string
	}{
		{"the closes come first", base(lcTabBlock(101), lcTabBlock(102), lcListBlock()),
			append(slices.Clone(detach), removed(101, 1030), removed(102, 1035)),
			[]string{"PASS CANCEL-CLOSE: order=close_first detach_to_close_ms=30,35 closes=ok,ok events=0 left=0 bar_after_wait=none"}},
		{"closes first with an event", base(`{"events":[`+lcEvent+`],"tab_id":101}`, lcTabBlock(102), lcListBlock()),
			append(slices.Clone(detach), removed(101, 1030), removed(102, 1035)),
			[]string{"FAIL CANCEL-CLOSE: ", "1 events with the closes first, want 0"}},
		{"the flush comes first", base(lcCodeBlock("debugger_detached", lcEvent), refused, lcListBlock(101, 102)),
			detach,
			[]string{"NOTE CANCEL-CLOSE: the closes did not come before the flush", "PASS CANCEL-CLOSE: order=flush_first detach_to_close_ms=refused,refused closes=debugger_detached,debugger_detached events=1"}},
		{"the flush first with no event", base(refused, refused, lcListBlock(101, 102)),
			detach,
			[]string{"FAIL CANCEL-CLOSE: ", "0 events with the flush first, want 1"}},
		{"a closed tab is listed", base(lcTabBlock(101), lcTabBlock(102), lcListBlock(102)),
			append(slices.Clone(detach), removed(101, 1030), removed(102, 1035)),
			[]string{"FAIL CANCEL-CLOSE: ", "after the closes, the list has '102'"}},
		{"a refused tab is not listed", base(refused, lcTabBlock(102), lcListBlock()),
			append(slices.Clone(detach), removed(102, 1200)),
			[]string{"FAIL CANCEL-CLOSE: ", "want the refused tabs '101'"}},
		{"a time near the flush", base(`{"events":[`+lcEvent+`],"tab_id":101}`, lcTabBlock(102), lcListBlock()),
			append(slices.Clone(detach), removed(101, 1120), removed(102, 1125)),
			[]string{"PASS CANCEL-CLOSE: order=edge detach_to_close_ms=120,125"}},
		{"no tap", base(lcTabBlock(101), lcTabBlock(102), lcListBlock()), nil,
			[]string{"FAIL CANCEL-CLOSE: ", "no tap line, so the order is not known"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{files: map[string]string{
				"probe.out": lcProbeOut([]int{5, 8}, c.blocks), "out/server.log": lcTapLog(c.rows...),
			}}
			stdout, _ := s.run(t, `step_CANCEL_CLOSE`)
			lcWantAll(t, stdout, c.want)
		})
	}
}

func lcEffectCancelOrder(t *testing.T) {
	// The closes wait past the batch time of the worker: this is the fault of the issue.
	var prev string
	waited := false
	for _, l := range lcScriptCode(t) {
		if l.fn == "step_CANCEL_ORDER" && strings.TrimSpace(l.text) == "open_gate c2" {
			waited = strings.TrimSpace(prev) == `sleep "$BATCH_WAIT"`
		}
		prev = l.text
	}
	if !waited {
		t.Error("no wait right before the closes of CANCEL-ORDER")
	}
	base := func(extra map[int]string) map[int]string {
		blocks := map[int]string{
			1: lcTabBlock(101), 2: lcTabBlock(102), 3: lcTabBlock(101), 4: lcTabBlock(102),
			5: lcCodeBlock("debugger_detached", lcEvent), 7: lcCodeBlock("debugger_detached", ""), 8: lcCodeBlock("debugger_detached", ""),
			10: lcListBlock(101, 102), 11: lcCodeBlock("debugger_detached", ""), 12: lcOKBlock, 13: lcOKBlock, 14: lcCodeBlock("unknown_tab", ""), 15: lcListBlock(),
		}
		for step, block := range extra {
			blocks[step] = block
		}
		return blocks
	}
	for _, c := range []struct {
		name   string
		blocks map[int]string
		want   []string
	}{
		{"one event, and the closes end the tabs", base(nil),
			[]string{"PASS CANCEL-ORDER: no_reply=0 events=1 event_step=5 waited=0.5 closes=debugger_detached,ok left=0 bar_after_wait=none"}},
		{"no event", base(map[int]string{5: lcCodeBlock("debugger_detached", "")}),
			[]string{"FAIL CANCEL-ORDER: ", "0 events in the run, want 1"}},
		{"a tab stays", base(map[int]string{15: lcListBlock(101)}),
			[]string{"FAIL CANCEL-ORDER: ", "listed after the closes: 101"}},
		{"a close with another code", base(map[int]string{12: lcCodeBlock("timeout", "")}),
			[]string{"FAIL CANCEL-ORDER: ", "step 12 timeout, want ok or debugger_detached"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{files: map[string]string{"probe.out": lcProbeOut([]int{6, 9}, c.blocks)}}
			stdout, _ := s.run(t, `step_CANCEL_ORDER`)
			lcWantAll(t, stdout, c.want)
		})
	}
}

// lcEffectDarkTree holds the rule of issue 91: a no match on a tree of 2 nodes or less is
// no evidence. On G3 of 57e5d05 the screen locked, each walk saw 2 nodes, and UC15-TAB
// read its tab as gone. The rows run on the stub, and the last checks that the reader of
// ui_seen fits the text of uidrive.
func lcEffectDarkTree(t *testing.T) {
	for _, c := range []struct {
		name, mode, body, want string
	}{
		{"a gone tab on a tree with a window", "", `ui_absent --role AXRadioButton --name "LBA gone"; printf 'rc=%s\n' "$?"`, "rc=0"},
		{"a gone tab on a dark tree", "dark", `ui_absent --role AXRadioButton --name "LBA gone"; printf 'rc=%s\n' "$?"`, "rc=1"},
		{"a dark tree reads 6", "dark", `ui_seen --role AXRadioButton --name "LBA gone"; printf 'rc=%s\n' "$?"`, "rc=6"},
		{"a match on a dark tree is still a match", "dark", `ui_seen --role AXRadioButton --name "LBA text"; printf 'rc=%s\n' "$?"`, "rc=0"},
		{"a press that closed the tab, then a dark tree", "dark", `close_tab "LBA hidden"; printf 'rc=%s\n' "$?"`, "rc=1"},
		{"no split view on a tree with a window", "", `printf 'split=%s\n' "$(split_view)"`, "split=no"},
		{"no split view read on a dark tree", "dark", `printf 'split=%s\n' "$(split_view)"`, "split=unknown"},
		{"a split view", "split dark", `printf 'split=%s\n' "$(split_view)"`, "split=yes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{mode: c.mode, tabs: []string{"LBA text", "LBA hidden"}}
			stdout, _ := s.run(t, c.body)
			if !strings.Contains(stdout, c.want+"\n") {
				t.Errorf("want %q:\n%s", c.want, stdout)
			}
		})
	}
	t.Run("no count in the text", func(t *testing.T) {
		t.Parallel()
		// A no match with no count, as from a tool of another form, is no evidence.
		stdout, _ := lcStub{}.run(t, `ui() { return 4; }; ui_absent --role AXRadioButton --name x; printf 'rc=%s\n' "$?"`)
		lcWantAll(t, stdout, []string{"rc=1\n"})
	})
	t.Run("the reader fits uidrive", func(t *testing.T) {
		root, path := lcScriptPath(t)
		if !strings.Contains(cc2Read(t, path), "\n  "+lcNoMatchReader+"\n") {
			t.Errorf("ui_seen has no line %q", lcNoMatchReader)
		}
		swift := cc2Read(t, filepath.Join(root, "test", "gate", "uidrive", "main.swift"))
		for _, want := range []string{`fputs("uidrive: \(message)\n", stderr)`, `die(Exit.noMatch, "no match in \(nodes) nodes")`} {
			if !strings.Contains(swift, want) {
				t.Errorf("main.swift has no %q, so the reader of ui_seen may not fit", want)
			}
		}
	})
}

// lcEffectFindTabMiss: a miss leaves no row, so a later step cannot print the row of an
// older tab, as PULLED-TAB did on G3 of 57e5d05.
func lcEffectFindTabMiss(t *testing.T) {
	s := lcStub{tabs: []string{"LBA text"}}
	stdout, _ := s.run(t, `find_tab "LBA text"; printf 'rc1=%s row1=%s\n' "$?" "$TAB_ROW"; find_tab "LBA state"; printf 'rc2=%s row2=%s.\n' "$?" "$TAB_ROW"`)
	lcWantAll(t, stdout, []string{`rc1=0 row1=[0] role=AXRadioButton depth=5 AXTitle="LBA text"`, "rc2=1 row2=.\n"})
}

// lcEffectLock runs the step loop with steps that fail. With the screen locked, the first
// FAIL names the lock and keeps what the step saw in a NOTE, and no later step runs.
func lcEffectLock(t *testing.T) {
	const steps = `ensure_chrome() { return 0; }
probe_stop() { :; }
step_T3() { fail T3 "no bar before the quit"; }
step_UC13() { pass UC13 ran; }
step_UC14() { pass UC14 ran; }
SELECTED=(T3 UC13 UC14)
run_steps
printf 'passed=%s failed=%s locked=%s\n' "$PASSED" "$FAILED" "$LOCKED"
`
	for _, c := range []struct {
		name, mode string
		want, not  []string
	}{
		{"the screen locked", "locked",
			[]string{"FAIL T3: the screen locked\n", "NOTE T3: the step saw: no bar before the quit\n",
				"FAIL UC13: not run, the screen locked\n", "FAIL UC14: not run, the screen locked\n", "passed=0 failed=3 locked=1\n"},
			[]string{"FAIL T3: no bar", "PASS UC13", "PASS UC14"}},
		{"the screen is open", "",
			[]string{"FAIL T3: no bar before the quit\n", "PASS UC13: ran\n", "PASS UC14: ran\n", "passed=2 failed=1 locked=0\n"},
			[]string{"the screen locked"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			stdout, _ := lcStub{mode: c.mode}.run(t, steps)
			lcWantAll(t, stdout, c.want)
			for _, not := range c.not {
				if strings.Contains(stdout, not) {
					t.Errorf("%q in:\n%s", not, stdout)
				}
			}
		})
	}
	t.Run("no lock check outside a step", func(t *testing.T) {
		t.Parallel()
		stdout, _ := lcStub{mode: "locked"}.run(t, `fail teardown "a real pid went away"`)
		lcWantAll(t, stdout, []string{"FAIL teardown: a real pid went away\n"})
	})
}

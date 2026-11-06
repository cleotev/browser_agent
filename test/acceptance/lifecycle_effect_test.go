//go:build lbatest

package acceptance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// These tests run the proof of each window route of m1_lifecycle.sh on a stub uidrive
// that keeps a small model of the tab strip. The stub can press with no effect, as a stale
// menu did on G3 of 7fa3a6c (issue 67). They prove what the script accepts. A live run
// is what proves the routes.

const lcStubPid = "1000001"

// lcStubUI is the stub uidrive. Its files in $STUB: tabs has one title on each line, menu
// holds the tab of an open menu, front holds the tab in front, and mode has the words that
// change what a press does.
const lcStubUI = `#!/bin/bash
printf '%s\n' "$*" >> "$STUB/calls"
verb=$1
shift 2
args="$*"
has() { grep -qw "$1" "$STUB/mode" 2> /dev/null; }
drop() { grep -vx "$1" "$STUB/tabs" > "$STUB/tabs.new"; mv "$STUB/tabs.new" "$STUB/tabs"; }
case "$verb $args" in
  activate* | shot* | "key escape") rm -f "$STUB/menu" "$STUB/groupmenu"; exit 0 ;;
  key* | type*) has typed && touch "$STUB/page"; exit 0 ;;
  windows*)
    if [ -e "$STUB/dragged" ]; then cat "$STUB/windows.after"; else cat "$STUB/windows.before"; fi
    exit 0
    ;;
  drag*) touch "$STUB/dragged"; echo "held 1,2"; echo released; exit 0 ;;
  "list --role AXRadioButton --name "*)
    t=${args#*--name }
    grep -qx "$t" "$STUB/tabs" 2> /dev/null || exit 4
    echo "[0] role=AXRadioButton depth=5 AXTitle=\"$t\" frame=10,20,30,40"
    exit 0
    ;;
  "list --role AXTab"*) exit 4 ;;
  "list --role AXMenuItem --name Close") [ -e "$STUB/menu" ] || exit 4; echo '[0] role=AXMenuItem depth=3 AXTitle="Close"'; exit 0 ;;
  "list --role AXWindow --name "*)
    t=${args#*--name }
    has shown && exit 0
    [ "$(cat "$STUB/front" 2> /dev/null)" = "$t" ] || exit 4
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
    has stale || drop "$(cat "$STUB/menu")"
    has stale || rm -f "$STUB/menu"
    has press_err && exit 1
    exit 0
    ;;
  "press --role AXMenu --action AXCancel") rm -f "$STUB/menu" "$STUB/groupmenu"; exit 0 ;;
  "press --menu --role AXMenuItem --name Close Tab") has no_bar_item || drop "$(cat "$STUB/front")"; exit 0 ;;
  "list --contains lba-uc15")
    has no_header && exit 4
    [ -s "$STUB/tabs" ] || exit 4
    echo '[0] role=AXRadioButton depth=5 AXTitle="LBA text - Part of group agent · lba-uc15"'
    echo '[1] role=AXTabGroup depth=5 AXDescription="Group agent · lba-uc15"'
    exit 0
    ;;
  "press --role AXTabGroup --contains lba-uc15 --action AXShowMenu") touch "$STUB/groupmenu"; has show_err && exit 1; exit 0 ;;
  "list --name Close group")
    has hide && exit 4
    [ -e "$STUB/groupmenu" ] || exit 4
    echo '[0] role=AXButton depth=4 AXTitle="Close group"'
    exit 0
    ;;
  "list --name Hide group")
    has hide || exit 4
    [ -e "$STUB/groupmenu" ] || exit 4
    echo '[0] role=AXButton depth=4 AXTitle="Hide group"'
    exit 0
    ;;
  "press --role AXButton --name Close group" | "press --role AXButton --name Hide group")
    has group_stale || : > "$STUB/tabs"
    exit 0
    ;;
  "list --role AXButton --name cancel") has bar && exit 0; exit 4 ;;
  "press --role AXButton --name cancel") exit 0 ;;
  "list --contains right view") has split && exit 0; exit 4 ;;
  "list --contains left view") exit 4 ;;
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
  list*) exit 4 ;;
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
	t.Run("only", lcScriptOnly)
	t.Run("close_tab", lcEffectCloseTab)
	t.Run("close_group", lcEffectCloseGroup)
	t.Run("extensions", lcEffectExtensions)
	t.Run("menu_proofs", lcEffectMenuProofs)
	t.Run("tap_readers", lcEffectTapReaders)
	t.Run("tap_install", lcEffectTapInstall)
	t.Run("pulled", lcEffectPulled)
	t.Run("cancel_close", lcEffectCancelClose)
	t.Run("cancel_order", lcEffectCancelOrder)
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
		{"a stale menu, and no route has an effect", "stale no_bar_item", "1", true},
		{"a stale menu, and the tab does not come to the front", "stale noselect", "1", false},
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
		note             bool
	}{
		{"the header closes it", "", "rc=0 route=header", false},
		{"AXShowMenu gives an error and the bubble opens", "show_err", "rc=0 route=header", false},
		{"a saved group names the item Hide group", "hide", "rc=0 route=header", false},
		{"no header row", "no_header", "rc=0 route=tabs", true},
		{"the item has no effect", "group_stale", "rc=0 route=tabs", true},
		{"no route has an effect", "group_stale stale no_bar_item", "rc=1 route=tabs", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := lcStub{mode: c.mode, tabs: []string{"LBA text", "LBA hidden"}}
			stdout, _ := s.run(t, `close_group; printf 'rc=%s route=%s\n' "$?" "$UC15_ROUTE"`)
			if !strings.Contains(stdout, c.want+"\n") {
				t.Errorf("want %q:\n%s", c.want, stdout)
			}
			if got := strings.Contains(stdout, "NOTE UC15-GROUP: the header route failed"); got != c.note {
				t.Errorf("NOTE %v, want %v:\n%s", got, c.note, stdout)
			}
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

// lcEffectMenuProofs reads which function presses a Chrome menu, and what proves it.
func lcEffectMenuProofs(t *testing.T) {
	proofs := map[string]string{
		"quit_chrome":     "wait_until 15 0.2 pid_gone",
		"close_tab":       "wait_tab_absent",
		"open_extensions": "wait_reload_rows",
		"close_group":     "group_tabs_absent",
	}
	seen := map[string]bool{}
	for _, l := range lcScriptCode(t) {
		if !strings.Contains(l.text, "ui_press") {
			continue
		}
		menu := strings.Contains(l.text, "AXMenuItem") || strings.Contains(l.text, `"exact:$item"`)
		if !menu {
			continue
		}
		fn := l.fn
		if fn == "press_group_item" {
			fn = "close_group"
		}
		if _, ok := proofs[fn]; !ok {
			t.Errorf("a menu press with no known proof: %q in %q", l.text, l.fn)
		}
		seen[fn] = true
	}
	for fn, proof := range proofs {
		if !seen[fn] {
			t.Errorf("%s presses no menu", fn)
		}
		found := false
		for _, l := range lcScriptCode(t) {
			found = found || (l.fn == fn && strings.Contains(l.text, proof))
		}
		if !found {
			t.Errorf("%s has no %q", fn, proof)
		}
	}
}

// lcTapLog makes a page server log from rows of the tap.
func lcTapLog(rows ...string) string {
	var b strings.Builder
	b.WriteString(`{"time":"t","method":"GET","path":"/text.html","sec_fetch_user":null,"sec_fetch_site":"none","referer":null}` + "\n")
	for _, row := range rows {
		fmt.Fprintf(&b, `{"time":"t","method":"GET","path":"/gate-tap/%s","sec_fetch_user":null,"sec_fetch_site":"cross-site","referer":null}`+"\n", row)
	}
	return b.String()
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
	lcWrite(t, filepath.Join(dest, "manifest.json"), `{"name":"x","key":"k"}`)
	s := lcStub{}
	stdout, code := s.run(t, `REPO=`+root+`; tap_install `+dest+`; echo rc=$?`)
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
			for _, want := range c.want {
				if !strings.Contains(stdout, want) {
					t.Errorf("no %q in:\n%s", want, stdout)
				}
			}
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
			for _, want := range c.want {
				if !strings.Contains(stdout, want) {
					t.Errorf("no %q in:\n%s", want, stdout)
				}
			}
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
			for _, want := range c.want {
				if !strings.Contains(stdout, want) {
					t.Errorf("no %q in:\n%s", want, stdout)
				}
			}
		})
	}
}

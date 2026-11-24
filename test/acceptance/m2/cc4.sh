#!/bin/bash
# The CC4 chain script: the kill switch (chain claim CC4, with T18 and UC34). Gate step G2
# drives a real scratch Chrome with it, and no person acts (spec 17.1, "Gate runs").
# test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2/cc4.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2/cc4.sh
#
# Claim: a stop by the person ends an open call at once, holds every later call, and
# Resume lets the agent go on.
# Entry: two clients, each with wait_for {"tab_id": T, "until": "text", "value":
# "LBA-NEVER"}, the minimal payload. While both wait, uidrive presses one kill control:
# the toolbar menu item (press --action AXShowMenu on the toolbar button, then the item
# "Stop agent"), the shortcut (key ctrl+shift+s), or the panel button "Stop agent"
# (click-on), one per part.
# Exit: both open waits return stopped less than 1 s after the press. The debugger bar
# is gone (AX reads), and the toolbar button shows STOP (the image of the part, for the
# image judge). The next read_page returns stopped. After Resume, read_page returns items.
# Broken looks like: the wait runs to 20 s and returns met: false, or the next call
# attaches again before Resume.
#
# Steps, in this order, each but T18 with its own Chrome:
#   CC4-noseed  Profile 2, which this step sets up with scratch setup --no-seed, so the
#               bar of the session restore holds the debugger bar back (spec 12.1). It
#               runs first, because its start must be the first normal start of the
#               home: on Chrome 158 a later start applies the variations seed that a
#               normal start fetched, and shows no bar of the session restore (spec 12.1,
#               item 3, verified 2026-11-21, #210). One Chrome start for all parts,
#               because the bar shows only at that start.
#   CC4-seed    Default, which scratch setup seeds, so the debugger bar shows.
#   T18         the verdict of T18, which reads the folders of both profile steps, so
#               it comes after them. It starts no Chrome.
#   UC34        a Stop during the press of a drag on m2/buttons.html leaves no button down.
# A profile step runs the part bind, then the part sites, then the parts menu, key, and
# panel. The part bind is the bind prompt of T18: browser_launch on the unpaired browser
# while the side panel is closed, an AX read of the prompt, and Confirm. The part sites
# answers the site prompt of the test server for the parts after it (spec 17.4, Site
# permission; #264), after the bind prompt is gone, so the two prompts never show at one
# time. On Profile 2 no seed may start a Chrome before CC4-noseed, whose start must stay the
# first normal start of the home, so the part opens the page with its own client and clicks
# "Always allow" itself. On Default it runs the seed of the frame on the Chrome of the step
# (cc1_seed --pid), and UC34, which comes later on Default, finds that answer saved. The
# panel part comes last, because it opens the side panel. A part that fails writes fail.txt
# in its folder, and the next part runs. The menu and key parts resume with the menu item "Resume agent", and the panel
# part with the panel button "Resume agent", and each waits until browser_status no
# longer reads stopped before its next call. A part that fails after its Stop and before
# its Resume leaves the agent stopped, so the parts after it fail at their tab_open, and
# the first fail.txt names the cause.
#
# Time. The claim is less than 1 s from the press to each stopped answer. The probe lines
# have no time, so the script stamps the start and the end of each press with cc4verdict
# --now, the wall clock of this computer in ms, and the verdict reads the ts of the audit
# end line of each wait_for, which the daemon writes as it sends the result, on the same
# clock. The answer must come after the start of the press and less than 1 s after its
# end, because an AX press first walks the tree for about 1.5 s.
#
# UC34. A drag holds the left button for about 150 ms (DRAG_STEPS moves in input.ts). The
# script polls the server log for the mousedown report of the drag and sends the shortcut
# at once. A try where the drag released at its end point first shows nothing, so the
# script tries again, CC4_PRESS_TRIES times at most. The verdict needs the mouseup with
# buttons=0 before the end point, from the release of the Stop, and no button down after
# it (UC34, D16).
#
# Notes for G2 (record them):
# - I11 (spec 17.3) showed on a test copy: the shortcut is ctrl+shift+s (⌃⇧S) and its key
#   fires the command, and AXShowMenu on the pinned toolbar button opens the menu with
#   "Stop agent", whose press fires. menu.txt of each menu part has the exit of each
#   AXShowMenu: G3 saw exit 1 (AXError -25204) with the menu open all the same.
# - The badge text is not in the AX text of the toolbar button (verified on G2,
#   2026-11-20, Chrome 158.0.8127.36: its AXTitle and AXDescription hold only the lines of
#   the clients). So the script does not check the badge in AX, and the image
#   cc4-<profile>-<control>-stopped.png (a3-stopped.png for the panel part on Default)
#   proves STOP, for the image judge (test/acceptance/M2.1.md, Window images).
# - Chrome adds the profile name to the AXWindow title of the window of the bind prompt
#   (verified on G2, 2026-11-20, Chrome 158.0.8127.36): "LBA - Your Chrome" on Default
#   and "LBA - Person 2" on Profile 2. Its web area has the title of prompt.html, LBA, and
#   a browser window reads "<page> - Google Chrome - <profile>". The verdict takes LBA
#   alone or with that suffix. prompt.ax and t18-prompt-<profile>.png are the records.
# - The AX role of a tab in the strip is AXRadioButton or AXTab (G3); this script reads
#   whole trees, and the dumps show which one Chrome used.
# - The badge colors [0, 0, 0, 0] of the other states give back the colors of Chrome
#   (general knowledge, not live-tested). a3-stopped.png is the panel in state A3.
#
# Output: the lines of the frame (PREREQ, PASS, FAIL, NOTE), then one line for each
# control and profile, CC4-<menu|key|panel>-<seed|noseed> PASS or FAIL <reason>, then
# T18, UC34, and last CC4, each PASS or FAIL <reason>. The seed lines come first, whatever
# the order of the steps. CC4 needs the six control lines, and T18, UC34, and CC4 each
# need END, the proof that the real Chrome stayed untouched. The run exits 0 only when
# every line passes. The tool cc4verdict judges the folder $LBA_GATE_OUT/cc4, and the
# images there are for the image judge.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of each client, and the STEP lines. It runs no tool and prints no claim line.
# The lists show <port> and <part> for the values of a run, and a real run adds the last
# wait of cc2_probe to each. Bad usage exits 2 with no claim line.
#
# make acceptance-m2-lifecycle runs it as a step of G2, after the rows of m2_lifecycle.sh.
# A run of this chain alone needs the hold of the display (test/gate/README.md, Display
# hold), and then:
#   make gate-preflight gate-run-tools
#   M1_BIN=$PWD/test/gate/bin test/acceptance/m2/cc4.sh
#
# M1_BIN  As in m1_chrome.sh. It also needs cc4verdict, which make gate-run-tools builds.
#
# This is the section cc4 of the frame in test/acceptance/m1_chrome.sh, so all safety
# code stays there: the one uidrive caller, the pid rule, soft failures, END, and the
# lock read. Bash 3.2: this script uses no arrays.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/../m1_chrome.sh"

M1_SECTIONS=cc4
M1_SOFT=1 # A failed step stops its own Chrome, and the next step and END still run.
M1_NOTE_MAX=800

CC4_A=cc4-alpha     # m2.CC4ClientA: the verdict finds its audit lines by this name.
CC4_B=cc4-bravo     # m2.CC4ClientB
CC4_BIND=cc4-bind   # The client of the bind prompt.
CC4_ALLOW=cc4-allow # The client of the site prompt of the part sites on Profile 2.
CC4_PRESS=cc4-press # The client of the drag of UC34.
CC4_NOSEED_PROFILE='Profile 2'
CC4_PAGE=m2/buttons.html
CC4_KEY=ctrl+shift+s # The shortcut stop-agent, MacCtrl+Shift+S.
CC4_CONTROLS='menu key panel'
# The tests lower these three by text, so each keeps its exact form.
CC4_POLL=0.25
CC4_SETTLE=1   # After both start lines, so each request is open and the bar shows in before.ax.
CC4_BAR_WAIT=7 # From the end of the press: the debugger bar stays 5 s after the last detach (spec 17.1).
CC4_TRIES=60   # CC4_POLL apart: the audit start lines of both waits.
# The browser_status reads after a Resume. Each starts a new daemon, which holds its first
# call for its start window of 2 s (internal/daemon/lifecycle.go), so the reads need no
# sleep, and 6 cover about 15 s.
CC4_RESUME_TRIES=6
CC4_DOWN_TRIES=4000 # About 10 s of polls with no sleep: the mousedown report of a drag.
CC4_PRESS_TRIES=4
CC4_TAG= # seed, noseed, t18, or uc34: the step that runs.
# PASS or FAIL of each step, and its note, from m1_row.
CC4_ROW_SEED=
CC4_WHY_SEED=
CC4_ROW_NOSEED=
CC4_WHY_NOSEED=
CC4_ROW_T18=
CC4_WHY_T18=
CC4_ROW_UC34=
CC4_WHY_UC34=
CC4_ROW_END=
CC4_WHY_END=

# m1_row replaces the row of the frame, and m1_step is its only caller. It keeps the
# results for cc4_say and writes no M1.md, because C17 owns the table of M2.1.
m1_row() {
  case $1 in
    CC4-seed)
      CC4_ROW_SEED=$2
      CC4_WHY_SEED=$3
      ;;
    CC4-noseed)
      CC4_ROW_NOSEED=$2
      CC4_WHY_NOSEED=$3
      ;;
    T18)
      CC4_ROW_T18=$2
      CC4_WHY_T18=$3
      ;;
    UC34)
      CC4_ROW_UC34=$2
      CC4_WHY_UC34=$3
      ;;
    END)
      CC4_ROW_END=$2
      CC4_WHY_END=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the claim lines come last.
m1_at_exit() {
  cc2_server_stop
  cc4_say
}

cc4_dir() { printf '%s/cc4' "${LBA_GATE_OUT:?}"; }

# cc4_line <id> prints the line of one id from the verdict file of its step. cc4_steps
# removes the folder cc4 first, so a file of an earlier run is never read. A step that ran
# and stopped before its verdict gives its own note. A run that stopped before cc4_steps
# has no step result, so no file is read.
cc4_line() {
  local id=$1 step result why tag line=
  case $id in
    *-seed) step=CC4-seed result=$CC4_ROW_SEED why=$CC4_WHY_SEED tag=seed ;;
    *-noseed) step=CC4-noseed result=$CC4_ROW_NOSEED why=$CC4_WHY_NOSEED tag=noseed ;;
    T18) step=T18 result=$CC4_ROW_T18 why=$CC4_WHY_T18 tag=t18 ;;
    UC34) step=UC34 result=$CC4_ROW_UC34 why=$CC4_WHY_UC34 tag=uc34 ;;
  esac
  [ -z "$result" ] || line=$(grep -m 1 "^$id " "$(cc4_dir)/$tag/verdict.txt" 2> /dev/null) || line=
  if [ -n "$line" ]; then
    printf '%s\n' "$line"
  elif [ -n "$result" ]; then
    printf '%s FAIL step %s: %s\n' "$id" "$step" "$why"
  else
    printf '%s FAIL the run stopped before step %s, see the FAIL line above\n' "$id" "$step"
  fi
}

# cc4_end_line <line> <end> adds the reason of a failed END to a proof line.
cc4_end_line() {
  case "$2:$1" in
    :*) printf '%s\n' "$1" ;;
    *' PASS') printf '%s FAIL %s\n' "${1% PASS}" "$2" ;;
    *) printf '%s; %s\n' "$1" "$2" ;;
  esac
}

# cc4_say prints the claim lines: each control line, then T18, UC34, and CC4.
cc4_say() {
  local tag ctl id line failed= end=
  [ "$CC4_ROW_END" = PASS ] || end="END: ${CC4_WHY_END:-it did not run}"
  for tag in seed noseed; do
    for ctl in $CC4_CONTROLS; do
      id=CC4-$ctl-$tag
      line=$(cc4_line "$id")
      printf '%s\n' "$line"
      [ "$line" = "$id PASS" ] || failed="$failed${failed:+, }$id"
    done
  done
  cc4_end_line "$(cc4_line T18)" "$end"
  cc4_end_line "$(cc4_line UC34)" "$end"
  line='CC4 PASS'
  [ -z "$failed" ] || line="CC4 FAIL $failed failed"
  cc4_end_line "$line" "$end"
}

# cc4_prereqs prints the tool and the profiles in both modes. A real run checks the tool
# before any Chrome starts.
cc4_prereqs() {
  printf 'PREREQ tool cc4verdict: in M1_BIN, from make gate-run-tools\n'
  printf 'PREREQ profiles: Default with the seed of scratch setup, and %s, which step CC4-noseed sets up with --no-seed\n' "$CC4_NOSEED_PROFILE"
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || [ -x "$M1_BIN/cc4verdict" ] ||
    m1_fail "no tool $M1_BIN/cc4verdict: run make gate-run-tools"
}

# === The calls ===
# Each step that the verdict judges has a save name, the names of verdict_cc4.go. 40 s is
# above the 35 s wait of the daemon, so a timeout comes back as a block.

# cc4_call <tool> <args after tab_id> <save> prints one call on the tab of the list.
cc4_call() { printf '{"call":"%s","args":{"tab_id":"$tab.tab_id",%s},"timeout":"40s","save":"%s"}' "$1" "$2" "$3"; }

cc4_open() { printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"40s","save":"tab"}' "$(cc1_page "$CC4_PAGE")"; }

# cc4_list <go file> prints the calls of one client of a control part. The wait has no
# limit of its own, so the default limit of 20 s applies. The read_page after the wait
# comes before Resume. The wait for the go file holds the last read_page until the
# Resume.
cc4_list() {
  printf '%s,%s,%s,{"wait_file":"%s","timeout":"300s"},%s' "$(cc4_open)" \
    "$(cc4_call wait_for "\"until\":\"text\",\"value\":\"LBA-NEVER\"" wait)" \
    "$(cc4_call read_page '"filter":"interactive"' held)" "$1" \
    "$(cc4_call read_page '"filter":"interactive"' resumed)"
}

# cc4_press_list <go file> prints the calls of the client of UC34: a drag across the pad
# of buttons.html (a 400 by 300 area at 8,8), which starts when the go file exists.
cc4_press_list() {
  printf '%s,{"wait_file":"%s","timeout":"60s"},%s' "$(cc4_open)" "$1" \
    "$(cc4_call act '"action":"drag","point":{"x":60,"y":60},"to_point":{"x":340,"y":240}' drag)"
}

# cc4_allow_list prints the calls of the client of the site prompt: a tab_open of the page,
# which waits on the prompt, and a tab_close of its tab, so no group of it stays for the
# parts after it.
cc4_allow_list() {
  printf '%s,{"call":"tab_close","args":{"tab_id":"$tab.tab_id"},"timeout":"40s","save":"close"}' "$(cc4_open)"
}

# cc4_calls prints the calls of each client in a dry run. The local reaches cc1_page by
# dynamic scope, as in cc5_calls.
cc4_calls() {
  local CC2_PORT='<port>'
  printf 'CALLS %s: lba mcp --profile <profile> --client-name %s: [%s]\n' "$CC4_BIND" "$CC4_BIND" "$CC2_STATUS,$CC2_LAUNCH"
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$CC4_ALLOW" "$CC4_ALLOW" "$(cc4_allow_list)"
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$CC4_A" "$CC4_A" "$(cc4_list '<part>/a.go')"
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$CC4_B" "$CC4_B" "$(cc4_list '<part>/b.go')"
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$CC4_PRESS" "$CC4_PRESS" "$(cc4_press_list '<part>/go')"
}

# === The window ===

# cc4_size prints the size of a file in bytes, 0 for no file.
cc4_size() {
  if [ -f "$1" ]; then
    wc -c < "$1" | tr -d ' '
  else
    printf '0\n'
  fi
}

# cc4_since <file> <bytes> prints the lines that a part added to a log that outlives it.
cc4_since() {
  [ -f "$1" ] || return 0
  tail -c "+$(($2 + 1))" -- "$1"
}

# cc4_now prints the time of this computer in ms, the clock of the audit ts.
cc4_now() { "$M1_BIN/cc4verdict" --now; }

# cc4_toolbar <client> [args...] presses the toolbar button. Its AX name is the tooltip:
# the lines of the clients with a tab, or the extension name with none (badge.ts), so it
# tries the client first, unless it is empty, and then the extension name. Each window
# has the button, and the front window comes first, so it takes the first match. It
# waits up to CC1_BUTTON_WAIT for one, and returns the exit code of uidrive, or 4 for no
# button.
cc4_toolbar() {
  local client=$1 rc end=$((SECONDS + CC1_BUTTON_WAIT))
  shift
  while :; do
    if [ -n "$client" ]; then
      rc=0
      cc2_ui press --role AXPopUpButton --contains "$client:" --index 0 "$@" || rc=$?
      [ "$rc" = 4 ] || return "$rc"
    fi
    rc=0
    cc2_ui press --role AXPopUpButton --name "Local Browser Agent" --index 0 "$@" || rc=$?
    [ "$rc" = 4 ] || return "$rc"
    [ "$SECONDS" -lt "$end" ] || return 4
    sleep 1
  done
}

# cc4_menu <part folder> <client> opens the menu of the toolbar button. AXShowMenu can exit
# 1 with AXError -25204 and open the menu all the same (G3), so exit 1 goes on, and the
# press of the item is the proof. menu.txt keeps each exit for G2.
cc4_menu() {
  local rc=0
  cc4_toolbar "$2" --action AXShowMenu >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  printf 'AXShowMenu exited %s\n' "$rc" >> "$1/menu.txt"
  case $rc in
    0 | 1) ;;
    *) m1_fail "AXShowMenu on the toolbar button exited with $rc" ;;
  esac
}

# cc4_item <name> presses one item of the open menu.
cc4_item() {
  local rc=0
  cc2_act press "$1" AXMenuItem || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive press $1 exited with $rc"
}

# cc4_front brings the scratch Chrome to the front before a key. The key has its own
# guards, so a refused activate goes on (cc2_activate).
cc4_front() { cc2_activate || m1_fail "uidrive activate exited with $?"; }

# cc4_key sends the shortcut to the scratch Chrome, which cc4_front brought to the front.
cc4_key() { cc2_ui key "$CC4_KEY" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || m1_fail "uidrive key exited with $?"; }

# cc4_press <part folder> <control> presses one kill control, and writes the start and
# the end of the press in press.txt. The menu opens, and the key's Chrome comes to the
# front, before the start, because only the press of the item or the key stops.
cc4_press() {
  local start
  case $2 in
    menu) cc4_menu "$1" "$CC4_A" ;;
    key) cc4_front ;;
  esac
  start=$(cc4_now)
  case $2 in
    menu) cc4_item "Stop agent" ;;
    key) cc4_key ;;
    panel) cc2_click "Stop agent" ;;
  esac
  printf '%s %s\n' "$start" "$(cc4_now)" > "$1/press.txt"
}

# cc4_stop_is <probe> <true|false> is true when browser_status reads the stop state as want
# (spec 17.3, Stop, item 3): the signal that a press of a kill control took effect. cc7.sh
# uses it too, with its own probe name. A read with no result, or with an error code such
# as no_browser, is no answer, so the caller reads again. It reads the line itself and not
# with cc1_block, whose m1_fail would write fail.txt of the part on a read that the next
# read can make good.
cc4_stop_is() {
  local line
  cc1_once "$1" "$CC2_STATUS"
  line=$(cc2_step_line "$LBA_GATE_OUT/$1.out" 1) || return 1
  printf '%s\n' "$line" | /usr/bin/jq -e --argjson want "$2" \
    'select(.status == "result") | .text | fromjson | .code == null and (.result.stopped // false) == $want' > /dev/null
}

# cc4_resumed <probe> waits until browser_status reads the agent as not stopped, up to
# CC4_RESUME_TRIES reads. The press of Resume returns before the worker clears the stop
# state: on G2 (2026-11-20, Chrome 158.0.8127.36) a read_page right after
# the press still returned stopped, and a call 0.4 s later did not. A Resume that needs
# more than one read gets a NOTE line, so G2 records the wait. At the limit, the output
# of the last read names why: stopped, or an error such as no_browser.
cc4_resumed() {
  local n=1
  until cc4_stop_is "$1" false; do
    [ "$n" -lt "$CC4_RESUME_TRIES" ] || m1_fail "browser_status did not read the agent as resumed after Resume, see $1.out"
    n=$((n + 1))
  done
  [ "$n" = 1 ] || printf 'NOTE %s: Resume took effect at browser_status read %s\n' "$CC4_TAG" "$n"
}

# cc4_resume <part folder> <control> <client>: the panel part resumes in the panel, and the
# others in the menu, so the panel stays closed. The shortcut only stops. It returns once
# the Resume took effect, so the next call of the part does not meet the stop.
cc4_resume() {
  if [ "$2" = panel ]; then
    cc2_click "Resume agent"
  else
    cc4_menu "$1" "$3"
    cc4_item "Resume agent"
  fi
  cc4_resumed cc4-stop
}

# cc4_dump <part folder> <name> saves the whole tree as <name>.ax in the part folder. A
# tree with no window fails the part, as in cc1_dump.
cc4_dump() {
  local file=cc4-$CC4_TAG-${1##*/}-$2
  cc1_dump "$file"
  cp -- "$LBA_GATE_OUT/$file.ax" "$1/$2.ax"
}

# cc4_reply <probe> <step> waits for the line of one step. No line is a note, and the
# verdict names the step.
cc4_reply() {
  cc2_step_line "$LBA_GATE_OUT/$1.out" "$2" > /dev/null ||
    printf 'NOTE %s: no line of step %s in %s.out\n' "$CC4_TAG" "$2" "$1"
}

# cc4_keep <part folder> <probe> <stem> copies the list and the output of one probe.
cc4_keep() {
  cp -- "$LBA_GATE_OUT/$2.json" "$1/$3.json"
  cp -- "$LBA_GATE_OUT/$2.out" "$1/$3.out"
}

# cc4_stop ends the probes of a part. A probe that ended badly is a note, and the verdict
# judges its lines.
cc4_stop() {
  local rc=0
  cc2_probe_stop || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE %s: a probe of the part exited with %s\n' "$CC4_TAG" "$rc"
}

# cc4_started <audit> <bytes> <client> is true once the part has the audit start line of
# the wait_for of the client.
cc4_started() {
  cc4_since "$1" "$2" | grep -F "\"client\":\"$3\"" | grep -F '"tool":"wait_for"' | grep -qF '"event":"start"'
}

# cc4_open_waits waits for the start of both waits, then CC4_SETTLE more, so each request
# is open in the extension at the press.
cc4_open_waits() {
  local n=0
  until cc4_started "$1" "$2" "$CC4_A" && cc4_started "$1" "$2" "$CC4_B"; do
    [ "$n" -lt "$CC4_TRIES" ] || m1_fail "no audit start line of the wait_for of $CC4_A and $CC4_B"
    n=$((n + 1))
    sleep "$CC4_POLL"
  done
  sleep "$CC4_SETTLE"
}

# === The parts ===

# cc4_part <step folder> <part> <function> [args...] runs one part in a subshell with its
# own set -e, as m1_step runs a step, and with M1_NOTE in the part folder, so m1_fail
# writes fail.txt there. A failed part stops its probes by their trap, and the next part
# runs.
cc4_part() {
  local d=$1/$2 fn=$3 rc
  shift 3
  mkdir -p -- "$d"
  set +e
  (
    M1_NOTE=$d/fail.txt
    set -e
    "$fn" "$d" "$@"
  )
  rc=$?
  set -e
  [ "$rc" = 0 ] && return 0
  [ -s "$d/fail.txt" ] || printf 'the part exited with %s\n' "$rc" > "$d/fail.txt"
  printf 'NOTE %s %s: %s\n' "$CC4_TAG" "${d##*/}" "$(cat -- "$d/fail.txt")"
}

# cc4_bind <part folder> <profile> is the bind prompt of T18. browser_status first holds
# for the link, as in cc1_bind. The prompt opens at the end of the 15 s window of the call,
# in its own window, because the side panel is closed.
cc4_bind() {
  local name=cc4-$CC4_TAG-bind
  cc2_probe "$name" "$CC2_STATUS,$CC2_LAUNCH" --profile "$2" --client-name "$CC4_BIND"
  cc2_wait_button Confirm
  cc4_dump "$1" prompt
  cc1_shot "t18-prompt-$CC4_TAG"
  cc2_click Confirm
  cc4_reply "$name" 2
  cc4_stop
  cc4_keep "$1" "$name" bind
}

# cc4_sites <part folder> answers the site prompt of the test server for the parts after
# it (see the header). On Profile 2 the client cc4-allow opens the page, the step clicks
# "Always allow" at its prompt, and the client closes the tab. cc2_click waits out the
# press delay of the prompt page. On Default the seed of the frame runs on this Chrome.
cc4_sites() {
  local name=cc4-$CC4_TAG-allow
  if [ "$CC4_TAG" != noseed ]; then
    cc1_seed --pid
    return 0
  fi
  cc2_probe "$name" "$(cc4_allow_list)" --client-name "$CC4_ALLOW"
  cc2_click "Always allow"
  cc1_want_once "$name" 1 '(.tab_id|type) == "number"' "tab_open of $CC4_PAGE after Always allow"
  cc1_want_once "$name" 2 '.code == null' "tab_close of $CC4_ALLOW"
  cc4_stop
  cc4_keep "$1" "$name" allow
}

# cc4_shot_name <control> names the image of a part while stopped. The panel part of the
# seeded profile shows the panel in state A3.
cc4_shot_name() {
  if [ "$1:$CC4_TAG" = panel:seed ]; then
    printf 'a3-stopped'
  else
    printf 'cc4-%s-%s-stopped' "$CC4_TAG" "$1"
  fi
}

# cc4_control <part folder> <control> runs the claim with one control. The panel part
# opens the panel before the clients start, so no client has a tab then. The bar time
# runs from the end of the press, the image fills part of it, and the bar read comes
# after the read_page of each client, so a call that attached again shows its bar.
cc4_control() {
  local d=$1 ctl=$2 a=cc4-$CC4_TAG-$2-a b=cc4-$CC4_TAG-$2-b audit=$LBA_TEST_ROOT/state/audit.jsonl at pressed rc=0
  at=$(cc4_size "$audit")
  if [ "$ctl" = panel ]; then
    cc4_toolbar "" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
    [ "$rc" = 0 ] || m1_fail "uidrive press of the toolbar button exited with $rc"
    cc2_wait_button "Stop agent"
  fi
  cc2_probe "$a" "$(cc4_list "$d/a.go")" --client-name "$CC4_A"
  cc2_probe "$b" "$(cc4_list "$d/b.go")" --client-name "$CC4_B"
  cc1_want_once "$a" 1 '(.tab_id|type) == "number"' "tab_open of $CC4_A"
  cc1_want_once "$b" 1 '(.tab_id|type) == "number"' "tab_open of $CC4_B"
  cc4_open_waits "$audit" "$at"
  cc4_dump "$d" before
  cc4_press "$d" "$ctl"
  pressed=$SECONDS
  cc4_reply "$a" 3
  cc4_reply "$b" 3
  cc1_shot "$(cc4_shot_name "$ctl")"
  # SECONDS counts whole seconds, so this waits CC4_BAR_WAIT - 1 s at least.
  while [ $((SECONDS - pressed)) -lt "$CC4_BAR_WAIT" ]; do sleep 0.2; done
  cc4_dump "$d" bar
  cc4_resume "$d" "$ctl" "$CC4_A"
  : > "$d/a.go"
  : > "$d/b.go"
  cc4_reply "$a" 5
  cc4_reply "$b" 5
  cc4_stop
  cc4_keep "$d" "$a" a
  cc4_keep "$d" "$b" b
  cc4_since "$audit" "$at" > "$d/audit.jsonl"
}

# cc4_judge <part> <step folder> runs cc4verdict on the folder cc4, with its lines in
# verdict.txt of the step folder and its facts in verdict.err. It returns the exit of
# cc4verdict.
cc4_judge() { "$M1_BIN/cc4verdict" "$1" "$(cc4_dir)" > "$2/verdict.txt" 2> "$2/verdict.err"; }

# cc4_end_step <exit of cc4verdict> <step folder> ends a step by its verdict.
cc4_end_step() {
  case $1 in
    0) m1_note "cc4verdict: $(tr '\n' ' ' < "$2/verdict.err")Evidence: $2." ;;
    1 | 3) m1_fail "$(grep -v ' PASS$' "$2/verdict.txt" | tr '\n' ' ')" ;;
    *) m1_fail "cc4verdict exited with $1: $(cat -- "$2/verdict.txt" "$2/verdict.err")" ;;
  esac
}

# cc4_profile <tag> <profile> runs the parts of one profile on one Chrome.
cc4_profile() {
  local dir ctl rc=0
  CC4_TAG=$1
  dir=$(cc4_dir)/$1
  mkdir -p -- "$dir"
  cc2_unpair
  cc1_pin "$2"
  cc2_start "$2"
  cc1_ready
  cc4_part "$dir" bind cc4_bind "$2"
  cc4_part "$dir" sites cc4_sites
  for ctl in $CC4_CONTROLS; do
    cc4_part "$dir" "$ctl" cc4_control "$ctl"
  done
  m1_scratch stop
  cc4_judge "$1" "$dir" || rc=$?
  cc4_end_step "$rc" "$dir"
}

cc4_seed() { cc4_profile seed Default; }

# cc4_noseed sets up the profile with no seed. scratch setup ends its own Chrome. It is
# the first step, so only flagged setup runs came before its start (see the header).
cc4_noseed() {
  local id
  id=$(m1_scratch setup --ext "$LBA_GATE_OUT/ext-a" --profile "$CC4_NOSEED_PROFILE" --no-seed) ||
    m1_fail "scratch setup --no-seed failed for $CC4_NOSEED_PROFILE"
  [ "$id" = "$CC2_EXT_ID" ] || m1_fail "extension ID $id in $CC4_NOSEED_PROFILE, want $CC2_EXT_ID"
  cc4_profile noseed "$CC4_NOSEED_PROFILE"
}

# cc4_t18 judges T18 from the folders of both profile steps, with its verdict file in the
# folder t18. It starts no Chrome.
cc4_t18() {
  local dir rc=0
  CC4_TAG=t18
  dir=$(cc4_dir)/t18
  mkdir -p -- "$dir"
  cc4_judge t18 "$dir" || rc=$?
  cc4_end_step "$rc" "$dir"
}

# cc4_downs <log> prints the count of mousedown reports of buttons.html in the log, 0 for
# no log. The page puts page and ev first in each report (test/README.md).
cc4_downs() {
  if [ -f "$1" ]; then
    grep -cF 'page=buttons&ev=mousedown' "$1" || true
  else
    printf '0\n'
  fi
}

# cc4_down <log> <count> waits for one more mousedown report than count. The press of a
# drag lasts about 150 ms, so each poll runs one grep, not a pipeline, and no sleep, which
# alone costs about 18 ms.
cc4_down() {
  local n=0
  until [ "$(cc4_downs "$1")" -gt "$2" ]; do
    [ "$n" -lt "$CC4_DOWN_TRIES" ] || return 1
    n=$((n + 1))
  done
}

# cc4_try <try folder> <n> is one try of UC34: a drag, and the shortcut as soon as the
# page reports the press of the drag. The menu resumes, so the next try can run. key.txt
# marks that the Stop went out: a failure after it ends the tries, because the agent can
# stay stopped, and a failure before it lets the next try run.
cc4_try() {
  local d=$1 name=cc4-press-$2 log=$LBA_GATE_OUT/server.log at downs
  cc2_probe "$name" "$(cc4_press_list "$d/go")" --client-name "$CC4_PRESS"
  cc1_want_once "$name" 1 '(.tab_id|type) == "number"' "tab_open of $CC4_PAGE"
  at=$(cc4_size "$log")
  downs=$(cc4_downs "$log")
  cc4_front
  : > "$d/go"
  cc4_down "$log" "$downs" || m1_fail "no mousedown report of the drag on $CC4_PAGE"
  cc4_key
  : > "$d/key.txt"
  cc4_reply "$name" 3
  cc4_resume "$d" menu "$CC4_PRESS"
  cc4_stop
  # The stopped answer does not wait for the fetch of the page that reports the release,
  # so the log is read after Resume, when that report has reached the server.
  cc4_since "$log" "$at" > "$d/server.log"
  cc4_keep "$d" "$name" drag
}

# cc4_uc34 runs the tries of UC34 on one Chrome of Default, until one is conclusive.
cc4_uc34() {
  local dir n=1 rc=3
  CC4_TAG=uc34
  dir=$(cc4_dir)/uc34
  mkdir -p -- "$dir"
  cc1_pin Default
  cc2_start Default
  cc1_ready
  while [ "$rc" = 3 ] && [ "$n" -le "$CC4_PRESS_TRIES" ]; do
    cc4_part "$dir" "try-$n" cc4_try "$n"
    rc=0
    cc4_judge uc34 "$dir" || rc=$?
    n=$((n + 1))
  done
  m1_scratch stop
  cc4_end_step "$rc" "$dir"
}

# cc4_steps runs the steps in the order of the header, which says why. The output folder
# outlives a run, so the folder cc4 goes before the first step, and cc4_line never reads
# a verdict of an earlier run.
cc4_steps() {
  if [ "$M1_DRY" = 1 ]; then
    cc4_calls
  else
    rm -rf -- "$(cc4_dir)"
  fi
  m1_step CC4-noseed "Each of the three stop controls ends two open waits with stopped, holds the next call, and Resume lets it go on, on $CC4_NOSEED_PROFILE with no seed at the first normal start of the home, while the bar of the session restore holds the debugger bar back, after the bind prompt in its own window with the panel closed (T18)" cc4_noseed
  [ "$M1_DRY" = 0 ] || cc1_seed --pid # The SEED line of the part sites of CC4-seed.
  m1_step CC4-seed "The same on Default with the seed, where the debugger bar shows" cc4_seed
  m1_step T18 "Judged from the folders of both profile steps, with no Chrome: the bind prompt in its own window with the panel closed, each control part on both profiles, and on $CC4_NOSEED_PROFILE no debugger bar before each press" cc4_t18
  m1_step UC34 "A Stop during the press of a drag on $CC4_PAGE leaves no button down" cc4_uc34
}

# cc4_main turns GATE_DRY_RUN=1 into --dry-run. A real run arms m1_at_exit first, so a
# stop before m1_main arms it still ends with the claim lines. An empty first argument is
# a real run in m1_main, so it counts as no argument here too.
cc4_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  [ -n "${1:-}" ] || trap m1_at_exit EXIT
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || cc4_main "$@"

#!/bin/bash
# The CC3 chain script: frames and new tabs (chain claim CC3, T22P, UC17, UC7, UC18). Gate
# step G1 drives a real scratch Chrome with it, and no person acts (spec 17.1, "Gate
# runs"). test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2/cc3.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2/cc3.sh
#
# Claim: an act reaches a field in a frame from another site, and a popup that an act
# opens joins the agent tab set and keeps its opener. A tab that a click of the page opens
# from an agent tab more than 10 s after the last act leaves the agent group (#227).
# Entry: read_page on m2/frame_top.html, then act {"tab_id": T, "action": "type", "ref":
# <read item 0, Frame name>, "text": "LBA-FRAME-1"}, the minimal payload, on the field of the
# localhost frame. Then act click on Open popup of m2/popup_open.html, and act click on the
# target=_blank link New tab of m2/blank.html, each in the first tab. After the last call,
# more than 10 s after the link click, uidrive click-on clicks the row of the first tab and
# then its target=_blank link New tab with opener: the late click, as a person would.
# Exit: the read_page item Frame name has frame f1. The server log has
# page=frame_inner&ev=input&id=frame-name&v=LBA-FRAME-1 from the host localhost:<port>.
# The popup click result has new_tab N, tab_list lists N, and N is in a window of its
# own, whose AX title names the group agent · cc3-frames. The server log has
# page=popup_open&ev=opener from the first tab. The link click result has new_tab N2,
# tab_list lists N2, and N2 is in the agent group of the window of the first tab. The
# server log has page=nav_target&ev=load&v=blank-opener, and in late.ax the window of the
# first tab has two tabs LBA nav_target, and only N2 shows the label of the group.
# Broken looks like: the text reaches the top page or nothing. Or the popup or the new
# tab is not in tab_list. Or the opener message does not arrive. Or the tab of the late
# click stays in the agent group, out of the set.
#
# One client runs one list in the background, so it stays alive while the shell reads the
# windows: a client that exits leaves its groups disconnected (D22). After the popup
# click, the list waits for popup.go. The shell first waits for the opener report in the
# server log, because the navigate to blank.html ends popup_open.html, and then takes the
# image of the popup window. After the last call (browser_status), the shell saves the
# whole AX tree as windows.ax, then ends the client. tab_list has no window (spec 17.1),
# so cc3verdict reads the windows from the group items of browser_status, one for each
# window of the client, and from windows.ax. Then, while the client still runs, the shell
# makes the late click (cc3_late) and saves the whole tree again as late.ax.
#
# Notes for G1 (record them):
# - The follow rule (#136, #202): webNavigation.onCreatedNavigationTarget whose source is an
#   agent tab, plus an open or recent (< 10 s) act or navigate on that source. I10 saw each
#   new tab active, with the focus on its window.
# - Shown live (#202, 2026-11-20, Chrome 158.0.8127.36): the openerTabId of the tab of the
#   target=_blank link is the active tab of the window (the start tab of the scratch
#   Chrome), not the agent tab in the back, and Chrome puts the tab after that opener, in
#   the agent group. The navigation target names the agent tab as its source.
# - Shown live (#201, 2026-11-20, Chrome 158.0.8127.36): the type into the frame answered
#   ok, and its aim sends Page.getLayoutMetrics in the out-of-process frame session and
#   reads the frameId of DOM.describeNode for the owner of the cross-site frame (#131).
# - Not tested live (#175): the AX state focused on an <iframe> owner. The type here takes
#   a ref, so it does not walk the focus; a key with no target would.
# - Known limit (#164): a same-process frame that loaded before the attach of its session
#   is not read. frame_top.html has a cross-site frame, which has its own session.
# - Shown live (G1 and #201, 2026-11-20, Chrome 158.0.8127.36): the AXWindow title of the
#   popup window is "LBA popup - Part of group agent · cc3-frames - Google Chrome - <profile>",
#   and a tab row in a group reads "<page title> - Part of group agent · cc3-frames". The
#   popup window has no tab strip, so cc3verdict proves the group label of the popup from
#   that title in windows.ax (#202).
# - The tab of the late click (#227, spec 17.3, New tabs, decision of 2026-11-21): Chrome puts a
#   target=_blank tab in the group of its source tab (I10, #202), and the follow rule does
#   not take a tab more than 10 s after the last act, so the extension ungroups it. In the
#   G1 run on 55c097d, the popup window had the frame 0,30,480,426 and the row of the first
#   tab 747,52,256,41, so a click on that row lands on the main window and brings it over
#   the popup before the click on the link at the top left of the page.
# - The image cc3-popup-group.png is the front window of the scratch Chrome after the
#   popup click and the opener report, which is the popup window when the popup took the
#   focus (I10). The second subagent judges it for T22P: the popup in a window of its
#   own. It cannot show the group, so its criterion does not name it.
#
# A real run prints the lines of the frame (PREREQ, PASS or FAIL for CC3 and END, NOTE),
# and last one line, CC3 PASS or CC3 FAIL <reason>. It exits 0 only with CC3 PASS, which
# needs CC3 and END to pass: END is the proof that the real Chrome stayed untouched. A
# run that stops before step CC3 prints FAIL prereq, then CC3 FAIL. The tool cc3verdict
# judges the evidence folder $LBA_GATE_OUT/cc3: the call list, the probe output, the
# lines that the run added to the server log, windows.ax, and late.ax.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of the client, the SEED line of the seed in the step, and the STEP lines. It
# runs no tool and prints no CC3 line.
# The list shows <port> and <out> for the values of a run, and a real run adds the last
# wait of cc2_probe. Bad usage exits 2 with no CC3 line.
#
# make acceptance-m2 runs it as a step of G1, after the rows of m2_chrome.sh. A run of
# this chain alone needs the hold of the display (test/gate/README.md, Display hold), and
# then:
#   make gate-preflight gate-run-tools
#   M1_BIN=$PWD/test/gate/bin test/acceptance/m2/cc3.sh
#
# M1_BIN  As in m1_chrome.sh. It also needs cc3verdict, which make gate-run-tools builds.
#
# This is the section cc3 of the frame in test/acceptance/m1_chrome.sh, so all safety
# code stays there: the one uidrive caller, the pid rule, soft failures, END, and the
# lock read. Bash 3.2: this script uses no arrays.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/../m1_chrome.sh"

M1_SECTIONS=cc3
M1_SOFT=1 # A failed CC3 stops its own Chrome, and END still runs.
M1_NOTE_MAX=800

CC3_CLIENT=cc3-frames # m2.CC3Client, and the name of its probe: $LBA_GATE_OUT/cc3-frames.json, .out, and .done.
CC3_POPUP_STEP=7      # The click on Open popup, before the wait for popup.go.
CC3_LAST_STEP=13      # browser_status, the last call before the wait of cc2_probe.
# The tests lower these two by text, so each keeps its exact form.
CC3_POLL=0.25
CC3_TRIES=40 # CC3_POLL apart: about 10 s for the opener report.
# The waits of cc2_step_line, 70 s each, for one step: 350 s is above the 7 calls of 40 s
# before the popup click, so the image never comes before the click has its line.
CC3_REPLY_TRIES=5
# The late click (#227). The tests lower CC3_LATE and CC3_SETTLE by text, so each keeps its exact form.
CC3_LATE=11 # s after the last call, so the last act on the first tab is more than FOLLOW_MS (10 s) before.
CC3_SETTLE=1 # s for the ungroup and the tab strip after the load report of the tab.
CC3_FIRST_TITLE='LBA blank' # The title of the first tab, m2.cc3FirstTitle.
CC3_LATE_LINK='New tab with opener' # The target=_blank link of m2/blank.html that the late click clicks.
CC3_LATE_LOAD='page=nav_target&ev=load&v=blank-opener' # m2.cc3LateLoad.
CC3_DIR=     # The evidence folder of cc3verdict.
CC3_STEP=    # PASS or FAIL of step CC3, and its reason.
CC3_WHY=
CC3_END= # PASS or FAIL of END, and its reason.
CC3_END_WHY=

# cc3_line prints the one line of the claim. CC3 PASS needs END too.
cc3_line() {
  if [ "$CC3_STEP" = PASS ] && [ "$CC3_END" = PASS ]; then
    printf 'CC3 PASS\n'
  elif [ "$CC3_STEP" != PASS ]; then
    printf 'CC3 FAIL %s\n' "${CC3_WHY:-the run stopped before step CC3, see the FAIL line above}"
  else
    printf 'CC3 FAIL END: %s\n' "${CC3_END_WHY:-it did not run}"
  fi
}

# m1_row replaces the row of the frame, and m1_step is its only caller. It keeps the
# results for cc3_line and writes no M1.md, because C17 owns the table of M2.1.
m1_row() {
  case $1 in
    CC3)
      CC3_STEP=$2
      CC3_WHY=$3
      ;;
    END)
      CC3_END=$2
      CC3_END_WHY=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the CC3 line is the last line.
m1_at_exit() {
  cc2_server_stop
  cc3_line
}

# cc3_prereqs prints the tool of this section in both modes. A real run checks it before
# any Chrome starts.
cc3_prereqs() {
  printf 'PREREQ tool cc3verdict: in M1_BIN, from make gate-run-tools\n'
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || [ -x "$M1_BIN/cc3verdict" ] || {
    CC3_WHY=$(m1_scrub "no tool $M1_BIN/cc3verdict: run make gate-run-tools")
    m1_fail "$CC3_WHY"
  }
}

# === The calls ===
# Each step that cc3verdict judges has a save name, the names of verdict_cc3.go, and the
# verdict finds the step by it. A read or a find saves the result whose ref the act after
# it takes.
# 40 s is above the 35 s wait of the daemon, so a timeout comes back as a block.

# cc3_call <tool> <args after tab_id> <save> prints one call on the first tab.
cc3_call() { printf '{"call":"%s","args":{"tab_id":"$tab.tab_id",%s},"timeout":"40s","save":"%s"}' "$1" "$2" "$3"; }

cc3_nav() { cc3_call navigate "\"url\":\"$(cc1_page "$1")\"" "$2"; }

cc3_find() { cc3_call find "\"query\":\"$1\"" "$2"; }

# cc3_click <save of the find> <save> clicks the first match of a find: the minimal
# payload, tab_id, action, and ref.
cc3_click() { cc3_call act "\"action\":\"click\",\"ref\":\"\$$1.page.matches.0.ref\"" "$2"; }

# cc3_list prints the calls of the client, all on the first tab. Step CC3_POPUP_STEP is
# the popup click, and the wait for popup.go after it holds the navigate to blank.html.
# The type takes item 0 of the interactive read, the textbox Frame name, by its index, as
# the rows of m2_chrome.sh do, and cc3verdict checks that item: match 0 of the find of
# Frame name is the StaticText of its label (#201). That find stays, unjudged, so the step
# numbers hold for #202. The first match of New tab is the link New tab, which has no
# rel=opener (I10 followed both links). tab_list has no args, and browser_status, step
# CC3_LAST_STEP, comes last.
cc3_list() {
  printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"40s","save":"tab"}' "$(cc1_page m2/frame_top.html)"
  printf ',%s' \
    "$(cc3_call read_page '"filter":"interactive"' frame_read)" "$(cc3_find 'Frame name' frame_find)" \
    "$(cc3_call act '"action":"type","ref":"$frame_read.page.items.0.ref","text":"LBA-FRAME-1"' frame_type)" \
    "$(cc3_nav m2/popup_open.html popup_nav)" "$(cc3_find 'Open popup' popup_find)" "$(cc3_click popup_find popup_click)" \
    "{\"wait_file\":\"$LBA_GATE_OUT/cc3/popup.go\",\"timeout\":\"120s\"}" \
    "$(cc3_nav m2/blank.html link_nav)" "$(cc3_find 'New tab' link_find)" "$(cc3_click link_find link_click)" \
    '{"call":"tab_list","timeout":"40s","save":"tabs"}' '{"call":"browser_status","timeout":"40s","save":"status"}'
}

# cc3_calls prints the calls of the client in a dry run. The locals reach the builders by
# dynamic scope, as in cc5_calls.
cc3_calls() {
  local CC2_PORT='<port>' LBA_GATE_OUT='<out>'
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$CC3_CLIENT" "$CC3_CLIENT" "$(cc3_list)"
}

# === The run ===

# cc3_size prints the size of a file in bytes, 0 for no file.
cc3_size() {
  if [ -f "$1" ]; then
    wc -c < "$1" | tr -d ' '
  else
    printf '0\n'
  fi
}

# cc3_since <file> <bytes> prints the part of a file after its first bytes: the lines
# that this run added. The server log outlives a step, so a line of an earlier step is no
# evidence of this one.
cc3_since() {
  [ -f "$1" ] || return 0
  tail -c "+$(($2 + 1))" -- "$1"
}

# cc3_reply <step> waits for the line of one step. The probe prints a line for each call
# by its limit, also no_reply, so each wait ends with a line unless the probe ended. No
# line is a note, and the verdict names the step.
cc3_reply() {
  local n=0 rc=1
  while [ "$rc" = 1 ] && [ "$n" -lt "$CC3_REPLY_TRIES" ]; do
    rc=0
    cc2_step_line "$LBA_GATE_OUT/$CC3_CLIENT.out" "$1" > /dev/null || rc=$?
    n=$((n + 1))
  done
  [ "$rc" = 0 ] || printf 'NOTE CC3: no line of step %s in %s.out\n' "$1" "$CC3_CLIENT"
}

# cc3_report <log> <bytes> <report> <what> waits for a report in the lines that the run
# added: the opener report of popup_open.html, or the load report of the tab of the late
# click. This is a sync point and no check: the verdict parses the log. A miss is a
# note, and the verdict names it.
cc3_report() {
  local n=0
  until cc3_since "$1" "$2" | grep -qF -- "$3"; do
    if [ "$n" -ge "$CC3_TRIES" ]; then
      printf 'NOTE CC3: no %s in the server log after %s polls\n' "$4" "$CC3_TRIES"
      return 0
    fi
    n=$((n + 1))
    sleep "$CC3_POLL"
  done
}

# cc3_late <log> <bytes> makes the late click after the last call (#227). CC3_LATE puts the
# clicks more than FOLLOW_MS after the last act on the first tab. A click on the row of the
# first tab brings its window to the front and shows the tab, and a click on the link opens
# a tab that Chrome puts in the agent group, which the rule of New tabs does not take. The
# shell waits for the load report of that tab and CC3_SETTLE, and then saves the whole tree
# as late.ax. cc2_click brings the scratch Chrome to the front when another app is there.
cc3_late() {
  sleep "$CC3_LATE"
  cc2_click "$CC3_FIRST_TITLE" AXRadioButton
  cc2_click "$CC3_LATE_LINK" AXLink
  cc3_report "$1" "$2" "$CC3_LATE_LOAD" "load report of the tab of the late click"
  sleep "$CC3_SETTLE"
  cc3_dump late
}

# cc3_dump <name> saves the whole tree as $LBA_GATE_OUT/cc3-<name>.ax and copies it to the
# evidence folder as <name>.ax.
cc3_dump() {
  cc1_dump "cc3-$1"
  cp -- "$LBA_GATE_OUT/cc3-$1.ax" "$CC3_DIR/$1.ax"
}

# cc3_stop ends the probe. A probe that ended badly is a note, and the verdict judges its
# lines.
cc3_stop() {
  local rc=0
  cc2_probe_stop || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE CC3: the probe exited with %s, see %s.out\n' "$rc" "$CC3_CLIENT"
}

# cc3_note prints the note of a PASS. The tabs come from the stderr of cc3verdict, so the
# note shows the tabs that the verdict judged.
cc3_note() {
  printf 'The type reached Frame name of the localhost frame f1. cc3verdict: %s. ' "$(cat -- "$CC3_DIR/verdict.err")"
  printf 'The popup and the new tab are in tab_list, the popup in a window of its own whose AX title names the group %s, and the opener report arrived. ' "agent · $CC3_CLIENT"
  printf 'The tab that the late click opened from the first tab %s s after the last call is out of the agent group in late.ax. ' "$CC3_LATE"
  printf 'Image for the second subagent: cc3-popup-group.png. Evidence: %s.' "$CC3_DIR"
}

# The step. The output folder outlives a run, so the evidence and the image of an earlier
# run go first. The run has no record, so the seed of the site answers runs on the Chrome
# of the step (cc1_seed --pid, #264), before the mark of the server log. It answers for the
# localhost frame of frame_top.html too.
cc3_run() {
  local log=$LBA_GATE_OUT/server.log at line rc=0
  CC3_DIR=${LBA_GATE_OUT:?}/cc3
  rm -rf -- "$CC3_DIR"
  rm -f -- "$LBA_GATE_OUT/cc3-popup-group.png" "$LBA_GATE_OUT/cc3-windows.ax" "$LBA_GATE_OUT/cc3-late.ax"
  mkdir -- "$CC3_DIR"
  cc2_start Default
  cc1_ready
  cc1_seed --pid
  at=$(cc3_size "$log")
  cc2_probe "$CC3_CLIENT" "$(cc3_list)" --client-name "$CC3_CLIENT"
  cc3_reply "$CC3_POPUP_STEP"
  cc3_report "$log" "$at" 'page=popup_open&ev=opener' 'opener report'
  cc1_shot cc3-popup-group
  : > "$CC3_DIR/popup.go"
  cc3_reply "$CC3_LAST_STEP"
  cc3_dump windows
  cc3_late "$log" "$at"
  cc3_stop
  cp -- "$LBA_GATE_OUT/$CC3_CLIENT.json" "$CC3_DIR/calls.json"
  cp -- "$LBA_GATE_OUT/$CC3_CLIENT.out" "$CC3_DIR/probe.out"
  cc3_since "$log" "$at" > "$CC3_DIR/server.log"
  m1_scratch stop
  line=$("$M1_BIN/cc3verdict" "$CC3_DIR" 2> "$CC3_DIR/verdict.err") || rc=$?
  case "$rc:$line" in
    '0:CC3 PASS') m1_note "$(cc3_note)" ;;
    '1:CC3 FAIL '*) m1_fail "${line#CC3 FAIL }" ;;
    *) m1_fail "cc3verdict exited with $rc: $line $(cat -- "$CC3_DIR/verdict.err")" ;;
  esac
}

cc3_steps() {
  if [ "$M1_DRY" = 1 ]; then
    cc3_calls
    cc1_seed --pid # The SEED line of the seed in cc3_run.
  fi
  m1_step CC3 "An act types into the field of a frame from another site, a popup and a new tab that an act opens join the agent tab set, and a tab that a late click opens leaves the agent group" cc3_run
}

# cc3_main turns GATE_DRY_RUN=1 into --dry-run. A real run arms cc3_line first, so a stop
# before m1_main arms m1_at_exit still ends with the CC3 line. An empty first argument is
# a real run in m1_main, so it counts as no argument here too.
cc3_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  [ -n "${1:-}" ] || trap cc3_line EXIT
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || cc3_main "$@"

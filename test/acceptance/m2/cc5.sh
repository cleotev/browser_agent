#!/bin/bash
# The CC5 chain script: group loss and orphans (chain claim CC5, T5, UC29). Gate step G2
# drives a real scratch Chrome with it, and no person acts (spec 17.1, "Gate runs").
# test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2/cc5.sh [--dry-run]
#
# Claim: the client learns of a group that the person closed, and the person sees the
# group of an exited client as disconnected.
# Entry: uidrive closes the agent group of client A (the UC15-GROUP route of G3). A calls
# tab_list {}. Client B closes its stdin. The press of the header adds --outer
# (cc5_header; test/gate/README.md, The group header on Chrome 158).
# Exit: the tab_list result of A has events[0] group_lost with the closed tab_ids. The
# group title of B reads disconnected · <name of B> (an AX read), and its tab is still
# open. Broken looks like events: [], or the title of B stays agent · <name of B>.
#
# A real run prints the lines of the frame (PREREQ, PASS or FAIL for CC5 and END), and
# last one line, CC5 PASS or CC5 FAIL <reason>. It exits 0 only with CC5 PASS, which
# needs CC5 and END to pass: END is the proof that the real Chrome stayed untouched. A
# run that stops before step CC5 prints FAIL prereq, then CC5 FAIL. The tool cc5verdict
# judges the evidence in $LBA_GATE_OUT, and the images there are for the image judge.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of each client, the SEED line of the seed in the step, and the STEP lines. It
# runs no tool and prints no CC5 line.
# The lists show <port> and <out> for the values of a run, and a real run adds the last
# wait of cc2_probe to each. Bad usage exits 2 with no CC5 line.
#
# make acceptance-m2-lifecycle runs it as a step of G2, after the rows of m2_lifecycle.sh.
# A run of this chain alone needs the hold of the display (test/gate/README.md, Display
# hold), and then:
#   make gate-preflight gate-run-tools
#   M1_BIN=$PWD/test/gate/bin test/acceptance/m2/cc5.sh
#
# M1_BIN  As in m1_chrome.sh. It also needs cc5verdict, which make gate-run-tools builds.
#
# This is the section cc5 of the frame in test/acceptance/m1_chrome.sh, so all safety
# code stays there: the one uidrive caller, the pid rule, soft failures, END, and the
# lock read. Bash 3.2: this script uses no arrays.

. "$(dirname "${BASH_SOURCE[0]}")/../m1_chrome.sh"

M1_SECTIONS=cc5
M1_SOFT=1 # A failed CC5 stops its own Chrome, and END still runs.
M1_NOTE_MAX=800

CC5_A=cc5-alpha
CC5_B=cc5-bravo
CC5_ITEM="Close group" # Its title also shows the shortcut, so this is a prefix.
# The tests lower these two by text, so each keeps its exact form.
CC5_POLL=0.5
CC5_BATCH_WAIT=1 # Past LOST_BATCH_MS of extension/src/group_lost.ts and the relay.
# 20 tries, CC5_POLL apart, for the route and for each read of a title. Each uidrive read
# waits 1.5 s before its walk, and a try of cc5_a_gone can make five reads, so this is no
# fixed time: a check can take 40 s, and the route up to about 150 s.
CC5_TRIES=20
CC5_STEP= # PASS or FAIL of step CC5, and its reason.
CC5_WHY=
CC5_END= # PASS or FAIL of END, and its reason.
CC5_END_WHY=
CC5_ROUTE= # How the bubble of the header opened, or where the route stopped.
CC5_X=     # The centre of a header row, and the front window, in screen points.
CC5_Y=
CC5_WIN_X=
CC5_WIN_Y=

# cc5_line prints the one line of the claim. CC5 PASS needs END too.
cc5_line() {
  if [ "$CC5_STEP" = PASS ] && [ "$CC5_END" = PASS ]; then
    printf 'CC5 PASS\n'
  elif [ "$CC5_STEP" != PASS ]; then
    printf 'CC5 FAIL %s\n' "${CC5_WHY:-the run stopped before step CC5, see the FAIL line above}"
  else
    printf 'CC5 FAIL END: %s\n' "${CC5_END_WHY:-it did not run}"
  fi
}

# m1_row replaces the row of the frame, and m1_step is its only caller. It keeps the
# results for cc5_line and writes no M1.md, because C17 owns the table of M2.1.
m1_row() {
  case $1 in
    CC5)
      CC5_STEP=$2
      CC5_WHY=$3
      ;;
    END)
      CC5_END=$2
      CC5_END_WHY=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the CC5 line is the last line.
m1_at_exit() {
  cc2_server_stop
  cc5_line
}

# cc5_prereqs prints the tool of this section in both modes. A real run checks it before
# any Chrome starts.
cc5_prereqs() {
  printf 'PREREQ tool cc5verdict: in M1_BIN, from make gate-run-tools\n'
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || [ -x "$M1_BIN/cc5verdict" ] || {
    CC5_WHY="no tool $M1_BIN/cc5verdict: run make gate-run-tools"
    m1_fail "$CC5_WHY"
  }
}

# cc5_open prints a tab_open of one test page. Each page has its own title.
cc5_open() { printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"30s"}' "$(cc1_page "$1")"; }

# The calls of A: two tabs, so the check of the ids also catches one event for each tab.
# The wait holds A until its group is closed. Its limit is above the read of B and the
# whole route (see CC5_TRIES). After a failed step, cc2_probe_stop ends A with a TERM
# when its wait for the .done file runs out. The tab_list has no args, the minimal
# payload of the claim.
cc5_list_a() {
  printf '%s,%s,{"wait_file":"%s","timeout":"300s"},%s' \
    "$(cc5_open state.html)" "$(cc5_open hidden.html)" "$LBA_GATE_OUT/cc5-a.go" "$CC1_LIST"
}

# The calls of B. cc2_probe adds a last wait, and its release ends the list, so the probe
# closes the stdin of lba mcp.
cc5_list_b() { cc5_open text.html; }

# cc5_calls prints the calls of each client in a dry run. The locals reach the builders by
# dynamic scope, as in cc1_block.
cc5_calls() {
  local CC2_PORT='<port>' LBA_GATE_OUT='<out>'
  printf 'CALLS cc5-a: lba mcp --client-name %s: [%s]\n' "$CC5_A" "$(cc5_list_a)"
  printf 'CALLS cc5-b: lba mcp --client-name %s: [%s]\n' "$CC5_B" "$(cc5_list_b)"
}

# === The route ===
# The UC15-GROUP route of m1_lifecycle.sh, on cc2_ui. Each helper runs in a condition,
# where set -e is off, so each returns its status.

# cc5_absent <select...> is true only for a no match on a tree with a window. A tool error
# or a dark tree (see CC1_DARK_ROWS) is no evidence that a row is gone.
cc5_absent() {
  local err=$LBA_GATE_OUT/cc5-seen.err rc=0 nodes
  cc2_ui list "$@" > /dev/null 2> "$err" || rc=$?
  cat -- "$err" >> "$LBA_GATE_OUT/uidrive.log"
  [ "$rc" = 4 ] || return 1
  nodes=$(sed -n 's/^uidrive: no match in \([0-9][0-9]*\) nodes$/\1/p' "$err")
  [ -n "$nodes" ] && [ "$nodes" -gt "$CC1_DARK_ROWS" ]
}

# The role of a tab in the strip is unverified, so a tab is gone only in both roles.
cc5_tab_absent() { cc5_absent --role AXRadioButton --name "$1" && cc5_absent --role AXTab --name "$1"; }

# cc5_a_gone <name> is the proof of the route: both tabs of A and the header of the client
# left the strip. CC7 closes its own group with the same two pages.
cc5_a_gone() {
  cc5_tab_absent "LBA state" && cc5_tab_absent "LBA hidden" && cc5_absent --role AXTabGroup --contains "$1"
}

# cc5_until <command...> runs a check up to CC5_TRIES times, CC5_POLL seconds apart.
cc5_until() {
  local n=1
  until "$@"; do
    [ "$n" -lt "$CC5_TRIES" ] || return 1
    n=$((n + 1))
    sleep "$CC5_POLL"
  done
}

# cc5_menu_has reads the item of the open bubble. A stale bubble could pass it, so it only
# says that the press may go on, and the effect is the proof.
cc5_menu_has() { cc2_ui list --role AXButton --name "$CC5_ITEM" > /dev/null 2>> "$LBA_GATE_OUT/uidrive.log"; }

# cc5_center sets CC5_X and CC5_Y to the centre of the frame of a list row.
cc5_center() {
  local box x y w h
  box=${1##* frame=}
  [ "$box" != "$1" ] || return 1
  IFS=, read -r x y w h <<< "$box"
  CC5_X=$((x + w / 2))
  CC5_Y=$((y + h / 2))
}

# cc5_word <line> <key> prints the whole part of one value of a line of uidrive windows.
cc5_word() {
  local value
  value=${1#* $2=}
  value=${value%% *}
  printf '%s\n' "${value%%.*}"
}

# cc5_window_box sets CC5_WIN_X and CC5_WIN_Y from the front window.
cc5_window_box() {
  local rows=$LBA_GATE_OUT/cc5-windows.txt line
  cc2_ui windows > "$rows" 2>> "$LBA_GATE_OUT/uidrive.log" || return 1
  line=$(grep -m 1 'layer=0 onscreen=true' "$rows") || return 1
  CC5_WIN_X=$(cc5_word "$line" x)
  CC5_WIN_Y=$(cc5_word "$line" y)
}

# cc5_header <verb> <name> [flag...] runs one uidrive verb on the header of the group of a
# client. On Chrome 158 a press with no --outer stops with 2 matches, because the header
# has a copy inside it (test/gate/README.md, The group header on Chrome 158). UC36 of
# m2_lifecycle.sh reaches it through cc5_show_menu, and cc7.sh through cc5_close_group and
# cc7_drag.
cc5_header() {
  local verb=$1 name=$2
  shift 2
  cc2_ui "$verb" --role AXTabGroup --contains "$name" --outer "$@"
}

# cc5_stopped <text> adds where the route stopped to CC5_ROUTE, and fails.
cc5_stopped() {
  CC5_ROUTE="$CC5_ROUTE: $1"
  return 1
}

# cc5_show_menu <name> opens the bubble of a group header. AXShowMenu gave AXError -25204
# on G3 runs and the bubble opened all the same, so exit 0 and 1 both go on to look for
# the item. The fallback is a right click at the centre of the header, in window points.
# Each way out sets CC5_ROUTE, so the reason of a failed route is never empty.
cc5_show_menu() {
  local rc=0 row log=$LBA_GATE_OUT/uidrive.log
  cc5_header press "$1" --action AXShowMenu >> "$log" 2>&1 || rc=$?
  CC5_ROUTE="AXShowMenu exited $rc"
  case $rc in
    0 | 1) ;;
    *) return "$rc" ;;
  esac
  if cc5_menu_has; then
    return 0
  fi
  CC5_ROUTE="$CC5_ROUTE, then a right click"
  row=$(cc5_header list "$1" 2>> "$log" | head -n 1)
  cc5_center "$row" || cc5_stopped "no frame in the header row" || return
  cc2_activate || cc5_stopped "uidrive activate exited $?" || return
  cc5_window_box || cc5_stopped "no front window" || return
  cc2_ui click "$((CC5_X - CC5_WIN_X))" "$((CC5_Y - CC5_WIN_Y))" --right >> "$log" 2>&1 ||
    cc5_stopped "uidrive click exited $?" || return
  cc5_menu_has || cc5_stopped "no $CC5_ITEM after it"
}

# cc5_close_group <name> closes the group of a client by its header. The exit of the press
# proves nothing either way, so the proof is that the tabs and the header left the strip.
# One close for each tab is no route: at the last close the tab stays, with the sheet
# "Close Tab and Delete Group?". Two items get no press, which is the rule of G3.
cc5_close_group() {
  local rc=0
  cc5_show_menu "$1" || return 1
  cc2_ui press --role AXButton --name "$CC5_ITEM" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  [ "$rc" = 0 ] || CC5_ROUTE="$CC5_ROUTE; the press of $CC5_ITEM exited $rc"
  if [ "$rc" = 5 ]; then
    cc2_ui list --role AXButton --name "$CC5_ITEM" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || true
  fi
  cc5_until cc5_a_gone "$1"
}

# === The reads ===

# cc5_header_has <name> <file> <text> reads the header of a group into file, and is true
# when the read has text.
cc5_header_has() {
  cc2_ui list --role AXTabGroup --contains "$1" > "$2" 2>> "$LBA_GATE_OUT/uidrive.log" || true
  grep -qF -- "$3" "$2"
}

# cc5_read_header <name> <file> <text> reads the header until it has text. It never fails,
# because the verdict judges the last read.
cc5_read_header() { cc5_until cc5_header_has "$1" "$LBA_GATE_OUT/$2.ax" "$3" || true; }

# cc5_read_tab <title> <file> reads a tab of the strip in each role, and keeps the last
# read. It never fails, as cc5_read_header.
cc5_read_tab() {
  local file=$LBA_GATE_OUT/$2.ax log=$LBA_GATE_OUT/uidrive.log
  cc2_ui list --role AXRadioButton --name "$1" > "$file" 2>> "$log" ||
    cc2_ui list --role AXTab --name "$1" > "$file" 2>> "$log" || true
}

# cc5_ended <name> is true once the probe printed its end line.
cc5_ended() { grep -q '^{"kind":"end"' "$LBA_GATE_OUT/$1.out"; }

# cc5_evidence <name> saves what uidrive sees when the route fails. It is best effort.
cc5_evidence() {
  cc1_save_ax "$1" || true
  cc2_ui windows > "$LBA_GATE_OUT/$1.windows" 2>> "$LBA_GATE_OUT/uidrive.log" || true
  cc2_ui shot "$LBA_GATE_OUT/$1.png" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || true
}

# cc5_note prints the note of a PASS: the facts that G2 records, then the images for the
# second subagent. It runs in $( ), so a failed read prints less.
cc5_note() {
  local events header tab
  events=$(cc1_field cc5-a 4 .events) || events=unread
  header=$(grep -m 1 'role=AXTabGroup' "$LBA_GATE_OUT/cc5-b-after.ax") || header=unread
  tab=$(grep -m 1 'role=' "$LBA_GATE_OUT/cc5-b-tab.ax") || tab=unread
  printf 'events of A: %s. Route: %s. Header of B after its exit: %s. Tab of B: %s. ' \
    "$events" "$CC5_ROUTE" "${header#* role=}" "${tab#* role=}"
  printf 'Images: uc29-disconnected-chip.png shows the chip of B with disconnected · %s, in the color of uc29-agent-chip-before.png, and no group of A.' "$CC5_B"
}

# The step. Both probes end before cc1_close, so they get no TERM. The output folder
# outlives a run, so the files of an earlier run go first. The run has no record, so the
# seed of the site answers runs on the Chrome of the step (cc1_seed --pid, #264). It closes
# each tab that it opens, so no group of it stays in the strip.
cc5_run() {
  local out=$LBA_GATE_OUT line rc=0
  rm -f -- "$out"/cc5-* "$out"/uc29-*.png
  cc2_start Default
  cc1_ready
  cc1_seed --pid
  cc2_probe cc5-a "$(cc5_list_a)" --client-name "$CC5_A"
  cc1_want_once cc5-a 1 '(.tab_id|type) == "number" and .page.title == "LBA state"' "tab_open state.html of A"
  cc1_want_once cc5-a 2 '(.tab_id|type) == "number" and .page.title == "LBA hidden"' "tab_open hidden.html of A"
  cc2_probe cc5-b "$(cc5_list_b)" --client-name "$CC5_B"
  cc1_want_once cc5-b 1 '(.tab_id|type) == "number" and .page.title == "LBA text"' "tab_open text.html of B"
  cc5_read_header "$CC5_B" cc5-b-before "agent · $CC5_B"
  cc1_shot uc29-agent-chip-before
  cc5_close_group "$CC5_A" || {
    cc5_evidence cc5-route-fail
    m1_fail "the header route did not close the group of $CC5_A ($CC5_ROUTE): a tab or the header is still in the strip, see cc5-route-fail.ax"
  }
  sleep "$CC5_BATCH_WAIT"
  : > "$out/cc5-a.go"
  cc1_block cc5-a 4 > /dev/null
  # The release of the last wait of each list (the .done file of cc2_probe) ends it, and
  # the probe closes the stdin of lba mcp: for B, this is the exit of the claim. The poll
  # of CC5_TRIES is above the 5 s exit wait of the probe.
  : > "$out/cc5-a.done"
  : > "$out/cc5-b.done"
  cc5_until cc5_ended cc5-a && cc5_until cc5_ended cc5-b ||
    m1_fail "no end line of a probe after its stdin close, see cc5-a.out and cc5-b.out"
  cc5_read_header "$CC5_B" cc5-b-after "disconnected · $CC5_B"
  cc5_read_tab "LBA text" cc5-b-tab
  cc1_dump cc5-window
  cc1_shot uc29-disconnected-chip
  cc1_close
  line=$("$M1_BIN/cc5verdict" "$out" "$CC5_B" 2> "$out/cc5-verdict.err") || rc=$?
  case $rc in
    0) m1_note "$(cc5_note)" ;;
    1) m1_fail "${line#CC5 FAIL }" ;;
    *) m1_fail "cc5verdict exited with $rc: $line $(cat -- "$out/cc5-verdict.err")" ;;
  esac
}

cc5_steps() {
  if [ "$M1_DRY" = 1 ]; then
    cc5_calls
    cc1_seed --pid # The SEED line of the seed in cc5_run.
  fi
  m1_step CC5 "uidrive closes the group of A, A's next tab_list starts with group_lost, and the group of B reads disconnected after B exits" cc5_run
}

# cc5_main turns GATE_DRY_RUN=1 into --dry-run. A real run arms cc5_line first, so a stop
# before m1_main arms m1_at_exit still ends with the CC5 line. An empty first argument is
# a real run in m1_main, so it counts as no argument here too.
cc5_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  [ -n "${1:-}" ] || trap cc5_line EXIT
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || cc5_main "$@"

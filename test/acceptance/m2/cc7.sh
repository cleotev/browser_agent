#!/bin/bash
# The CC7 chain script: lifecycle and teardown (chain claim CC7, with T5, UC29, UC34, and
# UC35). Gate step G2 drives a real scratch Chrome with it, and no person acts (spec 17.1,
# "Gate runs"). test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2/cc7.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2/cc7.sh
#
# Claim: after each way that control ends (a Cancel, a Stop and Resume, a group close, a
# port loss, a worker restart, a client exit, and an extension reload), the next call
# either works with full events or fails at once with the right code, and no group keeps
# a live title with no agent.
# Exit: the act after the Cancel returns debugger_detached once, and the next call has
# Page.enable and Target.setAutoAttach in its audit cdp list. After Resume, read_page
# returns dialog_open or items in time, and the confirm gets its answer. tab_list after the
# group close starts with group_lost, and the next tab_open gets a new group id. The group
# drag gives no group_lost, and tab_list does not change. After the port loss and the
# worker stop, an old tab id gives unknown_tab, and the titles read disconnected · . The
# new daemon gets a new agent · group. After the extension reload, no group has the title
# agent · with no live client.
# Broken looks like: a call hangs to the 30-second limit after a re-attach. Or a dialog
# after Resume gives no dialog result. Or a group keeps agent · <name> after its client is
# gone.
#
# One Chrome of Default, which scratch setup seeds, so the debugger bar shows, with the
# toolbar button pinned for the menu. The parts run in the order of the claim, each in
# its own folder of $LBA_GATE_OUT/cc7, and each with its own client cc7-<part>. A part
# that fails writes fail.txt in its folder, and the next part runs: a part after a Stop
# with no Resume then fails at its tab_open with stopped, and the first fail.txt names the
# cause.
#
# The flow plan, step by step. "probe" is the client of the part, and "uidrive" acts on the
# scratch Chrome by its pid (cc2_ui). Each wait of a list holds the probe until the script
# writes the go file of the part.
#   cancel  1 probe: tab_open m2/buttons.html, read_page, act click at 60,60 on the pad
#             (the attach, so the debugger bar shows).
#           2 uidrive: press --role AXButton --name cancel, the Cancel of the bar (the
#             select of m1_lifecycle.sh), retried until the bar shows. Then 1 s, past the
#             detach batch of 100 ms, so the event reaches the daemon.
#           3 probe: act click at 60,60 (debugger_detached, with the event once), then
#             read_page (the re-attach: Page.enable and Target.setAutoAttach in its cdp).
#   resume  1 probe: tab_open m2/dialog.html, find Ask, act click on its ref (the confirm
#             LBA-CONFIRM-1 opens).
#           2 uidrive: press --action AXShowMenu on the toolbar button, then press the
#             AXMenuItem "Stop agent" (cc4_menu, cc4_item). The confirm stays open.
#             browser_status until it reads stopped: true.
#           3 uidrive: the same with "Resume agent", and browser_status until it reads
#             no stopped.
#           4 probe: read_page, then act dialog {"accept": true}.
#           5 uidrive, only when act dialog returned dialog_open: activate, then press the
#             tab LBA dialog in the strip (AXRadioButton, or AXTab) and list --role AXButton
#             --name OK until OK shows, then press OK, the answer of the person (spec 17.3,
#             Dialogs, item 7). With no OK, the part saves no-ok.ax, no-ok.windows, and
#             no-ok.png in its folder, and fails.
#           6 probe: read_page (items, once the dialog is gone).
#   group   1 probe: tab_open state.html and hidden.html, browser_status (the group id).
#           2 uidrive: the header route of cc5.sh: press --role AXTabGroup --contains
#             cc7-group --outer --action AXShowMenu (cc5_header), or a right click at its
#             centre, then press the AXButton "Close group", until both tabs and the header
#             left the strip.
#           3 probe: tab_list (group_lost first), tab_open text.html, browser_status.
#   drag    1 probe: tab_open m2/empty.html, tab_list.
#           2 uidrive: activate, windows (saved), list --role AXTabGroup --contains
#             cc7-drag --outer (cc5_header) for the frame of the header, then drag from
#             its centre to the centre of the front window with --hold 1000: a tear-off
#             into a new window. Then windows again (saved).
#           3 probe: tab_list (no group_lost, the same tabs).
#   host    1 probe: tab_open text.html, read_page. uidrive: list the header (agent · ).
#           2 the TERM of the host that cc7_host_pid proves: the one child of the scratch
#             Chrome that is M1_BIN/lba (the PORT-CLOSE route of m1_lifecycle.sh). The port
#             closes in a live worker, so the extension runs its port_lost teardown.
#           3 browser_status until a new host links, then CC2_SETTLE. uidrive: list the
#             header until it reads disconnected · .
#           4 probe: read_page on the old tab (unknown_tab).
#   worker  1 probe: tab_open m2/buttons.html, find "Hold me". uidrive: list the header.
#           2 uidrive: activate, key cmd+n (a new window, so no key reaches a tab of an
#             agent), windows until the new window is in front, activate, type
#             chrome://serviceworker-internals, key return. Then list the
#             whole tree until a Stop button follows the row of the scope
#             chrome-extension://<id>/, and click-on --role AXButton --name Stop --index
#             <n> of that button (a web page, where a press fires no event). The session
#             store stays.
#           3 browser_status until a new host links (the alarm wakes the worker in 30 s at
#             most). uidrive: list the header until it reads disconnected · .
#           4 probe: act click on the ref of the old worker (unknown_tab, and no input
#             reaches the page: UC35).
#   client  1 probe A of cc7-client: tab_open text.html, browser_status. Then its list
#             ends, and the probe closes the stdin of lba mcp: the client exit.
#           2 uidrive: list the header until it reads disconnected · cc7-client.
#           3 probe B, a new daemon with the same name: tab_open text.html, browser_status
#             (a new group id). uidrive: list the headers until both agent · and
#             disconnected · cc7-client show.
#   reload  1 probe: tab_open text.html. uidrive: list the header (agent · ).
#           2 uidrive, the EXT-RELOAD route of m1_lifecycle.sh: activate, press the menu
#             item Extensions (the shallowest row, then the deepest), and with no page the
#             typed address chrome://extensions in a new window (cmd+n, not cmd+l, because
#             the front tab can be a tab of an agent). Then click-on the deepest of two or
#             more Reload buttons.
#           3 browser_status until a new host links. uidrive: list every group header,
#             before any call, so no client has a tab in the new worker.
#           4 probe: tab_list.
#
# Where this script meets the spec (record of the PR for #145):
# - The host stop is the TERM of the PORT-CLOSE route, not the SIGSTOP of HOST-STOP. A
#   SIGSTOP keeps the port open and gives extension_asleep (G3 HOST-STOP), so no teardown
#   runs, and the Exit needs a port loss. The review of Check 6 names either route.
# - The read after Resume with the confirm open attaches first and waits for the reply of
#   Page.enable up to ENABLE_LIMIT_MS, 3 s (spec 17.3, Dialogs, items 16 and 17), so the
#   verdict allows 2 s more than that limit for its dialog_open, and 2 s for items.
# - act dialog after Resume returns dialog_open with "Ask the user to answer the dialog in
#   Chrome. The side panel names the tab. Then call again." (Dialogs, item 7: Chrome does
#   not report the dialog again, #223), so the script answers the confirm as the person
#   would. The person brings the tab to the front first: tab_open opens a tab in the back
#   (17.1, Tool details, item 2), and Chrome 158 shows the confirm only while its tab is in
#   front (test/gate/README.md, The confirm of an agent tab on Chrome 158). If Chrome does
#   report it, act dialog answers, and the script presses nothing.
# - The Cancel comes while the bar of the click shows: an AX press walks for about 1.5 s,
#   and a click lasts about 100 ms. The act after it is the call of the Exit.
#
# Notes for G2 (record them):
# - The exact header text after each retitle: before.ax and after.ax of host, worker,
#   and reload, and gone.ax and after.ax of client. The AX role of a tab is AXRadioButton
#   or AXTab (G3); the route of cc5.sh reads both.
# - menu.txt of part resume has the exit of each AXShowMenu (G3 saw exit 1 with the menu
#   open all the same). The note of a passed run names the branch of act dialog.
# - The OK button of the confirm, once its tab is in front, and the Stop button of the
#   extension on chrome://serviceworker-internals are verified by a live check (2026-11-21,
#   Chrome 158.0.8127.36, #206). The tear-off of a group by its header is unverified: the
#   windows files decide it.
# - The row "Dialog open" of the side panel (spec 17.3, Dialogs, item 7, #223): no check
#   reads it yet. Open the side panel after the Stop of part resume, and record the row of
#   cc7-resume (LBA dialog, the title of the tab) and when it goes.
#
# Output: the lines of the frame (PREREQ, PASS, FAIL, NOTE), then one line for each part,
# CC7-<part> PASS or FAIL <reason>, and last CC7 PASS or FAIL <reason>. CC7 needs the eight
# part lines and END, the proof that the real Chrome stayed untouched. The run exits 0
# only when every line passes. The tool cc7verdict judges the folder $LBA_GATE_OUT/cc7.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of each probe, the SEED line of the seed in the step, and the STEP lines. It
# runs no tool and prints no claim line.
# The lists show <port> and <cc7> for the values of a run, and a real run adds the last
# wait of cc2_probe to each. Bad usage exits 2 with no claim line.
#
# make acceptance-m2-lifecycle runs it as a step of G2, after the rows of m2_lifecycle.sh.
# A run of this chain alone needs the hold of the display (test/gate/README.md, Display
# hold), and then:
#   make gate-preflight gate-run-tools
#   M1_BIN=$PWD/test/gate/bin test/acceptance/m2/cc7.sh
#
# M1_BIN  As in m1_chrome.sh. It also needs cc7verdict, which make gate-run-tools builds.
#
# This is the section cc7 of the frame in test/acceptance/m1_chrome.sh, so all safety code
# stays there: the one uidrive caller, the pid rule, soft failures, END, and the lock read.
# It takes the Stop and Resume of cc4.sh and the group route of cc5.sh, which source the
# frame. Its one signal is the TERM of a host that cc7_host_pid proves, right before it.
# Bash 3.2: this script uses no arrays.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/cc4.sh"
. "$(dirname "${BASH_SOURCE[0]}")/cc5.sh"

M1_SECTIONS=cc7
M1_SOFT=1 # A failed CC7 stops its own Chrome, and END still runs.
M1_NOTE_MAX=800

CC7_PARTS='cancel resume group drag host worker client reload' # m2.CC7Parts
CC7_PAGE=m2/buttons.html
CC7_PAD='"action":"click","point":{"x":60,"y":60}' # The pad of buttons.html, 400 by 300 at 8,8.
CC7_SW_PAGE=chrome://serviceworker-internals
CC7_EXT_PAGE=chrome://extensions
CC7_CONFIRM_TAB='LBA dialog' # The title of m2/dialog.html, so the start of the name of its tab in the strip.
# The tests lower these by text, so each keeps its exact form. Each other poll is cc5_until
# of cc5.sh, with CC5_TRIES and CC5_POLL.
CC7_BATCH_WAIT=1  # Past the batch of a detach (100 ms) or a group loss (100 ms), and the relay.
CC7_HOST_TRIES=30 # browser_status tries for a new host, each about 2 s: the alarm period is 30 s.
CC7_HOLD=1000     # The hold of the drag of a group header, in ms.
CC7_STEP= # PASS or FAIL of step CC7, and its reason.
CC7_WHY=
CC7_TAB_RC= # The exit of the last press of the tab of the confirm.
CC7_END= # PASS or FAIL of END, and its reason.
CC7_END_WHY=

# m1_row replaces the row of the frame, and m1_step is its only caller. It keeps the
# results for cc7_say and writes no M1.md, because C17 owns the table of M2.1.
m1_row() {
  case $1 in
    CC7)
      CC7_STEP=$2
      CC7_WHY=$3
      ;;
    END)
      CC7_END=$2
      CC7_END_WHY=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the claim lines come last.
m1_at_exit() {
  cc2_server_stop
  cc7_say
}

cc7_dir() { printf '%s/cc7' "${LBA_GATE_OUT:?}"; }

# cc7_line <part> prints the line of one part from verdict.txt. cc7_steps removes the
# folder cc7 first, so a file of an earlier run is never read. A step that stopped before
# its verdict gives its own note, and a run that stopped before the step names the FAIL
# line above.
cc7_line() {
  local id=CC7-$1 line=
  [ -z "$CC7_STEP" ] || line=$(grep -m 1 "^$id " "$(cc7_dir)/verdict.txt" 2> /dev/null) || line=
  if [ -n "$line" ]; then
    printf '%s\n' "$line"
  elif [ -n "$CC7_STEP" ]; then
    printf '%s FAIL step CC7: %s\n' "$id" "$CC7_WHY"
  else
    printf '%s FAIL the run stopped before step CC7, see the FAIL line above\n' "$id"
  fi
}

# cc7_say prints the claim lines: each part, then CC7, which needs END too.
cc7_say() {
  local part line failed= end=
  [ "$CC7_END" = PASS ] || end="END: ${CC7_END_WHY:-it did not run}"
  for part in $CC7_PARTS; do
    line=$(cc7_line "$part")
    printf '%s\n' "$line"
    [ "$line" = "CC7-$part PASS" ] || failed="$failed${failed:+, }CC7-$part"
  done
  line='CC7 PASS'
  [ -z "$failed" ] || line="CC7 FAIL $failed failed"
  cc4_end_line "$line" "$end"
}

# cc7_prereqs prints the tool and the profile in both modes. A real run checks the tool
# before any Chrome starts.
cc7_prereqs() {
  printf 'PREREQ tool cc7verdict: in M1_BIN, from make gate-run-tools\n'
  printf 'PREREQ profile: Default with the seed of scratch setup, so the debugger bar shows\n'
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || [ -x "$M1_BIN/cc7verdict" ] ||
    m1_fail "no tool $M1_BIN/cc7verdict: run make gate-run-tools"
}

# === The calls ===
# Each step that the verdict judges has a save name, the names of verdict_cc7.go. 40 s is
# above the 35 s wait of the daemon, so a timeout comes back as a block. A wait holds the
# probe until the script writes its go file, and 300 s is above each route.

cc7_open() { printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"40s","save":"%s"}' "$(cc1_page "$1")" "${2:-tab}"; }

# cc7_read <save> prints a read_page of the interactive items, by cc4_call of cc4.sh.
cc7_read() { cc4_call read_page '"filter":"interactive"' "$1"; }

# cc7_plain <tool> <save> prints a call with no args, the minimal payload of tab_list.
cc7_plain() { printf '{"call":"%s","timeout":"40s","save":"%s"}' "$1" "$2"; }

cc7_wait() { printf '{"wait_file":"%s","timeout":"300s"}' "$1"; }

# cc7_list <part> <part folder> prints the calls of the probe of a part.
cc7_list() {
  local d=$2
  case $1 in
    cancel)
      printf '%s,%s,%s,%s,%s,%s' "$(cc7_open "$CC7_PAGE")" "$(cc7_read read)" "$(cc4_call act "$CC7_PAD" click)" \
        "$(cc7_wait "$d/go")" "$(cc4_call act "$CC7_PAD" after)" "$(cc7_read next)"
      ;;
    resume)
      printf '%s,%s,%s,%s,%s,%s,%s,%s' "$(cc7_open m2/dialog.html)" "$(cc4_call find '"query":"Ask"' ask)" \
        "$(cc4_call act '"action":"click","ref":"$ask.page.matches.0.ref"' click)" "$(cc7_wait "$d/go")" \
        "$(cc7_read read)" "$(cc4_call act '"action":"dialog","accept":true' answer)" "$(cc7_wait "$d/answered")" "$(cc7_read next)"
      ;;
    group)
      printf '%s,%s,%s,%s,%s,%s,%s' "$(cc7_open state.html)" "$(cc7_open hidden.html tab2)" "$(cc7_plain browser_status status)" \
        "$(cc7_wait "$d/go")" "$(cc7_plain tab_list lost)" "$(cc7_open text.html open)" "$(cc7_plain browser_status after)"
      ;;
    drag) printf '%s,%s,%s,%s' "$(cc7_open m2/empty.html)" "$(cc7_plain tab_list list)" "$(cc7_wait "$d/go")" "$(cc7_plain tab_list moved)" ;;
    host) printf '%s,%s,%s,%s' "$(cc7_open text.html)" "$(cc7_read read)" "$(cc7_wait "$d/go")" "$(cc7_read old)" ;;
    worker)
      printf '%s,%s,%s,%s' "$(cc7_open "$CC7_PAGE")" "$(cc4_call find '"query":"Hold me"' hold)" "$(cc7_wait "$d/go")" \
        "$(cc4_call act '"action":"click","ref":"$hold.page.matches.0.ref"' old)"
      ;;
    client) printf '%s,%s' "$(cc7_open text.html)" "$(cc7_plain browser_status status)" ;;
    reload) printf '%s,%s,%s' "$(cc7_open text.html)" "$(cc7_wait "$d/go")" "$(cc7_plain tab_list list)" ;;
  esac
}

# cc7_calls prints the calls of each probe in a dry run. The local reaches cc1_page by
# dynamic scope, as in cc5_calls. Part client has two probes with one client name.
cc7_calls() {
  local CC2_PORT='<port>' part daemon
  for part in $CC7_PARTS; do
    if [ "$part" != client ]; then
      printf 'CALLS cc7-%s: lba mcp --client-name cc7-%s: [%s]\n' "$part" "$part" "$(cc7_list "$part" "<cc7>/$part")"
      continue
    fi
    for daemon in first second; do
      printf 'CALLS cc7-client-%s: lba mcp --client-name cc7-client: [%s]\n' "$daemon" "$(cc7_list client '')"
    done
  done
}

# === The helpers ===

# cc7_probe <part folder> <part> starts the probe of a part, with the client cc7-<part>.
cc7_probe() {
  cc2_probe "cc7-$2" "$(cc7_list "$2" "$1")" --client-name "cc7-$2"
}

# cc7_reply <probe> <step> waits for the line of one step before a route acts on its
# state. With no line the route has nothing to act on, so the part fails.
cc7_reply() {
  cc2_step_line "$LBA_GATE_OUT/$1.out" "$2" > /dev/null || m1_fail "no line of step $2 in $1.out"
}

# cc7_audit prints the audit log of the daemons. The part keeps only the lines after its
# size at the start (cc4_since), because the log outlives a part.
cc7_audit() { printf '%s/state/audit.jsonl' "$LBA_TEST_ROOT"; }

# cc7_end <part folder> <probe> <audit size> ends the probes of a part, and keeps the list,
# the output, and the audit lines of the part.
cc7_end() {
  cc4_stop
  cc4_keep "$1" "$2" probe
  cc4_since "$(cc7_audit)" "$3" > "$1/audit.jsonl"
}

# cc7_ready waits for a new host with browser_status, as cc1_ready waits for the first,
# and then for its link to each daemon.
cc7_ready() {
  cc1_try_ready cc7-ready "$CC7_HOST_TRIES" || m1_fail "no browser after $CC7_HOST_TRIES tries of browser_status"
  sleep "$CC2_SETTLE"
}

# cc7_host_pid prints the one child of the scratch Chrome that is M1_BIN/lba, as find_host
# of m1_lifecycle.sh. That a native host is a direct child of the browser process is
# general knowledge, not verified here. With no proof it prints nothing, and nothing gets
# a signal.
cc7_host_pid() {
  local child n=0 found=
  for child in $(pgrep -P "$CC2_PID"); do
    [ "$(ps -o comm= -p "$child")" -ef "$M1_BIN/lba" ] || continue
    [ "$(ps -o ppid= -p "$child" | tr -d ' ')" = "$CC2_PID" ] || continue
    n=$((n + 1))
    found=$child
  done
  [ "$n" = 1 ] || return 1
  printf '%s\n' "$found"
}

# cc7_term ends the host with TERM right after its proof. The port closes in a live
# worker, so the extension runs its port_lost teardown (spec 17.1, Keep-alive and link
# loss), and its retry starts a new host.
cc7_term() {
  local pid
  pid=$(cc7_host_pid) || m1_fail "no proven host among the children of $CC2_PID, no signal sent"
  kill -TERM "$pid" || m1_fail "the TERM of host $pid failed"
}

# cc7_pick <deepest|shallowest> <rows> prints the index of the one row of greatest or
# least depth of a uidrive list, as pick_index of m1_lifecycle.sh. A tie picks nothing.
cc7_pick() {
  awk -v rule="$1" '
    /^\[[0-9]+\] role=[^ ]+ depth=[0-9]+/ {
      n = substr($0, 2, index($0, "]") - 2)
      d = $0
      sub(/.* depth=/, "", d)
      sub(/ .*/, "", d)
      d += 0
      if (rule == "shallowest") d = -d
      if (rows == 0 || d > top) { top = d; pick = n; ties = 1 } else if (d == top) ties++
      rows++
    }
    END { if (rows == 0 || ties != 1) exit 1; print pick }' "$2"
}

# cc7_click_on <name> <index> clicks one button of a web page, where a press fires no
# event (test/gate/README.md, Press and click). A refused guard brings the scratch Chrome
# forward once, as cc2_click does, which takes no index.
cc7_click_on() {
  local rc=0 log=$LBA_GATE_OUT/uidrive.log
  cc2_ui click-on --role AXButton --name "$1" --index "$2" >> "$log" 2>&1 || rc=$?
  if [ "$rc" = 3 ]; then
    cc4_front
    rc=0
    cc2_ui click-on --role AXButton --name "$1" --index "$2" >> "$log" 2>&1 || rc=$?
  fi
  [ "$rc" = 0 ] || m1_fail "uidrive click-on $1 --index $2 exited with $rc"
}

# cc7_front_window prints the id of the front window of the scratch Chrome, which uidrive
# windows lists first, or nothing.
cc7_front_window() {
  local line
  line=$(cc2_ui windows 2>> "$LBA_GATE_OUT/uidrive.log" | grep -m 1 'layer=0 onscreen=true') || return 0
  printf '%s\n' "${line%% *}"
}

# cc7_window_moved <id> is true once the front window is another one than id.
cc7_window_moved() { [ "$(cc7_front_window)" != "$1" ]; }

# cc7_new_window <address> opens the address in a new window of the scratch Chrome, so
# no key reaches a tab of an agent. The keys of the address wait until the new window is
# in front, because uidrive guards the pid and not the window.
cc7_new_window() {
  local log=$LBA_GATE_OUT/uidrive.log front
  cc4_front
  front=$(cc7_front_window)
  cc2_ui key cmd+n >> "$log" 2>&1 || m1_fail "uidrive key cmd+n exited with $?"
  cc5_until cc7_window_moved "$front" || m1_fail "no new window in front after cmd+n"
  cc4_front
  cc2_ui type "$1" >> "$log" 2>&1 || m1_fail "uidrive type $1 exited with $?"
  cc2_ui key return >> "$log" 2>&1 || m1_fail "uidrive key return exited with $?"
}

# cc7_ok_shows presses the tab of the confirm in the strip, by AXPress, as each control of
# Chrome's own window, and is true once the OK button of the confirm shows. The role of a
# tab is AXRadioButton or AXTab (G3), so AXTab comes only after a no match. Each try
# presses again: the exit of a press proves nothing, and a press on the tab in front
# changes nothing, so OK is the proof. CC7_TAB_RC keeps the exit of the last press for
# the reason of a failure.
cc7_ok_shows() {
  local role
  for role in AXRadioButton AXTab; do
    CC7_TAB_RC=0
    cc2_ui press --role "$role" --name "$CC7_CONFIRM_TAB" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || CC7_TAB_RC=$?
    [ "$CC7_TAB_RC" = 4 ] || break
  done
  cc2_ui list --role AXButton --name OK > /dev/null 2>> "$LBA_GATE_OUT/uidrive.log"
}

# cc7_answer answers the confirm as the person would (Dialogs, item 7). Chrome 158 shows
# the confirm only while its tab is in front, and the live check that showed it ran with
# the scratch Chrome in front, so that Chrome comes to the front first. With no OK, the
# part fails, and its folder keeps the whole tree, the windows, and an image.
cc7_answer() {
  cc4_front
  cc5_until cc7_ok_shows || {
    cc5_evidence cc7/resume/no-ok
    m1_fail "no OK button of the confirm after $CC5_TRIES tries, the last press of the tab $CC7_CONFIRM_TAB exited $CC7_TAB_RC: see cc7/resume/no-ok.ax"
  }
  cc2_press OK
}

# === The parts ===
# Each runs in cc4_part with its folder first. A route that cannot act fails the part.

# cc7_cancel: a Cancel on the bar, the act after it, and the re-attach of the next call.
cc7_cancel() {
  local d=$1 name=cc7-cancel at
  at=$(cc4_size "$(cc7_audit)")
  cc7_probe "$d" cancel
  cc7_reply "$name" 3
  cc2_press cancel
  sleep "$CC7_BATCH_WAIT"
  : > "$d/go"
  cc4_reply "$name" 6
  cc7_end "$d" "$name" "$at"
}

# cc7_resume: a Stop by the menu with the confirm open, Resume, the read and the answer.
# The person answers the confirm when act dialog cannot (Dialogs, item 7). The script
# waits for each press of the menu to take effect (cc4_stop_is, cc4_resumed), so the menu
# opens again only when its item has the new title.
cc7_resume() {
  local d=$1 name=cc7-resume at log=$LBA_GATE_OUT/server.log logged code
  at=$(cc4_size "$(cc7_audit)")
  logged=$(cc4_size "$log")
  cc7_probe "$d" resume
  cc7_reply "$name" 3
  cc4_menu "$d" "$name"
  cc4_item "Stop agent"
  cc5_until cc4_stop_is cc7-stop true || m1_fail "browser_status does not read stopped: true after the Stop"
  cc4_menu "$d" "$name"
  cc4_item "Resume agent"
  cc4_resumed cc7-stop
  : > "$d/go"
  cc7_reply "$name" 6
  code=$(cc1_field "$name" 6 '.code // empty')
  [ "$code" != '"dialog_open"' ] || cc7_answer
  : > "$d/answered"
  cc4_reply "$name" 8
  cc7_end "$d" "$name" "$at"
  # The answer reaches the server after its fetch, so the log is read after the read.
  cc4_since "$log" "$logged" > "$d/server.log"
}

# cc7_group: the header route of cc5.sh closes the group. Its proof reads the tabs LBA state
# and LBA hidden, the pages of this list.
cc7_group() {
  local d=$1 name=cc7-group at
  at=$(cc4_size "$(cc7_audit)")
  cc7_probe "$d" group
  cc7_reply "$name" 3
  cc5_close_group "$name" || {
    cc5_evidence cc7-group-route
    m1_fail "the header route did not close the group of $name ($CC5_ROUTE): a tab or the header is still in the strip, see cc7-group-route.ax"
  }
  sleep "$CC7_BATCH_WAIT"
  : > "$d/go"
  cc4_reply "$name" 7
  cc7_end "$d" "$name" "$at"
}

# cc7_drag: the header of the group goes from its centre to the centre of the front
# window, in window points, as the pulled tab of m1_lifecycle.sh. The windows before and
# after show whether a window came.
cc7_drag() {
  local d=$1 name=cc7-drag at row line log=$LBA_GATE_OUT/uidrive.log x y
  at=$(cc4_size "$(cc7_audit)")
  cc7_probe "$d" drag
  cc7_reply "$name" 2
  cc4_front
  cc2_ui windows > "$d/windows-before.txt" 2>> "$log" || m1_fail "uidrive windows exited with $?"
  line=$(grep -m 1 'layer=0 onscreen=true' "$d/windows-before.txt") || m1_fail "no front window in uidrive windows"
  row=$(cc5_header list "$name" 2>> "$log" | head -n 1) || true
  cc5_center "$row" || m1_fail "no frame of the header of $name: $row"
  x=$((CC5_X - $(cc5_word "$line" x)))
  y=$((CC5_Y - $(cc5_word "$line" y)))
  cc2_ui drag "$x" "$y" "$(($(cc5_word "$line" w) / 2))" "$(($(cc5_word "$line" h) / 2))" --hold "$CC7_HOLD" >> "$log" 2>&1 ||
    m1_fail "uidrive drag exited with $?"
  sleep "$CC7_BATCH_WAIT"
  cc2_ui windows > "$d/windows-after.txt" 2>> "$log" || m1_fail "uidrive windows exited with $?"
  : > "$d/go"
  cc4_reply "$name" 4
  cc7_end "$d" "$name" "$at"
}

# cc7_host: a port loss with Chrome up, by the TERM of the proved host.
cc7_host() {
  local d=$1 name=cc7-host at
  at=$(cc4_size "$(cc7_audit)")
  cc7_probe "$d" host
  cc7_reply "$name" 2
  cc5_read_header "$name" cc7/host/before "agent · $name"
  cc7_term
  cc7_ready
  cc5_read_header "$name" cc7/host/after "disconnected · $name"
  : > "$d/go"
  cc4_reply "$name" 4
  cc7_end "$d" "$name" "$at"
}

# cc7_sw_index <file> saves the whole tree in file, and prints the index of the first Stop
# button after the row that names the scope of the extension, counted among the Stop
# buttons from 0, as uidrive list --role AXButton --name Stop counts them (a prefix in any
# case). n + 0 prints 0 for the first Stop of the tree: an empty index made uidrive exit 2
# (#206).
cc7_sw_index() {
  cc2_ui list > "$1" 2>> "$LBA_GATE_OUT/uidrive.log" || return 1
  awk -v scope="chrome-extension://$CC2_EXT_ID/" '
    / role=AXButton / && /AX(Title|Description|Value|Help)="[Ss][Tt][Oo][Pp]/ {
      if (seen) { print n + 0; found = 1; exit }
      n++
      next
    }
    index($0, scope) { seen = 1 }
    END { exit !found }' "$1"
}

# cc7_sw_stop stops the worker of the extension on chrome://serviceworker-internals. On
# Chrome 158 the Stop after the scope of the extension was the first Stop of the tree, and
# its click stopped the worker (live check of 2026-11-21, #206). That the page has a Stop
# for each running worker is general knowledge, not verified: sw.ax keeps the page for G2.
cc7_sw_stop() {
  local index
  cc7_new_window "$CC7_SW_PAGE"
  index=$(cc5_until cc7_sw_index "$1/sw.ax") ||
    m1_fail "no Stop button after the scope of the extension on $CC7_SW_PAGE, see sw.ax"
  cc7_sw_show "$index" "$1/sw-shown.ax"
  cc7_click_on Stop "$index"
}

# cc7_sw_show <index> <file> brings Stop number <index> into the view of the page before
# its click. A window of 980 by 637 points, with a second worker listed above the one of
# the extension, put that Stop below the scroll area with a frame of height 0, and
# click-on exits 4 on a match with no frame (G2 of 2026-11-23, Chrome 158.0.8127.37).
# AXScrollToVisible goes to the same match as the click, and the frame in <file> decides.
cc7_sw_show() {
  local rc=0
  cc2_ui press --role AXButton --name Stop --index "$1" --action AXScrollToVisible \
    >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive press Stop --index $1 --action AXScrollToVisible exited with $rc"
  cc5_until cc7_sw_shown "$1" "$2" ||
    m1_fail "Stop number $1 on $CC7_SW_PAGE has no frame after AXScrollToVisible, see $(basename "$2")"
}

# cc7_sw_shown <index> <file> is true when Stop number <index>, counted as cc7_sw_index
# counts, has a frame of nonzero height.
cc7_sw_shown() {
  cc2_ui list > "$2" 2>> "$LBA_GATE_OUT/uidrive.log" || return 1
  awk -v want="$1" '
    / role=AXButton / && /AX(Title|Description|Value|Help)="[Ss][Tt][Oo][Pp]/ {
      if (n++ != want) next
      if (match($0, /frame=[^ ]+/)) {
        split(substr($0, RSTART + 6, RLENGTH - 6), f, ",")
        shown = f[4] + 0 > 0
      }
      exit
    }
    END { exit !shown }' "$2"
}

# cc7_worker: a worker restart that keeps the session store, and the act on a ref of the
# old worker.
cc7_worker() {
  local d=$1 name=cc7-worker at log=$LBA_GATE_OUT/server.log logged
  at=$(cc4_size "$(cc7_audit)")
  logged=$(cc4_size "$log")
  cc7_probe "$d" worker
  cc7_reply "$name" 2
  cc5_read_header "$name" cc7/worker/before "agent · $name"
  cc7_sw_stop "$d"
  cc7_ready
  cc5_read_header "$name" cc7/worker/after "disconnected · $name"
  : > "$d/go"
  cc4_reply "$name" 4
  cc7_end "$d" "$name" "$at"
  cc4_since "$log" "$logged" > "$d/server.log"
}

# cc7_both <client> <file> is true when the headers have the new agent group and the
# disconnected group of the client.
cc7_both() { cc5_header_has "$1" "$2" "agent · $1" && grep -qF -- "disconnected · $1" "$2"; }

# cc7_client: the first daemon exits by its stdin close, which the release of its last
# wait (the .done file of cc2_probe) starts, and a new daemon with the same name opens a
# tab.
cc7_client() {
  local d=$1 name=cc7-client first=cc7-client-first second=cc7-client-second at
  at=$(cc4_size "$(cc7_audit)")
  cc2_probe "$first" "$(cc7_list client "$d")" --client-name "$name"
  cc7_reply "$first" 2
  : > "$LBA_GATE_OUT/$first.done"
  # cc5_until polls as long as cc5.sh does for the same end, above the 5 s exit wait of
  # the probe.
  cc5_until cc5_ended "$first" || m1_fail "no end line of $first after its stdin close"
  cc5_read_header "$name" cc7/client/gone "disconnected · $name"
  cc2_probe "$second" "$(cc7_list client "$d")" --client-name "$name"
  cc7_reply "$second" 2
  cc5_until cc7_both "$name" "$d/after.ax" || true
  cc4_stop
  cc4_keep "$d" "$first" first
  cc4_keep "$d" "$second" second
  cc4_since "$(cc7_audit)" "$at" > "$d/audit.jsonl"
}

# cc7_reload_index prints the index of the Reload button of the page: the one of greatest
# depth of two or more rows, because the toolbar has a Reload too, and a second window
# ties with its own.
cc7_reload_index() {
  local rows=$LBA_GATE_OUT/cc7-reload-rows.txt
  cc2_ui list --role AXButton --name Reload > "$rows" 2>> "$LBA_GATE_OUT/uidrive.log" || return 1
  [ "$(grep -c '^\[' "$rows")" -ge 2 ] && cc7_pick deepest "$rows"
}

# cc7_ext_reload reloads the extension on chrome://extensions, by the route of
# m1_lifecycle.sh: the menu item Extensions first, which has two rows in the menu bar, the
# shallowest and then the deepest, then the typed address.
cc7_ext_reload() {
  local rule index= items=$LBA_GATE_OUT/cc7-menu-rows.txt pick
  cc4_front
  if cc2_ui list --menu --role AXMenuItem --name Extensions > "$items" 2>> "$LBA_GATE_OUT/uidrive.log"; then
    for rule in shallowest deepest; do
      pick=$(cc7_pick "$rule" "$items") || continue
      cc2_ui press --menu --role AXMenuItem --name Extensions --index "$pick" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || continue
      if index=$(cc5_until cc7_reload_index); then
        break
      fi
    done
  fi
  if [ -z "$index" ]; then
    printf 'NOTE cc7 reload: the menu route failed, typing the address\n'
    cc7_new_window "$CC7_EXT_PAGE"
    index=$(cc5_until cc7_reload_index) || m1_fail "no route reached $CC7_EXT_PAGE"
  fi
  cc7_click_on Reload "$index"
}

# cc7_headers <file> <text> reads every group header into file, and is true when it has
# text.
cc7_headers() {
  cc2_ui list --role AXTabGroup > "$1" 2>> "$LBA_GATE_OUT/uidrive.log" || true
  grep -qF -- "$2" "$1"
}

# cc7_reload: an extension reload, which wipes the session store. The headers are read
# before any call after it.
cc7_reload() {
  local d=$1 name=cc7-reload at
  at=$(cc4_size "$(cc7_audit)")
  cc7_probe "$d" reload
  cc7_reply "$name" 1
  cc5_read_header "$name" cc7/reload/before "agent · $name"
  cc7_ext_reload
  cc7_ready
  cc5_until cc7_headers "$d/after.ax" "disconnected · $name" || true
  : > "$d/go"
  cc4_reply "$name" 3
  cc7_end "$d" "$name" "$at"
}

# === The step ===

# cc7_judge <folder> runs cc7verdict, with its lines in verdict.txt and its facts in
# verdict.err, and ends the step by its exit.
cc7_judge() {
  local rc=0
  "$M1_BIN/cc7verdict" "$1" > "$1/verdict.txt" 2> "$1/verdict.err" || rc=$?
  case $rc in
    0) m1_note "cc7verdict: $(tr '\n' ' ' < "$1/verdict.err")Evidence: $1." ;;
    1) m1_fail "$(grep -v ' PASS$' "$1/verdict.txt" | tr '\n' ' ')" ;;
    *) m1_fail "cc7verdict exited with $rc: $(cat -- "$1/verdict.txt" "$1/verdict.err")" ;;
  esac
}

# cc7_run runs the parts in order on one Chrome. CC4_TAG names the step in the notes of
# cc4_part and cc4_stop. The run has no record, so the seed of the site answers runs on
# this Chrome (cc1_seed --pid, #264) before the first part, and the start of the Chrome
# stays the first normal start of the home. Each part takes its audit lines from its own
# start, so none has a line of the seed. An extension reload keeps chrome.storage.local,
# so the answers last through part reload (general knowledge, not tested live).
cc7_run() {
  local dir part
  CC4_TAG=cc7
  dir=$(cc7_dir)
  mkdir -p -- "$dir"
  cc1_pin Default
  cc2_start Default
  cc1_ready
  cc1_seed --pid
  for part in $CC7_PARTS; do
    cc4_part "$dir" "$part" "cc7_$part"
  done
  m1_scratch stop
  cc7_judge "$dir"
}

# cc7_steps runs the step. The output folder outlives a run, so the folder cc7 goes first,
# and cc7_line never reads a verdict of an earlier run.
cc7_steps() {
  if [ "$M1_DRY" = 1 ]; then
    cc7_calls
    cc1_seed --pid # The SEED line of the seed in cc7_run.
  else
    rm -rf -- "$(cc7_dir)"
  fi
  m1_step CC7 "After a Cancel, a Stop and Resume, a group close, a group drag, a port loss, a worker restart, a client exit, and an extension reload, the next call works or fails at once with its code, and no group keeps a live title with no agent" cc7_run
}

# cc7_main turns GATE_DRY_RUN=1 into --dry-run. A real run arms m1_at_exit first, so a
# stop before m1_main arms it still ends with the claim lines. An empty first argument is
# a real run in m1_main, so it counts as no argument here too.
cc7_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  [ -n "${1:-}" ] || trap m1_at_exit EXIT
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || cc7_main "$@"

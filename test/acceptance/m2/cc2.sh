#!/bin/bash
# The CC2 chain script: dialogs (chain claim CC2, UC16). Gate step G1 drives a real
# scratch Chrome with it, and no person acts (spec 17.1, "Gate runs").
# test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2/cc2.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2/cc2.sh
#
# Claim: a click that opens a confirm returns at once with the dialog, and an act dialog
# answer reaches the page.
# Entry: act click on Ask of m2/dialog.html, then act {"tab_id": T, "action": "dialog",
# "accept": true}, the minimal payload. Then the same for Prompt, answered with the text
# LBA-PROMPT-1, and for Alert. Then a click on Arm leave and a navigate to
# m2/nav_target.html.
# Exit: the click result has dialog confirm and page.dialog.message LBA-CONFIRM-1 in less
# than 2 s (the ms of its audit end line). A read_page between the click and the answer
# returns dialog_open. The server log of the run has page=dialog&ev=confirm&v=true,
# ev=prompt&v=LBA-PROMPT-1, and ev=alert. The navigate returns dialog_open with the fix
# "Call act with action dialog, then call navigate again."
# Broken looks like: the click ends with timeout, dialog_open stays after the answer, or
# the page reports nothing.
#
# A real run prints the lines of the frame (PREREQ, PASS or FAIL for CC2 and END), and
# last one line, CC2 PASS or CC2 FAIL <reason>. It exits 0 only with CC2 PASS, which
# needs CC2 and END to pass: END is the proof that the real Chrome stayed untouched. A
# run that stops before step CC2 prints FAIL prereq, then CC2 FAIL. The tool cc2verdict
# judges the evidence folder $LBA_GATE_OUT/cc2: the call list, the probe output, and the
# lines that the run added to the audit log and to the server log.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of the client, and the STEP lines. It runs no tool and prints no CC2 line.
# The list shows <port> for the port of the test server. Bad usage exits 2 with no CC2
# line.
#
# make acceptance-m2 (#146, not in the tree yet) will run it as a step of G1. Until then,
# a run by hand needs the hold of the display (test/gate/README.md, Display hold), and
# then:
#   make gate-preflight gate-run-tools
#   M1_BIN=$PWD/test/gate/bin test/acceptance/m2/cc2.sh
#
# M1_BIN  As in m1_chrome.sh. It also needs cc2verdict, which make gate-run-tools builds.
#
# This is the section dlg of the frame in test/acceptance/m1_chrome.sh, so all safety
# code stays there: the pid rule, soft failures, END, and the lock read. Its names start
# with dlg (dialogs), because the frame already has cc2_* and CC2_* for the CC2 of M1.
# Bash 3.2: this script uses no arrays.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/../m1_chrome.sh"

M1_SECTIONS=dlg
M1_SOFT=1 # A failed CC2 stops its own Chrome, and END still runs.
M1_NOTE_MAX=800

DLG_CLIENT=cc2-dialog # m2.CC2Client: the verdict finds its audit lines by this name.
DLG_DIR=              # The evidence folder of cc2verdict.
DLG_STEP=             # PASS or FAIL of step CC2, and its reason.
DLG_WHY=
DLG_END= # PASS or FAIL of END, and its reason.
DLG_END_WHY=

# dlg_line prints the one line of the claim. CC2 PASS needs END too.
dlg_line() {
  if [ "$DLG_STEP" = PASS ] && [ "$DLG_END" = PASS ]; then
    printf 'CC2 PASS\n'
  elif [ "$DLG_STEP" != PASS ]; then
    printf 'CC2 FAIL %s\n' "${DLG_WHY:-the run stopped before step CC2, see the FAIL line above}"
  else
    printf 'CC2 FAIL END: %s\n' "${DLG_END_WHY:-it did not run}"
  fi
}

# m1_row replaces the row of the frame, and m1_step is its only caller. It keeps the
# results for dlg_line and writes no M1.md, because C17 owns the table of M2.1.
m1_row() {
  case $1 in
    CC2)
      DLG_STEP=$2
      DLG_WHY=$3
      ;;
    END)
      DLG_END=$2
      DLG_END_WHY=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the CC2 line is the last line.
m1_at_exit() {
  cc2_server_stop
  dlg_line
}

# dlg_prereqs prints the tool of this section in both modes. A real run checks it before
# any Chrome starts.
dlg_prereqs() {
  printf 'PREREQ tool cc2verdict: in M1_BIN, from make gate-run-tools\n'
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || [ -x "$M1_BIN/cc2verdict" ] || {
    DLG_WHY=$(m1_scrub "no tool $M1_BIN/cc2verdict: run make gate-run-tools")
    m1_fail "$DLG_WHY"
  }
}

# === The calls ===
# Each step that cc2verdict judges has a save name, the names of verdict_cc2.go, and the
# verdict finds the step by it. A find saves the result whose ref the click after it
# takes. 40 s is above the 35 s wait of the daemon, so a timeout comes back as a block.

# dlg_call <tool> <args after tab_id> [save] prints one call on the tab of the list.
dlg_call() {
  local save=
  [ -z "${3:-}" ] || save=",\"save\":\"$3\""
  printf '{"call":"%s","args":{"tab_id":"$tab.tab_id",%s},"timeout":"40s"%s}' "$1" "$2" "$save"
}

# dlg_find <button> <save> finds a button of dialog.html by its name.
dlg_find() { dlg_call find "\"query\":\"$1\"" "$2"; }

# dlg_click <save of the find> <save> clicks the first match of a find.
dlg_click() { dlg_call act "\"action\":\"click\",\"ref\":\"\$$1.page.matches.0.ref\"" "$2"; }

# dlg_answer <fields> [save] answers the open dialog.
dlg_answer() { dlg_call act "\"action\":\"dialog\",$1" "${2:-}"; }

dlg_read() { dlg_call read_page '"filter":"interactive"' "$1"; }

# dlg_list prints the calls of the client. The answer to the confirm sends only tab_id,
# action, and accept, the minimal payload of the claim. The last answer accepts the
# beforeunload dialog, so no dialog stays open at the stop, and the verdict ignores it.
dlg_list() {
  printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"40s","save":"tab"}' "$(cc1_page m2/dialog.html)"
  printf ',%s' \
    "$(dlg_find Ask ask)" "$(dlg_click ask ask_click)" "$(dlg_read ask_read)" \
    "$(dlg_answer '"accept":true' ask_answer)" "$(dlg_read ask_after)" \
    "$(dlg_find Prompt prompt)" "$(dlg_click prompt prompt_click)" \
    "$(dlg_answer '"accept":true,"text":"LBA-PROMPT-1"' prompt_answer)" \
    "$(dlg_find Alert alert)" "$(dlg_click alert alert_click)" "$(dlg_answer '"accept":true' alert_answer)" \
    "$(dlg_find 'Arm leave' arm)" "$(dlg_click arm arm_click)" \
    "$(dlg_call navigate "\"url\":\"$(cc1_page m2/nav_target.html)\"" leave)" "$(dlg_answer '"accept":true')"
}

# dlg_calls prints the calls of the client in a dry run. The local reaches cc1_page by
# dynamic scope, as in cc5_calls.
dlg_calls() {
  local CC2_PORT='<port>'
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$DLG_CLIENT" "$DLG_CLIENT" "$(dlg_list)"
}

# === The run ===

# dlg_size prints the size of a file in bytes, 0 for no file.
dlg_size() {
  if [ -f "$1" ]; then
    wc -c < "$1" | tr -d ' '
  else
    printf '0\n'
  fi
}

# dlg_since <file> <bytes> prints the part of a file after its first bytes: the lines
# that this run added. The audit log and the server log outlive a step, so a line of an
# earlier step is no evidence of this one.
dlg_since() {
  [ -f "$1" ] || return 0
  tail -c "+$(($2 + 1))" -- "$1"
}

# dlg_probe runs the calls in the foreground. Each call has its own limit, so the probe
# ends. A failed probe is a note, and cc2verdict names the step that has no reply.
dlg_probe() {
  local rc=0
  printf '[%s]\n' "$(dlg_list)" > "$DLG_DIR/calls.json"
  "$M1_BIN/probe" --calls "$DLG_DIR/calls.json" -- "$M1_BIN/lba" mcp --client-name "$DLG_CLIENT" \
    < /dev/null > "$DLG_DIR/probe.out" 2> "$DLG_DIR/probe.err" || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE CC2: the probe exited with %s, see %s\n' "$rc" "$DLG_DIR/probe.out"
}

# dlg_note prints the note of a PASS: the ms of the end line of the first act click of
# the client, the click on Ask in dlg_list. cc2verdict judged that call by the ref of
# the find, and the dry-run test pins the list. It runs in $( ), so a failed read prints
# less.
dlg_note() {
  local ms
  ms=$(/usr/bin/jq -rs --arg c "$DLG_CLIENT" \
    '(map(select(.event == "start" and .client == $c and .tool == "act" and .args.action? == "click")) | first | .id) as $id
      | map(select(.event == "end" and .id == $id)) | first | .ms // empty' \
    "$DLG_DIR/audit.jsonl" 2> /dev/null) || ms=
  printf 'The click on Ask returned the confirm LBA-CONFIRM-1 in %s ms, and read_page before the answer gave dialog_open. ' "${ms:-unread}"
  printf 'The server log has ev=confirm&v=true, ev=prompt&v=LBA-PROMPT-1, and ev=alert. The navigate after Arm leave gave dialog_open with its fix. Evidence: %s.' "$DLG_DIR"
}

# The step. The output folder outlives a run, so the evidence of an earlier run goes
# first.
dlg_run() {
  local audit=$LBA_TEST_ROOT/state/audit.jsonl log=$LBA_GATE_OUT/server.log at_audit at_log line rc=0
  DLG_DIR=${LBA_GATE_OUT:?}/cc2
  rm -rf -- "$DLG_DIR"
  mkdir -- "$DLG_DIR"
  cc2_start Default
  cc1_ready
  at_audit=$(dlg_size "$audit")
  at_log=$(dlg_size "$log")
  dlg_probe
  dlg_since "$audit" "$at_audit" > "$DLG_DIR/audit.jsonl"
  dlg_since "$log" "$at_log" > "$DLG_DIR/server.log"
  m1_scratch stop
  line=$("$M1_BIN/cc2verdict" "$DLG_DIR" 2> "$DLG_DIR/verdict.err") || rc=$?
  case "$rc:$line" in
    '0:CC2 PASS') m1_note "$(dlg_note)" ;;
    '1:CC2 FAIL '*) m1_fail "${line#CC2 FAIL }" ;;
    *) m1_fail "cc2verdict exited with $rc: $line $(cat -- "$DLG_DIR/verdict.err")" ;;
  esac
}

dlg_steps() {
  [ "$M1_DRY" = 0 ] || dlg_calls
  m1_step CC2 "A click that opens a confirm returns at once with the dialog, and an act dialog answer reaches the page" dlg_run
}

# dlg_main turns GATE_DRY_RUN=1 into --dry-run. A real run arms dlg_line first, so a stop
# before m1_main arms m1_at_exit still ends with the CC2 line. An empty first argument is
# a real run in m1_main, so it counts as no argument here too.
dlg_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  [ -n "${1:-}" ] || trap dlg_line EXIT
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || dlg_main "$@"

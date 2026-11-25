#!/bin/bash
# The CC1 chain script: real input (chain claim CC1, UC8, UC10, UC12, UC26, and the
# audit half of UC4). Gate step G1 drives a real scratch Chrome with it, and no person
# acts (spec 17.1, "Gate runs"). test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2/cc1.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2/cc1.sh
#
# Claim: a ref from read_page makes a trusted click and trusted key events on a local
# test page, and a password field gets no key.
# Entry: read_page {"tab_id": T, "filter": "interactive"} on m2/click.html, then act
# {"tab_id": T, "action": "click", "ref": "<Press me>"}, the minimal payload. Then act
# type with the text LBA-TYPED-1 on the Name field, and act type with the text x on the
# password field. Each act takes its ref from the items of a read_page just before it,
# because a type that changes the page makes the refs of an earlier read stale. Last
# comes the chord of spec 17.3, Type and key, record item 9: act key a with the
# modifiers ["Meta"] on Name, then act type LBA-CHORD-1 on Name.
# Exit: the server log of the run has ev=mousedown, ev=mouseup, and ev=click from
# page=click for the button id press, each with trusted=true. It has a keydown and a
# keyup for each character of LBA-TYPED-1 and ev=input&id=name&v=LBA-TYPED-1 for the
# Name field, and no event for the password field id password. The password call
# returns use_type_secret. Its audit end line has masked: true, and its start line has
# "text": "***". The chord returns ok: true, and the server log has
# ev=input&id=name&v=LBA-CHORD-1, so Meta+A selected all of LBA-TYPED-1. No test page
# reports a selection, so the value is the evidence. The extension finds macOS from
# navigator.userAgentData.platform. No test checks this live; G1 shows it.
# Broken looks like: act returns ok: true, and the server log has no event, or an event
# with trusted=false. Or the password field gets a key event.
#
# A real run prints the lines of the frame (PREREQ, PASS or FAIL for CC1 and END, NOTE),
# and last one line, CC1 PASS or CC1 FAIL <reason>. It exits 0 only with CC1 PASS, which
# needs CC1 and END to pass: END is the proof that the real Chrome stayed untouched. A
# run that stops before step CC1 prints FAIL prereq, then CC1 FAIL. The tool cc1verdict
# judges the evidence folder $LBA_GATE_OUT/cc1: the call list, the probe output, and the
# lines that the run added to the audit log and to the server log.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of the client, the SEED line of the seed in the step, and the STEP lines. It
# runs no tool and prints no CC1 line.
# The list shows <port> for the port of the test server. Bad usage exits 2 with no CC1
# line.
#
# make acceptance-m2 runs it as a step of G1, after the rows of m2_chrome.sh. A run of
# this chain alone needs the hold of the display (test/gate/README.md, Display hold), and
# then:
#   make gate-preflight gate-run-tools
#   M1_BIN=$PWD/test/gate/bin test/acceptance/m2/cc1.sh
#
# M1_BIN  As in m1_chrome.sh. It also needs cc1verdict, which make gate-run-tools builds.
#
# This is the section inp of the frame in test/acceptance/m1_chrome.sh, so all safety
# code stays there: the pid rule, soft failures, END, and the lock read. Its names start
# with inp (input), because the frame already has cc1_* and CC1_* for the CC1 of M1.
# Bash 3.2: this script uses no arrays.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/../m1_chrome.sh"

M1_SECTIONS=inp
M1_SOFT=1 # A failed CC1 stops its own Chrome, and END still runs.
M1_NOTE_MAX=800

INP_CLIENT=cc1-input # m2.CC1Client: the verdict finds its audit lines by this name.
INP_DIR=             # The evidence folder of cc1verdict.
INP_STEP=            # PASS or FAIL of step CC1, and its reason.
INP_WHY=
INP_END= # PASS or FAIL of END, and its reason.
INP_END_WHY=
# The tests lower these two by text, so each keeps its exact form.
INP_POLL=0.25
INP_TRIES=40 # INP_POLL apart: about 10 s for the last reports of the run.

# inp_line prints the one line of the claim. CC1 PASS needs END too.
inp_line() {
  if [ "$INP_STEP" = PASS ] && [ "$INP_END" = PASS ]; then
    printf 'CC1 PASS\n'
  elif [ "$INP_STEP" != PASS ]; then
    printf 'CC1 FAIL %s\n' "${INP_WHY:-the run stopped before step CC1, see the FAIL line above}"
  else
    printf 'CC1 FAIL END: %s\n' "${INP_END_WHY:-it did not run}"
  fi
}

# m1_row replaces the row of the frame, and m1_step is its only caller. It keeps the
# results for inp_line and writes no M1.md, because C17 owns the table of M2.1.
m1_row() {
  case $1 in
    CC1)
      INP_STEP=$2
      INP_WHY=$3
      ;;
    END)
      INP_END=$2
      INP_END_WHY=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the CC1 line is the last line.
m1_at_exit() {
  cc2_server_stop
  inp_line
}

# inp_prereqs prints the tool of this section in both modes. A real run checks it before
# any Chrome starts.
inp_prereqs() {
  printf 'PREREQ tool cc1verdict: in M1_BIN, from make gate-run-tools\n'
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || [ -x "$M1_BIN/cc1verdict" ] || {
    INP_WHY=$(m1_scrub "no tool $M1_BIN/cc1verdict: run make gate-run-tools")
    m1_fail "$INP_WHY"
  }
}

# === The calls ===
# Each act takes the ref of one item of the read_page just before it, and the verdict
# checks the name of that item. The verdict finds each act by its save name, the names
# of verdict_cc1.go. 40 s is above the 35 s wait of the daemon, so a timeout comes back
# as a block.

# inp_call <tool> <args after tab_id> <save> prints one call on the tab of the list.
inp_call() {
  printf '{"call":"%s","args":{"tab_id":"$tab.tab_id",%s},"timeout":"40s","save":"%s"}' "$1" "$2" "$3"
}

# inp_act <save> <item> <args> prints a read_page saved as read_<save>, then an act with
# the args and the ref of one item of that read. click.html has the items Press me,
# Name, Password, Code, and Next page, in this order.
inp_act() {
  printf ',%s,%s' "$(inp_call read_page '"filter":"interactive"' "read_$1")" \
    "$(inp_call act "$3,\"ref\":\"\$read_$1.page.items.$2.ref\"" "$1")"
}

# inp_list prints the calls of the client. The click sends only tab_id, action, and ref,
# the minimal payload of the claim.
inp_list() {
  printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"40s","save":"tab"}' "$(cc1_page m2/click.html)"
  inp_act press 0 '"action":"click"'
  inp_act name 1 '"action":"type","text":"LBA-TYPED-1"'
  inp_act password 2 '"action":"type","text":"x"'
  inp_act chord 1 '"action":"key","key":"a","modifiers":["Meta"]'
  inp_act replace 1 '"action":"type","text":"LBA-CHORD-1"'
}

# inp_calls prints the calls of the client in a dry run. The local reaches cc1_page by
# dynamic scope, as in cc5_calls.
inp_calls() {
  local CC2_PORT='<port>'
  printf 'CALLS %s: lba mcp --client-name %s: [%s]\n' "$INP_CLIENT" "$INP_CLIENT" "$(inp_list)"
}

# === The run ===

# inp_size prints the size of a file in bytes, 0 for no file.
inp_size() {
  if [ -f "$1" ]; then
    wc -c < "$1" | tr -d ' '
  else
    printf '0\n'
  fi
}

# inp_since <file> <bytes> prints the part of a file after its first bytes: the lines
# that this run added. The audit log and the server log outlive a step, so a line of an
# earlier step is no evidence of this one.
inp_since() {
  [ -f "$1" ] || return 0
  tail -c "+$(($2 + 1))" -- "$1"
}

# inp_settled <log> <bytes> reports whether the lines that the run added have the last
# reports of the run: the input of LBA-CHORD-1 and the keyup of its last key. The input
# comes before that keyup, but each report has its own fetch, so they can arrive in
# any order. LBA-TYPED-1 also ends with 1, so the last keyup is the second keyup of 1
# in Name.
inp_settled() {
  local since
  since=$(inp_since "$1" "$2")
  printf '%s\n' "$since" | grep -F 'ev=input&id=name&' | grep -qF '&v=LBA-CHORD-1&' &&
    [ "$(printf '%s\n' "$since" | grep -F 'ev=keyup&id=name&' | grep -cF '&key=1&mods=&')" -ge 2 ]
}

# inp_settle <log> <bytes> waits for the last reports of the run. The page sends each
# report with a fetch of its own, so the act can return before its reports reach the
# log. This is a sync point, not a check: the verdict parses the log. A miss is a note,
# and the verdict names what is missing.
inp_settle() {
  local n=0
  until inp_settled "$1" "$2"; do
    if [ "$n" -ge "$INP_TRIES" ]; then
      printf 'NOTE CC1: no input of LBA-CHORD-1 and its last keyup in the server log after %s polls\n' "$INP_TRIES"
      return 0
    fi
    n=$((n + 1))
    sleep "$INP_POLL"
  done
}

# inp_probe runs the calls in the foreground. Each call has its own limit, so the probe
# ends. A failed probe is a note, and cc1verdict names the step that has no reply.
inp_probe() {
  local rc=0
  printf '[%s]\n' "$(inp_list)" > "$INP_DIR/calls.json"
  "$M1_BIN/probe" --calls "$INP_DIR/calls.json" -- "$M1_BIN/lba" mcp --client-name "$INP_CLIENT" \
    < /dev/null > "$INP_DIR/probe.out" 2> "$INP_DIR/probe.err" || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE CC1: the probe exited with %s, see %s\n' "$rc" "$INP_DIR/probe.out"
}

# inp_note prints the note of a PASS.
inp_note() {
  printf 'The click on Press me gave trusted mousedown, mouseup, and click. The type in Name gave trusted keys and the input LBA-TYPED-1. '
  printf 'The type in Password returned use_type_secret with no event and a masked audit. After Meta+A, the type of LBA-CHORD-1 replaced the whole value. Evidence: %s.' "$INP_DIR"
}

# The step. The output folder outlives a run, so the evidence of an earlier run goes
# first. The run has no record, so the seed of the site answers runs on the Chrome of the
# step (cc1_seed --pid, #264), before the marks, so the evidence has none of its lines.
inp_run() {
  local audit=$LBA_TEST_ROOT/state/audit.jsonl log=$LBA_GATE_OUT/server.log at_audit at_log line rc=0
  INP_DIR=${LBA_GATE_OUT:?}/cc1
  rm -rf -- "$INP_DIR"
  mkdir -- "$INP_DIR"
  cc2_start Default
  cc1_ready
  cc1_seed --pid
  at_audit=$(inp_size "$audit")
  at_log=$(inp_size "$log")
  inp_probe
  inp_settle "$log" "$at_log"
  inp_since "$audit" "$at_audit" > "$INP_DIR/audit.jsonl"
  inp_since "$log" "$at_log" > "$INP_DIR/server.log"
  m1_scratch stop
  line=$("$M1_BIN/cc1verdict" "$INP_DIR" 2> "$INP_DIR/verdict.err") || rc=$?
  case "$rc:$line" in
    '0:CC1 PASS') m1_note "$(inp_note)" ;;
    '1:CC1 FAIL '*) m1_fail "${line#CC1 FAIL }" ;;
    *) m1_fail "cc1verdict exited with $rc: $line $(cat -- "$INP_DIR/verdict.err")" ;;
  esac
}

inp_steps() {
  if [ "$M1_DRY" = 1 ]; then
    inp_calls
    cc1_seed --pid # The SEED line of the seed in inp_run.
  fi
  m1_step CC1 "A ref from read_page makes a trusted click and trusted key events, and a password field gets no key" inp_run
}

# inp_main turns GATE_DRY_RUN=1 into --dry-run. A real run arms inp_line first, so a stop
# before m1_main arms m1_at_exit still ends with the CC1 line. An empty first argument is
# a real run in m1_main, so it counts as no argument here too.
inp_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  [ -n "${1:-}" ] || trap inp_line EXIT
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || inp_main "$@"

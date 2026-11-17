#!/bin/bash
# The CC6 chain script: a profile pick with a label in the side panel binds this browser,
# and browser_status shows the label (issue 144, spec 17.3, Profile pick). Gate step G1
# drives a real scratch Chrome with it, and no person acts (spec 17.1, "Gate runs").
#
# Usage: test/acceptance/m2/cc6.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2/cc6.sh
#
# The dry form prints the prerequisites, the steps, and a PLAN line for each part of the
# CC6 step, and touches no tool. GATE_DRY_RUN selects it only with the value 1, and
# --dry-run is the same. A real run starts Chrome.
#
# This is the section cc6 of the frame in ../m1_chrome.sh, so all safety code stays
# there: the pid rule, the lock read, the stop of a failed step, and the END step. A
# failed CC6 step stops its Chrome, and END still runs.
#
# M1_BIN         As in m1_chrome.sh. A real run also takes cc6verdict from this folder,
#                and the script builds nothing. The build line:
#                go build -tags lbatest -o "$M1_BIN/cc6verdict" ./test/acceptance/m2/cmd/cc6verdict
# CC6_SAVE_WAIT  The seconds to wait for a change of the pairing file after Save, by
#                default 12: the 5 s save wait of the panel, the 5 s lock limit of
#                Upsert, and 2 s more. The tests lower it.
#
# Output: the lines of the frame (PREREQ, PASS, FAIL, NOTE), then EVIDENCE <folder>,
# then one last line CC6 PASS or CC6 FAIL <reason>. The folder cc6 in the EVIDENCE folder
# holds what cc6verdict reads. Exit 0 on CC6 PASS, 1 on CC6 FAIL, and 2 on bad usage.
# The dry form has no CC6 line.
#
# Bash 3.2: no associative arrays, no empty arrays under set -u, and no here-strings or
# here-documents, because bash 3.2 writes those to TMPDIR and the dry form writes nothing.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/../m1_chrome.sh"

M1_SECTIONS=cc6
M1_SOFT=1 # A failed CC6 step must not stop END, which shows the real Chrome untouched.
M1_NOTE_MAX=800

CC6_PROFILE='Profile 1'
CC6_LABEL=LBA-LABEL-1
CC6_SAVE_WAIT=${CC6_SAVE_WAIT:-12}
CC6_DIR=      # The evidence folder of cc6verdict.
CC6_FILE=     # The pairing file of the scratch root.
CC6_RESULT=   # PASS or FAIL of the row CC6, from m1_row.
CC6_REASON=   # The note of the row CC6.
CC6_END=      # PASS or FAIL of the row END.
CC6_END_NOTE= # The note of the row END.

# The one list of the CC6 step, in run order: id|what. Each id has a function cc6_<id>,
# and the dry form prints each line as PLAN <id>: <what>.
CC6_FLOW='unpair|Remove the pairing file, so the panel opens in state B2
pin|Pin the toolbar button in Profile 1/Preferences while no Chrome runs
chrome|scratch start --profile "Profile 1" with no flag, take its pid, and wait for its host
client|Start one client (lba mcp --client-name cc6, no browser choice); its browser_status shows one browser, not paired
before|Save the state of the pairing file before the pick
panel|Press the toolbar button, and wait for the button "Pick a profile"
pick|click-on "Pick a profile", save the form AX dump, click-on the radio "Profile 1"
label|click-on the field "Label", then type LBA-LABEL-1
save|click-on "Save", then poll for a change of the pairing file for up to CC6_SAVE_WAIT seconds
evidence|Wait for state B1, save panel.ax and b1-bound.png, copy the pairing file and its mode
status|The client calls browser_status, the probe ends, and Chrome stops by pid
verdict|cc6verdict reads the evidence and gives CC6 PASS or CC6 FAIL <reason>'

# cc6_ids prints the id of each line of CC6_FLOW. It reads a pipe and not a here-string,
# as the header says.
cc6_ids() {
  local id what
  printf '%s\n' "$CC6_FLOW" | while IFS='|' read -r id what; do
    printf '%s\n' "$id"
  done
}

cc6_unpair() { cc2_unpair; }

cc6_pin() { cc1_pin "$CC6_PROFILE"; }

# cc6_chrome starts the scratch Chrome of the profile. Its pid comes only through
# cc2_start, and cc1_ready waits for its host.
cc6_chrome() {
  cc2_start "$CC6_PROFILE"
  cc1_ready
}

# cc6_client starts the one client of the pick. It has no --profile, so its daemon has
# no browser choice, and each browser_status reads the one connected browser. Step 2
# holds the client until cc6_status writes cc6.go, so step 3 comes after the pick.
cc6_client() {
  local go=$LBA_GATE_OUT/cc6.go
  rm -f -- "$go"
  cc2_probe cc6 "$CC2_STATUS,{\"wait_file\":\"$go\",\"timeout\":\"300s\"},$CC2_STATUS" --client-name cc6
  cc2_want_step 1 '.code == null and (.browser.name // "") != "" and .result.paired == false' \
    "browser_status before the pick (want one browser, not paired)"
}

cc6_before() {
  [ ! -f "$CC6_FILE" ] || cp -- "$CC6_FILE" "$CC6_DIR/pairing-before.json"
}

cc6_panel() {
  cc1_action cc6 cc6-open
  cc2_wait_button "Pick a profile"
}

# The AX role and name of the radio and of the field are unverified, so the form dump
# cc6-form-panel.ax is the evidence that fixes them after a first live run.
cc6_pick() {
  cc2_click "Pick a profile"
  cc1_panel_wait cc6-form 'Pick the profile of this browser'
  cc2_click "$CC6_PROFILE" AXRadioButton
}

# The click puts the focus in the field, and the keys go to the pid of the scratch
# Chrome only.
cc6_label() {
  local rc=0
  cc2_click Label AXTextField
  cc2_activate || m1_fail "uidrive activate exited with $?"
  cc2_ui type "$CC6_LABEL" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive type exited with $rc"
  cc1_panel_wait cc6-typed "$CC6_LABEL"
}

# cc6_changed tells whether the pairing file exists and differs from its copy before the
# pick. GNU cmp can come first in PATH.
cc6_changed() {
  [ -f "$CC6_FILE" ] || return 1
  [ -f "$CC6_DIR/pairing-before.json" ] || return 0
  ! /usr/bin/cmp -s "$CC6_DIR/pairing-before.json" "$CC6_FILE"
}

# A file that does not change is a note and not a failure here, because cc6verdict
# names it with what the panel shows.
cc6_save() {
  local n=0 tries=$((CC6_SAVE_WAIT * 5))
  cc2_click Save
  until cc6_changed; do
    if [ "$n" -ge "$tries" ]; then
      printf 'NOTE CC6: the pairing file did not change in %s s\n' "$CC6_SAVE_WAIT"
      return 0
    fi
    sleep 0.2
    n=$((n + 1))
  done
}

# panel.ax is the dump of the window after Save. GNU stat can come first in PATH.
cc6_evidence() {
  cc1_panel_wait cc6-b1 '="Change"'
  cp -- "$LBA_GATE_OUT/cc6-b1-panel.ax" "$CC6_DIR/panel.ax"
  cc1_shot b1-bound
  if [ -f "$CC6_FILE" ]; then
    cp -- "$CC6_FILE" "$CC6_DIR/pairing-after.json"
    /usr/bin/stat -f %Lp "$CC6_FILE" > "$CC6_DIR/pairing-after.mode"
  fi
}

# cc6_reply waits for the line of probe step 3, as cc2_block does, and leaves its check
# to cc6verdict, so a failed call gets its reason there. cc2_probe_stop alone sends TERM
# after CC2_STOP_TRIES, which can come before the call ends. A probe that has gone
# writes no more, so the file gets one more read and the wait ends.
cc6_reply() {
  local out=$LBA_GATE_OUT/cc6.out line gone=0 end=$((SECONDS + 70))
  while :; do
    line=$(/usr/bin/jq -c 'select(.kind == "call" and .step == 3)' "$out" 2> /dev/null) || true
    [ -z "$line" ] || return 0
    if [ "$gone" = 1 ] || [ "$SECONDS" -ge "$end" ]; then
      printf 'NOTE CC6: no line of probe step 3 in cc6.out\n'
      return 0
    fi
    if cc2_probe_gone "$out"; then
      gone=1
    else
      sleep 0.1
    fi
  done
}

cc6_status() {
  local rc=0
  : > "$LBA_GATE_OUT/cc6.go"
  cc6_reply
  cc2_probe_stop || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE CC6: the probe exited with %s\n' "$rc"
  cp -- "$LBA_GATE_OUT/cc6.out" "$CC6_DIR/probe.out"
  m1_scratch stop
}

# cc6_verdict keeps the line of cc6verdict in verdict.txt, which the verdict ignores.
cc6_verdict() {
  local line rc=0
  line=$("$M1_BIN/cc6verdict" "$CC6_DIR") || rc=$?
  printf '%s\n' "$line" > "$CC6_DIR/verdict.txt"
  case "$rc:$line" in
    '0:CC6 PASS')
      m1_note "${CC1_PANEL}One 0600 record: $CC6_PROFILE, $CC6_LABEL, a browser_id. browser_status: paired, $CC6_PROFILE, $CC6_LABEL. Image for the second subagent: b1-bound.png (want: state B1)."
      ;;
    '1:CC6 FAIL '*) m1_fail "${line#CC6 FAIL }" ;;
    *) m1_fail "cc6verdict exited with $rc and printed: $line" ;;
  esac
}

# cc6_run is the CC6 step. The output folder outlives a run, so no file of an earlier run
# can stand as evidence of this one.
cc6_run() {
  local id
  CC6_DIR=${LBA_GATE_OUT:?}/cc6
  CC6_FILE=$LBA_TEST_ROOT/state/pairing.json
  rm -rf -- "$CC6_DIR"
  rm -f -- "$LBA_GATE_OUT/b1-bound.png" "$LBA_GATE_OUT"/cc6-*.ax
  mkdir -- "$CC6_DIR"
  for id in $(cc6_ids); do
    "cc6_$id"
  done
}

cc6_steps() {
  local id what
  for id in $(cc6_ids); do
    if ! declare -F "cc6_$id" > /dev/null; then
      printf 'FAIL CC6: no function cc6_%s\n' "$id"
      exit 1
    fi
  done
  m1_step CC6 "A profile pick with a label in the side panel binds this browser, and browser_status shows the label" cc6_run
  [ "$M1_DRY" = 1 ] || return 0
  printf '%s\n' "$CC6_FLOW" | while IFS='|' read -r id what; do
    printf 'PLAN %s: %s\n' "$id" "$what"
  done
}

cc6_prereqs() {
  printf 'PREREQ tool cc6verdict: in M1_BIN, built by go build -tags lbatest -o "$M1_BIN/cc6verdict" ./test/acceptance/m2/cmd/cc6verdict\n'
  printf 'PREREQ profiles: scratch setup prepares Default and Profile 1, and CC6 runs Profile 1\n'
  case $CC6_SAVE_WAIT in
    '' | *[!0-9]*) m1_fail "CC6_SAVE_WAIT is '$CC6_SAVE_WAIT', want whole seconds" ;;
  esac
  if [ "$M1_DRY" = 0 ] && [ -n "$M1_BIN" ]; then
    [ -x "$M1_BIN/cc6verdict" ] ||
      m1_fail "no tool $M1_BIN/cc6verdict: go build -tags lbatest -o \"\$M1_BIN/cc6verdict\" ./test/acceptance/m2/cmd/cc6verdict"
  fi
}

# m1_row replaces the row of the frame. CC6 writes no table, and cc6_say reads these.
m1_row() {
  case $1 in
    CC6)
      CC6_RESULT=$2
      CC6_REASON=$3
      ;;
    END)
      CC6_END=$2
      CC6_END_NOTE=$3
      ;;
  esac
}

# m1_at_exit replaces the hook of the frame, so the CC6 line comes last.
m1_at_exit() {
  cc2_server_stop
  cc6_say
}

# cc6_say prints the evidence folder and the one CC6 line. A run with no CC6 row stopped
# at a prerequisite or a missing function, and its FAIL line names the cause.
cc6_say() {
  local reason=
  [ -z "${LBA_GATE_OUT:-}" ] || printf 'EVIDENCE %s\n' "$LBA_GATE_OUT"
  case $CC6_RESULT in
    PASS) ;;
    FAIL) reason=$CC6_REASON ;;
    *) reason='the run stopped before the CC6 step, see the FAIL line above' ;;
  esac
  if [ -n "$CC6_RESULT" ]; then
    case $CC6_END in
      PASS) ;;
      FAIL) reason="${reason:+$reason; }END: $CC6_END_NOTE" ;;
      *) reason="${reason:+$reason; }the run ended before END" ;;
    esac
  fi
  if [ -z "$reason" ]; then
    printf 'CC6 PASS\n'
  else
    printf 'CC6 FAIL %s\n' "${reason//$'\n'/ }"
  fi
}

# cc6_main arms cc6_say for a real run first, so a failed prerequisite still gives the
# CC6 line. m1_main replaces that trap with m1_at_exit, which calls cc6_say, so a run
# prints exactly one CC6 line.
cc6_main() {
  local arg=${1:-}
  if [ "$#" -gt 1 ] || { [ "$#" = 1 ] && [ "$arg" != --dry-run ]; }; then
    printf 'usage: %s [--dry-run]\n       GATE_DRY_RUN=1 %s\n' "$0" "$0" >&2
    exit 2
  fi
  [ "${GATE_DRY_RUN:-}" != 1 ] || arg=--dry-run
  [ "$arg" = --dry-run ] || trap cc6_say EXIT
  m1_main "$arg"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || cc6_main "$@"

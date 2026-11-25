#!/bin/bash
# The M1 gate script: gate G1 drives a real scratch Chrome with it, and no person
# acts (spec 17.1, "Gate runs"). test/gate/README.md has the tools.
#
# Usage: test/acceptance/m1_chrome.sh [--dry-run]
#
# --dry-run prints the prerequisites and each step, and touches no tool. A real run
# starts Chrome, and make acceptance-chrome is the way to it.
#
# test/investigate/run.sh, test/investigate/m2/run.sh, test/investigate/m22/run.sh, the chain scripts
# test/acceptance/m2/cc*.sh, and the M2.1 gate scripts test/acceptance/m2_chrome.sh and
# m2_lifecycle.sh source this file to use the frame, and each runs its own section. A
# sourced copy runs no step. A sourcing script can replace m1_at_exit,
# m1_row, and cc2_prepare, and it can set M1_SECTIONS, M1_SOFT, and M1_NOTE_MAX after
# the source.
#
# M1_BIN    The folder of scratch, uidrive, lba, probe, and server. A real run needs
#           it, and the script builds nothing. --dry-run does not.
# M1_CHROME_PLIST
#           The Info.plist that gives the Chrome version. The default is the file in
#           the app bundle. The tests set it, so a stub run reads nothing of Chrome.
# M1_SECTIONS
#           The sections to run, in order. Each name has a <name>_steps function. A
#           test of one section names only that section, so a new section does not
#           change it. A section can also have a <name>_prereqs function, which
#           prints its own PREREQ lines in both modes, and a <name>_after function,
#           which runs its steps after END in both modes: test/acceptance/m2_chrome.sh
#           and m2_lifecycle.sh run there the chain scripts, which each make their own
#           scratch run. The default holds every section, CC2 first, because CC1 needs
#           what its launch and bind prove.
# M1_SETTLE, M1_STOP_TRIES, M1_READY_TRIES, M1_BUTTON_WAIT, M1_PANEL_TRIES, M1_PANEL_POLL
#           The wait for a host link, in seconds, the tries of 0.2 s for a probe to
#           end, the tries of one browser_status for the first host link, the
#           seconds to look for the toolbar button, the tries to find a tool name in
#           the panel, and the seconds between two reads of the panel. The stub tests
#           lower them, because a stub takes no time. A live run needs a poll of 1 s or
#           more, because UC8 waits one poll to reach a later second.
# M1_PRESS_WAIT
#           The seconds from the moment a control shows to its click in cc2_click, by
#           default 0.6. The prompt page takes no press for 500 ms after it builds a prompt
#           (PRESS_DELAY_MS of extension/src/prompt_view.ts, #249), and gaterun seed waits
#           600 ms for the same reason. The stub tests set it to 0.
#
# The frame must stay small, and it has no knowledge of a step. Bash 3.2: no
# associative arrays, and no empty arrays under set -u.

set -eu

M1_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
M1_BIN=${M1_BIN:-}
M1_PLIST=${M1_CHROME_PLIST:-/Applications/Google Chrome.app/Contents/Info.plist}
M1_SECTIONS=${M1_SECTIONS:-cc2 cc1}
M1_DRY=0
M1_NOTE=
M1_CHROME_VERSION=
M1_SOFT=0   # 1: a failed step does not end the run. Its step must own its Chrome.
M1_FAILED=0 # The failed steps that did not end the run: soft ones, and each after a lock.
M1_LOCKED=0 # A step found the screen locked, so only END runs after it.
M1_NOTE_MAX=300 # The characters that m1_note keeps.
M1_CHROME_DIR='Library/Application Support/Google/Chrome'
M1_FILE= # The path of the last m1_scratch_file.

m1_scratch() { "$M1_BIN/scratch" "$@"; }

# m1_size prints the size of a file in bytes, 0 for no file. m1_since <file> <bytes> prints
# the part of a file after its first bytes. The audit log and the server log outlive a
# step, so a script keeps only the lines that a step added. m1_audit_file is the audit log
# of the daemons of the run. The M2.1 gate scripts use them, and the chain scripts still
# have their own copies.
m1_size() {
  if [ -f "$1" ]; then
    wc -c < "$1" | tr -d ' '
  else
    printf '0\n'
  fi
}

m1_since() {
  [ -f "$1" ] || return 0
  tail -c "+$(($2 + 1))" -- "$1"
}

m1_audit_file() { printf '%s/state/audit.jsonl' "${LBA_TEST_ROOT:?}"; }

# m1_scrub prints its text as one line for a row, which must stay one row. The table
# gets committed, so fixed words replace the home path and the host name. This comes
# before the cut, which could leave a part of either.
m1_scrub() {
  local text=$* home=${HOME:-} host
  host=$(/bin/hostname 2> /dev/null) || host=
  host=${host%%.*}
  home=${home%/}
  [ -z "$home" ] || text=${text//"$home"/[home]}
  [ -z "$host" ] || text=${text//"$host"/[host]}
  printf '%s' "$text" | tr '\n|' '  ' | cut -c1-"$M1_NOTE_MAX"
}

m1_note() { m1_scrub "$*" > "$M1_NOTE"; }

# m1_fail ends a step, or the run if no step runs yet.
m1_fail() {
  if [ -z "$M1_NOTE" ]; then
    printf 'FAIL prereq: %s\n' "$*"
    exit 1
  fi
  m1_note "$*"
  exit 1
}

m1_row() {
  local file=$LBA_GATE_OUT/M1.md
  if [ ! -e "$file" ]; then
    printf '| Date | Chrome | ID | Result | Evidence |\n|---|---|---|---|---|\n' > "$file"
  fi
  printf '| %s | %s | %s | %s | %s |\n' "$(date +%F)" "$M1_CHROME_VERSION" "$1" "$2" "$3" >> "$file"
}

# m1_step is the only dispatcher, so the dry output cannot drift from the real steps.
# set -e is off inside "if fn", so the step runs in a subshell with its own set -e.
# A failed step always stops its Chrome, which is what makes M1_SOFT safe.
#
# A failed step reads the lock first. A locked screen reads as no window, no match, and no
# image, so the note would name a product fault that the step never saw. Then the line is
# FAIL <id>: the screen locked, a NOTE keeps the note, and each later step prints FAIL
# <id>: not run, the screen locked. END needs no screen and is the proof that the real
# Chrome stayed untouched, so it runs after a lock too, and it is never read as a lock.
m1_step() {
  local id=$1 title=$2 fn=$3 rc note
  if ! declare -F "$fn" > /dev/null; then
    printf 'FAIL %s: no function %s\n' "$id" "$fn"
    exit 1
  fi
  if [ "$M1_DRY" = 1 ]; then
    printf 'STEP %s: %s\n' "$id" "$title"
    return 0
  fi
  if [ "$M1_LOCKED" = 1 ] && [ "$fn" != m1_end ]; then
    M1_FAILED=$((M1_FAILED + 1))
    printf 'FAIL %s: not run, the screen locked\n' "$id"
    m1_row "$id" FAIL "not run, the screen locked"
    return 0
  fi
  M1_NOTE=$LBA_GATE_OUT/step-note
  : > "$M1_NOTE"
  set +e
  ( set -e; "$fn" )
  rc=$?
  set -e
  note=$(cat "$M1_NOTE")
  if [ "$rc" = 0 ]; then
    printf 'PASS %s: %s\n' "$id" "$note"
    m1_row "$id" PASS "$note"
    return 0
  fi
  note=${note:-the step exited with $rc}
  local line=$note row=$note locked=0
  if [ "$fn" != m1_end ] && m1_locked; then
    locked=1
    M1_LOCKED=1
    line="the screen locked"
    row="the screen locked. The step saw: $note"
  fi
  printf 'FAIL %s: %s\n' "$id" "$line"
  [ "$locked" = 0 ] || printf 'NOTE %s: the step saw: %s\n' "$id" "$note"
  m1_row "$id" FAIL "$row"
  m1_scratch stop || true
  if [ "$M1_SOFT" = 1 ] || [ "$locked" = 1 ]; then
    M1_FAILED=$((M1_FAILED + 1))
    return 0
  fi
  exit 1
}

# m1_locked reads the lock of the session with uidrive check, which names no pid. A read
# that fails is no lock, so the step keeps its own note.
m1_locked() {
  local out
  out=$(cc2_ui check 2>> "$LBA_GATE_OUT/uidrive.log") || return 1
  case $out in
    *screen_locked=true*) return 0 ;;
  esac
  return 1
}

# m1_prereq_lines prints the frame facts in both modes, so it runs no tool.
m1_prereq_lines() {
  printf 'PREREQ grants: macOS Accessibility and Screen Recording for this terminal, and an unlocked screen. scratch preflight checks them\n'
  printf 'PREREQ tools: scratch, uidrive, lba with tag lbatest, probe, and server in M1_BIN\n'
  printf 'PREREQ cliclick: uidrive click-on needs it. scratch preflight checks it\n'
  printf 'PREREQ jq: /usr/bin/jq\n'
  printf 'PREREQ extension build: extension/dist/worker.js\n'
  printf 'PREREQ Chrome version source: %s\n' "$M1_PLIST"
}

m1_prereqs() {
  local tool
  M1_CHROME_VERSION=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$M1_PLIST") ||
    m1_fail "no Chrome version in $M1_PLIST"
  printf 'PREREQ Chrome version: %s\n' "$M1_CHROME_VERSION"
  for tool in scratch uidrive lba probe server; do
    [ -x "$M1_BIN/$tool" ] || m1_fail "no tool $M1_BIN/$tool"
    printf 'PREREQ tool %s: %s\n' "$tool" "$M1_BIN/$tool"
  done
  # A build with no tag ignores the scratch variables, so its browser_launch and its
  # register would reach the real Chrome. Only a tagged build holds this name.
  grep -aq LBA_TEST_CHROME_HOME "$M1_BIN/lba" || m1_fail "$M1_BIN/lba has no tag lbatest"
  [ -x /usr/bin/jq ] || m1_fail "no /usr/bin/jq"
  [ -f "$M1_ROOT/extension/dist/worker.js" ] || m1_fail "no extension/dist/worker.js: run make build"
  printf 'PREREQ extension: %s\n' "$M1_ROOT/extension/dist/worker.js"
}

# The last step. The check of the real pids in stop --pass is the evidence that the
# real Chrome stayed untouched.
m1_end() {
  local out
  out=$(m1_scratch stop --pass 2>&1) || m1_fail "scratch stop --pass: $out"
  m1_note "scratch stop --pass found the real Chrome pids unchanged. $out"
}

# === CC2 start ===

CC2_CHROME='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
CC2_LAUNCH='{"call":"browser_launch","timeout":"60s"}'
CC2_STATUS='{"call":"browser_status","timeout":"30s"}'
CC2_SETTLE=${M1_SETTLE:-3} # Each host needs this time to link to a new daemon.
CC2_PRESS_WAIT=${M1_PRESS_WAIT:-0.6} # From the moment a control shows to its click (#249).
CC2_STOP_TRIES=${M1_STOP_TRIES:-50}
CC2_EXT_ID=
CC2_PORT=
CC2_SERVER_PID=
CC2_PROBES= # The probes of a step that still run, as pid:name, split by spaces.
CC2_OUT=

# CC2_PID is the scratch Chrome of a step. uidrive does not tie its pid to the scratch
# run, so a wrong pid can reach the real Chrome. cc2_take_pid is the one place that
# sets it, and cc2_start and cc2_adopt are the one source. cc2_ui is the one caller
# of uidrive, and the ps check of T19 only reads the pid. Its verb check reads the lock
# of the session and takes no pid, so the frame can call it after a step has ended.
CC2_PID=

cc2_take_pid() {
  case $1 in
    '' | 0* | *[!0-9]*) m1_fail "scratch gave no plain pid: '$1'" ;;
  esac
  CC2_PID=$1
}

cc2_start() {
  local out
  out=$(m1_scratch start --profile "$1" --owner $$) || m1_fail "scratch start failed"
  cc2_take_pid "$out"
}

# cc2_adopt takes the Chrome that browser_launch started. It needs a loop, because
# adopt exits 1 until the lock exists.
cc2_adopt() {
  local out end=$((SECONDS + 15))
  until out=$(m1_scratch adopt --owner $$ 2> /dev/null); do
    [ "$SECONDS" -lt "$end" ] || m1_fail "no scratch Chrome to adopt after 15 s, see $CC2_OUT"
    sleep 1
  done
  cc2_take_pid "$out"
}

cc2_ui() {
  local action=$1
  shift
  if [ "$action" != check ]; then
    [ -n "$CC2_PID" ] || m1_fail "uidrive $action with an empty CC2_PID"
    set -- "$CC2_PID" "$@"
  fi
  "$M1_BIN/uidrive" "$action" "$@"
}

# cc2_activate brings the scratch Chrome to the front, and it is the one activate of G1 and
# G2. uidrive activate returns when the front guard and the key-focus check of a key pass,
# or at its limit with exit 3 (test/gate/README.md, Key focus), so no fixed sleep follows
# it. Exit 3 is no failure here: the key or click that comes next has its own guards, and
# they decide. Any other code, such as 1 for an AX error, goes back to the caller.
cc2_activate() {
  local rc=0
  cc2_ui activate >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  [ "$rc" != 3 ] || rc=0
  return "$rc"
}

# cc2_kind names a control of one AX role in a message: "button" for AXButton, as the M1
# messages say, or else the role, so a missing radio or field is not called a button.
cc2_kind() {
  if [ "$1" = AXButton ]; then
    printf 'button'
  else
    printf '%s' "$1"
  fi
}

# cc2_find <action> <name> [role] runs one uidrive action on a control of role [role], by
# default AXButton, and returns the exit code of the last try. It retries while no
# control shows, because the prompt opens only after the 15-second window of the call,
# and a control of the side panel can show only some time after a click.
cc2_find() {
  local action=$1 name=$2 role=${3:-AXButton} rc end=$((SECONDS + 40))
  while :; do
    rc=0
    cc2_ui "$action" --role "$role" --name "$name" || rc=$?
    [ "$rc" = 4 ] || return "$rc"
    [ "$SECONDS" -lt "$end" ] || m1_fail "no $name $(cc2_kind "$role") after 40 s, see $CC2_OUT"
    sleep 1
  done
}

cc2_wait_button() {
  local rc=0
  cc2_find list "$1" > /dev/null 2>&1 || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive list $1 exited with $rc"
}

# cc2_act <action> <name> [role] runs press or click-on on one control of role [role], by
# default AXButton. After exit 5 it acts on --index 0 once, and the caller checks the
# outcome, so a wrong pick fails the step. Exit 5 comes before the guard reads the front
# pid, so exit 3 can come from either try, and it goes back to the caller.
cc2_act() {
  local action=$1 name=$2 role=${3:-AXButton} rc=0 list
  cc2_find "$action" "$name" "$role" >> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  case $rc in
    0) return 0 ;;
    5) ;;
    *) return "$rc" ;;
  esac
  list=$LBA_GATE_OUT/many-$name-$SECONDS.list
  cc2_ui list --role "$role" --name "$name" > "$list" || true
  printf 'NOTE more than one %s %s, see %s\n' "$name" "$(cc2_kind "$role")" "$list"
  rc=0
  cc2_ui "$action" --role "$role" --name "$name" --index 0 >> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  case $rc in
    0 | 3) return "$rc" ;;
    *) m1_fail "uidrive $action $name --index 0 exited with $rc" ;;
  esac
}

# cc2_press presses a control of Chrome's own window, such as Cancel on the debugger
# bar. It did not work on the prompt page, see cc2_click.
cc2_press() {
  local rc=0
  cc2_act press "$1" || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive press $1 exited with $rc"
}

# cc2_click <name> [role] clicks one control of role [role], by default AXButton, such as
# a button of the prompt page, or a radio or a field of the side panel. AXPress on a
# button of the prompt page returns success and fires no event in the page (issue 58),
# so a press would leave the prompt open. The prompt page also takes no press for 500 ms
# after it builds a prompt (#249), so a click as soon as the button shows would leave the
# prompt open too. So the click first waits until the control shows, with the retry of
# cc2_find, and then CC2_PRESS_WAIT more. A click goes through the focus guard. If the
# guard refuses, the usual cause is another app in front, so the scratch Chrome comes
# forward once and the guard reads again. A window of this Chrome over the match stays
# there, and the second refusal fails the step. The second click comes as soon as
# cc2_activate returns.
cc2_click() {
  local name=$1 role=${2:-AXButton} rc=0
  cc2_find list "$name" "$role" > /dev/null 2>> "$LBA_GATE_OUT/uidrive.log" || true
  sleep "$CC2_PRESS_WAIT"
  cc2_act click-on "$name" "$role" || rc=$?
  if [ "$rc" = 3 ]; then
    cc2_activate || m1_fail "uidrive activate exited with $?"
    rc=0
    cc2_act click-on "$name" "$role" || rc=$?
  fi
  [ "$rc" = 0 ] || m1_fail "uidrive click-on $name exited with $rc"
}

# cc2_probe starts one probe in the background, on lba mcp with the flags that follow
# the list. The list ends in a wait_file, because a probe must not cancel: a cancel in
# the window opens no prompt. cc2_probe_stop releases it. A step can have more than
# one probe at a time. CC2_OUT then names the last one.
cc2_probe() {
  local name=$1 list=$2 fin=$LBA_GATE_OUT/$1.done
  shift 2
  CC2_OUT=$LBA_GATE_OUT/$name.out
  rm -f -- "$fin"
  : > "$CC2_OUT" # cc2_block must find the file.
  printf '[%s,{"wait_file":"%s","timeout":"180s"}]\n' "$list" "$fin" > "$LBA_GATE_OUT/$name.json"
  "$M1_BIN/probe" --calls "$LBA_GATE_OUT/$name.json" -- "$M1_BIN/lba" mcp "$@" \
    < /dev/null > "$CC2_OUT" 2> "$LBA_GATE_OUT/$name.err" &
  CC2_PROBES="$CC2_PROBES $!:$name"
  trap cc2_probe_stop EXIT # A failed step must leave no probe.
}

# cc2_settled starts a probe whose calls wait until each host has linked to the new
# daemon. A browser that links during the call counts as a new browser.
cc2_settled() {
  local name=$1 list=$2 go=$LBA_GATE_OUT/$1.go
  shift 2
  rm -f -- "$go"
  cc2_probe "$name" "{\"wait_file\":\"$go\",\"timeout\":\"30s\"},$list" "$@"
  sleep "$CC2_SETTLE"
  : > "$go"
}

# cc2_probe_stop stops each probe of the step by its recorded pid. It is the EXIT trap
# of a step, so a failed step leaves no probe. It returns the last exit code that is
# not 0.
cc2_probe_stop() {
  local probes=$CC2_PROBES probe pid end rc=0 n
  CC2_PROBES=
  for probe in $probes; do
    : > "$LBA_GATE_OUT/${probe#*:}.done"
  done
  for probe in $probes; do
    pid=${probe%%:*}
    n=0
    while kill -0 "$pid" 2> /dev/null && [ "$n" -lt "$CC2_STOP_TRIES" ]; do
      sleep 0.2
      n=$((n + 1))
    done
    if kill -0 "$pid" 2> /dev/null; then
      kill -TERM "$pid" 2> /dev/null || true
    fi
    end=0
    wait "$pid" 2> /dev/null || end=$?
    [ "$end" = 0 ] || rc=$end
  done
  return "$rc"
}

cc2_probe_end() {
  local rc=0
  cc2_probe_stop || rc=$?
  [ "$rc" = 0 ] || m1_fail "probe exited with $rc, see $CC2_OUT"
}

# cc2_probe_gone tells whether no probe can still write output file $1. A foreground
# probe has ended, and cc2_probe_stop takes a stopped one out of CC2_PROBES, so a file
# with no entry is whole. Signal 0 sends nothing.
cc2_probe_gone() {
  local probe
  for probe in $CC2_PROBES; do
    if [ "$LBA_GATE_OUT/${probe#*:}.out" = "$1" ]; then
      if kill -0 "${probe%%:*}" 2> /dev/null; then
        return 1
      fi
      return 0
    fi
  done
  return 0
}

# cc2_step_line <file> <step> prints the probe line of one list step, counted from 1. It
# waits, because the probe runs in the background. 70 s is above the 60 s limit of a
# call. A probe that has gone writes no more, so the file gets one more read and the
# wait ends. It returns 1 when no line comes in 70 s, and 2 when the probe has ended
# with no line, and leaves the failure to the caller.
#
# This is a stream parse and not jq -R. jq -R reads a line in parts, and a multi-byte
# character on the edge of a part becomes U+FFFD (issue 61, seen at 6 KB). The probe
# prints one JSON object per line, so only the last line can be a part. There, jq stops
# after the lines before it and fails, so its exit code and its message mean nothing.
cc2_step_line() {
  local out=$1 step=$2 line gone=0 end=$((SECONDS + 70))
  while :; do
    line=$(/usr/bin/jq -c --argjson s "$step" 'select(.kind == "call" and .step == $s)' "$out" 2> /dev/null) || true
    if [ -n "$line" ]; then
      printf '%s\n' "$line"
      return 0
    fi
    [ "$gone" = 0 ] || return 2
    [ "$SECONDS" -lt "$end" ] || return 1
    if cc2_probe_gone "$out"; then
      gone=1
    else
      sleep 0.1
    fi
  done
}

# cc2_block prints the block of one list step, counted from 1, and fails the step when
# the line does not come or the call has no result.
cc2_block() {
  local step=$1 line rc=0
  line=$(cc2_step_line "$CC2_OUT" "$step") || rc=$?
  case $rc in
    0) ;;
    2) m1_fail "no reply to probe step $step in $CC2_OUT, and the probe has ended" ;;
    *) m1_fail "no reply to probe step $step in $CC2_OUT" ;;
  esac
  printf '%s\n' "$line" | /usr/bin/jq -e -c 'select(.status == "result") | .text | fromjson' ||
    m1_fail "probe step $step: $line"
}

# cc2_want fails the step unless the JSON fits the jq filter. jq arguments can follow
# the text.
cc2_want() {
  local block=$1 filter=$2 what=$3
  shift 3
  printf '%s\n' "$block" | /usr/bin/jq -e "$@" "$filter" > /dev/null 2>&1 || m1_fail "$what: $block"
}

# cc2_want_step is cc2_want on the block of one list step.
cc2_want_step() {
  local step=$1 filter=$2 what=$3 block
  shift 3
  block=$(cc2_block "$step")
  cc2_want "$block" "$filter" "$what" "$@"
}

cc2_unpair() { rm -f -- "$LBA_TEST_ROOT/state/pairing.json"; }

cc2_no_record() {
  [ ! -e "$LBA_TEST_ROOT/state/pairing.json" ] || m1_fail "a pairing file with no confirm"
}

cc2_records() {
  local file=$LBA_TEST_ROOT/state/pairing.json mode
  [ -f "$file" ] || m1_fail "no pairing file"
  mode=$(/usr/bin/stat -f %Lp "$file") # GNU stat can come first in PATH.
  [ "$mode" = 600 ] || m1_fail "pairing mode $mode, want 600"
  /usr/bin/jq -e --argjson n "$1" 'length == $n' "$file" > /dev/null || m1_fail "want $1 records: $(cat "$file")"
}

cc2_server_stop() {
  if [ -n "$CC2_SERVER_PID" ]; then
    kill -TERM "$CC2_SERVER_PID" 2> /dev/null || true
    wait "$CC2_SERVER_PID" 2> /dev/null || true
  fi
}

# m1_at_exit is the one EXIT trap of the main shell, and m1_main arms it. The script
# that sources this file adds to it by replacing this function, not by a trap of its
# own. That script may arm m1_at_exit before m1_main, which arms it again, so an exit at
# a prerequisite still runs the hook.
m1_at_exit() { cc2_server_stop; }

# cc2_server serves test/pages, or the folder $1, which the M2.1 kit uses for a copy.
cc2_server() {
  local err=$LBA_GATE_OUT/server.err n=0
  # The redirect runs in the child, and a loaded child can open the file after the
  # first read. That read would find no file, or the port of an earlier run (#179).
  : > "$err"
  CC2_PORT=
  "$M1_BIN/server" --addr 127.0.0.1:0 --pages "${1:-$M1_ROOT/test/pages}" --log "$LBA_GATE_OUT/server.log" \
    < /dev/null > /dev/null 2> "$err" &
  CC2_SERVER_PID=$!
  while [ -z "$CC2_PORT" ]; do
    [ "$n" -lt 100 ] || m1_fail "no port in $err"
    sleep 0.1
    n=$((n + 1))
    CC2_PORT=$(sed -n 's|^listening on http://127\.0\.0\.1:\([0-9][0-9]*\)$|\1|p' "$err")
  done
}

# cc2_prepare runs in the main shell, so the export lines stay for each step. eval of
# the output alone would hide a failed prepare.
cc2_prepare() {
  local exports second a
  exports=$(m1_scratch prepare) || m1_fail "scratch prepare failed"
  eval "$exports"
  : "${LBA_TEST_CHROME_HOME:?}" "${LBA_TEST_ROOT:?}" "${LBA_GATE_OUT:?}"
  a=$LBA_GATE_OUT/ext-a
  rm -rf -- "$a" "$LBA_GATE_OUT/ext-b"
  rsync -a --exclude=/node_modules "$M1_ROOT/extension/" "$a/" || m1_fail "no copy of the extension in $a"
  CC2_EXT_ID=$(m1_scratch setup --ext "$a") || m1_fail "scratch setup failed for Default"
  [ -n "$CC2_EXT_ID" ] || m1_fail "scratch setup gave no extension ID"
  second=$(m1_scratch setup --ext "$a" --profile "Profile 1") || m1_fail "scratch setup failed for Profile 1"
  [ "$second" = "$CC2_EXT_ID" ] || m1_fail "extension ID $second in Profile 1, want $CC2_EXT_ID"
  "$M1_BIN/lba" register || m1_fail "lba register failed"
  cc2_server
}

# T19: a launch with Chrome closed gives a normal Chrome. Its navigate is the first call of
# the run on a page, before the seed after CC1-BIND, so the step answers the site prompt of
# the test server itself (spec 17.4, Site permission; #264). The answer stays in Default.
cc2_t19() {
  local line tab='"$tab.tab_id"'
  cc2_probe t19 "$CC2_LAUNCH,$CC2_LAUNCH,{\"call\":\"tab_open\",\"timeout\":\"30s\",\"save\":\"tab\"},\
{\"call\":\"navigate\",\"args\":{\"tab_id\":$tab,\"url\":\"http://127.0.0.1:$CC2_PORT/state.html\"},\"timeout\":\"30s\"},\
{\"call\":\"page_text\",\"args\":{\"tab_id\":$tab},\"timeout\":\"30s\"}" --profile Default
  cc2_adopt
  cc2_click Confirm
  cc2_click "Always allow"
  cc2_want_step 1 '.result.started == true' "first call"
  cc2_want_step 2 '.result.started == false' "second call"
  cc2_want_step 5 '.page.text | contains("webdriver: false")' "page_text"
  line=$(ps -ww -o command= -p "$CC2_PID")
  [ "$line" = "$CC2_CHROME --profile-directory=Default" ] || m1_fail "ps line: $line"
  cc2_records 1
  cc2_probe_end
  m1_scratch stop
  m1_note "started true, then false. webdriver false. ps line: $line"
}

# UC7: the real Decline control, and then a Confirm from a new daemon.
cc2_uc7() {
  cc2_unpair
  cc2_probe uc7-decline "$CC2_LAUNCH" --profile Default
  cc2_adopt
  cc2_wait_button Decline
  cc2_ui shot "$LBA_GATE_OUT/uc7-prompt.png" >> "$LBA_GATE_OUT/uidrive.log"
  cc2_click Decline
  cc2_want_step 1 '.code == "bind_declined" and .source == "user"' "Decline"
  cc2_no_record
  cc2_probe_end
  cc2_settled uc7-confirm "$CC2_LAUNCH" --profile Default
  cc2_click Confirm
  cc2_want_step 2 '.result.paired == true and .result.started == false' "Confirm"
  cc2_records 1
  cc2_want "$(cat "$LBA_TEST_ROOT/state/pairing.json")" '.[0].profile_directory == "Default"' "record"
  cc2_probe_end
  m1_scratch stop
  m1_note "Decline gave bind_declined and no file. Confirm gave one 0600 record. Image: uc7-prompt.png"
}

# UC6, open: the call hands off to a Chrome that has the profile open.
cc2_uc6_open() {
  cc2_unpair
  cc2_start Default
  cc2_settled uc6-open "$CC2_LAUNCH" --profile Default
  cc2_click Confirm
  cc2_want_step 2 '.code == null and .result.started == false and .result.paired == true' "open profile"
  cc2_records 1
  cc2_probe_end
  m1_scratch stop
  m1_note "started false, no launch_failed, one record"
}

# UC6, closed: the call hands off to a Chrome that has only another profile open. It
# keeps the record of UC6-open, so Default is paired.
cc2_uc6_closed() {
  cc2_start Default
  cc2_settled uc6-closed "$CC2_LAUNCH" --profile "Profile 1"
  cc2_click Confirm
  cc2_want_step 2 '.code == null and .result.started == false and .browser.profile == "Profile 1"' "closed profile"
  cc2_records 2
  cc2_probe_end
  m1_scratch stop
  m1_note "started false, no launch_failed, two records"
}

# UC18: two unpaired browsers and no choice. A Decline keeps the second one unpaired.
cc2_uc18() {
  cc2_unpair
  cc2_start Default
  cc2_settled uc18-decline '{"call":"browser_launch","args":{"profile":"Profile 1"},"timeout":"60s"}'
  cc2_click Decline
  cc2_want_step 2 '.code == "bind_declined"' "Decline of Profile 1"
  cc2_no_record
  cc2_probe_end
  cc2_settled uc18-both "$CC2_LAUNCH,$CC2_STATUS"
  cc2_want_step 2 '.code == "ambiguous_browser"' "browser_launch"
  cc2_want_step 3 '.code == "ambiguous_browser"' "browser_status"
  cc2_no_record
  cc2_probe_end
  m1_scratch stop
  m1_note "browser_launch and browser_status gave ambiguous_browser, and no pairing file"
}

# The folder must come back in each case, because a later step can need it.
cc2_uc12_end() {
  if [ -d "$LBA_GATE_OUT/ext-b" ]; then
    mv -- "$LBA_GATE_OUT/ext-b" "$LBA_GATE_OUT/ext-a" || exit 1
  fi
}

# UC12: the extension ID comes from the key, so a moved folder keeps it. The step
# changes the scratch variables, and they end with this subshell. The second home has
# its own stop --pass, which is the stop of this step.
cc2_uc12() {
  local origin="chrome-extension://$CC2_EXT_ID/" parent exports id reg
  m1_scratch_file uc12 NativeMessagingHosts/lba.host.json
  reg=$M1_FILE
  /usr/bin/jq -e --arg o "$origin" '.allowed_origins | index($o) != null' "$reg" > /dev/null ||
    m1_fail "$reg does not name $origin"
  trap cc2_uc12_end EXIT
  mv -- "$LBA_GATE_OUT/ext-a" "$LBA_GATE_OUT/ext-b"
  parent=$(dirname "$LBA_TEST_CHROME_HOME")
  exports=$(m1_scratch prepare --home "$parent/home2" --root "$parent/root2") || m1_fail "second prepare failed"
  eval "$exports"
  id=$(m1_scratch setup --ext "$LBA_GATE_OUT/ext-b") || m1_fail "second setup failed"
  [ "$id" = "$CC2_EXT_ID" ] || m1_fail "extension ID $id after the move, want $CC2_EXT_ID"
  m1_scratch stop --pass
  m1_note "extension ID $id after the move, and the registration file names it"
}

cc2_steps() {
  m1_step T19 "browser_launch gives a normal Chrome, and a second call starts nothing" cc2_t19
  m1_step UC7 "Decline leaves no record, and Confirm writes one 0600 record" cc2_uc7
  m1_step UC6-open "A hand-off to an open profile gives started false" cc2_uc6_open
  m1_step UC6-closed "A hand-off with the profile closed gives started false" cc2_uc6_closed
  m1_step UC18 "Two unpaired browsers and no choice give ambiguous_browser" cc2_uc18
  m1_step UC12 "A moved extension folder keeps its ID and its registration" cc2_uc12
}

# === CC2 end ===

# === CC1 start ===

CC1_OPEN='{"call":"tab_open","args":{},"timeout":"30s","save":"tab"}'
CC1_TEXT='{"call":"page_text","args":{"tab_id":"$tab.tab_id"},"timeout":"40s"}'
CC1_LIST='{"call":"tab_list","timeout":"30s"}'
CC1_MARKER=LBA-TEXT-MARKER-7
CC1_AX_TREE=Accessibility.getFullAXTree
CC1_READY_TRIES=${M1_READY_TRIES:-20}
CC1_BUTTON_WAIT=${M1_BUTTON_WAIT:-15}
CC1_PANEL_TRIES=${M1_PANEL_TRIES:-5}
CC1_CLOSE_TRIES=10
CC1_PANEL_POLL=${M1_PANEL_POLL:-1}
CC1_DARK_ROWS=2 # A full list of this many rows or less read no window. See cc1_dump.
CC1_BAD=   # The steps of a NAV row that gave a false timeout.
CC1_PANEL= # The misses of the panel reads, each with a space after it, for the note of the row.

# The markers of hidden.html. UC3-hidden checks KEEP and DROP. A contenteditable and
# the two unverified roles have their own row, CC1_FIELDS, so a leak there fails one
# row only. 2187 is the year of the date field, because a leak can show as 03/29/2187.
# CC1_EDITABLE is the same row on fields.html, and these markers are not on hidden.html.
CC1_KEEP='LBA-KEEP-VISIBLE LBA-KEEP-OFFSCREEN-LEFT LBA-KEEP-OFFSCREEN-TOP'
CC1_DROP='LBA-DROP-DISPLAY-NONE LBA-DROP-HIDDEN-INPUT LBA-DROP-PASSWORD LBA-DROP-TEXT-INPUT LBA-DROP-TEXTAREA LBA-DROP-STYLE-DISPLAY LBA-DROP-STYLE-VISIBILITY'
CC1_FIELDS='LBA-DROP-CONTENTEDITABLE 8675309 2187'
CC1_EDITABLE='LBA-DROP-CE-PLAIN LBA-DROP-CE-ROLE'
# The signal of a skipped editable area (spec 17.1, tool detail 7). Each row checks it
# after its leak checks, so a leak is what the FAIL line names. A leak of CC1_FIELDS is
# not a check of UC3-hidden, so UC3-fields names it and UC3-hidden names the lost signal.
CC1_SIGNAL='.page.skipped_editable == true'

cc1_prereqs() { printf 'PREREQ network: https://example.com/ for T1\n'; }

cc1_page() { printf 'http://127.0.0.1:%s/%s' "$CC2_PORT" "$1"; }

# cc1_host prints the host name as the daemon shows it.
cc1_host() {
  local host
  host=$(/bin/hostname)
  printf '%s' "${host%.local}"
}

# cc1_nav prints a navigate step. 40 s is above the 35 s wait of the daemon, so a
# timeout comes back as a block and not as a probe failure.
cc1_nav() { printf '{"call":"navigate","args":{"tab_id":"$tab.tab_id","url":"%s"},"timeout":"40s"}' "$1"; }

# cc1_go prints the steps that open a tab and load a test page in it.
cc1_go() { printf '%s,%s' "$CC1_OPEN" "$(cc1_nav "$(cc1_page "$1")")"; }

# cc1_tab_call prints a call of a tool on one tab. The id is raw JSON.
cc1_tab_call() { printf '{"call":"%s","args":{"tab_id":%s},"timeout":"30s"}' "$1" "$2"; }

# cc1_once runs one probe to its end in the foreground. The steps of a list are all
# bounded, so it is not in CC2_PROBES and has no trap. --calls stays first, because
# the stub reads the name of the list from it.
cc1_once() {
  local name=$1 list=$2 rc=0
  shift 2
  printf '[%s]\n' "$list" > "$LBA_GATE_OUT/$name.json"
  "$M1_BIN/probe" --calls "$LBA_GATE_OUT/$name.json" -- "$M1_BIN/lba" mcp "$@" \
    < /dev/null > "$LBA_GATE_OUT/$name.out" 2> "$LBA_GATE_OUT/$name.err" || rc=$?
  [ "$rc" = 0 ] || m1_fail "probe $name exited with $rc, see $name.out"
}

# cc1_block is cc2_block on a named probe. The local CC2_OUT reaches cc2_block by
# dynamic scope, so it works on a foreground probe and after a background one.
cc1_block() {
  local CC2_OUT=$LBA_GATE_OUT/$1.out
  cc2_block "$2"
}

# cc1_want_once is cc2_want_step on a named probe: name, then the arguments of
# cc2_want_step.
cc1_want_once() {
  local CC2_OUT=$LBA_GATE_OUT/$1.out
  shift
  cc2_want_step "$@"
}

# cc1_field prints one jq value of one step of a named probe. Its callers run it in
# a command substitution, where bash turns set -e off, so the exit is explicit.
cc1_field() {
  local block
  block=$(cc1_block "$1" "$2") || exit 1
  printf '%s\n' "$block" | /usr/bin/jq -c "$3"
}

# cc1_try_ready <name> <tries> <flags...> looks for a browser with browser_status, and
# returns 1 if none shows. A failed call still ends the step, and it can name the
# browser (spec 17.1, Failure form), so only a success counts. A caller can run this as
# a condition, where set -e is off, so that exit is explicit.
cc1_try_ready() {
  local name=$1 tries=$2 n=0 block
  shift 2
  while [ "$n" -lt "$tries" ]; do
    cc1_once "$name" "$CC2_STATUS" "$@"
    block=$(cc1_block "$name" 1) || exit 1
    if printf '%s\n' "$block" | /usr/bin/jq -e '.code == null and .browser.name' > /dev/null; then
      return 0
    fi
    n=$((n + 1))
  done
  return 1
}

# cc1_ready waits for the first host link with a state signal in place of a fixed
# wait. A no_browser answer takes about 2 s, so the loop paces itself.
cc1_ready() {
  cc1_try_ready cc1-ready "$CC1_READY_TRIES" "$@" ||
    m1_fail "no browser after $CC1_READY_TRIES tries of browser_status: $(cc1_block cc1-ready 1)"
}

cc1_open() {
  cc2_start Default
  cc1_ready --profile Default
}

cc1_close() {
  cc2_probe_end
  m1_scratch stop
}

# cc1_closed_port prints a loopback port that refuses. A connection failure must not
# depend on DNS, and Chrome refuses a port on its unsafe list with another error.
cc1_closed_port() {
  local port=48650
  while [ "$port" -le 48700 ]; do
    if ! (exec 3<> "/dev/tcp/127.0.0.1/$port") 2> /dev/null; then
      printf '%s\n' "$port"
      return 0
    fi
    port=$((port + 1))
  done
  m1_fail "no closed port from 48650 to 48700"
}

# m1_scratch_home refuses any home but the scratch home of this run, before a step
# reads or writes a file there. <word> starts each failure. Call it as a plain command,
# never in $( ), because m1_fail must end the step.
m1_scratch_home() {
  local word=$1 home=${LBA_TEST_CHROME_HOME:-} root=${LBA_TEST_ROOT:-} real=${HOME:-} resolved
  [ -n "$home" ] || m1_fail "$word: no scratch home"
  [ -n "$root" ] || m1_fail "$word: no scratch root"
  [ "$(dirname "$home")" = "$(dirname "$root")" ] || m1_fail "$word: $home is not in the run of $root"
  [ -f "$home/gate/home-marker" ] || m1_fail "$word: $home has no scratch marker"
  if [ -n "$real" ]; then # /var is a link on macOS, so compare the resolved paths.
    resolved=$(cd "$home" && pwd -P) || m1_fail "$word: no folder $home"
    real=$(cd "$real" && pwd -P) || m1_fail "$word: no real home $real"
    case "$resolved/" in
      "$real"/*) m1_fail "$word: $home is under the real home" ;;
    esac
  fi
}

# m1_scratch_file is the one way to a file of the scratch Chrome: <word>, then the path
# under its Chrome folder. M1_FILE gets the path, because the guard must end the step.
# Call it as a plain command, as m1_scratch_home.
m1_scratch_file() {
  m1_scratch_home "$1"
  M1_FILE=$LBA_TEST_CHROME_HOME/$M1_CHROME_DIR/$2
}

# cc1_pin [profile] pins the toolbar button in the Preferences of one profile, by
# default Default, because a manifest with "action": {} can leave it in the Extensions
# menu. The pref name and whether Chrome honours a hand edit are from general
# knowledge, unverified, so a miss shows in cc1_action. Chrome is stopped here. The path
# comes only from m1_scratch_file, which refuses any other home.
cc1_pin() {
  local prefs tmp
  m1_scratch_file pin "${1:-Default}/Preferences"
  prefs=$M1_FILE
  tmp=$prefs.pin
  [ -f "$prefs" ] || m1_fail "pin: no file $prefs"
  /usr/bin/jq --arg id "$CC2_EXT_ID" '.extensions.pinned_extensions = ((.extensions.pinned_extensions // []) + [$id] | unique)' \
    "$prefs" > "$tmp" 2> /dev/null || m1_fail "pin: $prefs is not JSON"
  mv -- "$tmp" "$prefs"
}

# cc1_save_ax saves all that uidrive reads of the window. The AX names of a tab group,
# the toolbar button, and the panel are unverified, so this file is the evidence that
# fixes a name after a first live run.
cc1_save_ax() { cc2_ui list > "$LBA_GATE_OUT/$1.ax" 2>> "$LBA_GATE_OUT/uidrive.log"; }

# cc1_dump saves the full list, and refuses one of CC1_DARK_ROWS rows or less. A full list
# has a row for each node but the menu bar, so the dark tree of G3 on 2026-11-07, the
# application and its menu bar, gave 1 row. A window of Chrome gives over 100, so a limit
# of 2 leaves a margin. Such a list read no window, so a row that it lacks says nothing.
# A reader of a missing row, such as cc1_panel_gone or the bar of G2, must read a dump of
# this function.
cc1_dump() {
  local rc=0 rows
  cc1_save_ax "$1" || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive list exited with $rc for $1.ax"
  rows=$(grep -c '^\[' "$LBA_GATE_OUT/$1.ax" || true)
  [ "$rows" -gt "$CC1_DARK_ROWS" ] || m1_fail "$1.ax has $rows rows: a tree with no window is no evidence"
}

cc1_ax_has() {
  grep -qF -- "$2" "$LBA_GATE_OUT/$1" || m1_fail "no $3 in $1: the AX name is unverified"
}

# cc1_action presses the toolbar button by its AX name, which is unverified. With a
# title set, the name can be the tooltip and not the extension name, so it tries both.
cc1_action() {
  local client=$1 tag=$2 name rc end=$((SECONDS + CC1_BUTTON_WAIT))
  while :; do
    for name in "$client:" "Local Browser Agent"; do
      rc=0
      cc2_ui press --name "$name" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
      case $rc in
        0) return 0 ;;
        4) ;;
        5)
          cc1_save_ax "$tag-many" || true
          m1_fail "two controls named $name, see $tag-many.ax"
          ;;
        *) m1_fail "uidrive press $name exited with $rc" ;;
      esac
    done
    if [ "$SECONDS" -ge "$end" ]; then
      cc1_save_ax "$tag-no-button" || true
      m1_fail "no toolbar button after $CC1_BUTTON_WAIT s: the pin or the AX name failed, see $tag-no-button.ax"
    fi
    sleep 1
  done
}

# cc1_panel_miss prints one miss of a panel read and keeps it for the note of the row.
cc1_panel_miss() {
  printf 'NOTE no %s in %s after %s tries\n' "$1" "$2" "$3"
  CC1_PANEL="${CC1_PANEL}No $1 in $2. "
}

# cc1_panel_wait waits for at least $3 lines with text $2, by default one. It goes on
# either way, because the image is the evidence of the panel.
cc1_panel_wait() {
  local n=0 want=${3:-1} what=$2
  [ "$want" = 1 ] || what="$want of $2"
  while [ "$n" -lt "$CC1_PANEL_TRIES" ]; do
    cc1_dump "$1-panel"
    if [ "$(grep -cF -- "$2" "$LBA_GATE_OUT/$1-panel.ax")" -ge "$want" ]; then
      return 0
    fi
    n=$((n + 1))
    [ "$n" = "$CC1_PANEL_TRIES" ] || sleep "$CC1_PANEL_POLL"
  done
  cc1_panel_miss "$what" "$1-panel.ax" "$CC1_PANEL_TRIES"
}

# cc1_panel_gone waits for the end of the close, because an image right after the press
# showed the panel on its way out (issue 61). The panel is gone when no line names its
# close button, and the slide is over when a second read has the same lines and frames.
# That read comes a poll later, so the window has painted. The dumps of a live G1 with
# the panel open have that name, and uc8.ax, from before the first open, does not. uidrive
# windows cannot show this, because it has the frame of the whole window. A miss goes
# on as in cc1_panel_wait, because the image decides.
cc1_panel_gone() {
  local n=0 file=$LBA_GATE_OUT/$1-closed.ax now before=
  while [ "$n" -lt "$CC1_CLOSE_TRIES" ]; do
    cc1_dump "$1-closed"
    now=$(cat -- "$file")
    if ! grep -qiF -- 'close side panel' "$file" && [ -n "$now" ] && [ "$now" = "$before" ]; then
      return 0
    fi
    before=$now
    n=$((n + 1))
    [ "$n" = "$CC1_CLOSE_TRIES" ] || sleep "$CC1_PANEL_POLL"
  done
  cc1_panel_miss "closed panel" "$1-closed.ax" "$CC1_CLOSE_TRIES"
}

cc1_shot() {
  local file=$LBA_GATE_OUT/$1.png rc=0
  cc2_ui shot "$file" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive shot exited with $rc for image $1.png"
  [ -s "$file" ] || m1_fail "image $1.png is empty"
}

# cc1_probe_path prints the client_path of a daemon: the parent of lba mcp, with the
# links resolved as the system reports it.
cc1_probe_path() { printf '%s/probe' "$(cd "$M1_BIN" && pwd -P)"; }

# cc1_audit checks the whole audit file against a jq filter, with $p the probe path
# and $a the CDP command of page_text. END removes the root, so a failure names the
# copy of UC21.
cc1_audit() {
  local file=$LBA_TEST_ROOT/state/audit.jsonl path
  path=$(cc1_probe_path)
  [ -f "$file" ] || m1_fail "audit: no file $file"
  /usr/bin/jq -e -s --arg p "$path" --arg a "$CC1_AX_TREE" "$1" "$file" > /dev/null 2>&1 ||
    m1_fail "audit: $2, see audit.jsonl"
}

# cc1_nav_want is cc1_want_once for a NAV row. A timeout is noted and the row goes
# on, so one row shows every false timeout. The steps after a timeout can fail for
# that reason, so such a failure names the timeout first.
cc1_nav_want() {
  local name=$1 step=$2 filter=$3 what=$4 block
  shift 4
  block=$(cc1_block "$name" "$step")
  if printf '%s\n' "$block" | /usr/bin/jq -e '.code == "timeout"' > /dev/null; then
    CC1_BAD="$CC1_BAD $step"
    return 0
  fi
  [ -z "$CC1_BAD" ] || what="DEFECT false timeout at step$CC1_BAD, then $what"
  cc2_want "$block" "$filter" "$what" "$@"
}

cc1_nav_end() {
  [ -z "$CC1_BAD" ] || m1_fail "DEFECT false timeout at step$CC1_BAD of $1 (spec 17.1, tool details, item 3)"
}

# The page_text filter of a good read of text.html. An empty or null text fails,
# because contains is false or an error.
CC1_TEXT_GOOD='.page.untrusted == true and .page.title == "LBA text" and (.page.text|contains($m)) and (.page.text|contains("LBA text")|not) and (.page|has("skipped_editable")|not) and (has("text")|not) and (has("cdp")|not) and (tostring|contains($a)|not)'

# cc1_want_text checks one page_text step of a named probe on text.html.
cc1_want_text() {
  cc1_want_once "$1" "$2" "$CC1_TEXT_GOOD" "page_text" --arg m "$CC1_MARKER" --arg a "$CC1_AX_TREE"
}

# cc1_want_read checks tab_open, navigate, and page_text of a list on text.html, at
# steps 1 to 3.
cc1_want_read() {
  local name=$1 url
  url=$(cc1_page text.html)
  cc1_want_once "$name" 1 '(.tab_id|type) == "number" and .page.url == "about:blank" and .page.untrusted == true' "tab_open"
  cc1_want_once "$name" 2 '.result.status == "complete" and .result.method == "direct" and .page.url == $u' "navigate" --arg u "$url"
  cc1_want_text "$name" 3
}

# CC1-BIND: every later step needs a record, and UC18 removed it. The status call
# ends only after the 2-second hold, so browser_launch finds the link done, and no
# fixed wait is needed. browser_launch stays step 2, as in each settled list of CC2.
cc1_bind() {
  cc2_unpair
  cc2_start Default
  cc1_ready
  cc2_probe cc1-bind "$CC2_STATUS,$CC2_LAUNCH" --profile Default
  cc2_click Confirm
  cc2_want_step 2 '.code == null and .result.paired == true and .result.started == false' "browser_launch"
  cc2_records 1
  cc1_close
  m1_note "One record for Default. started false"
}

# cc1_seed [--pid] [--site <url>]... runs gaterun seed (#242), which answers "Always allow"
# at the site prompt of 127.0.0.1, localhost, and [::1] with the port of the test server,
# and of each --site, so no later step waits on a site prompt with no person (spec 17.4,
# Site permission; #264). It is no step, so a record form gets no row. With no --pid no
# Chrome runs: the verb starts and stops its own scratch Chrome of Default, and its daemon
# finds that browser by --profile Default, so the record of cc1_bind must exist. A step whose
# Chrome runs and that has no record, as in a chain script, passes --pid after cc1_ready: the
# daemon of the verb then has no --profile and takes the one connected browser. The lines of
# the verb stay in the output. A failed seed fails the step that runs it. Outside a step it
# prints FAIL seed and ends the run, because each later step would wait on a prompt, but
# after a lock END still runs, as in m1_step. A dry run prints one SEED line, with <bin>,
# <port>, and <pid> for the values of a run.
cc1_seed() {
  local pid=0 rc=0
  if [ "${1:-}" = --pid ]; then
    pid=1
    shift
  fi
  if [ "$M1_DRY" = 1 ]; then
    if [ "$pid" = 1 ]; then set -- --pid '<pid>' "$@"; else set -- --profile Default "$@"; fi
    printf 'SEED gaterun seed --bin <bin> --port <port> %s\n' "$*"
    return 0
  fi
  if [ "$pid" = 1 ]; then
    [ -n "$CC2_PID" ] || m1_fail "gaterun seed with an empty CC2_PID"
    "$M1_BIN/gaterun" seed --bin "$M1_BIN" --port "$CC2_PORT" --pid "$CC2_PID" "$@" || rc=$?
    [ "$rc" = 0 ] || m1_fail "gaterun seed exited with $rc, see its lines above"
    return 0
  fi
  if [ "$M1_LOCKED" = 1 ]; then
    printf 'NOTE seed: not run, the screen locked\n'
    return 0
  fi
  "$M1_BIN/gaterun" seed --bin "$M1_BIN" --port "$CC2_PORT" --profile Default "$@" || rc=$?
  [ "$rc" != 0 ] || return 0
  m1_scratch stop || true
  if m1_locked; then
    M1_LOCKED=1
    printf 'FAIL seed: the screen locked\nNOTE seed: gaterun seed exited with %s\n' "$rc"
    return 0
  fi
  printf 'FAIL seed: gaterun seed exited with %s, see its lines above\n' "$rc"
  exit 1
}

# T1: tab_open and navigate on the site of the spec. The probe stays, because the
# label and the badge last as long as the client.
cc1_t1() {
  cc1_pin
  cc1_open
  cc2_probe t1 "$CC1_OPEN,$(cc1_nav https://example.com/)" --profile Default --client-name cc1-t1
  cc2_want_step 2 '.result.status == "complete" and .result.method == "direct" and .page.url == "https://example.com/"' "navigate to https://example.com/ needs network"
  cc1_dump t1
  cc1_action cc1-t1 t1
  cc1_panel_wait t1 navigate
  cc1_shot t1-group-badge-panel
  cc1_ax_has t1.ax "agent · cc1-t1" "group label"
  cc1_close
  m1_note "${CC1_PANEL}navigate complete, method direct, label agent · cc1-t1 in t1.ax. Image for the second subagent: t1-group-badge-panel.png."
}

# T2: chrome_version against the Info.plist of the bundle that scratch runs, in place
# of chrome://version. No way to read that page from here is safe, and the plist
# still catches a major-only value.
cc1_t2() {
  local host version
  host=$(cc1_host)
  version=$(/usr/bin/jq -r .version "$M1_ROOT/extension/manifest.json") || m1_fail "no version in extension/manifest.json"
  cc1_open
  cc1_once t2 "$CC2_STATUS" --profile Default
  cc1_want_once t2 1 '.browser.name == "Google Chrome" and .browser.os == "macOS" and .browser.host == $H
    and .browser.profile == "Default" and (.browser.label|type) == "string"
    and .browser.chrome_version == $V and (.browser|has("browser_id")|not)
    and .result.extension_version == $E and .result.paired == true
    and .result.permissions == "site permissions (M2.2)" and .result.group == [] and (has("tab_id")|not)' \
    "browser_status" --arg H "$host" --arg V "$M1_CHROME_VERSION" --arg E "$version"
  cc1_close
  m1_note "chrome_version $M1_CHROME_VERSION equals CFBundleShortVersionString, which stands in for chrome://version. Extension $version"
}

# UC3 on text.html, on the port of this run, which stands in for 8765. The list is the
# minimal payload of the claim, plus one status for the group.
cc1_uc3_text() {
  local tab
  cc1_open
  cc1_once uc3-text "$(cc1_go text.html),$CC1_TEXT,$CC2_STATUS" --profile Default --client-name cc1-text
  cc1_want_read uc3-text
  tab=$(cc1_field uc3-text 1 .tab_id)
  cc1_want_once uc3-text 4 '[.result.group[].tab_ids[]] | index($t) != null' "tab not in the group" --argjson t "$tab"
  cc1_close
  m1_note "$CC1_MARKER in page.text, untrusted, tab $tab in the group. Port $CC2_PORT stands in for 8765"
}

# The output folder outlives a run, and UC3-fields reads this file, so a row whose
# probe never ran must leave none.
cc1_uc3_hidden() {
  local block marker
  rm -f -- "$LBA_GATE_OUT/uc3-hidden.out"
  cc1_open
  cc1_once uc3-hidden "$(cc1_go hidden.html),$CC1_TEXT" --profile Default
  block=$(cc1_block uc3-hidden 3)
  for marker in $CC1_KEEP; do
    cc2_want "$block" '.page.text|contains($m)' "page_text has no $marker" --arg m "$marker"
  done
  for marker in $CC1_DROP; do
    cc2_want "$block" '.page.text|contains($m)|not' "page_text has $marker" --arg m "$marker"
  done
  cc2_want "$block" "$CC1_SIGNAL" "page_text has no skipped_editable on the contenteditable of hidden.html"
  cc1_close
  m1_note "Each KEEP marker is in page.text, and no DROP marker, and skipped_editable is true. The number, date, and contenteditable fields are in UC3-fields"
}

# cc1_leaks <block> <markers> prints each marker that the text of the block holds, with
# a space before it. A block that jq cannot read counts as a leak.
cc1_leaks() {
  local marker
  for marker in $2; do
    if ! printf '%s\n' "$1" | /usr/bin/jq -e --arg m "$marker" '.page.text|contains($m)|not' > /dev/null 2>&1; then
      printf ' %s' "$marker"
    fi
  done
}

# UC3-fields reads the block of UC3-hidden, then fields.html in its own Chrome (spec
# 17.1, tool detail 7). A leak here is a product finding, not a script fault.
# Both pages are read before the leak check, so its line names each leak. A failed read
# of fields.html fails the row first and names no leak of hidden.html.
cc1_uc3_fields() {
  local hidden block leaks
  [ -s "$LBA_GATE_OUT/uc3-hidden.out" ] || m1_fail "no uc3-hidden.out: row UC3-hidden has no probe output"
  hidden=$(cc1_block uc3-hidden 3)
  cc2_want "$hidden" '.page.text|contains("LBA-KEEP-VISIBLE")' "page_text has no text to check"
  cc1_open
  cc1_once uc3-fields "$(cc1_go fields.html),$CC1_TEXT" --profile Default
  block=$(cc1_block uc3-fields 3)
  cc2_want "$block" '.page.text|contains("LBA-KEEP-FIELDS")' "page_text has no LBA-KEEP-FIELDS"
  leaks="$(cc1_leaks "$hidden" "$CC1_FIELDS")$(cc1_leaks "$block" "$CC1_EDITABLE")"
  [ -z "$leaks" ] || m1_fail "DEFECT field text in page_text:$leaks"
  cc2_want "$block" "$CC1_SIGNAL" "page_text has no skipped_editable on the contenteditable fields of fields.html"
  cc1_close
  m1_note "No text of the number, date, or contenteditable field in page.text, LBA-KEEP-FIELDS is there, and skipped_editable is true. A contenteditable holds static text in place of typed text"
}

cc1_uc3_long() {
  local big='"max_chars":100000'
  local first='{"call":"page_text","args":{"tab_id":"$tab.tab_id",'$big'},"timeout":"40s","save":"p1"}'
  local next='{"call":"page_text","args":{"tab_id":"$tab.tab_id",'$big',"cursor":"$p1.result.more_cursor"},"timeout":"40s"}'
  cc1_open
  cc1_once uc3-long "$(cc1_go long.html),$first,$next,$CC1_TEXT" --profile Default
  cc1_want_once uc3-long 3 '(.page.text|length) == 100000 and .result.more_cursor == "100000"
    and (.page.text|contains("LBA-LONG-START")) and (.page.text|contains("LBA-LONG-END")|not)
    and (.page.text|contains("�")|not)' "first page"
  cc1_want_once uc3-long 4 '(.page.text|contains("LBA-LONG-END")) and (.result|has("more_cursor")|not)' "second page"
  cc1_want_once uc3-long 5 '(.page.text|length) == 20000 and .result.more_cursor == "20000"' "default page"
  cc1_close
  m1_note "100,000 code points with no split pair, the cursor reaches LBA-LONG-END, and the default is 20,000"
}

# UC3-slow is the live proof of the #16 criterion "tab_open with slow.html returns the
# final url and title". The audit line shows that the call waited for the page.
cc1_uc3_slow() {
  local url
  url=$(cc1_page slow.html)
  cc1_open
  cc1_once uc3-slow "{\"call\":\"tab_open\",\"args\":{\"url\":\"$url\"},\"timeout\":\"40s\",\"save\":\"tab\"},$CC1_TEXT" --profile Default --client-name cc1-slow
  cc1_want_once uc3-slow 1 '.page.url == $u and .page.title == "LBA slow"' "slow page: tab_open" --arg u "$url"
  cc1_want_once uc3-slow 2 '.page.text|contains("LBA-SLOW-MARKER")' "slow page: page_text"
  cc1_audit '[.[]|select(.client == "cc1-slow" and .event == "end" and .tool == "tab_open")] | length == 1 and .[0].code == "ok" and .[0].ms >= 2000' \
    "slow page: tab_open ended before the 2 s delay"
  cc1_close
  m1_note "tab_open returned the final url and title after the 2 s delay"
}

# NAV-blank: spec 17.1, tool details, item 3 calls a back to about:blank unverified.
cc1_nav_blank() {
  local list code back
  back=$(cc1_nav back)
  list="$CC1_OPEN,$back,$(cc1_nav "$(cc1_page text.html)"),$back,$(cc1_nav forward),$CC1_TEXT"
  cc1_open
  cc1_once nav-blank "$list" --profile Default
  cc1_nav_want nav-blank 2 '.code == "bad_args"' "back with no entry"
  cc1_nav_want nav-blank 4 '(.result.status == "complete" and .result.method == "history" and .page.url == "about:blank") or .code == "bad_args"' "back to about:blank"
  code=$(cc1_field nav-blank 4 .code)
  if [ "$code" = '"bad_args"' ]; then
    cc1_nav_want nav-blank 5 '.code == "bad_args"' "forward with no entry"
  else
    cc1_nav_want nav-blank 5 '.result.method == "history" and (.page.url|endswith("/text.html"))' "forward to text.html"
  fi
  cc1_nav_want nav-blank 6 '.page.text|contains($m)' "page_text" --arg m "$CC1_MARKER"
  cc1_nav_end nav-blank
  cc1_close
  if [ "$code" = '"bad_args"' ]; then
    m1_note "No false timeout. back gave bad_args, because Chrome kept no about:blank entry"
  else
    m1_note "No false timeout. back reached about:blank and forward reached text.html"
  fi
}

# NAV-samedoc: whether a same-document URL fires complete is unverified.
cc1_nav_samedoc() {
  local url
  url=$(cc1_page text.html)
  cc1_open
  cc1_once nav-samedoc "$CC1_OPEN,$(cc1_nav "$url"),$(cc1_nav "$url#lba"),$(cc1_nav "$url#lba-2"),$(cc1_nav back),$CC1_TEXT" --profile Default
  cc1_nav_want nav-samedoc 3 '.result.status == "complete" and .result.method == "direct" and (.page.url|endswith("#lba"))' "same-document url"
  cc1_nav_want nav-samedoc 4 '.result.status == "complete" and .result.method == "direct" and (.page.url|endswith("#lba-2"))' "second same-document url"
  cc1_nav_want nav-samedoc 5 '.result.method == "history" and (.page.url|endswith("#lba"))' "same-document back"
  cc1_nav_want nav-samedoc 6 '.page.text|contains($m)' "page_text" --arg m "$CC1_MARKER"
  cc1_nav_end nav-samedoc
  cc1_close
  m1_note "No false timeout on a same-document navigate or back"
}

# UC8: the images come first, because the checks after them rest on unverified AX
# names. The list is the minimal payload, so the images are the on-Chrome part of the
# Exit of CC1. A second subagent reads them with the note of the row, so the file name
# and the note say what each one shows. The state after the second press is a toggle
# from general knowledge, so that image decides it. The third press opens the panel
# again: the panel log has seconds, so the wait of one poll puts the row of the call in
# a later second than the time in the note. The note has a cap, so a miss comes first,
# and the cap can cut only the last sentence.
cc1_uc8() {
  local go=$LBA_GATE_OUT/uc8.go tooltip=$LBA_GATE_OUT/uc8-tooltip.txt path rc=0 closed
  rm -f -- "$go"
  cc1_pin
  cc1_open
  cc2_probe uc8 "$(cc1_go text.html),$CC1_TEXT,{\"wait_file\":\"$go\",\"timeout\":\"120s\"},$CC1_TEXT" --profile Default --client-name cc1-ui
  cc1_want_read uc8
  cc1_dump uc8
  cc1_shot uc8-group-badge
  cc1_action cc1-ui uc8-open
  cc1_panel_wait uc8 page_text
  cc1_shot uc8-panel-open
  cc1_action cc1-ui uc8-close
  cc1_panel_gone uc8
  cc1_shot uc8-panel-closed
  closed=$(/bin/date +%H:%M:%S)
  sleep "$CC1_PANEL_POLL"
  : > "$go"
  cc1_want_text uc8 5
  cc1_action cc1-ui uc8-reopen
  cc1_panel_wait uc8-reopened 'AXValue="page_text"' 2
  cc1_shot uc8-panel-reopened-after-call
  cc2_ui read --name "cc1-ui:" > "$tooltip" 2>> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  if [ "$rc" != 0 ]; then
    cc1_save_ax uc8-no-tooltip || true
    m1_fail "uidrive read of the tooltip exited with $rc: the AX name is unverified, see uc8-no-tooltip.ax"
  fi
  path=$(cc1_probe_path)
  grep -qF -- "$path" "$tooltip" || m1_fail "no $path in the tooltip, see uc8-tooltip.txt"
  cc1_ax_has uc8.ax "agent · cc1-ui" "group label"
  cc1_close
  m1_note "${CC1_PANEL}Images: uc8-group-badge.png, uc8-panel-open.png, uc8-panel-closed.png (want: panel gone), uc8-panel-reopened-after-call.png (want: newest page_text row later than the close at $closed). Label and tooltip read."
}

# UC9: another client sees and closes only its own tabs. A foreign tab and no tab
# give one message, so a client cannot tell them apart.
cc1_uc9() {
  local go=$LBA_GATE_OUT/uc9.go a b own step words first
  rm -f -- "$go"
  cc1_open
  cc2_probe uc9-a "$(cc1_go text.html),$CC1_LIST,{\"wait_file\":\"$go\",\"timeout\":\"120s\"},$CC1_LIST" --profile Default --client-name cc1-uc9-a
  cc2_want_step 3 '[.result.tabs[].tab_id] | length == 1' "tab_list of A"
  a=$(cc1_field uc9-a 1 .tab_id)
  b="$CC1_OPEN,$CC1_LIST,$(cc1_tab_call page_text "$a"),$(cc1_tab_call tab_close "$a"),$(cc1_tab_call tab_close 999999),$(cc1_tab_call tab_close '"$tab.tab_id"'),$CC1_LIST"
  cc1_once uc9-b "$b" --profile Default --client-name cc1-uc9-b
  own=$(cc1_field uc9-b 1 .tab_id)
  cc1_want_once uc9-b 2 '[.result.tabs[].tab_id] == [$o]' "tab_list of B" --argjson o "$own"
  for step in 3 4 5; do
    cc1_want_once uc9-b "$step" '.code == "unknown_tab" and (.fix|contains("tab_open")) and (.message|contains("text.html")|not)
      and .browser.name == "Google Chrome"' "foreign tab, step $step"
    words=$(cc1_field uc9-b "$step" '.message|gsub("[0-9]+";"N")')
    first=${first:-$words}
    [ "$words" = "$first" ] || m1_fail "foreign tab, step $step: the message differs: $words"
  done
  cc1_want_once uc9-b 6 '.result.ok == true' "tab_close of its own tab"
  cc1_want_once uc9-b 7 '.result.tabs == []' "tab_list after tab_close"
  : > "$go"
  cc1_want_once uc9-a 5 '[.result.tabs[].tab_id] | index($a) != null' "tab_list of A after B" --argjson a "$a"
  cc1_close
  m1_note "B listed only tab $own. Tab $a of A and tab 999999 gave one unknown_tab message, which names no page. A kept tab $a"
}

# UC16: the closed port is a site of its own, 127.0.0.1:<port>, and the seed cannot answer
# for it, because its tab_open would fail on that port. So the probe runs in the background,
# and the step answers the site prompt of the navigate itself (spec 17.4, Site permission;
# #264). chrome:// and data: have no site key, so they get no prompt.
cc1_uc16() {
  local port
  port=$(cc1_closed_port)
  cc1_open
  cc2_probe uc16 "$CC1_OPEN,$(cc1_nav "http://127.0.0.1:$port/"),$(cc1_nav chrome://version),$(cc1_nav data:text/html,LBA)" --profile Default
  cc2_click "Always allow"
  cc1_want_once uc16 2 '.code == "navigate_failed" and (.message|contains("net::ERR_CONNECTION_REFUSED")) and (.fix|length > 0)
    and .browser.name == "Google Chrome"' "closed port $port"
  cc1_want_once uc16 3 '.code == "not_attachable" and (.fix|length > 0) and (has("browser")|not)' "chrome://version"
  cc1_want_once uc16 4 '.code == "bad_args" and (.fix|length > 0) and (has("browser")|not)' "data: url"
  cc1_close
  m1_note "Connection failure, chrome://, and data: each gave a fix. The policy block is mapped by extension/test/cdp_errors.test.ts"
}

# cc1_socks prints the socket files of the run. A daemon removes its file at a clean
# end, but one that got SIGKILL leaves it, and no host may be there to clear it.
cc1_socks() { find "$LBA_TEST_ROOT/state/sock" -name '*.sock' 2> /dev/null | sort; }

# UC19: two clients at the same time on one Chrome. CC2_PROBES holds both, so a failed
# row stops both. Only sockets new in this row count, because an ended daemon of an
# earlier step can leave a file.
cc1_uc19() {
  local go=$LBA_GATE_OUT/uc19.go before=$LBA_GATE_OUT/uc19-socks-before after=$LBA_GATE_OUT/uc19-socks-after
  local hold="{\"wait_file\":\"$go\",\"timeout\":\"30s\"}" a b ga gb n rc=0
  rm -f -- "$go"
  cc1_open
  cc1_socks > "$before"
  cc2_probe uc19-a "$hold,$(cc1_go text.html),$CC1_TEXT,$CC2_STATUS,$CC1_LIST" --profile Default --client-name cc1-a
  cc2_probe uc19-b "$hold,$(cc1_go state.html),$CC1_TEXT,$CC2_STATUS,$CC1_LIST" --profile Default --client-name cc1-b
  : > "$go"
  cc1_want_once uc19-a 3 '.page.url|endswith("/text.html")' "A: navigate"
  cc1_want_once uc19-b 3 '.page.url|endswith("/state.html")' "B: navigate"
  cc1_want_once uc19-a 4 '(.page.text|contains($m)) and (.page.text|contains("webdriver:")|not)' "A: page_text" --arg m "$CC1_MARKER"
  cc1_want_once uc19-b 4 '(.page.text|contains("webdriver:")) and (.page.text|contains($m)|not)' "B: page_text" --arg m "$CC1_MARKER"
  a=$(cc1_field uc19-a 2 .tab_id)
  b=$(cc1_field uc19-b 2 .tab_id)
  [ "$a" != "$b" ] || m1_fail "tab_open: one tab $a for both clients"
  ga=$(cc1_field uc19-a 5 '.result.group[0].id')
  gb=$(cc1_field uc19-b 5 '.result.group[0].id')
  [ "$ga" != null ] || m1_fail "A: no group in browser_status"
  [ "$gb" != null ] || m1_fail "B: no group in browser_status"
  [ "$ga" != "$gb" ] || m1_fail "one group $ga for both clients"
  cc1_want_once uc19-a 5 '[.result.group[].tab_ids[]] == [$t]' "A: group" --argjson t "$a"
  cc1_want_once uc19-b 5 '[.result.group[].tab_ids[]] == [$t]' "B: group" --argjson t "$b"
  cc1_want_once uc19-a 6 '[.result.tabs[].tab_id] == [$t]' "A: tab_list" --argjson t "$a"
  cc1_want_once uc19-b 6 '[.result.tabs[].tab_id] == [$t]' "B: tab_list" --argjson t "$b"
  cc1_socks > "$after"
  n=$(comm -13 "$before" "$after" | wc -l | tr -d ' ')
  [ "$n" = 2 ] || m1_fail "$n new sockets, want 2, see uc19-socks-after"
  cc1_shot uc19-two-groups
  cc1_dump uc19
  cc1_ax_has uc19.ax "agent · cc1-a" "group label of A"
  cc1_ax_has uc19.ax "agent · cc1-b" "group label of B"
  cc2_probe_stop || rc=$?
  [ "$rc" = 0 ] || m1_fail "a probe of the pair exited with $rc"
  m1_scratch stop
  m1_note "Two sockets, groups $ga and $gb, tabs $a and $b, each client with its own page. Image: uc19-two-groups.png"
}

# UC21: END removes the root, so the file goes to LBA_GATE_OUT first.
cc1_uc21() {
  local file=$LBA_TEST_ROOT/state/audit.jsonl copy=$LBA_GATE_OUT/audit.jsonl list
  [ -f "$file" ] || m1_fail "audit: no file $file"
  cp -- "$file" "$copy"
  cc1_audit '[.[]|select(.client == "cc1-text")] as $l | ($l|map(select(.event == "end"))) as $e
    | ($l|group_by(.id)|all(length == 2 and (map(.event)|sort) == ["end","start"]))
    and ($e|map(.tool)|sort) == ["browser_status","navigate","page_text","tab_open"]
    and ($e|all(.code == "ok" and .client_path == $p))
    and ($e|map(select(.tool == "page_text"))[0].cdp|index($a) != null)
    and ($e|map(select(.tool == "navigate"))[0].cdp|index("Page.navigate") != null)
    and ($e|map(select(.tool == "tab_open"))[0].cdp == [])' "the four calls of cc1-text"
  if grep -qF -- "$CC1_MARKER" "$copy"; then
    m1_fail "audit: the file holds $CC1_MARKER"
  fi
  list=$(/usr/bin/jq -c -s '[.[]|select(.client == "cc1-text" and .event == "end" and .tool == "page_text")][0].cdp' "$copy")
  m1_note "Each call has a start and an end line. page_text cdp: $list. Copy: audit.jsonl"
}

# UC22: a daemon that starts after Chrome gets the open browser at its first call.
# That no hello event was needed is shown by TestChainRead/late_daemon, because a live
# run cannot see the inbound side of the daemon.
cc1_uc22() {
  local host
  host=$(cc1_host)
  cc1_open
  cc1_once uc22 "$CC2_STATUS" --profile Default
  cc1_want_once uc22 1 '.code == null and .browser.name == "Google Chrome" and .browser.host == $H
    and .result.permissions == "site permissions (M2.2)" and (.result.extension_version|length > 0)' \
    "browser_status" --arg H "$host"
  cc1_close
  m1_note "A new daemon got the open browser with no wait"
}

cc1_steps() {
  m1_step CC1-BIND "A record exists for the steps that name a profile" cc1_bind
  # T1 opens https://example.com/, a row of A1, so the seed answers for both sites of A1.
  cc1_seed --site https://example.com/ --site https://iana.org/help/example-domains
  M1_SOFT=1 # Each step below owns its Chrome, so a failed one hides no later one.
  m1_step T1 "tab_open and navigate on example.com show in the group, badge, and panel" cc1_t1
  m1_step T2 "browser_status matches this computer and this Chrome" cc1_t2
  m1_step UC3-text "The marker of text.html reaches the client in page.text" cc1_uc3_text
  m1_step UC3-hidden "page_text keeps visible text and drops hidden and field text" cc1_uc3_hidden
  m1_step UC3-fields "page_text drops number, date, and contenteditable text" cc1_uc3_fields
  m1_step UC3-long "max_chars 100000 and a cursor walk long.html with no split pair" cc1_uc3_long
  m1_step UC3-slow "tab_open with slow.html returns the final url and title" cc1_uc3_slow
  m1_step NAV-blank "back and forward near about:blank end with no false timeout" cc1_nav_blank
  m1_step NAV-samedoc "A same-document navigate and back end with no false timeout" cc1_nav_samedoc
  m1_step UC8 "Label, tooltip, and panel show the client, and a call runs with the panel closed" cc1_uc8
  m1_step UC9 "A client sees and closes only its own tabs" cc1_uc9
  m1_step UC16 "A connection failure, chrome://, and data: each return a fix" cc1_uc16
  m1_step UC19 "Two clients at one time get their own socket, group, and label" cc1_uc19
  m1_step UC21 "The audit log has both lines of each call with its CDP list" cc1_uc21
  m1_step UC22 "A daemon that starts after Chrome gets the open browser" cc1_uc22
  M1_SOFT=0
}

# === CC1 end ===

m1_main() {
  case ${1:-} in
    '') ;;
    --dry-run) M1_DRY=1 ;;
    *)
      printf 'usage: %s [--dry-run]\n' "$0" >&2
      exit 2
      ;;
  esac
  local section
  m1_prereq_lines
  for section in $M1_SECTIONS; do
    if declare -F "${section}_prereqs" > /dev/null; then
      "${section}_prereqs"
    fi
  done
  if [ "$M1_DRY" = 0 ]; then
    [ -n "$M1_BIN" ] || m1_fail "M1_BIN is not set: run make acceptance-chrome or make investigate"
    trap m1_at_exit EXIT # After the check: a run with no tools has nothing to close.
    m1_prereqs
    cc2_prepare
  fi
  for section in $M1_SECTIONS; do
    "${section}_steps"
  done
  m1_step END "scratch stop --pass shows that the real Chrome stayed untouched" m1_end
  for section in $M1_SECTIONS; do
    if declare -F "${section}_after" > /dev/null; then
      "${section}_after"
    fi
  done
  if [ "$M1_FAILED" != 0 ]; then
    printf 'FAIL run: %s steps failed\n' "$M1_FAILED"
    exit 1
  fi
}

[ "${BASH_SOURCE[0]}" != "$0" ] || m1_main "$@"

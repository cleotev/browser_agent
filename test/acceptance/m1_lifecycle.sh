#!/bin/bash
# The lifecycle gate script: gate G3 drives a real scratch Chrome with it, and no
# person acts (spec 17.1, "Gate runs"). test/gate/README.md has the tools and what
# the live runs have shown.
#
# Usage: test/acceptance/m1_lifecycle.sh [--only <id,id...>] [--dry-run]
#        test/acceptance/m1_lifecycle.sh --parse <probe output> <step>
#        test/acceptance/m1_lifecycle.sh --pick <rule> <row file>
#
# --dry-run prints each step and touches no tool. --parse and --pick run one reader
# of this script on a file, and they also start nothing. Any other run starts Chrome.
# --only runs the named steps after the setup. T3 and UC13 share a probe, and so do
# UC15-TAB and UC15-GROUP, so naming one of a pair runs both.
#
# GATE_BIN  The folder of scratch and uidrive. The default is test/gate/bin.
#
# Output lines: PASS <id>: <evidence>, FAIL <id>: <evidence>, NOTE <id>: <text>, and
# last SUMMARY pass=N fail=M seconds=S log=<path>. They go to stdout and to
# $LBA_GATE_OUT/m1_lifecycle.log. It runs every step after a failure, and it exits 1
# on any FAIL. A step that fails with the screen locked prints FAIL <id>: the screen
# locked, and a NOTE with what it saw. Each later step then prints FAIL <id>: not run,
# the screen locked, and the teardown still runs.
#
# Rules of this file. There is no set -e, because a failed step must not stop the
# run. Bash 3.2: no associative arrays, and no empty arrays under set -u. Under
# pipefail, grep -q at the end of a pipe can fail a match with SIGPIPE, so a check
# reads into a variable first. A process gets a signal only by a $! of this script
# or by a pid that find_host proved. Chrome stops only through ui or scratch stop.
# A route that touches a window can stop working on a new Chrome, so a failed one saves
# what it saw.

set -uo pipefail

EXT_ID=agmbedgicndepfbaimjnlidgbflgijio
ADDR=127.0.0.1:8765
BASE=http://$ADDR
HOST_SETTLE=3 # A new host needs this time to link to each daemon.
# DETACH_BATCH_MS is 100 in extension/src/cdp.ts. A wait of this many seconds is past it.
BATCH_WAIT=0.5
TAP_SETTLE=0.5 # SETTLE_MS is 200 in gate_tap.js: a window list comes that late after an event.
# A removal this many ms after the first detach came before or after the flush. The
# flush starts at 100 ms and reads the owner of each tab in turns of its own, so a time
# between the two says nothing.
CLOSE_FIRST_MS=80
FLUSH_FIRST_MS=150
MIN_WINDOW_H=200 # A popup or a hover card of Chrome is no window of its own here.
# A walk of this many nodes or less read no window, so its no match is no evidence. On G3
# of 2026-11-07 the screen locked, and each walk saw 2 nodes: the application and its
# menu bar. Each no match of the G3 runs that passed saw over 130.
DARK_NODES=2

case ${BASH_SOURCE[0]} in
  */*) SCRIPT_DIR=${BASH_SOURCE[0]%/*} ;;
  *) SCRIPT_DIR=. ;;
esac
REPO=$(cd "$SCRIPT_DIR/../.." && pwd)
GATE_BIN=${GATE_BIN:-$REPO/test/gate/bin}
UIDRIVE=$GATE_BIN/uidrive

STEPS=(T3 UC13 UC14 CANCEL-ORDER CANCEL-CLOSE UC15-TAB UC15-GROUP UC17 UC20-STDIN UC20-SIGKILL
  PULLED-TAB EXT-RELOAD HOST-STOP PORT-CLOSE PROMPT-QUIT)
SELECTED=("${STEPS[@]}")

# SCRATCH_PID is the scratch Chrome. Only start_chrome sets it, from scratch start,
# and it is cleared once that Chrome is gone.
SCRATCH_PID=

OUT=
LOG=
GATES=
LBA=
LBA_NEXT=
# The protocol version of this tree and the next one, which the rebuilt side of UC17
# has. build_tools reads them from envelope.go, so a bump needs no edit here.
PROTO_CUR=
PROTO_NEXT=
PROBE=
SERVER=
PASSED=0
FAILED=0
STEP_DONE=0
STEP_LIVE=0 # 1 in run_step: a step runs, so a FAIL reads the lock first.
LOCKED=0    # A step found the screen locked, so no later step runs.
KEEP_PROBE=0 # The next step goes on with this probe.
WHY=
OWNED=" "
PROBE_PID=
HOST_PID=
HOST_START=
HOST_FLAG=
TAB_ROLE=
TAB_ROW=
WIN_X=0
WIN_Y=0
WIN_W=0
WIN_H=0
FRAME_X=0
FRAME_Y=0
WALK_WHY="T3 did not run" # Cleared at the end of the walk that UC13 goes on with.
QUIT_FAILED=0
T3_NEW=
T3_CODE=
UC15_READY=0
UC15_GROUP=
CLOSE_ORDER=unknown
CLOSE_GAPS=none

# === Text ===

step_title() {
  case $1 in
    T3) printf 'A quit with a call in flight, then a call starts no process' ;;
    UC13) printf 'The held call and the next give no_browser, and a restart gives control back' ;;
    UC14) printf 'Cancel on the bar gives one event, one refusal, and a working next call' ;;
    CANCEL-ORDER) printf 'Calls right after Cancel end, one event comes past the batch time, and the bar stays gone' ;;
    CANCEL-CLOSE) printf 'A close right after Cancel: the row states the order and what it gives' ;;
    UC15-TAB) printf 'A tab closed from its menu leaves the list and its id' ;;
    UC15-GROUP) printf 'A closed group leaves no tabs, and the next tab gets a new group' ;;
    UC17) printf 'A rebuilt daemon gets protocol_mismatch with both numbers' ;;
    UC20-STDIN) printf 'A client that closes stdin leaves the tab open, and the bar goes' ;;
    UC20-SIGKILL) printf 'A killed client leaves the tab open, and the bar goes' ;;
    PULLED-TAB) printf 'A tab pulled into a new window leaves the set, and the group stays' ;;
    EXT-RELOAD) printf 'An extension reload brings a new host, new tabs work, and old tabs do not' ;;
    HOST-STOP) printf 'A stopped host gives extension_asleep, and SIGCONT clears it' ;;
    PORT-CLOSE) printf 'A host that ends with Chrome up gives no_browser in the gap, then a new host' ;;
    PROMPT-QUIT) printf 'A quit with a prompt open gives no_browser and no pairing' ;;
  esac
}

print_prereqs() {
  printf 'PREREQ go\n'
  printf 'PREREQ /usr/bin/jq\n'
  printf 'PREREQ gate tools in %s: make gate-tools\n' "$GATE_BIN"
  printf 'PREREQ Chrome major 156 or above\n'
  printf 'PREREQ Accessibility grant\n'
  printf 'PREREQ Screen Recording grant\n'
  printf 'PREREQ unlocked screen\n'
  printf 'PREREQ cliclick\n'
  printf 'PREREQ port 8765 free\n'
  printf 'PREREQ extension/node_modules\n'
  printf 'PREREQ LBA_GATE_OUT outside any repository\n'
}

dry_run() {
  local id
  print_prereqs
  # The seed runs in setup, so its line comes before the first step.
  printf 'SEED gaterun seed --bin %s --port %s --lba <out>/lba --pid <pid>\n' "$GATE_BIN" "${ADDR##*:}"
  for id in "${SELECTED[@]}"; do
    printf 'STEP %s: %s\n' "$id" "$(step_title "$id")"
  done
  printf 'TEARDOWN copy the evidence, then scratch stop --pass\n'
}

say() {
  printf '%s\n' "$*"
  if [ -n "$LOG" ]; then printf '%s\n' "$*" >> "$LOG"; fi
}

# diag stays out of stdout, because ui runs inside $(...).
diag() {
  printf '%s\n' "$*" >&2
  if [ -n "$LOG" ]; then printf '%s\n' "$*" >> "$LOG"; fi
}

pass() {
  PASSED=$((PASSED + 1))
  STEP_DONE=1
  say "PASS $1: $2"
}

# fail reads the lock when a step fails. A locked screen reads as no window, no match, and
# no image, so the text of the step would name a product fault that it never saw.
fail() {
  FAILED=$((FAILED + 1))
  STEP_DONE=1
  if [ "$STEP_LIVE" = 1 ] && screen_locked; then
    LOCKED=1
    say "FAIL $1: the screen locked"
    note "$1" "the step saw: $2"
    return
  fi
  say "FAIL $1: $2"
}

note() { say "NOTE $1: $2"; }

# need runs one check and adds its text to WHY if it fails. verdict prints the line.
need() {
  local what=$1
  shift
  "$@" || WHY="$WHY; $what"
}

verdict() {
  if [ -z "$WHY" ]; then
    pass "$1" "$2"
  else
    fail "$1" "${WHY#; } ($2)"
  fi
  WHY=
}

same() { [ "$1" = "$2" ]; }
differ() { [ "$1" != "$2" ]; }

# in_list reports whether a word is in a list of words. An empty word is in no list,
# so a step that gave no id cannot pass a check against a step that listed nothing.
in_list() {
  [ -n "$1" ] || return 1
  case " $2 " in
    *" $1 "*) return 0 ;;
  esac
  return 1
}

# === Probe output ===

# These readers are stream parses and not jq -R. jq -R reads a line in parts, and a
# multi-byte character on the edge of a part becomes U+FFFD (issue 61). The probe prints
# one JSON object per line, so only the last line can be a part. There, jq has an error
# after the lines before it, and try ends the read with no failed exit, which step_ok
# would see through pipefail.

# step_line prints the final line of a step.
step_line() {
  /usr/bin/jq -c -n --argjson s "$2" \
    'try inputs catch empty | select(.step == $s and (.kind == "call" or .kind == "method"))' "$1" 2> /dev/null |
    tail -n 1
}

step_status() { step_line "$1" "$2" | /usr/bin/jq -r .status; }

# step_block prints the decoded text of a step. A step with no text prints nothing.
step_block() { step_line "$1" "$2" | /usr/bin/jq -c '.text // empty | fromjson?'; }

# step_query runs a filter on the block of a step. With no block, the filter reads null.
step_query() { step_block "$1" "$2" | /usr/bin/jq -n -r "[inputs][0] | $3" 2> /dev/null; }

step_code() { step_query "$1" "$2" '.code // empty'; }
step_fix() { step_query "$1" "$2" '.fix // empty'; }
step_message() { step_query "$1" "$2" '.message // empty'; }
step_tab() { step_query "$1" "$2" '.tab_id // empty'; }
step_tabs() { step_query "$1" "$2" '[.result.tabs[]?.tab_id] | join(" ")'; }
step_group() { step_query "$1" "$2" '.result.group[0].id // empty'; }
step_group_count() { step_query "$1" "$2" '.result.group // [] | length'; }
step_group_tabs() { step_query "$1" "$2" '.result.group[0].tab_ids // [] | join(" ")'; }
step_events() { step_query "$1" "$2" '[.events[]? | select(.name == "debugger_detached")] | length'; }
step_browser() { step_query "$1" "$2" '.browser.name // empty'; }
step_browser_key() { step_query "$1" "$2" 'has("browser")?'; }

file_events() {
  /usr/bin/jq -n '[try inputs catch empty | .text // empty | fromjson? | .events[]? |
    select(.name == "debugger_detached")] | length' "$1" 2> /dev/null
}

no_negative_id() { [ "$(step_query "$1" "$2" 'any(..; type == "number" and . < 0)')" = false ]; }

# code_of is step_code for evidence: it is never empty.
code_of() {
  local code status
  code=$(step_code "$1" "$2")
  if [ -n "$code" ]; then
    printf '%s\n' "$code"
    return 0
  fi
  status=$(step_status "$1" "$2")
  if [ "$status" = result ]; then printf 'ok\n'; else printf '%s\n' "${status:-none}"; fi
}

has_code() { [ "$(step_code "$1" "$2")" = "$3" ]; }

fix_names() {
  local fix
  fix=$(step_fix "$1" "$2")
  case $fix in
    *"$3"*) return 0 ;;
  esac
  return 1
}

step_ok() {
  step_line "$1" "$2" | /usr/bin/jq -e \
    'select(.status == "result" and .is_error == false) | .text | fromjson | has("code") | not' \
    > /dev/null 2>&1
}

# want_ok adds to WHY for each step that is no success.
want_ok() {
  local f=$1 s
  shift
  for s in "$@"; do
    need "step $s $(code_of "$f" "$s"), want ok" step_ok "$f" "$s"
  done
}

# want_code adds to WHY unless a step has this code and, if named, this word in its fix.
want_code() {
  need "step $2 $(code_of "$1" "$2"), want $3" has_code "$1" "$2" "$3"
  if [ -n "${4:-}" ]; then need "step $2 fix" fix_names "$1" "$2" "$4"; fi
}

# want_named and want_unnamed read the browser key of a failure (spec 17.1, Failure
# form). A key with an empty name is still a key, so want_unnamed reads the key itself.
want_named() { need "step $2 names no browser" [ -n "$(step_browser "$1" "$2")" ]; }
want_unnamed() { need "step $2 names a browser" [ "$(step_browser_key "$1" "$2")" != true ]; }

parse_step() {
  local file=$1 n=$2 status
  status=$(step_status "$file" "$n")
  [ -n "$status" ] || {
    printf 'no step %s in %s\n' "$n" "$file" >&2
    return 1
  }
  printf 'status=%s\n' "$status"
  printf 'code=%s\n' "$(step_code "$file" "$n")"
  printf 'fix=%s\n' "$(step_fix "$file" "$n")"
  printf 'message=%s\n' "$(step_message "$file" "$n")"
  printf 'tab=%s\n' "$(step_tab "$file" "$n")"
  printf 'tabs=%s\n' "$(step_tabs "$file" "$n")"
  printf 'group=%s\n' "$(step_group "$file" "$n")"
  printf 'group_tabs=%s\n' "$(step_group_tabs "$file" "$n")"
  printf 'groups=%s\n' "$(step_group_count "$file" "$n")"
  printf 'events=%s\n' "$(step_events "$file" "$n")"
  printf 'browser=%s\n' "$(step_browser "$file" "$n")"
  printf 'browser_key=%s\n' "$(step_browser_key "$file" "$n")"
  printf 'run_events=%s\n' "$(file_events "$file")"
  if step_ok "$file" "$n"; then printf 'ok=true\n'; else printf 'ok=false\n'; fi
}

# wait_until runs a check every gap seconds, up to a limit in seconds.
wait_until() {
  local end=$((SECONDS + $1)) gap=$2
  shift 2
  until "$@"; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep "$gap"
  done
}

step_done() { [ -n "$(step_line "$1" "$2")" ]; }
step_paused() { grep -qE "^\{\"step\":$2,\"kind\":\"wait\".*\"status\":\"waiting\"" "$1" 2> /dev/null; }
probe_ended() { grep -q '^{"kind":"end"' "$1" 2> /dev/null; }

wait_step() { wait_until "$3" 0.1 step_done "$1" "$2"; }

wait_pause() { wait_until "$3" 0.1 step_paused "$1" "$2"; }

wait_end() { wait_until "$2" 0.1 probe_ended "$1"; }

# === Processes ===

own() { OWNED="$OWNED$1 "; }
unown() { OWNED=${OWNED/ $1 / }; }

stop_owned() {
  local pid
  for pid in $OWNED; do
    kill -TERM "$pid" 2> /dev/null
  done
  OWNED=" "
}

# run_bounded runs a command with a limit in seconds. macOS has no timeout. The
# watchdog has stdout on /dev/null, or a $(...) around this would wait for it. A TERM
# lets a drag release the button, and one cliclick run can take 15 s, so the KILL
# comes only 25 s later.
run_bounded() {
  local limit=$1 child dog rc
  shift
  "$@" &
  child=$!
  (
    trap 'exit 0' TERM
    exec > /dev/null 2>&1
    tick() {
      n=0
      while [ "$n" -lt "$1" ]; do
        sleep 1
        kill -0 "$child" || exit 0
        n=$((n + 1))
      done
    }
    tick "$limit"
    kill -TERM "$child"
    tick 25
    kill -KILL "$child"
  ) &
  dog=$!
  wait "$child"
  rc=$?
  kill -TERM "$dog" 2> /dev/null
  return "$rc"
}

# This read is only a list, and it stays alone on its line, so the banned-line scan
# of test/gate/static_test.go stays simple.
real_chrome_pids() {
  pgrep -x "Google Chrome"
}

# chrome_list writes the sorted pids to a file. pgrep exits 1 for no match.
chrome_list() {
  real_chrome_pids | sort > "$1"
  [ "${PIPESTATUS[0]}" -le 1 ]
}

# added_lines prints the lines of the second sorted file that the first lacks.
added_lines() { comm -13 "$1" "$2" | paste -sd ' ' -; }

# find_host prints the one child of the recorded Chrome that is our binary. That a
# native host is a direct child of the browser process is general knowledge, not
# verified here. With no proof it prints nothing, and nothing gets a signal.
find_host() {
  local child n=0 found=
  [ -n "$SCRATCH_PID" ] || return 1
  for child in $(pgrep -P "$SCRATCH_PID"); do
    [ "$(ps -o comm= -p "$child")" -ef "$LBA" ] || continue
    [ "$(ps -o ppid= -p "$child" | tr -d ' ')" = "$SCRATCH_PID" ] || continue
    n=$((n + 1))
    found=$child
  done
  [ "$n" = 1 ] || return 1
  printf '%s\n' "$found"
}

host_prove() {
  HOST_PID=$(find_host)
  [ -n "$HOST_PID" ] || return 1
  HOST_START=$(ps -o lstart= -p "$HOST_PID")
  [ -n "$HOST_START" ]
}

host_same() {
  [ -n "$HOST_PID" ] && [ "$(ps -o lstart= -p "$HOST_PID")" = "$HOST_START" ]
}

# host_stop leaves a flag file and a watchdog. The watchdog sends CONT after 90 s if
# the flag is still there, which covers a SIGKILL of this script: a stopped host
# would outlive Chrome, because it cannot read EOF.
host_stop() {
  host_prove || return 1
  HOST_FLAG=$OUT/host-stopped.$$
  : > "$HOST_FLAG"
  if ! kill -STOP "$HOST_PID"; then
    rm -f -- "$HOST_FLAG"
    HOST_FLAG=
    return 1
  fi
  host_watchdog "$HOST_PID" "$HOST_START" "$HOST_FLAG"
}

host_watchdog() {
  local pid=$1 start=$2 flag=$3
  (
    exec < /dev/null > /dev/null 2>&1
    n=0
    while [ "$n" -lt 90 ]; do
      sleep 1
      [ -e "$flag" ] || exit 0
      n=$((n + 1))
    done
    rm -f -- "$flag"
    if [ "$(ps -o lstart= -p "$pid")" = "$start" ]; then
      kill -CONT "$pid"
    fi
  ) &
}

host_cont() {
  [ -n "$HOST_FLAG" ] || return 0
  rm -f -- "$HOST_FLAG"
  HOST_FLAG=
  if host_same; then
    kill -CONT "$HOST_PID"
  fi
}

# host_term proves the pid once more, right before the signal.
host_term() {
  [ "$(find_host)" = "$HOST_PID" ] || return 1
  host_same || return 1
  kill -TERM "$HOST_PID"
}

wait_new_host() {
  local old=$1 end=$((SECONDS + $2)) now
  while :; do
    now=$(find_host)
    if [ -n "$now" ] && [ "$now" != "$old" ]; then
      printf '%s\n' "$now"
      return 0
    fi
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.5
  done
}

chrome_alive() {
  [ -n "$SCRATCH_PID" ] && kill -0 "$SCRATCH_PID" 2> /dev/null
}

pid_gone() { ! kill -0 "$1" 2> /dev/null; }

start_chrome() {
  SCRATCH_PID=$("$GATE_BIN/scratch" start --owner $$)
  case $SCRATCH_PID in
    '' | 0* | *[!0-9]*)
      diag "scratch start gave no plain pid: '$SCRATCH_PID'"
      SCRATCH_PID=
      return 1
      ;;
  esac
}

wait_link() {
  local end=$((SECONDS + $1)) calls=$OUT/link.calls.json out=$OUT/link.out
  until find_host > /dev/null; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.5
  done
  printf '[{"call":"browser_status","timeout":"10s"}]\n' > "$calls"
  while :; do
    run_bounded 20 "$PROBE" --calls "$calls" -- "$LBA" mcp > "$out" 2> "$OUT/link.err"
    step_ok "$out" 1 && return 0
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 1
  done
}

# ensure_chrome restores the state of a run after a step that failed.
ensure_chrome() {
  chrome_alive && return 0
  start_chrome || return 1
  wait_link 40
}

# restart_chrome is for a quit that did not work. A signal must not pass for a quit,
# so this only restores the run, and the step has its FAIL.
restart_chrome() {
  "$GATE_BIN/scratch" stop
  SCRATCH_PID=
  ensure_chrome
}

# quit_chrome presses the menu item, and only the end of the pid proves it. A press
# can return 1, because the app can end before it answers.
quit_chrome() {
  local pid=$SCRATCH_PID rc
  ui_press none --menu --role AXMenuItem --name Quit
  rc=$?
  case $rc in
    0 | 1) ;;
    *) return "$rc" ;;
  esac
  wait_until 15 0.2 pid_gone "$pid" || return 1
  SCRATCH_PID=
}

# === The window ===

# ui is the one call of the UI tool. The tool does not tie a pid to the scratch run,
# so a wrong pid could reach the real Chrome. The pid comes only from SCRATCH_PID.
ui() {
  local verb=$1 lock rc
  shift
  [ -n "$SCRATCH_PID" ] || {
    diag "ui: no recorded pid"
    return 90
  }
  lock=$("$GATE_BIN/scratch" pid) || {
    diag "ui: no scratch lock"
    return 91
  }
  [ "$lock" = "$SCRATCH_PID" ] || {
    diag "ui: lock $lock differs from $SCRATCH_PID"
    return 92
  }
  grep -qx -- "$SCRATCH_PID" "$LBA_TEST_CHROME_HOME/gate/real-before"
  rc=$?
  [ "$rc" = 1 ] || {
    diag "ui: pid $SCRATCH_PID is in real-before, or the file cannot be read"
    return 93
  }
  run_bounded 45 "$UIDRIVE" "$verb" "$SCRATCH_PID" "$@"
}

# ui_activate brings Chrome to the front, and it is the one activate of the script.
# uidrive activate returns when the front guard and the key-focus check of a key pass, or
# at its limit with exit 3 (test/gate/README.md, Key focus), so no fixed sleep follows it.
# Exit 3 is no failure here: the key, click, or drag that comes next has its own guards,
# and a press needs none. Any other code, such as 1 for an AX error, fails.
ui_activate() { ui activate >> "$LOG" 2>&1 || [ "$?" = 3 ]; }

# screen_locked reads the lock of the session. check names no pid, so it is the one call of
# the UI tool outside ui. A read that fails is no lock, so the step keeps its own text.
screen_locked() {
  local out
  out=$(run_bounded 20 "$UIDRIVE" check 2>> "$LOG") || return 1
  case $out in
    *screen_locked=true*) return 0 ;;
  esac
  return 1
}

# pick_index prints the row to act on after exit 5, or exits 1 for no fit. A row is a
# line of list: [n] role=... depth=... AXTitle="..." ... frame=...
#   same:<text>   Every row has this exact text, so take the first. The bar is global,
#                 so each window shows one, and Cancel detaches every tab.
#   exact:<text>  Exactly one row has this exact text.
#   deepest       The one row of greatest depth.
#   shallowest    The one row of least depth.
#   none          Never picks.
pick_index() {
  local rule=$1 file=$2 line n depth text= rows=0 hits=0 hit= top= ties=0 deep=
  [ -r "$file" ] || return 1
  case $rule in
    same:* | exact:*)
      text=${rule#*:}
      [ -n "$text" ] || return 1
      ;;
    deepest | shallowest) ;;
    *) return 1 ;;
  esac
  while IFS= read -r line || [ -n "$line" ]; do
    case $line in
      '['[0-9]*'] role='*) ;;
      *) continue ;;
    esac
    n=${line#\[}
    n=${n%%\]*}
    rows=$((rows + 1))
    if [ "$rule" = deepest ] || [ "$rule" = shallowest ]; then
      depth=${line#* depth=}
      depth=${depth%% *}
      case $depth in
        '' | *[!0-9]*) return 1 ;;
      esac
      if [ "$rule" = shallowest ]; then depth=$((-depth)); fi
      if [ -z "$deep" ] || [ "$depth" -gt "$top" ]; then
        top=$depth
        deep=$n
        ties=1
      elif [ "$depth" = "$top" ]; then
        ties=$((ties + 1))
      fi
      continue
    fi
    case $line in
      *" AXTitle=\"$text\""* | *" AXDescription=\"$text\""* | *" AXValue=\"$text\""* | *" AXHelp=\"$text\""*)
        hits=$((hits + 1))
        [ -n "$hit" ] || hit=$n
        ;;
    esac
  done < "$file"
  case $rule in
    same:*) [ "$rows" -gt 0 ] && [ "$hits" = "$rows" ] && printf '%s\n' "$hit" ;;
    exact:*) [ "$hits" = 1 ] && printf '%s\n' "$hit" ;;
    deepest | shallowest) [ "$ties" = 1 ] && printf '%s\n' "$deep" ;;
  esac
}

# ui_act runs press or click-on on one match. After exit 5 it logs the rows and applies
# the rule, and with no fit it acts on nothing.
ui_act() {
  local verb=$1 rule=$2 rc idx rows=$OUT/ui-rows.txt
  shift 2
  ui "$verb" "$@" >> "$LOG" 2>&1
  rc=$?
  [ "$rc" = 5 ] || return "$rc"
  ui list "$@" > "$rows" 2>> "$LOG"
  cat "$rows" >> "$LOG"
  if ! idx=$(pick_index "$rule" "$rows"); then
    diag "$verb: no row fits the rule $rule, nothing done"
    return 5
  fi
  diag "$verb: the rule $rule picks row $idx"
  ui "$verb" "$@" --index "$idx" >> "$LOG" 2>&1
}

# ui_press presses a control of Chrome's own window: a menu item, a tab, or the debugger
# bar. A button of a web page takes ui_click.
ui_press() { ui_act press "$@"; }

# ui_click clicks one button of a web page. AXPress on such a button returns success
# and fires no event (issue 58). A click goes through the focus guard. If the guard
# refuses, Chrome comes forward once and the guard reads again, as soon as ui_activate
# returns. A match with no frame yet exits 4, and a retry 1 s later can end that.
ui_click() {
  local rc end=$((SECONDS + 10)) forward=0
  while :; do
    ui_act click-on "$@"
    rc=$?
    case $rc in
      4)
        [ "$SECONDS" -lt "$end" ] || return 4
        sleep 1
        ;;
      3)
        [ "$forward" = 0 ] || return 3
        forward=1
        ui_activate || return 1
        ;;
      *) return "$rc" ;;
    esac
  done
}

# menu_has reads an item of an open menu, by role and name. The items of the group header
# are buttons of a bubble. A stale menu in the tree could pass this, so it only says that
# a press may go on, and the effect is the proof.
menu_has() { ui list --role "$1" --name "$2" > /dev/null 2>> "$LOG"; }

# menu_close ends a menu that stayed open, so it cannot answer for the next tab. It
# asks with AXCancel first, because a press needs no focus guard.
menu_close() {
  menu_has AXMenuItem "$1" || return 0
  ui_press none --role AXMenu --action AXCancel >> "$LOG" 2>&1
  menu_has AXMenuItem "$1" || return 0
  ui key escape >> "$LOG" 2>&1
}

# frame_center sets FRAME_X and FRAME_Y from a list row, in screen points.
frame_center() {
  local box x y w h
  box=${1##* frame=}
  [ "$box" != "$1" ] || return 1
  IFS=, read -r x y w h <<EOF
$box
EOF
  FRAME_X=$((x + w / 2))
  FRAME_Y=$((y + h / 2))
}

window_word() {
  local value
  value=${1#* $2=}
  value=${value%% *}
  printf '%s\n' "${value%%.*}"
}

# window_box sets WIN_X, WIN_Y, WIN_W, and WIN_H from the front window.
window_box() {
  local rows=$OUT/ui-windows.txt line
  ui windows > "$rows" 2>> "$LOG" || return 1
  line=$(grep -m 1 'layer=0 onscreen=true' "$rows")
  [ -n "$line" ] || return 1
  WIN_X=$(window_word "$line" x)
  WIN_Y=$(window_word "$line" y)
  WIN_W=$(window_word "$line" w)
  WIN_H=$(window_word "$line" h)
}

# big_windows prints the sorted ids of the on-screen windows in a list of `ui windows`.
big_windows() {
  local line h id
  while IFS= read -r line || [ -n "$line" ]; do
    case $line in
      *'layer=0 onscreen=true'*) ;;
      *) continue ;;
    esac
    h=$(window_word "$line" h)
    case $h in
      '' | *[!0-9]*) continue ;;
    esac
    [ "$h" -ge "$MIN_WINDOW_H" ] || continue
    id=${line#id=}
    printf '%s\n' "${id%% *}"
  done < "$1" | sort
}

# ui_show_menu opens a context menu. AXShowMenu gave AXError -25204 on G3 runs, and the
# menu opened all the same, so the error is no proof either way: exit 0 and 1 both go
# on to look for the item. The fallback is a right click at the frame centre.
ui_show_menu() {
  local role=$1 want=$2 rc row
  shift 2
  ui press "$@" --action AXShowMenu >> "$LOG" 2>&1
  rc=$?
  case $rc in
    0 | 1) ;;
    *) return "$rc" ;;
  esac
  menu_has "$role" "$want" && return 0
  row=$(ui list "$@" 2>> "$LOG" | head -n 1)
  frame_center "$row" || return 1
  ui_activate || return 1
  window_box || return 1
  ui click "$((FRAME_X - WIN_X))" "$((FRAME_Y - WIN_Y))" --right >> "$LOG" 2>&1 || return 1
  menu_has "$role" "$want"
}

# find_tab sets TAB_ROLE and TAB_ROW. The role of a tab in Chrome is not verified, and
# each miss costs a walk of the tree, so the last good role goes first. A miss leaves
# TAB_ROW empty, so no step reads the row of an older tab.
find_tab() {
  local role rows=$OUT/ui-tab.txt
  TAB_ROW=
  for role in $TAB_ROLE AXRadioButton AXTab; do
    if ui list --role "$role" --name "$1" > "$rows" 2>> "$LOG"; then
      TAB_ROLE=$role
      TAB_ROW=$(head -n 1 "$rows")
      return 0
    fi
  done
  return 1
}

# ui_seen reads one select. It returns 0 for a match and 4 for a no match on a tree with
# a window. A no match on a tree of DARK_NODES nodes or less, or with no count in the text
# of uidrive, returns 6, because it read no window. Any other code is the code of ui.
ui_seen() {
  local err=$OUT/ui-seen.txt rc nodes
  ui list "$@" > /dev/null 2> "$err"
  rc=$?
  cat "$err" >> "$LOG"
  [ "$rc" = 4 ] || return "$rc"
  nodes=$(sed -n 's/^uidrive: no match in \([0-9][0-9]*\) nodes$/\1/p' "$err")
  if [ -z "$nodes" ] || [ "$nodes" -le "$DARK_NODES" ]; then
    printf 'ui: a no match in %s nodes is no evidence\n' "${nodes:-an unknown count of}" >> "$LOG"
    return 6
  fi
  return 4
}

# ui_absent is true only on a no match that read a window, so neither a tool error nor a
# dark tree counts as gone.
ui_absent() {
  ui_seen "$@"
  [ "$?" = 4 ]
}

# The role that found the tab is the one to read.
tab_absent() {
  local role
  for role in ${TAB_ROLE:-AXRadioButton AXTab}; do
    ui_absent --role "$role" --name "$1" || return 1
  done
}

wait_tab_absent() { wait_until 5 0.5 tab_absent "$1"; }

# window_shows reads the title of a window, which names the tab in front.
window_shows() { menu_has AXWindow "$1"; }

# close_tab returns 0 only if the tab left the strip. The exit of a press proves nothing
# either way. On the last tab of a group a press of Close exits 0 and the tab stays, and
# the sheet "Close Tab and Delete Group?" comes up (issue 67). A menu that blocks the
# press can give an error after it acted. The menu bar item closes the tab in
# front, so it goes only when a window shows this tab and that window is raised. Any
# window can match the read, and PULLED-TAB has two.
close_tab() {
  local title=$1
  find_tab "$title" || return 1
  menu_close Close
  if ui_show_menu AXMenuItem Close --role "$TAB_ROLE" --name "$title"; then
    ui_press exact:Close --role AXMenuItem --name Close
    wait_tab_absent "$title" && return 0
  fi
  # The tab stays while the sheet is open, so the menu bar item could not end this.
  if menu_has AXButton "Delete Group"; then
    diag "close_tab: $title is the last tab of a group, and the sheet of Chrome is open"
    return 1
  fi
  diag "close_tab: the context menu did not close $title"
  menu_close Close
  ui_press none --role "$TAB_ROLE" --name "$title" || return 1
  ui_activate || return 1
  wait_until 3 0.5 window_shows "$title" || return 1
  ui_press none --role AXWindow --name "$title" --action AXRaise || return 1
  ui_press "exact:Close Tab" --menu --role AXMenuItem --name "Close Tab"
  wait_tab_absent "$title"
}

wait_bar() { wait_until "$1" 0.5 ui list --role AXButton --name cancel > /dev/null 2>&1; }

# press_cancel returns 4 if no bar shows. The press itself is the control that the
# bar was there.
press_cancel() {
  local end=$((SECONDS + 15)) rc
  while :; do
    ui_press same:Cancel --role AXButton --name cancel
    rc=$?
    [ "$rc" = 4 ] || return "$rc"
    [ "$SECONDS" -lt "$end" ] || return 4
    sleep 0.5
  done
}

bar_gone() { ui_absent --role AXButton --name cancel; }

# Spec 17.1, Debugger bar: it stays 5 seconds after the last detach.
wait_no_bar() {
  sleep 6
  bar_gone && return 0
  sleep 2
  bar_gone
}

ui_evidence() {
  ui list > "$OUT/$1-list.txt" 2>&1
  ui windows > "$OUT/$1-windows.txt" 2>&1
  ui shot "$OUT/$1.png" >> "$LOG" 2>&1
}

# fail_ui is the FAIL of a window route. What it saves is what the gate agent uses to fix
# the script.
fail_ui() {
  ui_evidence "$1"
  fail "$1" "$2"
}

# === Probes ===

gate() { printf '%s/%s' "$GATES" "$1"; }
open_gate() { : > "$(gate "$1")"; }

# probe_start runs <id>.calls.json on a daemon, in the background. The out folder
# stays between runs, and the redirect runs in the child, so this empties the file
# first: a wait must not read the lines of an old run.
probe_start() {
  local id=$1 daemon=$2
  shift 2
  : > "$OUT/$id.out"
  "$PROBE" --calls "$OUT/$id.calls.json" --call-timeout 180s "$@" -- "$daemon" mcp \
    < /dev/null > "$OUT/$id.out" 2> "$OUT/$id.err" &
  PROBE_PID=$!
  own "$PROBE_PID"
}

# probe_stop ends the probe of the step, also one that still waits at a gate.
probe_stop() {
  local pid=$PROBE_PID n=0
  [ -n "$pid" ] || return 0
  PROBE_PID=
  while kill -0 "$pid" 2> /dev/null && [ "$n" -lt 10 ]; do
    sleep 0.1
    n=$((n + 1))
  done
  if kill -0 "$pid" 2> /dev/null; then
    kill -TERM "$pid" 2> /dev/null
  fi
  wait "$pid" 2> /dev/null
  unown "$pid"
}

probe_once() {
  local id=$1 daemon=$2
  run_bounded 40 "$PROBE" --calls "$OUT/$id.calls.json" --call-timeout 25s -- "$daemon" mcp \
    > "$OUT/$id.out" 2> "$OUT/$id.err"
}

sockets() {
  local path
  for path in "$LBA_TEST_ROOT"/state/sock/*.sock; do
    if [ -e "$path" ]; then printf '%s ' "${path##*/}"; fi
  done
}

new_socket() {
  local name
  for name in $(sockets); do
    in_list "$name" "$1" || {
      printf '%s\n' "$name"
      return 0
    }
  done
  return 1
}

slow_hits() { grep -c '"path":"/slow.html"' "$OUT/server.log"; }

slow_above() { [ "$(slow_hits)" -gt "$1" ]; }

wait_slow() { wait_until "$2" 0.1 slow_above "$1"; }

scratch_lock_gone() {
  "$GATE_BIN/scratch" pid > /dev/null 2>&1
  [ "$?" = 1 ]
}

pairing_empty() {
  local file=$LBA_TEST_ROOT/state/pairing.json
  [ -e "$file" ] || return 0
  ! grep -q '"browser_id"' "$file"
}

# === The tap ===

# test/gate/tap/gate_tap.js records what the worker reads, in the page server log. It
# lives only in the scratch copy of the extension. Its header lists the kinds. A row here
# is the path after /gate-tap/, such as tabs_get/seq=4/ms=1793/tab=12/window=3/group=7.

tap_rows() { sed -n 's|.*"path":"/gate-tap/\([^"]*\)".*|\1|p' "$OUT/server.log" 2> /dev/null; }

# tap_value prints one field of a row, and returns 1 if the row has no such field.
tap_value() {
  local value=${1#*/$2=}
  [ "$value" != "$1" ] || return 1
  printf '%s\n' "${value%%/*}"
}

# tap_tab prints the rows of one kind for one tab.
tap_tab() { tap_rows | grep -E "^$1/.*/tab=$2(/|\$)"; }

tap_last() { tap_rows | grep "^$1/" | tail -n 1; }

tap_seen() { [ -n "$(tap_last start)" ]; }

# tap_reads prints each read of one tab, by product code and by the tap.
tap_reads() {
  tap_tab tabs_get "$1"
  tap_tab sample "$1"
}

# tap_badge prints the last badge that the tap read, or nothing.
tap_badge() { tap_value "$(tap_last badge)" text; }

tap_badge_is() { [ "$(tap_badge)" = "$1" ]; }

# tap_install changes only the copy: the tap goes first in the worker, and the manifest
# names the page server, so a local request from the worker needs no prompt (general
# knowledge, unverified). test/gate/README.md says why this seam exists. From #493 the
# product manifest has connect-src 'none', which stops the fetch of the tap (row K7 of INV
# of M5), so the copy loses the key content_security_policy.
tap_install() {
  local dest=$1 tmp
  cp "$REPO/test/gate/tap/gate_tap.js" "$dest/dist/gate_tap.js" || return 1
  tmp=$dest/dist/worker.js.tap
  { printf 'import "./gate_tap.js";\n' && cat "$dest/dist/worker.js"; } > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/dist/worker.js" || return 1
  tmp=$dest/manifest.json.tap
  /usr/bin/jq --arg host "$BASE/*" 'del(.content_security_policy) | .host_permissions = [$host]' "$dest/manifest.json" > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/manifest.json"
}

# === Steps ===

# t3_no_walk is the FAIL of T3 when the walk stopped early, and UC13 reports the why.
t3_no_walk() {
  WALK_WHY=$1
  fail_ui T3 "$1"
}

# T3 and UC13 share one quit, and the probe of UC13 lives across both steps.
step_T3() {
  local f=$OUT/uc13.out n=1 slow fix=other lock=live
  KEEP_PROBE=1
  cat > "$OUT/uc13.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"tab"},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/text.html"}},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/slow.html"},"no_wait":true},
{"wait_file":"$(gate uc13-a)"},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/text.html"}},
{"wait_file":"$(gate uc13-b)"},
{"call":"browser_status"},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/text.html"}},
{"call":"tab_open","save":"tab2"},
{"call":"navigate","args":{"tab_id":"\$tab2.tab_id","url":"$BASE/state.html"}},
{"call":"tab_close","args":{"tab_id":"\$tab2.tab_id"}}]
EOF
  slow=$(slow_hits)
  probe_start uc13 "$LBA"
  if ! wait_pause "$f" 4 60 || ! step_ok "$f" 1 || ! step_ok "$f" 2; then
    t3_no_walk "the first steps did not pass, step 1 $(code_of "$f" 1), step 2 $(code_of "$f" 2)"
    return
  fi
  if ! wait_slow "$slow" 15; then
    t3_no_walk "no request for /slow.html"
    return
  fi
  if ! quit_chrome; then
    QUIT_FAILED=1
    t3_no_walk "the Quit item did not end pid $SCRATCH_PID"
    return
  fi
  WALK_WHY=
  wait_step "$f" 3 5

  t3_attempt 1
  if [ -n "$T3_NEW" ]; then
    note T3 "new Chrome pid $T3_NEW in attempt 1, running it once more"
    n=2
    t3_attempt 2
  fi
  if fix_names "$OUT/t3-$n.out" 1 browser_launch; then fix=browser_launch; fi
  if scratch_lock_gone; then lock=none; fi
  need "code $T3_CODE, want no_browser" same "$T3_CODE" no_browser
  need "the fix does not name browser_launch" same "$fix" browser_launch
  need "new Chrome pid $T3_NEW" same "$T3_NEW" ""
  need "the scratch lock has a live pid" same "$lock" none
  verdict T3 "code=$T3_CODE fix=$fix new_chrome_pids=${T3_NEW:-none} scratch_lock=$lock attempt=$n"
}

# t3_attempt uses a new daemon, so the loop breaker cannot answer for no_browser.
t3_attempt() {
  local n=$1 tab
  tab=$(step_tab "$OUT/uc13.out" 1)
  cat > "$OUT/t3-$n.calls.json" <<EOF
[{"call":"navigate","args":{"tab_id":${tab:-1},"url":"$BASE/text.html"}}]
EOF
  need "no Chrome pid list before the call" chrome_list "$OUT/t3-$n.before"
  probe_once "t3-$n" "$LBA"
  sleep 1
  need "no Chrome pid list after the call" chrome_list "$OUT/t3-$n.after"
  T3_NEW=$(added_lines "$OUT/t3-$n.before" "$OUT/t3-$n.after")
  T3_CODE=$(code_of "$OUT/t3-$n.out" 1)
}

step_UC13() {
  local f=$OUT/uc13.out
  KEEP_PROBE=0
  if [ -n "$WALK_WHY" ]; then
    fail UC13 "no walk: $WALK_WHY"
    probe_stop
    if [ "$QUIT_FAILED" = 1 ]; then restart_chrome; fi
    return
  fi
  open_gate uc13-a
  wait_step "$f" 5 5
  if ! start_chrome || ! wait_link 40; then
    fail UC13 "Chrome did not come back after the quit"
    return
  fi
  sleep "$HOST_SETTLE"
  open_gate uc13-b
  wait_end "$f" 60
  want_code "$f" 3 no_browser browser_launch
  want_unnamed "$f" 3
  want_code "$f" 5 no_browser
  want_unnamed "$f" 5
  want_ok "$f" 7
  want_code "$f" 8 unknown_tab tab_open
  want_named "$f" 8
  want_ok "$f" 9 10 11
  verdict UC13 "held=$(code_of "$f" 3) next=$(code_of "$f" 5) status=$(code_of "$f" 7) old_tab=$(code_of "$f" 8) tab_open=$(code_of "$f" 9)"
}

step_UC14() {
  local f=$OUT/uc14.out rc
  cat > "$OUT/uc14.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"tab"},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/state.html"}},
{"wait_file":"$(gate uc14)"},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/text.html"}},
{"call":"tab_list"},
{"call":"navigate","args":{"tab_id":"\$tab.tab_id","url":"$BASE/state.html"}},
{"call":"tab_close","args":{"tab_id":"\$tab.tab_id"}}]
EOF
  probe_start uc14 "$LBA"
  if ! wait_pause "$f" 3 60 || ! step_ok "$f" 2; then
    fail_ui UC14 "no attached tab, step 2 $(code_of "$f" 2)"
    return
  fi
  press_cancel
  rc=$?
  if [ "$rc" != 0 ]; then
    fail_ui UC14 "the press of Cancel exited with $rc"
    return
  fi
  sleep 0.5
  open_gate uc14
  wait_end "$f" 60
  need "$(step_events "$f" 4) events in step 4, want 1" same "$(step_events "$f" 4)" 1
  need "$(file_events "$f") events in the run, want 1" same "$(file_events "$f")" 1
  want_code "$f" 4 debugger_detached
  want_named "$f" 4
  want_ok "$f" 5 6
  verdict UC14 "events=$(file_events "$f") refused=$(code_of "$f" 4) next=$(code_of "$f" 5) reattach=$(code_of "$f" 6)"
}

# A smoke test of the PR 37 items on the order of Cancel: flush clears its pending
# set before the event, so a call in that gap can attach after Cancel. The gap cannot
# be forced. Both tabs attach first, or a late call attaches legally and the bar
# comes back for a valid reason. A bar at the end of this step is a real finding.
#
# The closes wait past the batch time, so this row counts the one event of the Cancel.
# G3 on 7fa3a6c closed within the 100 ms, and flush sends nothing for a tab with no
# owner, so it had 0 events (issue 67). The hold of a tab-lost answer (PR 69) now also
# keeps steps 5, 7, and 8 open for up to 1 s, but the wait does not lean on that.
# CANCEL-CLOSE has the close that comes first. A close here may be the call that the
# blocked set refuses once, so it goes twice, and the last list is the proof.
step_CANCEL_ORDER() {
  local f=$OUT/cancel.out rc slow s lost=0 code bar=none closes left where=
  cat > "$OUT/cancel.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"a"},
{"call":"tab_open","args":{"url":"$BASE/state.html"},"save":"b"},
{"call":"page_text","args":{"tab_id":"\$a.tab_id"}},
{"call":"page_text","args":{"tab_id":"\$b.tab_id"}},
{"call":"navigate","args":{"tab_id":"\$a.tab_id","url":"$BASE/slow.html"},"no_wait":true},
{"wait_file":"$(gate c1)"},
{"call":"page_text","args":{"tab_id":"\$b.tab_id"},"no_wait":true},
{"call":"page_text","args":{"tab_id":"\$a.tab_id"},"no_wait":true},
{"wait_file":"$(gate c2)"},
{"call":"tab_list"},
{"call":"tab_close","args":{"tab_id":"\$a.tab_id"}},
{"call":"tab_close","args":{"tab_id":"\$b.tab_id"}},
{"call":"tab_close","args":{"tab_id":"\$a.tab_id"}},
{"call":"tab_close","args":{"tab_id":"\$b.tab_id"}},
{"call":"tab_list"}]
EOF
  slow=$(slow_hits)
  probe_start cancel "$LBA"
  if ! wait_pause "$f" 6 60 || ! step_ok "$f" 3 || ! step_ok "$f" 4; then
    fail_ui CANCEL-ORDER "the tabs did not attach, step 3 $(code_of "$f" 3), step 4 $(code_of "$f" 4)"
    return
  fi
  if ! wait_slow "$slow" 15; then
    fail_ui CANCEL-ORDER "no request for /slow.html"
    return
  fi
  press_cancel
  rc=$?
  open_gate c1
  if [ "$rc" != 0 ]; then
    fail_ui CANCEL-ORDER "the press of Cancel exited with $rc"
    return
  fi
  for s in 5 7 8; do
    wait_step "$f" "$s" 45
    if [ "$(step_status "$f" "$s")" != result ]; then lost=$((lost + 1)); fi
  done
  sleep "$BATCH_WAIT"
  open_gate c2
  wait_end "$f" 30
  wait_no_bar || bar=present
  need "$lost of the calls have no reply" same "$lost" 0
  for s in 5 7 8; do
    code=$(code_of "$f" "$s")
    if [ "$code" != debugger_detached ] && { [ "$s" != 5 ] || [ "$code" != ok ]; }; then
      WHY="$WHY; step $s $code, want debugger_detached"
    fi
    if [ "$(step_events "$f" "$s")" != 0 ]; then where="$where$s,"; fi
  done
  want_ok "$f" 10
  if [ "$(step_events "$f" 10)" != 0 ]; then where="$where"10,; fi
  closes=$(code_of "$f" 11),$(code_of "$f" 12)
  want_close "$f" 11
  want_close "$f" 12
  left=$(step_tabs "$f" 15)
  want_ok "$f" 15
  need "listed after the closes: $left" same "$left" ""
  need "$(file_events "$f") events in the run, want 1" same "$(file_events "$f")" 1
  need "the bar is back after the wait" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence CANCEL-ORDER; fi
  verdict CANCEL-ORDER "no_reply=$lost events=$(file_events "$f") event_step=${where%,} waited=$BATCH_WAIT closes=$closes left=$(word_count $left) bar_after_wait=$bar"
}

# want_close adds to WHY unless a close ended or the blocked set refused it.
want_close() {
  case $(code_of "$1" "$2") in
    ok | debugger_detached) ;;
    *) WHY="$WHY; step $2 $(code_of "$1" "$2"), want ok or debugger_detached" ;;
  esac
}

# tap_detach_first prints the first detach time of two tabs.
tap_detach_first() {
  local row ms first=
  while IFS= read -r row; do
    ms=$(tap_value "$row" ms) || continue
    if [ -z "$first" ] || [ "$ms" -lt "$first" ]; then first=$ms; fi
  done <<EOF
$(tap_tab detach "$1"; tap_tab detach "$2")
EOF
  [ -n "$first" ] && printf '%s\n' "$first"
}

# close_order sets CLOSE_ORDER and CLOSE_GAPS from the tap: how long after the first
# detach each tab went. A tab in the third word list had its first close refused by the
# blocked set, so the event had reached the daemon first. Its removal comes from the
# second close, so that time says nothing about the order.
close_order() {
  local a=$1 b=$2 kept=$3 first row ms tab gaps= refused=0 early=0 late=0
  CLOSE_ORDER=unknown
  CLOSE_GAPS=none
  first=$(tap_detach_first "$a" "$b") || return 0
  for tab in "$a" "$b"; do
    if in_list "$tab" "$kept"; then
      gaps=$gaps,refused
      refused=$((refused + 1))
      continue
    fi
    row=$(tap_tab removed "$tab" | head -n 1)
    if ! ms=$(tap_value "$row" ms); then
      gaps=$gaps,none
      continue
    fi
    ms=$((ms - first))
    gaps=$gaps,$ms
    if [ "$ms" -lt "$CLOSE_FIRST_MS" ]; then early=$((early + 1)); fi
    if [ "$ms" -gt "$FLUSH_FIRST_MS" ]; then late=$((late + 1)); fi
  done
  CLOSE_GAPS=${gaps#,}
  if [ "$early" = 2 ]; then
    CLOSE_ORDER=close_first
  elif [ "$((late + refused))" = 2 ]; then
    CLOSE_ORDER=flush_first
  else
    CLOSE_ORDER=edge
  fi
}

# The other half of CANCEL-ORDER: the closes go as soon as Cancel returns, so they can
# beat the flush of 100 ms. flush sends nothing for a tab with no owner, so a close that
# comes first gives no event. A close after the event is refused once by the blocked
# set, and that tab stays open until the next close. The order cannot be forced, so the
# tap times it, and the row says which case ran and what it gave.
step_CANCEL_CLOSE() {
  local f=$OUT/cancelclose.out rc a b s code bar=none events closes listed left kept=
  cat > "$OUT/cancelclose.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"a"},
{"call":"tab_open","args":{"url":"$BASE/state.html"},"save":"b"},
{"call":"page_text","args":{"tab_id":"\$a.tab_id"}},
{"call":"page_text","args":{"tab_id":"\$b.tab_id"}},
{"wait_file":"$(gate cc1)"},
{"call":"tab_close","args":{"tab_id":"\$a.tab_id"},"no_wait":true},
{"call":"tab_close","args":{"tab_id":"\$b.tab_id"},"no_wait":true},
{"wait_file":"$(gate cc2)"},
{"call":"tab_list"},
{"call":"tab_close","args":{"tab_id":"\$a.tab_id"}},
{"call":"tab_close","args":{"tab_id":"\$b.tab_id"}},
{"call":"tab_list"}]
EOF
  probe_start cancelclose "$LBA"
  if ! wait_pause "$f" 5 60 || ! step_ok "$f" 3 || ! step_ok "$f" 4; then
    fail_ui CANCEL-CLOSE "the tabs did not attach, step 3 $(code_of "$f" 3), step 4 $(code_of "$f" 4)"
    return
  fi
  press_cancel
  rc=$?
  open_gate cc1
  if [ "$rc" != 0 ]; then
    fail_ui CANCEL-CLOSE "the press of Cancel exited with $rc"
    return
  fi
  wait_step "$f" 6 10
  wait_step "$f" 7 10
  sleep "$BATCH_WAIT"
  open_gate cc2
  wait_end "$f" 30
  wait_no_bar || bar=present
  a=$(step_tab "$f" 1)
  b=$(step_tab "$f" 2)
  for s in 6:"$a" 7:"$b"; do
    code=$(code_of "$f" "${s%%:*}")
    if [ "$code" = debugger_detached ]; then kept="$kept ${s#*:}"; fi
  done
  close_order "$a" "$b" "$kept"
  events=$(file_events "$f")
  closes=$(code_of "$f" 6),$(code_of "$f" 7)
  want_close "$f" 6
  want_close "$f" 7
  want_ok "$f" 9 12
  listed=$(step_tabs "$f" 9)
  need "after the closes, the list has '$listed', want the refused tabs '${kept# }'" same_words "$listed" "$kept"
  left=$(step_tabs "$f" 12)
  need "listed after the second closes: $left" same "$left" ""
  need "no tap line, so the order is not known" differ "$CLOSE_ORDER" unknown
  case $CLOSE_ORDER in
    close_first) need "$events events with the closes first, want 0" same "$events" 0 ;;
    flush_first) need "$events events with the flush first, want 1" same "$events" 1 ;;
    *) need "$events events, want at most 1" [ "$events" -le 1 ] ;;
  esac
  need "the bar is back after the wait" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence CANCEL-CLOSE; fi
  if [ "$CLOSE_ORDER" != close_first ]; then
    note CANCEL-CLOSE "the closes did not come before the flush, so this run does not show that case"
  fi
  verdict CANCEL-CLOSE "order=$CLOSE_ORDER detach_to_close_ms=$CLOSE_GAPS closes=$closes events=$events left=$(word_count $left) bar_after_wait=$bar"
}

# same_words compares two lists of words in any order.
same_words() {
  local word
  for word in $1; do
    in_list "$word" "$2" || return 1
  done
  for word in $2; do
    in_list "$word" "$1" || return 1
  done
}

# The probe of UC15-TAB goes on in UC15-GROUP. Its own client name keeps the group
# header unique.
UC15_CLIENT=lba-uc15
GROUP_ITEM="Close group" # Its title also shows the shortcut, so this is a prefix.

step_UC15_TAB() {
  local f=$OUT/uc15.out a b c listed group_tabs seen=
  KEEP_PROBE=1
  cat > "$OUT/uc15.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"a"},
{"call":"tab_open","args":{"url":"$BASE/state.html"},"save":"b"},
{"call":"page_text","args":{"tab_id":"\$a.tab_id"}},
{"wait_file":"$(gate u1)"},
{"call":"tab_list"},
{"call":"navigate","args":{"tab_id":"\$b.tab_id","url":"$BASE/text.html"}},
{"call":"tab_open","args":{"url":"$BASE/hidden.html"},"save":"c"},
{"call":"browser_status"},
{"wait_file":"$(gate u2)"},
{"call":"tab_list"},
{"call":"tab_open","save":"d"},
{"call":"browser_status"},
{"call":"tab_close","args":{"tab_id":"\$d.tab_id"}}]
EOF
  probe_start uc15 "$LBA" --client-name "$UC15_CLIENT"
  if ! wait_pause "$f" 4 60 || ! step_ok "$f" 3; then
    fail_ui UC15-TAB "no tabs, step 3 $(code_of "$f" 3)"
    return
  fi
  if ! close_tab "LBA state"; then
    ui key escape >> "$LOG" 2>&1
    fail_ui UC15-TAB "no route closed the tab LBA state"
    return
  fi
  sleep 1
  open_gate u1
  wait_pause "$f" 9 30
  UC15_READY=1
  a=$(step_tab "$f" 1)
  b=$(step_tab "$f" 2)
  c=$(step_tab "$f" 7)
  listed=$(step_tabs "$f" 5)
  group_tabs=$(step_group_tabs "$f" 8)
  UC15_GROUP=$(step_group "$f" 8)
  need "tab a is not listed: $listed" in_list "$a" "$listed"
  if in_list "$a" "$listed"; then seen=a; fi
  if in_list "$b" "$listed $group_tabs"; then
    WHY="$WHY; the closed tab $b is listed"
    seen=$seen,b
  fi
  need "tab c is not in the group: $group_tabs" in_list "$c" "$group_tabs"
  if in_list "$c" "$group_tabs"; then seen=$seen,c; fi
  want_code "$f" 6 unknown_tab tab_open
  verdict UC15-TAB "listed=$seen dead=$(code_of "$f" 6)"
}

group_tabs_absent() { tab_absent "LBA text" && tab_absent "LBA hidden"; }

# The header is the AXTabGroup with the client name: " group agent · lba-uc15 - 2 Tabs,
# ...". A tab has the name too, and so has the button of the saved group in the bookmarks
# bar, which stays after a close. So the role is part of each read. group_header_absent
# is true only on a no-match answer. The press adds --outer, as cc5_header of
# test/acceptance/m2/cc5.sh does (test/gate/README.md, The group header on Chrome 158).
group_header_absent() { ui_absent --role AXTabGroup --contains "$UC15_CLIENT"; }

# close_group closes the group by its header, and the proof is that both tabs left the
# strip. One close for each tab is no route: at the last close the tab stays, with the
# sheet that close_tab names.
close_group() {
  ui_show_menu AXButton "$GROUP_ITEM" --role AXTabGroup --contains "$UC15_CLIENT" --outer || return 1
  ui_press none --role AXButton --name "$GROUP_ITEM"
  wait_until 5 0.5 group_tabs_absent
}

word_count() { printf '%s\n' "$#"; }

step_UC15_GROUP() {
  local f=$OUT/uc15.out g2 tabs
  KEEP_PROBE=0
  if [ "$UC15_READY" != 1 ]; then
    fail UC15-GROUP "UC15-TAB did not reach the group step"
    return
  fi
  if ! close_group; then
    ui_evidence UC15-GROUP
    ui key escape >> "$LOG" 2>&1
    open_gate u2
    fail UC15-GROUP "the header route did not close the group"
    return
  fi
  need "the group header is still there" group_header_absent
  sleep 1
  open_gate u2
  wait_end "$f" 60
  g2=$(step_group "$f" 12)
  tabs=$(step_tabs "$f" 10)
  want_ok "$f" 10
  need "step 10 lists: $tabs" same "$tabs" ""
  want_ok "$f" 11
  need "group ids $UC15_GROUP and $g2, want two" differ "$UC15_GROUP" "$g2"
  need "no group id in step 12" differ "$g2" ""
  want_ok "$f" 13
  verdict UC15-GROUP "route=header tabs=$(word_count $tabs) group_before=$UC15_GROUP group_after=$g2"
}

step_UC17() {
  local f=$OUT/uc17.out message numbers=missing
  cat > "$OUT/uc17.calls.json" <<EOF
[{"call":"browser_status"},{"call":"tab_list"}]
EOF
  probe_once uc17 "$LBA_NEXT"
  message=$(step_message "$f" 1)
  want_code "$f" 1 protocol_mismatch
  want_code "$f" 2 protocol_mismatch
  if has_both_numbers "$message" "$PROTO_CUR" "$PROTO_NEXT"; then numbers=$PROTO_CUR,$PROTO_NEXT; fi
  need "the message lacks both numbers: $message" same "$numbers" "$PROTO_CUR,$PROTO_NEXT"
  verdict UC17 "code=$(code_of "$f" 1) numbers=$numbers"
}

# has_number is true when the text has the number with no digit beside it.
has_number() {
  case " $1 " in
    *[!0-9]"$2"[!0-9]*) return 0 ;;
  esac
  return 1
}

has_both_numbers() { has_number "$1" "$2" && has_number "$1" "$3"; }

# uc20 runs one client end. The badge comes from the tap, which reads
# chrome.action.getBadgeText in the worker. AX cannot reach it: the action is unpinned
# by default, and G3 of 7fa3a6c found no such element. With no tap line, the row says
# badge=not read. A read that is wrong fails the row.
uc20() {
  local id=$1 name=$2 page=$3 flag=$4 tag=$5 f=$OUT/$2.out before sock
  local socket=left bar=gone tab=closed chrome=gone badge="not read" tail= before_badge after_badge
  cat > "$OUT/$name.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/$page.html"},"save":"t"},
{"call":"page_text","args":{"tab_id":"\$t.tab_id"}},
{"wait_file":"$(gate "$name")"}]
EOF
  before=$(sockets)
  probe_start "$name" "$LBA" "$flag" 3
  if ! wait_pause "$f" 3 60 || ! step_ok "$f" 2; then
    fail_ui "$id" "no attached tab, step 2 $(code_of "$f" 2)"
    return
  fi
  if ! wait_bar 15; then
    fail_ui "$id" "no bar before the client end"
    return
  fi
  sock=$(new_socket "$before")
  wait_until 4 0.2 tap_badge_is ON
  before_badge=$(tap_badge)
  open_gate "$name"
  wait_end "$f" 20
  need "no socket of the daemon was seen" differ "$sock" ""
  if [ -n "$sock" ] && wait_until 5 0.1 [ ! -e "$LBA_TEST_ROOT/state/sock/$sock" ]; then socket=gone; fi
  need "the socket is still there" same "$socket" gone
  wait_no_bar || bar=present
  need "the bar is still there" same "$bar" gone
  if find_tab "LBA $page"; then tab=open; fi
  need "the tab did not stay open" same "$tab" open
  if chrome_alive; then chrome=alive; fi
  need "Chrome went away" same "$chrome" alive
  if [ "$flag" = --kill-after ]; then
    tail=" signal=none"
    if probe_end_killed "$f"; then tail=" signal=killed"; fi
    need "no signal in the end line" same "$tail" " signal=killed"
  fi
  ui shot "$OUT/uc20-$tag.png" >> "$LOG" 2>&1
  wait_until 4 0.2 tap_badge_is none
  after_badge=$(tap_badge)
  if [ -z "$before_badge$after_badge" ]; then
    note "$id" "badge=not read, no tap line"
  else
    badge="${before_badge:-unread}->${after_badge:-unread}"
    need "the badge read $badge, want ON->none" same "$badge" "ON->none"
  fi
  verdict "$id" "socket=$socket bar=$bar tab=$tab chrome=$chrome badge=$badge$tail"
}

probe_end_killed() {
  local line
  line=$(grep '^{"kind":"end"' "$1")
  case $line in
    *'"signal":"killed"'*) return 0 ;;
  esac
  return 1
}

step_UC20_STDIN() { uc20 UC20-STDIN uc20-stdin hidden --close-stdin-after stdin; }
step_UC20_SIGKILL() { uc20 UC20-SIGKILL uc20-sigkill long --kill-after sigkill; }

# The step pulls a real tab out of the group and drops it at the center of the window.
# A drop near the side makes a split view on Chrome 156, and that is no tear-off: G3 on
# 7fa3a6c dropped at 82% of the width and read "LBA state - Right view". So the proof
# is a window list before and after, the title of the new window, and the windowId of
# the tab from the tap. A split view fails the step.
#
# The tap also logs each tabs.get of the worker, and a sample of the tab while it moves,
# to pulled-reads.txt. That answers whether a read gives -1 in a drag, and with it the
# row "a read with window -1 and a known group keeps the window of the group" of
# extension/test/group.test.ts. test/gate/README.md says what the fields mean.
step_PULLED_TAB() {
  local f=$OUT/pulled.out a b g1 g2 groups x y drag_pid rc listed left=drop same_group=no
  local adopt=not_seen in_hold=answered s end before after new_win split=no shown=no
  local win_before=$OUT/pulled-windows-before.txt win_after=$OUT/pulled-windows-after.txt
  local a_place b_place a_win=none a_group=none a_split=none b_win=none reads=$OUT/pulled-reads.txt
  cat > "$OUT/pulled.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/state.html"},"save":"a"},
{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"b"},
{"call":"page_text","args":{"tab_id":"\$a.tab_id"}},
{"call":"page_text","args":{"tab_id":"\$b.tab_id"}},
{"call":"browser_status"},
{"wait_file":"$(gate d1)"},
{"call":"browser_status","timeout":"5s"},
{"call":"tab_list","timeout":"5s"},
{"call":"tab_open","timeout":"5s"},
{"wait_file":"$(gate d2)"},
{"call":"navigate","args":{"tab_id":"\$a.tab_id","url":"$BASE/text.html"}},
{"call":"tab_list"},
{"call":"tab_open"},
{"call":"browser_status"},
{"call":"navigate","args":{"tab_id":"\$b.tab_id","url":"$BASE/state.html"}},
{"call":"tab_close","args":{"tab_id":"\$b.tab_id"}}]
EOF
  probe_start pulled "$LBA"
  if ! wait_pause "$f" 6 60 || ! step_ok "$f" 5; then
    fail_ui PULLED-TAB "no tabs, step 5 $(code_of "$f" 5)"
    return
  fi
  a=$(step_tab "$f" 1)
  b=$(step_tab "$f" 2)
  g1=$(step_group "$f" 5)
  if ! ui_activate || ! find_tab "LBA state" ||
    ! frame_center "$TAB_ROW" || ! window_box; then
    fail_ui PULLED-TAB "no frame for the tab LBA state: $TAB_ROW"
    return
  fi
  cp "$OUT/ui-windows.txt" "$win_before"
  before=$(big_windows "$win_before")
  x=$((FRAME_X - WIN_X))
  y=$((FRAME_Y - WIN_Y))
  : > "$OUT/drag.out"
  ui drag "$x" "$y" "$((WIN_W / 2))" "$((WIN_H / 2))" --hold 6000 > "$OUT/drag.out" 2>&1 &
  drag_pid=$!
  own "$drag_pid"
  end=$((SECONDS + 15))
  until grep -q '^held ' "$OUT/drag.out" 2> /dev/null; do
    if [ "$SECONDS" -ge "$end" ] || ! kill -0 "$drag_pid" 2> /dev/null; then break; fi
    sleep 0.1
  done
  open_gate d1
  wait_step "$f" 9 20
  wait "$drag_pid"
  rc=$?
  unown "$drag_pid"
  if [ "$rc" != 0 ]; then
    open_gate d2
    fail_ui PULLED-TAB "the drag exited with $rc: $(tr '\n' ' ' < "$OUT/drag.out")"
    pulled_cleanup
    return
  fi
  sleep 1
  ui windows > "$win_after" 2>> "$LOG"
  after=$(big_windows "$win_after")
  new_win=$(added_lines <(printf '%s\n' "$before") <(printf '%s\n' "$after"))
  split=$(split_view)
  if window_shows "LBA state"; then shown=yes; fi
  open_gate d2
  wait_end "$f" 60
  sleep "$TAP_SETTLE"

  for s in 7 8 9; do
    if [ "$(step_status "$f" "$s")" != result ]; then in_hold="step $s $(code_of "$f" "$s")"; fi
  done
  need "a call in the hold: $in_hold" same "$in_hold" answered
  want_ok "$f" 7
  need "a negative id in step 7" no_negative_id "$f" 7
  need "a negative id in step 8" no_negative_id "$f" 8
  need "step 9 $(code_of "$f" 9), want ok or cdp_error on the tab strip" tab_open_in_hold "$f"
  want_code "$f" 11 unknown_tab
  want_ok "$f" 12
  if in_list "$a" "$(step_tabs "$f" 12)"; then WHY="$WHY; the pulled tab $a is listed"; fi
  want_ok "$f" 13 15

  listed=$(step_tabs "$f" 8)
  if step_ok "$f" 8 && ! in_list "$a" "$listed"; then left=hold; fi
  g2=$(step_group "$f" 14)
  groups=$(step_group_count "$f" 14)
  if [ -n "$g1" ] && [ "$g1" = "$g2" ] && [ "$groups" = 1 ]; then
    same_group=yes
  elif [ -n "$g1" ] && [ -n "$g2" ]; then
    adopt=seen
  fi
  need "groups $g1 and $g2, $groups in the window" same "$same_group" yes
  need "the pulled tab is gone from Chrome" find_tab "LBA state"

  need "no new window: $(word_count $before) before, $(word_count $after) after" differ "$new_win" ""
  need "a split view read: $split" same "$split" no
  need "no window shows the pulled tab" same "$shown" yes
  a_place=$(tap_tab snap "$a" | tail -n 1)
  b_place=$(tap_tab snap "$b" | tail -n 1)
  if [ -n "$a_place" ]; then
    a_win=$(tap_value "$a_place" window)
    a_group=$(tap_value "$a_place" group)
    a_split=$(tap_value "$a_place" split)
  fi
  if [ -n "$b_place" ]; then b_win=$(tap_value "$b_place" window); fi
  need "no windowId read of the pulled tab" differ "$a_win" none
  need "no windowId read of the other tab" differ "$b_win" none
  need "the pulled tab has window $a_win, the same as the other tab" differ "$a_win" "$b_win"
  case $a_split in
    none | -1) ;;
    *) WHY="$WHY; the tap read split view $a_split on the pulled tab" ;;
  esac
  { tap_reads "$a"; tap_tab updated "$a"; tap_tab snap "$a"; } > "$reads"
  need "no tabs.get read of the pulled tab" [ -n "$(tap_reads "$a")" ]
  need "the tap could not wrap a call, so its counts say nothing" same "$(tap_last wrap_failed)" ""
  if [ -n "$WHY" ]; then ui_evidence PULLED-TAB; fi
  pulled_cleanup
  verdict PULLED-TAB "calls_in_hold=$in_hold left_at=$left group_same=$same_group pulled=$(code_of "$f" 11) minus1_adopt=$adopt windows=$(word_count $before)->$(word_count $after) new_window=${new_win:-none} split=$split a_window=$a_win a_group=$a_group b_window=$b_win $(read_counts "$a")"
}

# split_view looks for the words that Chrome 156 adds to the tab title. It prints yes for
# a match, no when each read found none on a tree with a window, and unknown otherwise,
# because a dark tree shows no split view either.
split_view() {
  local word
  for word in "right view" "left view"; do
    ui_seen --contains "$word"
    case $? in
      0)
        printf 'yes\n'
        return
        ;;
      4) ;;
      *)
        printf 'unknown\n'
        return
        ;;
    esac
  done
  printf 'no\n'
}

# read_counts sums what the tap saw for a tab. window_minus1 is a read with window -1.
# group_minus1 is a read with group -1, which is the normal end of a pulled tab.
# adopt_case is a read with window -1 and a known group, the case of the row in
# group.test.ts, and only a read by product code counts for it.
read_counts() {
  local row window group gets=0 samples=0 window_minus1=0 group_minus1=0 adopt_case=0
  while IFS= read -r row; do
    window=$(tap_value "$row" window) || continue
    group=$(tap_value "$row" group) || continue
    case $row in
      tabs_get/*)
        gets=$((gets + 1))
        if [ "$window" = -1 ] && [ "$group" != -1 ]; then adopt_case=$((adopt_case + 1)); fi
        ;;
      *) samples=$((samples + 1)) ;;
    esac
    if [ "$window" = -1 ]; then window_minus1=$((window_minus1 + 1)); fi
    if [ "$group" = -1 ]; then group_minus1=$((group_minus1 + 1)); fi
  done <<EOF
$(tap_reads "$1")
EOF
  printf 'tabs_get=%s samples=%s window_minus1=%s group_minus1=%s adopt_case=%s' \
    "$gets" "$samples" "$window_minus1" "$group_minus1" "$adopt_case"
}

# The next steps act on the front window, so the window of the pull must go. A tab left
# here is no verdict on the pull, so it is a NOTE.
pulled_cleanup() {
  find_tab "LBA state" || return 0
  close_tab "LBA state" || note PULLED-TAB "the tab LBA state stayed open"
}

# The tab_open in the hold may meet a busy tab strip (PR 38).
tab_open_in_hold() {
  local message
  step_ok "$1" 9 && return 0
  has_code "$1" 9 cdp_error || return 1
  message=$(step_message "$1" 9)
  case $message in
    *"tab strip"*) return 0 ;;
  esac
  return 1
}

# The toolbar has a Reload too, and a click on a single match would hit it, so the
# page must show two rows before the deepest one is clicked. A second window has a
# toolbar too, and two toolbars tie, so the deepest row must also be one row.
reload_rows() {
  local n rows=$OUT/ui-reload.txt
  ui list --role AXButton --name Reload > "$rows" 2>> "$LOG" || return 1
  n=$(grep -c '^\[' "$rows")
  [ "${n:-0}" -ge 2 ] && pick_index deepest "$rows" > /dev/null
}

wait_reload_rows() { wait_until "$1" 1 reload_rows; }

open_extensions() {
  local rule
  ui_activate || return 1
  # "Extensions" has two rows in the menu bar, and which one opens the page is not
  # known. Only the Reload rows of the page prove a press.
  for rule in shallowest deepest; do
    ui_press "$rule" --menu --role AXMenuItem --name Extensions
    wait_reload_rows 6 && return 0
  done
  note EXT-RELOAD "the menu route failed, typing the address"
  ui key cmd+l >> "$LOG" 2>&1 || return 1
  ui type chrome://extensions >> "$LOG" 2>&1 || return 1
  ui key return >> "$LOG" 2>&1 || return 1
  wait_reload_rows 10
}

step_EXT_RELOAD() {
  local f=$OUT/reload.out old new bar=none
  cat > "$OUT/reload.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"t"},
{"call":"page_text","args":{"tab_id":"\$t.tab_id"}},
{"wait_file":"$(gate r1)"},
{"call":"browser_status"},
{"call":"navigate","args":{"tab_id":"\$t.tab_id","url":"$BASE/state.html"}},
{"call":"tab_open","save":"n"},
{"call":"navigate","args":{"tab_id":"\$n.tab_id","url":"$BASE/state.html"}},
{"call":"tab_close","args":{"tab_id":"\$n.tab_id"}},
{"wait_file":"$(gate r2)"},
{"call":"tab_list"}]
EOF
  probe_start reload "$LBA"
  if ! wait_pause "$f" 3 60 || ! step_ok "$f" 2; then
    fail_ui EXT-RELOAD "no attached tab, step 2 $(code_of "$f" 2)"
    return
  fi
  if ! host_prove; then
    fail_ui EXT-RELOAD "no proven host: children $(host_children)"
    return
  fi
  old=$HOST_PID
  if ! wait_bar 15; then
    fail_ui EXT-RELOAD "no bar before the reload"
    return
  fi
  if ! open_extensions; then
    fail_ui EXT-RELOAD "no route reached the extensions page"
    return
  fi
  if ! ui_click deepest --role AXButton --name Reload; then
    fail_ui EXT-RELOAD "the click of Reload failed"
    return
  fi
  # The alarm period is 30 s.
  if ! new=$(wait_new_host "$old" 35); then
    fail_ui EXT-RELOAD "no new host within 35 s"
    return
  fi
  sleep "$HOST_SETTLE"
  open_gate r1
  wait_pause "$f" 9 60
  wait_no_bar || bar=present
  open_gate r2
  wait_end "$f" 30
  want_ok "$f" 4
  want_code "$f" 5 unknown_tab tab_open
  want_ok "$f" 6 7 8
  need "the bar stayed after the reload" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence EXT-RELOAD; fi
  verdict EXT-RELOAD "new_host=$new old_tab=$(code_of "$f" 5) new_tab=$(code_of "$f" 7) bar_after_wait=$bar"
}

# host_children lists what find_host looked at, for a FAIL line.
host_children() {
  local child
  for child in $(pgrep -P "$SCRATCH_PID"); do
    ps -o pid=,comm= -p "$child"
  done | tr '\n' ';'
}

# The daemon starts first, because a stopped host links to nothing. The mark comes 40
# to 60 s after the stop: the third unanswered ping of 20 s each.
step_HOST_STOP() {
  local f=$OUT/hoststop.out
  cat > "$OUT/hoststop.calls.json" <<EOF
[{"call":"tab_list"},
{"wait_file":"$(gate s1)"},
{"call":"tab_list"},
{"wait_file":"$(gate s2)"},
{"call":"tab_list"}]
EOF
  probe_start hoststop "$LBA"
  if ! wait_pause "$f" 2 60 || ! step_ok "$f" 1; then
    fail_ui HOST-STOP "no link, step 1 $(code_of "$f" 1)"
    return
  fi
  if ! host_stop; then
    fail_ui HOST-STOP "no proven host, no signal sent: children $(host_children)"
    return
  fi
  sleep 62
  open_gate s1
  wait_step "$f" 3 10
  host_cont
  sleep "$HOST_SETTLE"
  open_gate s2
  wait_step "$f" 5 10
  want_code "$f" 3 extension_asleep
  want_named "$f" 3
  need "step 3 fix" [ -n "$(step_fix "$f" 3)" ]
  want_ok "$f" 5
  verdict HOST-STOP "pid=$HOST_PID parent=$SCRATCH_PID asleep=$(code_of "$f" 3) after_cont=$(code_of "$f" 5)"
}

# An extension reload runs the worker_start teardown. Only a port that closes in a
# live worker reaches port_lost (extension/src/native.ts), which detaches with no
# getTargets (PR 37), so this step ends the host with Chrome up.
step_PORT_CLOSE() {
  local f=$OUT/portclose.out old new gap= bar=none chrome=same
  cat > "$OUT/portclose.calls.json" <<EOF
[{"call":"tab_open","args":{"url":"$BASE/text.html"},"save":"t"},
{"call":"page_text","args":{"tab_id":"\$t.tab_id"}},
{"wait_file":"$(gate p1)"},
{"call":"navigate","args":{"tab_id":"\$t.tab_id","url":"$BASE/state.html"},"no_wait":true,"timeout":"5s"},
{"wait_file":"$(gate p2)"},
{"call":"browser_status"},
{"call":"navigate","args":{"tab_id":"\$t.tab_id","url":"$BASE/text.html"}},
{"call":"tab_open","save":"n"},
{"call":"navigate","args":{"tab_id":"\$n.tab_id","url":"$BASE/state.html"}},
{"call":"tab_close","args":{"tab_id":"\$n.tab_id"}}]
EOF
  probe_start portclose "$LBA"
  if ! wait_pause "$f" 3 60 || ! step_ok "$f" 2; then
    fail_ui PORT-CLOSE "no attached tab, step 2 $(code_of "$f" 2)"
    return
  fi
  if ! host_prove; then
    fail_ui PORT-CLOSE "no proven host, no signal sent: children $(host_children)"
    return
  fi
  old=$HOST_PID
  if ! wait_bar 15; then
    fail_ui PORT-CLOSE "no bar before the host end"
    return
  fi
  need "no Chrome pid list before the host end" chrome_list "$OUT/portclose.before"
  if ! host_term; then
    fail_ui PORT-CLOSE "host $old lost its proof, no signal sent"
    return
  fi
  open_gate p1
  wait_step "$f" 4 8
  if ! new=$(wait_new_host "$old" 35); then
    fail_ui PORT-CLOSE "no new host within 35 s"
    return
  fi
  sleep "$HOST_SETTLE"
  open_gate p2
  wait_end "$f" 60
  wait_no_bar || bar=present
  need "no Chrome pid list after the host end" chrome_list "$OUT/portclose.after"
  if ! cmp -s "$OUT/portclose.before" "$OUT/portclose.after"; then chrome=changed; fi
  if has_code "$f" 4 unknown_tab; then
    gap=missed
    note PORT-CLOSE "gap missed"
  else
    gap=$(code_of "$f" 4)
    want_code "$f" 4 no_browser browser_launch
  fi
  need "the scratch lock moved" same "$("$GATE_BIN/scratch" pid 2> /dev/null)" "$SCRATCH_PID"
  need "the Chrome pids changed" same "$chrome" same
  want_ok "$f" 6
  want_code "$f" 7 unknown_tab tab_open
  want_ok "$f" 8 9 10
  need "the bar stayed after the host end" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence PORT-CLOSE; fi
  verdict PORT-CLOSE "old_host=$old new_host=$new gap=$gap chrome_pid=$chrome old_tab=$(code_of "$f" 7) new_tab=$(code_of "$f" 9) bar_after_wait=$bar"
}

# The last step, because Chrome stays down. Chrome is unpaired, so browser_launch
# hands off under CFFIXED_USER_HOME into the scratch Chrome, then waits 15 s, then
# opens the prompt. The lock check comes first, so the hand-off has its target.
step_PROMPT_QUIT() {
  local f=$OUT/promptquit.out gone waited new pairing=present
  if [ "$("$GATE_BIN/scratch" pid 2> /dev/null)" != "$SCRATCH_PID" ]; then
    fail PROMPT-QUIT "the scratch lock does not name pid $SCRATCH_PID, no browser_launch sent"
    return
  fi
  cat > "$OUT/promptquit.calls.json" <<EOF
[{"call":"browser_launch","no_wait":true,"timeout":"60s"},
{"wait_file":"$(gate q)"}]
EOF
  probe_start promptquit "$LBA"
  if ! wait_until 30 1 ui list --role AXButton --name Confirm > /dev/null 2>&1; then
    fail_ui PROMPT-QUIT "no Confirm button within 30 s"
    return
  fi
  need "no Chrome pid list before the quit" chrome_list "$OUT/promptquit.before"
  if ! quit_chrome; then
    open_gate q
    fail_ui PROMPT-QUIT "the Quit item did not end pid $SCRATCH_PID"
    return
  fi
  gone=$SECONDS
  wait_step "$f" 1 10
  waited=$((SECONDS - gone))
  need "no Chrome pid list after the quit" chrome_list "$OUT/promptquit.after"
  new=$(added_lines "$OUT/promptquit.before" "$OUT/promptquit.after")
  open_gate q
  want_code "$f" 1 no_browser browser_launch
  need "step 1 took $waited s after the pid went, want at most 3" [ "$waited" -le 3 ]
  if pairing_empty; then pairing=none; fi
  need "a pairing record exists" same "$pairing" none
  need "new Chrome pid $new" same "$new" ""
  need "the scratch lock has a live pid" scratch_lock_gone
  verdict PROMPT-QUIT "prompt=shown code=$(code_of "$f" 1) pairing=$pairing new_chrome_pids=${new:-none}"
}

# === Run ===

# STEP_LIVE is local here, so fail sees it in the step and no return can leave it set.
run_step() {
  local id=$1 fn=step_${1//-/_} STEP_LIVE=1
  STEP_DONE=0
  WHY=
  if [ "$KEEP_PROBE" = 0 ] && ! ensure_chrome; then
    fail "$id" "no scratch Chrome to run on"
    return
  fi
  "$fn"
  if [ "$STEP_DONE" != 1 ]; then fail "$id" "the step ended with no verdict"; fi
  if [ "$KEEP_PROBE" = 0 ]; then probe_stop; fi
}

# run_steps runs each selected step. After a lock the live part stops, because each later
# step would read a dark window. The teardown needs no screen, so it still runs.
run_steps() {
  local id
  for id in "${SELECTED[@]}"; do
    if [ "$LOCKED" = 1 ]; then
      fail "$id" "not run, the screen locked"
    else
      run_step "$id"
    fi
  done
}

setup_failed() {
  local id
  fail setup "$1"
  for id in "${SELECTED[@]}"; do
    fail "$id" "setup failed"
  done
}

# setup_do runs one setup action, and a failure ends the run under this name.
setup_do() {
  local what=$1
  shift
  "$@" && return 0
  setup_failed "$what"
  return 1
}

copy_extension() {
  local dest=$LBA_TEST_CHROME_HOME/gate/ext
  mkdir -p "$dest" || return 1
  rsync -a --exclude=/node_modules "$REPO/extension/" "$dest/" || return 1
  tap_install "$dest"
}

build_extension() { (cd extension && ./node_modules/.bin/tsc -p .); }

build_tools() {
  local dir=$OUT/next env=$REPO/internal/proto/envelope.go
  CGO_ENABLED=0 go build -tags lbatest -o "$LBA" ./cmd/lba || return 1
  CGO_ENABLED=0 go build -o "$PROBE" ./test/probe || return 1
  CGO_ENABLED=0 go build -o "$SERVER" ./test/server || return 1
  # A build with no tag ignores the scratch variables, so it could reach the real
  # Chrome. Only a tagged build holds this name.
  grep -aq LBA_TEST_CHROME_HOME "$LBA" || return 1
  PROTO_CUR=$(sed -n 's/^const ProtocolVersion = \([0-9][0-9]*\)$/\1/p' "$env")
  case $PROTO_CUR in '' | *[!0-9]*) return 1 ;; esac
  PROTO_NEXT=$((PROTO_CUR + 1))
  mkdir -p "$dir" || return 1
  sed "s/^const ProtocolVersion = $PROTO_CUR\$/const ProtocolVersion = $PROTO_NEXT/" "$env" > "$dir/envelope.go" || return 1
  grep -qx "const ProtocolVersion = $PROTO_NEXT" "$dir/envelope.go" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$env" "$dir/envelope.go" > "$dir/overlay.json"
  CGO_ENABLED=0 go build -overlay "$dir/overlay.json" -tags lbatest -o "$LBA_NEXT" ./cmd/lba
}

start_server() {
  local end=$((SECONDS + 10))
  # The tap rows of an older run in this folder must not count.
  : > "$OUT/server.log"
  "$SERVER" --addr "$ADDR" --pages "$REPO/test/pages" --log "$OUT/server.log" --slow-delay 12s \
    < /dev/null > "$OUT/server.out" 2>&1 &
  own "$!"
  until grep -q 'listening on' "$OUT/server.out" 2> /dev/null; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.1
  done
}

# seed_sites answers "Always allow" at the site prompt of 127.0.0.1, localhost, and [::1] on
# the port of the page server, with gaterun seed (#242, #264), so no step waits on a site
# prompt with no person (spec 17.4, Site permission). Each step uses only that server. The
# Chrome of the script runs, so the verb gets its pid, starts no Chrome, and its daemon has
# no --profile: the one browser of the run needs no pairing. --lba is the lba that the
# script built and registered, so the daemon of the seed and the host come from one build.
# Its lines go to the output and the log.
seed_sites() {
  local line
  "$GATE_BIN/gaterun" seed --bin "$GATE_BIN" --port "${ADDR##*:}" --lba "$LBA" --pid "$SCRATCH_PID" 2>&1 |
    while IFS= read -r line; do say "$line"; done
}

setup() {
  local out id
  setup_do "no /usr/bin/jq" [ -x /usr/bin/jq ] || return 1
  if ! out=$(GATE_DRY_RUN=1 "$GATE_BIN/scratch" preflight 2>&1); then
    say "$out"
    setup_failed "preflight"
    return 1
  fi
  say "$out"
  if ! out=$("$GATE_BIN/scratch" prepare); then
    setup_failed "scratch prepare"
    return 1
  fi
  eval "$out"
  OUT=$LBA_GATE_OUT
  LOG=$OUT/m1_lifecycle.log
  : > "$LOG"
  GATES=$OUT/gates.$$
  mkdir -p "$GATES"
  LBA=$OUT/lba
  LBA_NEXT=$OUT/lba-next
  PROBE=$OUT/probe
  SERVER=$OUT/server
  setup_do "no repository" cd "$REPO" || return 1
  setup_do "the build of lba, probe, server, or lba-next" build_tools || return 1
  setup_do tsc build_extension || return 1
  setup_do "the copy of the extension" copy_extension || return 1
  id=$("$GATE_BIN/scratch" setup --ext "$LBA_TEST_CHROME_HOME/gate/ext") || {
    setup_failed "scratch setup"
    return 1
  }
  setup_do "the extension ID is $id, want $EXT_ID" [ "$id" = "$EXT_ID" ] || return 1
  # After setup, so no host runs in a flagged Chrome. The next start connects.
  setup_do "lba register" "$LBA" register || return 1
  setup_do "the page server" start_server || return 1
  setup_do "scratch start" start_chrome || return 1
  setup_do "no link to the extension within 30 s" wait_link 30 || return 1
  setup_do "the seed of the site answers, see the lines of gaterun above" seed_sites || return 1
  if ! tap_seen; then note setup "no line from the tap in the page server log"; fi
}

save_evidence() {
  local root=${LBA_TEST_ROOT:-} home=${LBA_TEST_CHROME_HOME:-} file
  [ -n "$OUT" ] || return 0
  for file in "$root/state/audit.jsonl" "$root/state/pairing.json" "$home/gate/watch.log"; do
    if [ -f "$file" ]; then cp "$file" "$OUT/"; fi
  done
}

teardown() {
  local out rc
  probe_stop
  host_cont
  stop_owned
  save_evidence
  out=$("$GATE_BIN/scratch" stop --pass 2>&1)
  rc=$?
  SCRATCH_PID=
  if [ "$rc" = 0 ]; then
    note teardown "scratch stop --pass found the real Chrome pids unchanged"
  else
    fail teardown "$out"
  fi
}

on_exit() {
  local rc=$?
  trap - EXIT
  host_cont
  stop_owned
  save_evidence
  exit "$rc"
}

summary() {
  say "SUMMARY pass=$PASSED fail=$FAILED seconds=$SECONDS log=${LOG:-none}"
}

usage() {
  printf 'usage: m1_lifecycle.sh [--only <id,id...>] [--dry-run] | --parse <file> <step> | --pick <rule> <file>\n' >&2
  exit 2
}

# select_steps sets SELECTED to the named steps in the order of the run, with the other
# step of a pair that shares a probe.
select_steps() {
  local list=,$1, rest=$1 id known want
  case $list in
    *,T3,* | *,UC13,*) list=$list,T3,UC13, ;;
  esac
  case $list in
    *,UC15-TAB,* | *,UC15-GROUP,*) list=$list,UC15-TAB,UC15-GROUP, ;;
  esac
  while :; do
    want=${rest%%,*}
    known=0
    for id in "${STEPS[@]}"; do
      if [ "$id" = "$want" ]; then known=1; fi
    done
    if [ "$known" = 0 ]; then
      printf 'unknown step: %s\n' "$want" >&2
      usage
    fi
    case $rest in
      *,*) rest=${rest#*,} ;;
      *) break ;;
    esac
  done
  SELECTED=()
  for id in "${STEPS[@]}"; do
    case $list in
      *,"$id",*) SELECTED+=("$id") ;;
    esac
  done
}

main() {
  if [ "${1:-}" = --only ]; then
    [ "$#" -ge 2 ] || usage
    select_steps "$2"
    shift 2
  fi
  case ${1:-} in
    '') [ "$#" = 0 ] || usage ;;
    --dry-run)
      [ "$#" = 1 ] || usage
      dry_run
      exit 0
      ;;
    --parse)
      [ "$#" = 3 ] || usage
      parse_step "$2" "$3"
      exit
      ;;
    --pick)
      [ "$#" = 3 ] || usage
      pick_index "$2" "$3"
      exit
      ;;
    *) usage ;;
  esac

  print_prereqs
  trap on_exit EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP
  if setup; then
    run_steps
    teardown
  elif [ -n "$OUT" ]; then
    # The run failed before any step, so the home stays as evidence.
    "$GATE_BIN/scratch" stop
  fi
  summary
  [ "$FAILED" = 0 ] || exit 1
}

main "$@"

#!/bin/bash
# The lifecycle gate script: gate G3 drives a real scratch Chrome with it, and no
# person acts (spec 17.1, "Gate runs"). test/gate/README.md has the tools and the
# routes that no live run has proved yet.
#
# Usage: test/acceptance/m1_lifecycle.sh [--dry-run]
#        test/acceptance/m1_lifecycle.sh --parse <probe output> <step>
#        test/acceptance/m1_lifecycle.sh --pick <rule> <row file>
#
# --dry-run prints each step and touches no tool. --parse and --pick run one reader
# of this script on a file, and they also start nothing. Any other run starts Chrome.
#
# GATE_BIN  The folder of scratch and uidrive. The default is test/gate/bin.
#
# Output lines: PASS <id>: <evidence>, FAIL <id>: <evidence>, NOTE <id>: <text>, and
# last SUMMARY pass=N fail=M seconds=S log=<path>. They go to stdout and to
# $LBA_GATE_OUT/m1_lifecycle.log. It runs every step after a failure, and it exits 1
# on any FAIL.
#
# Rules of this file. There is no set -e, because a failed step must not stop the
# run. Bash 3.2: no associative arrays, and no empty arrays under set -u. Under
# pipefail, grep -q at the end of a pipe can fail a match with SIGPIPE, so a check
# reads into a variable first. A process gets a signal only by a $! of this script
# or by a pid that find_host proved. Chrome stops only through ui or scratch stop.
# Every route that touches a window is unproved, so a failed one saves what it saw.

set -uo pipefail

EXT_ID=agmbedgicndepfbaimjnlidgbflgijio
PROTO_LINE='const ProtocolVersion = 1'
ADDR=127.0.0.1:8765
BASE=http://$ADDR
HOST_SETTLE=3 # A new host needs this time to link to each daemon.

case ${BASH_SOURCE[0]} in
  */*) SCRIPT_DIR=${BASH_SOURCE[0]%/*} ;;
  *) SCRIPT_DIR=. ;;
esac
REPO=$(cd "$SCRIPT_DIR/../.." && pwd)
GATE_BIN=${GATE_BIN:-$REPO/test/gate/bin}
UIDRIVE=$GATE_BIN/uidrive

STEPS=(T3 UC13 UC14 CANCEL-ORDER UC15-TAB UC15-GROUP UC17 UC20-STDIN UC20-SIGKILL
  PULLED-TAB EXT-RELOAD HOST-STOP PORT-CLOSE PROMPT-QUIT)

# SCRATCH_PID is the scratch Chrome. Only start_chrome sets it, from scratch start,
# and it is cleared once that Chrome is gone. ui is the one caller of the UI tool.
SCRATCH_PID=

OUT=
LOG=
GATES=
LBA=
LBA_V2=
PROBE=
SERVER=
PASSED=0
FAILED=0
STEP_DONE=0
KEEP_PROBE=0 # The next step goes on with this probe.
WHY=
OWNED=" "
PROBE_PID=
SERVER_PID=
HOST_PID=
HOST_START=
HOST_FLAG=
TAB_ROLE=
TAB_ROW=
WIN_X=0
WIN_Y=0
WIN_H=0
FRAME_X=0
FRAME_Y=0
WALK_OK=0
WALK_WHY=
QUIT_FAILED=0
UC15_READY=0
UC15_GROUP=0

# === Text ===

step_title() {
  case $1 in
    T3) printf 'A quit with a call in flight, then a call starts no process' ;;
    UC13) printf 'The held call and the next give no_browser, and a restart gives control back' ;;
    UC14) printf 'Cancel on the bar gives one event, one refusal, and a working next call' ;;
    CANCEL-ORDER) printf 'Calls right after Cancel end, and the bar stays gone' ;;
    UC15-TAB) printf 'A tab closed from its menu leaves the list and its id' ;;
    UC15-GROUP) printf 'A closed group leaves no tabs, and the next tab gets a new group' ;;
    UC17) printf 'A rebuilt daemon gets protocol_mismatch with both numbers' ;;
    UC20-STDIN) printf 'A client that closes stdin leaves the tab open, and the bar goes' ;;
    UC20-SIGKILL) printf 'A killed client leaves the tab open, and the bar goes' ;;
    PULLED-TAB) printf 'A tab held in a drag and pulled out leaves the set, and the group stays' ;;
    EXT-RELOAD) printf 'An extension reload brings a new host, new tabs work, and old tabs do not' ;;
    HOST-STOP) printf 'A stopped host gives extension_asleep, and SIGCONT clears it' ;;
    PORT-CLOSE) printf 'A host that ends with Chrome up gives no_browser in the gap, then a new host' ;;
    PROMPT-QUIT) printf 'A quit with a prompt open gives no_browser and no pairing' ;;
  esac
}

print_prereqs() {
  printf 'PREREQ go\n'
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
  for id in "${STEPS[@]}"; do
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

fail() {
  FAILED=$((FAILED + 1))
  STEP_DONE=1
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

# A step has one final line. text comes before raw, and a quote in text is escaped,
# so ,"raw":" cannot come from inside text.
q='\"'

step_line() { grep -E "^\{\"step\":$2,\"kind\":\"(call|method)\"" "$1" 2> /dev/null | tail -n 1; }
step_text() { step_line "$1" "$2" | sed -e 's/,"raw":".*$//'; }

step_status() {
  step_text "$1" "$2" |
    sed -n -E 's/^\{"step":[0-9]+,"kind":"[a-z]+",("name":"[^"]*",)?("id":[0-9]+,)?"status":"([a-z_]+)".*$/\3/p'
}

# field prints one string field of the block in a text.
field() {
  local rest
  rest=${1#*"${q}$2${q}:${q}"}
  [ "$rest" != "$1" ] || return 1
  printf '%s\n' "${rest%%"$q"*}"
}

# number prints the first whole-number field with this key in a text.
number() {
  local rest
  rest=${1#*"${q}$2${q}:"}
  [ "$rest" != "$1" ] || return 1
  printf '%s\n' "${rest%%[!0-9]*}"
}

# count_of prints how many times a string is in a text.
count_of() {
  local rest=$1 n=0
  while :; do
    case $rest in
      *"$2"*)
        rest=${rest#*"$2"}
        n=$((n + 1))
        ;;
      *) break ;;
    esac
  done
  printf '%s\n' "$n"
}

step_field() {
  local text
  text=$(step_text "$1" "$2")
  field "$text" "$3"
}

step_code() { step_field "$1" "$2" code; }
step_fix() { step_field "$1" "$2" fix; }
step_message() { step_field "$1" "$2" message; }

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

fix_given() { [ -n "$(step_fix "$1" "$2")" ]; }

step_ok() {
  local text
  text=$(step_text "$1" "$2")
  case $text in
    *'"status":"result","is_error":false'*) ;;
    *) return 1 ;;
  esac
  case $text in
    *"${q}code${q}:${q}"*) return 1 ;;
  esac
  return 0
}

step_tab() {
  local text
  text=$(step_text "$1" "$2")
  number "$text" tab_id
}

# step_tabs prints the tab ids of a tab_list result, one line of words.
step_tabs() {
  local rest
  rest=$(step_text "$1" "$2")
  while :; do
    case $rest in
      *"${q}tab_id${q}:"[0-9]*)
        rest=${rest#*"${q}tab_id${q}:"}
        printf '%s ' "${rest%%[!0-9]*}"
        ;;
      *) break ;;
    esac
  done
  printf '\n'
}

# group_part prints the text from the group key of a browser_status result.
group_part() {
  local text rest
  text=$(step_text "$1" "$2")
  rest=${text#*"${q}group${q}:["}
  [ "$rest" != "$text" ] || return 1
  case $rest in
    ']'*) return 0 ;;
  esac
  printf '%s\n' "${rest%%\}]*}"
}

step_group() {
  local part
  part=$(group_part "$1" "$2")
  number "$part" id
}

step_group_count() {
  local part
  part=$(group_part "$1" "$2")
  count_of "$part" "${q}tab_ids${q}:"
}

# step_group_tabs prints the tab ids of the first group item.
step_group_tabs() {
  local part rest
  part=$(group_part "$1" "$2")
  rest=${part#*"${q}tab_ids${q}:["}
  [ "$rest" != "$part" ] || return 1
  rest=${rest%%]*}
  printf '%s\n' "${rest//,/ }"
}

step_events() {
  local text
  text=$(step_text "$1" "$2")
  count_of "$text" "${q}name${q}:${q}debugger_detached${q}"
}

# file_events counts the event over all the results of a run.
file_events() {
  local text
  text=$(sed -e 's/,"raw":".*$//' "$1" 2> /dev/null)
  count_of "$text" "${q}name${q}:${q}debugger_detached${q}"
}

has_negative_id() {
  local text
  text=$(step_text "$1" "$2")
  case $text in
    *':-'[0-9]*) return 0 ;;
  esac
  return 1
}

no_negative_id() { ! has_negative_id "$1" "$2"; }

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

# wait_step waits for the final line of a step.
wait_step() { wait_until "$3" 0.1 step_done "$1" "$2"; }

# wait_pause waits until the probe sits at a wait_file step.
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
    n=0
    while [ "$n" -lt "$limit" ]; do
      sleep 1
      kill -0 "$child" || exit 0
      n=$((n + 1))
    done
    kill -TERM "$child"
    n=0
    while [ "$n" -lt 25 ]; do
      sleep 1
      kill -0 "$child" || exit 0
      n=$((n + 1))
    done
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

# wait_new_host waits for a proven host that differs from the old pid.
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

wait_gone() { wait_until "$2" 0.2 pid_gone "$1"; }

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

# wait_link waits for the host, then for one short browser_status that passes.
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
  SCRATCH_PID=
  start_chrome || return 1
  wait_link 40
}

# restart_chrome is for a quit that did not work. A signal must not pass for a quit,
# so this only restores the run, and the step has its FAIL.
restart_chrome() {
  "$GATE_BIN/scratch" stop
  SCRATCH_PID=
  start_chrome || return 1
  wait_link 40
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
  wait_gone "$pid" 15 || return 1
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

# pick_index prints the row to press after exit 5, or exits 1 for no fit. A row is a
# line of list: [n] role=... depth=... AXTitle="..." ... frame=...
#   same:<text>   Every row has this exact text, so take the first. The bar is global,
#                 so each window shows one, and Cancel detaches every tab.
#   exact:<text>  Exactly one row has this exact text.
#   deepest       The one row of greatest depth.
#   none          Never picks.
pick_index() {
  local rule=$1 file=$2 line n depth text= rows=0 hits=0 hit= top=-1 ties=0 deep=
  [ -r "$file" ] || return 1
  case $rule in
    same:* | exact:*)
      text=${rule#*:}
      [ -n "$text" ] || return 1
      ;;
    deepest) ;;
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
    if [ "$rule" = deepest ]; then
      depth=${line#* depth=}
      depth=${depth%% *}
      case $depth in
        '' | *[!0-9]*) return 1 ;;
      esac
      if [ "$depth" -gt "$top" ]; then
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
    deepest) [ "$ties" = 1 ] && printf '%s\n' "$deep" ;;
  esac
}

# ui_press presses one match. After exit 5 it logs the rows and applies the rule, and
# with no fit it presses nothing.
ui_press() {
  local rule=$1 rc idx rows=$OUT/ui-rows.txt
  shift
  ui press "$@" >> "$LOG" 2>&1
  rc=$?
  [ "$rc" = 5 ] || return "$rc"
  ui list "$@" > "$rows" 2>> "$LOG"
  cat "$rows" >> "$LOG"
  if ! idx=$(pick_index "$rule" "$rows"); then
    diag "ui_press: no row fits the rule $rule, nothing pressed"
    return 5
  fi
  diag "ui_press: the rule $rule picks row $idx"
  ui press "$@" --index "$idx" >> "$LOG" 2>&1
}

menu_has() { ui list --role AXMenuItem --name "$1" > /dev/null 2>> "$LOG"; }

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

# window_word prints one number of a windows line, with no fraction.
window_word() {
  local value
  value=${1#* $2=}
  value=${value%% *}
  printf '%s\n' "${value%%.*}"
}

# window_box sets WIN_X, WIN_Y, and WIN_H from the front window.
window_box() {
  local rows=$OUT/ui-windows.txt line
  ui windows > "$rows" 2>> "$LOG" || return 1
  line=$(grep -m 1 'layer=0 onscreen=true' "$rows")
  [ -n "$line" ] || return 1
  WIN_X=$(window_word "$line" x)
  WIN_Y=$(window_word "$line" y)
  WIN_H=$(window_word "$line" h)
}

# ui_show_menu opens a context menu. AXPress on a menu commonly blocks for the AX
# timeout and returns an error (general knowledge, unverified), so exit 0 and 1 both
# go on to look for the item. The fallback is a right click at the frame centre.
ui_show_menu() {
  local want=$1 rc row
  shift
  ui press "$@" --action AXShowMenu >> "$LOG" 2>&1
  rc=$?
  case $rc in
    0 | 1) ;;
    *) return "$rc" ;;
  esac
  menu_has "$want" && return 0
  row=$(ui list "$@" 2>> "$LOG" | head -n 1)
  frame_center "$row" || return 1
  ui activate >> "$LOG" 2>&1 || return 1
  window_box || return 1
  ui click "$((FRAME_X - WIN_X))" "$((FRAME_Y - WIN_Y))" --right >> "$LOG" 2>&1 || return 1
  menu_has "$want"
}

# find_tab sets TAB_ROLE and TAB_ROW. The role of a tab in Chrome is not verified.
find_tab() {
  local role rows=$OUT/ui-tab.txt
  for role in AXRadioButton AXTab; do
    if ui list --role "$role" --name "$1" > "$rows" 2>> "$LOG"; then
      TAB_ROLE=$role
      TAB_ROW=$(head -n 1 "$rows")
      return 0
    fi
  done
  return 1
}

# close_tab closes one tab through its menu, or through the menu bar.
close_tab() {
  local title=$1
  find_tab "$title" || return 1
  if ui_show_menu Close --role "$TAB_ROLE" --name "$title" &&
    ui_press exact:Close --role AXMenuItem --name Close; then
    return 0
  fi
  ui key escape >> "$LOG" 2>&1
  ui_press none --role "$TAB_ROLE" --name "$title" || return 1
  ui activate >> "$LOG" 2>&1 || return 1
  ui_press none --menu --role AXMenuItem --name "Close Tab"
}

bar_shown() { ui list --role AXButton --name cancel > /dev/null 2>&1; }

wait_bar() { wait_until "$1" 0.5 bar_shown; }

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

# Spec 17.1, Debugger bar: it stays 5 seconds after the last detach. Only exit 4 is
# no match, so a tool error does not count as gone.
wait_no_bar() {
  local rc
  sleep 6
  ui list --role AXButton --name cancel > /dev/null 2>> "$LOG"
  rc=$?
  [ "$rc" = 4 ] && return 0
  sleep 2
  ui list --role AXButton --name cancel > /dev/null 2>> "$LOG"
  rc=$?
  [ "$rc" = 4 ]
}

ui_evidence() {
  ui list > "$OUT/$1-list.txt" 2>&1
  ui windows > "$OUT/$1-windows.txt" 2>&1
  ui shot "$OUT/$1.png" >> "$LOG" 2>&1
}

# fail_ui is the FAIL of a window route. No live run has proved any route, so what
# it saves is what the gate agent uses to fix the script.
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

# probe_once runs a short list in the foreground.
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

# new_socket prints a socket that is not in the list.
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

no_file() { [ ! -e "$1" ]; }

wait_no_file() { wait_until "$2" 0.1 no_file "$1"; }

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

# === Steps ===

# T3 and UC13 share one quit, and the probe of UC13 lives across both steps.
step_T3() {
  local f=$OUT/uc13.out n=1 slow fix=other lock=live
  KEEP_PROBE=1
  WALK_OK=0
  WALK_WHY=
  QUIT_FAILED=0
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
    WALK_WHY="the first steps did not pass, step 1 $(code_of "$f" 1), step 2 $(code_of "$f" 2)"
    fail_ui T3 "$WALK_WHY"
    return
  fi
  if ! wait_slow "$slow" 15; then
    WALK_WHY="no request for /slow.html"
    fail_ui T3 "$WALK_WHY"
    return
  fi
  if ! quit_chrome; then
    QUIT_FAILED=1
    WALK_WHY="the Quit item did not end pid $SCRATCH_PID"
    fail_ui T3 "$WALK_WHY"
    return
  fi
  WALK_OK=1
  wait_step "$f" 3 5

  while :; do
    t3_attempt "$n"
    [ -n "$T3_NEW" ] && [ "$n" = 1 ] || break
    note T3 "new Chrome pid $T3_NEW in attempt 1, running it once more"
    n=2
  done
  if fix_names "$OUT/t3-$n.out" 1 browser_launch; then fix=browser_launch; fi
  if scratch_lock_gone; then lock=none; fi
  need "code $T3_CODE, want no_browser" same "$T3_CODE" no_browser
  need "the fix does not name browser_launch" same "$fix" browser_launch
  need "new Chrome pid $T3_NEW" same "$T3_NEW" ""
  need "the scratch lock has a live pid" same "$lock" none
  verdict T3 "code=$T3_CODE fix=$fix new_chrome_pids=${T3_NEW:-none} scratch_lock=$lock attempt=$n"
}

T3_NEW=
T3_CODE=

# t3_attempt uses a new daemon, so the loop breaker cannot answer for no_browser.
t3_attempt() {
  local n=$1 tab
  tab=$(step_tab "$OUT/uc13.out" 1)
  cat > "$OUT/t3-$n.calls.json" <<EOF
[{"call":"navigate","args":{"tab_id":${tab:-1},"url":"$BASE/text.html"}}]
EOF
  chrome_list "$OUT/t3-$n.before" || WHY="$WHY; no Chrome pid list before the call"
  probe_once "t3-$n" "$LBA"
  sleep 1
  chrome_list "$OUT/t3-$n.after" || WHY="$WHY; no Chrome pid list after the call"
  T3_NEW=$(comm -13 "$OUT/t3-$n.before" "$OUT/t3-$n.after" | tr '\n' ' ')
  T3_NEW=${T3_NEW% }
  T3_CODE=$(code_of "$OUT/t3-$n.out" 1)
}

step_UC13() {
  local f=$OUT/uc13.out
  KEEP_PROBE=0
  if [ "$WALK_OK" != 1 ]; then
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
  need "step 3 $(code_of "$f" 3), want no_browser" has_code "$f" 3 no_browser
  need "step 3 fix" fix_names "$f" 3 browser_launch
  need "step 5 $(code_of "$f" 5), want no_browser" has_code "$f" 5 no_browser
  need "step 7 $(code_of "$f" 7), want ok" step_ok "$f" 7
  need "step 8 $(code_of "$f" 8), want unknown_tab" has_code "$f" 8 unknown_tab
  need "step 8 fix" fix_names "$f" 8 tab_open
  need "step 9 $(code_of "$f" 9), want ok" step_ok "$f" 9
  need "step 10 $(code_of "$f" 10), want ok" step_ok "$f" 10
  need "step 11 $(code_of "$f" 11), want ok" step_ok "$f" 11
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
  need "step 4 $(code_of "$f" 4), want debugger_detached" has_code "$f" 4 debugger_detached
  need "step 5 $(code_of "$f" 5), want ok" step_ok "$f" 5
  need "step 6 $(code_of "$f" 6), want ok" step_ok "$f" 6
  verdict UC14 "events=$(file_events "$f") refused=$(code_of "$f" 4) next=$(code_of "$f" 5) reattach=$(code_of "$f" 6)"
}

# A smoke test of the PR 37 items on the order of Cancel: flush clears its pending
# set before the event, so a call in that gap can attach after Cancel. The gap cannot
# be forced. Both tabs attach first, or a late call attaches legally and the bar
# comes back for a valid reason. A bar at the end of this step is a real finding.
step_CANCEL_ORDER() {
  local f=$OUT/cancel.out rc slow s lost=0 code bar=none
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
{"call":"tab_close","args":{"tab_id":"\$b.tab_id"}}]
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
  open_gate c2
  wait_end "$f" 30
  wait_no_bar || bar=present
  need "$lost of the calls have no reply" same "$lost" 0
  for s in 5 7 8; do
    code=$(code_of "$f" "$s")
    if [ "$code" != debugger_detached ] && { [ "$s" != 5 ] || [ "$code" != ok ]; }; then
      WHY="$WHY; step $s $code, want debugger_detached"
    fi
  done
  need "$(file_events "$f") events in the run, want 1" same "$(file_events "$f")" 1
  need "the bar is back 6 s after the last detach" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence CANCEL-ORDER; fi
  verdict CANCEL-ORDER "no_reply=$lost events=$(file_events "$f") bar_after_6s=$bar"
}

# The probe of UC15-TAB goes on in UC15-GROUP. Its own client name keeps the group
# header unique.
step_UC15_TAB() {
  local f=$OUT/uc15.out a b c listed group_tabs seen=
  KEEP_PROBE=1
  UC15_READY=0
  UC15_GROUP=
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
  probe_start uc15 "$LBA" --client-name lba-uc15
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
  need "step 6 $(code_of "$f" 6), want unknown_tab" has_code "$f" 6 unknown_tab
  need "step 6 fix" fix_names "$f" 6 tab_open
  verdict UC15-TAB "listed=$seen dead=$(code_of "$f" 6)"
}

close_group() {
  local name="agent · lba-uc15"
  if ui_show_menu "Close group" --name "$name" &&
    ui_press "exact:Close group" --role AXMenuItem --name "Close group"; then
    return 0
  fi
  ui key escape >> "$LOG" 2>&1
  note UC15-GROUP "the header route failed, closing each tab"
  close_tab "LBA text" && close_tab "LBA hidden"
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
    ui key escape >> "$LOG" 2>&1
    fail_ui UC15-GROUP "no route closed the group"
    return
  fi
  sleep 1
  open_gate u2
  wait_end "$f" 60
  g2=$(step_group "$f" 12)
  tabs=$(step_tabs "$f" 10)
  need "step 10 $(code_of "$f" 10), want ok" step_ok "$f" 10
  need "step 10 lists: $tabs" same "$tabs" ""
  need "step 11 $(code_of "$f" 11), want ok" step_ok "$f" 11
  need "group ids $UC15_GROUP and $g2, want two" differ "$UC15_GROUP" "$g2"
  need "no group id in step 12" differ "$g2" ""
  need "step 13 $(code_of "$f" 13), want ok" step_ok "$f" 13
  verdict UC15-GROUP "tabs=$(word_count $tabs) group_before=$UC15_GROUP group_after=$g2"
}

step_UC17() {
  local f=$OUT/uc17.out message numbers=missing
  cat > "$OUT/uc17.calls.json" <<EOF
[{"call":"browser_status"},{"call":"tab_list"}]
EOF
  probe_once uc17 "$LBA_V2"
  message=$(step_message "$f" 1)
  need "step 1 $(code_of "$f" 1), want protocol_mismatch" has_code "$f" 1 protocol_mismatch
  need "step 2 $(code_of "$f" 2), want protocol_mismatch" has_code "$f" 2 protocol_mismatch
  if has_both_numbers "$message"; then numbers=1,2; fi
  need "the message lacks both numbers: $message" same "$numbers" 1,2
  verdict UC17 "code=$(code_of "$f" 1) numbers=$numbers"
}

has_both_numbers() {
  case " $1 " in
    *[!0-9]1[!0-9]*) ;;
    *) return 1 ;;
  esac
  case " $1 " in
    *[!0-9]2[!0-9]*) return 0 ;;
  esac
  return 1
}

# uc20 runs one client end. The tooltip is a proxy for the badge: paint sets both from
# the same inputs. AX probably cannot read the badge text, and the action is unpinned
# by default, so a missed read is a NOTE and not a PASS.
uc20() {
  local id=$1 name=$2 page=$3 flag=$4 tag=$5 f=$OUT/$2.out before sock
  local socket=left bar=gone tab=closed chrome=gone badge="not read" tail=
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
  open_gate "$name"
  wait_end "$f" 20
  need "no socket of the daemon was seen" differ "$sock" ""
  if [ -n "$sock" ] && wait_no_file "$LBA_TEST_ROOT/state/sock/$sock" 5; then socket=gone; fi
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
  if ui list --name "Local Browser Agent" >> "$LOG" 2>&1; then
    badge="tooltip_idle"
  else
    note "$id" "badge=not read"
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

# A -1 read cannot be seen directly, so this step reads its effects: tab_list and
# browser_status during a real held drag, and the group id before and after. A read
# with window -1 and a known group adopts the group into window -1 and drops the key
# of the real window (extension/src/group.ts, extension/src/store.ts), so the next
# tab_open makes a second group. That is the todo row of extension/test/group.test.ts,
# "a read with window -1 and a known group keeps the window of the group". This step
# is the only live check of that row, so its line says if the adopt showed up.
step_PULLED_TAB() {
  local f=$OUT/pulled.out a b g1 g2 groups x y drag_pid rc listed left=drop same_group=no
  local adopt=not_seen in_hold=answered s end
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
  if ! ui activate >> "$LOG" 2>&1 || ! find_tab "LBA state" ||
    ! frame_center "$TAB_ROW" || ! window_box; then
    fail_ui PULLED-TAB "no frame for the tab LBA state: $TAB_ROW"
    return
  fi
  x=$((FRAME_X - WIN_X))
  y=$((FRAME_Y - WIN_Y))
  : > "$OUT/drag.out"
  ui drag "$x" "$y" "$x" "$((WIN_H / 2))" --hold 6000 > "$OUT/drag.out" 2>&1 &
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
    return
  fi
  sleep 1
  open_gate d2
  wait_end "$f" 60

  for s in 7 8 9; do
    if [ "$(step_status "$f" "$s")" != result ]; then in_hold="step $s $(code_of "$f" "$s")"; fi
  done
  need "a call in the hold: $in_hold" same "$in_hold" answered
  need "step 7 $(code_of "$f" 7), want ok" step_ok "$f" 7
  need "a negative id in step 7" no_negative_id "$f" 7
  need "a negative id in step 8" no_negative_id "$f" 8
  need "step 9 $(code_of "$f" 9), want ok or cdp_error on the tab strip" tab_open_in_hold "$f"
  need "step 11 $(code_of "$f" 11), want unknown_tab" has_code "$f" 11 unknown_tab
  need "step 12 $(code_of "$f" 12), want ok" step_ok "$f" 12
  if in_list "$a" "$(step_tabs "$f" 12)"; then WHY="$WHY; the pulled tab $a is listed"; fi
  need "step 13 $(code_of "$f" 13), want ok" step_ok "$f" 13
  need "step 15 $(code_of "$f" 15), want ok" step_ok "$f" 15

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
  verdict PULLED-TAB "calls_in_hold=$in_hold left_at=$left group_same=$same_group pulled=$(code_of "$f" 11) minus1_adopt=$adopt"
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

# The toolbar has a Reload too, and a press of a single match would hit it, so the
# page must show two rows before the deepest one is pressed.
reload_rows() {
  local n
  n=$(ui list --role AXButton --name Reload 2>> "$LOG" | grep -c '^\[')
  [ "${n:-0}" -ge 2 ]
}

wait_reload_rows() { wait_until "$1" 1 reload_rows; }

open_extensions() {
  ui activate >> "$LOG" 2>&1 || return 1
  if ui_press none --menu --role AXMenuItem --name Extensions && wait_reload_rows 10; then
    return 0
  fi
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
  if ! ui_press deepest --role AXButton --name Reload; then
    fail_ui EXT-RELOAD "the press of Reload failed"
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
  need "step 4 $(code_of "$f" 4), want ok" step_ok "$f" 4
  need "step 5 $(code_of "$f" 5), want unknown_tab" has_code "$f" 5 unknown_tab
  need "step 5 fix" fix_names "$f" 5 tab_open
  need "step 6 $(code_of "$f" 6), want ok" step_ok "$f" 6
  need "step 7 $(code_of "$f" 7), want ok" step_ok "$f" 7
  need "step 8 $(code_of "$f" 8), want ok" step_ok "$f" 8
  need "the bar stayed after the reload" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence EXT-RELOAD; fi
  verdict EXT-RELOAD "new_host=$new old_tab=$(code_of "$f" 5) new_tab=$(code_of "$f" 7) bar_after_6s=$bar"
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
  need "step 3 $(code_of "$f" 3), want extension_asleep" has_code "$f" 3 extension_asleep
  need "step 3 fix" fix_given "$f" 3
  need "step 5 $(code_of "$f" 5), want ok" step_ok "$f" 5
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
  chrome_list "$OUT/portclose.before" || WHY="$WHY; no Chrome pid list before the host end"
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
  chrome_list "$OUT/portclose.after" || WHY="$WHY; no Chrome pid list after the host end"
  if ! cmp -s "$OUT/portclose.before" "$OUT/portclose.after"; then chrome=changed; fi
  if has_code "$f" 4 unknown_tab; then
    gap=missed
    note PORT-CLOSE "gap missed"
  else
    gap=$(code_of "$f" 4)
    need "step 4 $gap, want no_browser" same "$gap" no_browser
    need "step 4 fix" fix_names "$f" 4 browser_launch
  fi
  need "the scratch lock moved" same "$("$GATE_BIN/scratch" pid 2> /dev/null)" "$SCRATCH_PID"
  need "the Chrome pids changed" same "$chrome" same
  need "step 6 $(code_of "$f" 6), want ok" step_ok "$f" 6
  need "step 7 $(code_of "$f" 7), want unknown_tab" has_code "$f" 7 unknown_tab
  need "step 7 fix" fix_names "$f" 7 tab_open
  need "step 8 $(code_of "$f" 8), want ok" step_ok "$f" 8
  need "step 9 $(code_of "$f" 9), want ok" step_ok "$f" 9
  need "step 10 $(code_of "$f" 10), want ok" step_ok "$f" 10
  need "the bar stayed after the host end" same "$bar" none
  if [ "$bar" != none ]; then ui_evidence PORT-CLOSE; fi
  verdict PORT-CLOSE "old_host=$old new_host=$new gap=$gap chrome_pid=$chrome old_tab=$(code_of "$f" 7) new_tab=$(code_of "$f" 9) bar_after_6s=$bar"
}

# The last step, because Chrome stays down. Chrome is unpaired, so browser_launch
# hands off under CFFIXED_USER_HOME into the scratch Chrome, then waits 15 s, then
# opens the prompt. The lock check comes first, so the hand-off has its target.
step_PROMPT_QUIT() {
  local f=$OUT/promptquit.out gone=0 waited new pairing=present
  if [ "$("$GATE_BIN/scratch" pid 2> /dev/null)" != "$SCRATCH_PID" ]; then
    fail PROMPT-QUIT "the scratch lock does not name pid $SCRATCH_PID, no browser_launch sent"
    return
  fi
  cat > "$OUT/promptquit.calls.json" <<EOF
[{"call":"browser_launch","no_wait":true,"timeout":"60s"},
{"wait_file":"$(gate q)"}]
EOF
  probe_start promptquit "$LBA"
  if ! wait_until 30 1 confirm_shown; then
    fail_ui PROMPT-QUIT "no Confirm button within 30 s"
    return
  fi
  chrome_list "$OUT/promptquit.before" || WHY="$WHY; no Chrome pid list before the quit"
  if ! quit_chrome; then
    open_gate q
    fail_ui PROMPT-QUIT "the Quit item did not end pid $SCRATCH_PID"
    return
  fi
  gone=$SECONDS
  wait_step "$f" 1 10
  waited=$((SECONDS - gone))
  chrome_list "$OUT/promptquit.after" || WHY="$WHY; no Chrome pid list after the quit"
  new=$(comm -13 "$OUT/promptquit.before" "$OUT/promptquit.after" | tr '\n' ' ')
  new=${new% }
  open_gate q
  need "step 1 $(code_of "$f" 1), want no_browser" has_code "$f" 1 no_browser
  need "step 1 fix" fix_names "$f" 1 browser_launch
  need "step 1 took $waited s after the pid went, want at most 3" within_three "$waited"
  if pairing_empty; then pairing=none; fi
  need "a pairing record exists" same "$pairing" none
  need "new Chrome pid $new" same "$new" ""
  need "the scratch lock has a live pid" scratch_lock_gone
  verdict PROMPT-QUIT "prompt=shown code=$(code_of "$f" 1) pairing=$pairing new_chrome_pids=${new:-none}"
}

within_three() { [ "$1" -le 3 ]; }

confirm_shown() { ui list --role AXButton --name Confirm > /dev/null 2>&1; }

# === Run ===

run_step() {
  local id=$1 fn=step_${1//-/_}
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

setup_failed() {
  local id
  say "FAIL setup: $1"
  FAILED=$((FAILED + 1))
  for id in "${STEPS[@]}"; do
    fail "$id" "setup failed"
  done
}

copy_extension() {
  local dest=$LBA_TEST_CHROME_HOME/gate/ext item
  mkdir -p "$dest" || return 1
  for item in manifest.json panel.html prompt.html lba.css dist; do
    cp -R "$REPO/extension/$item" "$dest/" || return 1
  done
}

build_tools() {
  local dir=$OUT/v2 env=$REPO/internal/proto/envelope.go
  CGO_ENABLED=0 go build -tags lbatest -o "$LBA" ./cmd/lba || return 1
  CGO_ENABLED=0 go build -o "$PROBE" ./test/probe || return 1
  CGO_ENABLED=0 go build -o "$SERVER" ./test/server || return 1
  # A build with no tag ignores the scratch variables, so it could reach the real
  # Chrome. Only a tagged build holds this name.
  grep -aq LBA_TEST_CHROME_HOME "$LBA" || return 1
  mkdir -p "$dir" || return 1
  sed "s/^$PROTO_LINE\$/const ProtocolVersion = 2/" "$env" > "$dir/envelope.go" || return 1
  grep -qx 'const ProtocolVersion = 2' "$dir/envelope.go" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$env" "$dir/envelope.go" > "$dir/overlay.json"
  CGO_ENABLED=0 go build -overlay "$dir/overlay.json" -tags lbatest -o "$LBA_V2" ./cmd/lba
}

start_server() {
  local end=$((SECONDS + 10))
  "$SERVER" --addr "$ADDR" --pages "$REPO/test/pages" --log "$OUT/server.log" --slow-delay 12s \
    < /dev/null > "$OUT/server.out" 2>&1 &
  SERVER_PID=$!
  own "$SERVER_PID"
  until grep -q 'listening on' "$OUT/server.out" 2> /dev/null; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.1
  done
}

setup() {
  local out id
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
  LBA_V2=$OUT/lba-v2
  PROBE=$OUT/probe
  SERVER=$OUT/server
  cd "$REPO" || {
    setup_failed "no repository"
    return 1
  }
  build_tools || {
    setup_failed "the build of lba, probe, server, or lba-v2"
    return 1
  }
  (cd extension && ./node_modules/.bin/tsc -p .) || {
    setup_failed "tsc"
    return 1
  }
  copy_extension || {
    setup_failed "the copy of the extension"
    return 1
  }
  id=$("$GATE_BIN/scratch" setup --ext "$LBA_TEST_CHROME_HOME/gate/ext") || {
    setup_failed "scratch setup"
    return 1
  }
  [ "$id" = "$EXT_ID" ] || {
    setup_failed "the extension ID is $id, want $EXT_ID"
    return 1
  }
  # After setup, so no host runs in a flagged Chrome. The next start connects.
  "$LBA" register || {
    setup_failed "lba register"
    return 1
  }
  start_server || {
    setup_failed "the page server"
    return 1
  }
  start_chrome || {
    setup_failed "scratch start"
    return 1
  }
  wait_link 30 || {
    setup_failed "no link to the extension within 30 s"
    return 1
  }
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
    FAILED=$((FAILED + 1))
    say "FAIL teardown: $out"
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
  printf 'usage: m1_lifecycle.sh [--dry-run | --parse <file> <step> | --pick <rule> <file>]\n' >&2
  exit 2
}

main() {
  local id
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
    for id in "${STEPS[@]}"; do
      run_step "$id"
    done
    teardown
  elif [ -n "$OUT" ]; then
    # The run failed before any step, so the home stays as evidence.
    "$GATE_BIN/scratch" stop
  fi
  summary
  [ "$FAILED" = 0 ] || exit 1
}

main "$@"

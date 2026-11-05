#!/bin/bash
# The M1 gate script: gate G1 drives a real scratch Chrome with it, and no person
# acts (spec 17.1, "Gate runs"). test/gate/README.md has the tools.
#
# Usage: test/acceptance/m1_chrome.sh [--dry-run]
#
# --dry-run prints each step and touches no tool. A real run starts Chrome.
#
# M1_BIN    The folder of scratch, uidrive, lba, probe, and server. If it is set, the
#           script uses it as it is and builds nothing. If it is not set, the script
#           builds the tools into test/gate/bin.
# M1_CHROME_PLIST
#           The Info.plist that gives the Chrome version. The default is the file in
#           the app bundle. The tests set it, so a stub run reads nothing of Chrome.
# M1_SECTIONS
#           The sections to run, in order. Each name has a <name>_steps function. A
#           test of one section names only that section, so a new section does not
#           change it. The default holds every section.
# M1_SETTLE, M1_STOP_TRIES
#           The wait for a host link, in seconds, and the tries of 0.2 s for a probe
#           to end. The stub tests lower them, because a stub takes no time.
#
# The frame must stay small, and it has no knowledge of a step. Bash 3.2: no
# associative arrays, and no empty arrays under set -u.

set -eu

M1_ROOT=$(cd "$(dirname "$0")/../.." && pwd)
M1_BIN=${M1_BIN:-}
M1_PLIST=${M1_CHROME_PLIST:-/Applications/Google Chrome.app/Contents/Info.plist}
M1_SECTIONS=${M1_SECTIONS:-cc2}
M1_DRY=0
M1_NOTE=
M1_CHROME_VERSION=

m1_scratch() { "$M1_BIN/scratch" "$@"; }

# m1_note writes one line to the note of the step. A row of M1.md must stay one row.
m1_note() { printf '%s' "$*" | tr '\n|' '  ' | cut -c1-300 > "$M1_NOTE"; }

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
  printf 'FAIL %s: %s\n' "$id" "$note"
  m1_row "$id" FAIL "$note"
  m1_scratch stop || true
  exit 1
}

m1_build() {
  M1_BIN=$M1_ROOT/test/gate/bin
  make -C "$M1_ROOT" build gate-tools GATE_BIN="$M1_BIN"
  (
    cd "$M1_ROOT"
    CGO_ENABLED=0 go build -tags lbatest -o "$M1_BIN/lba" ./cmd/lba
    CGO_ENABLED=0 go build -o "$M1_BIN/" ./test/probe ./test/server
  )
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
CC2_STOP_TRIES=${M1_STOP_TRIES:-50}
CC2_EXT_ID=
CC2_PORT=
CC2_SERVER_PID=
CC2_PROBE_PID=
CC2_OUT=
CC2_DONE=

# CC2_PID is the scratch Chrome of a step. uidrive does not tie its pid to the scratch
# run, so a wrong pid can reach the real Chrome. cc2_take_pid is the one place that
# sets it, and cc2_start and cc2_adopt are the one source. cc2_ui is the one caller
# of uidrive, and the ps check of T19 only reads the pid.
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
  [ -n "$CC2_PID" ] || m1_fail "uidrive $action with an empty CC2_PID"
  "$M1_BIN/uidrive" "$action" "$CC2_PID" "$@"
}

# cc2_find runs one uidrive action on a button, and returns the exit code of the
# last try. It retries while no button shows, because the prompt opens only after the
# 15-second window of the call.
cc2_find() {
  local action=$1 name=$2 rc end=$((SECONDS + 40))
  while :; do
    rc=0
    cc2_ui "$action" --role AXButton --name "$name" || rc=$?
    [ "$rc" = 4 ] || return "$rc"
    [ "$SECONDS" -lt "$end" ] || m1_fail "no $name button after 40 s, see $CC2_OUT"
    sleep 1
  done
}

cc2_wait_button() {
  local rc=0
  cc2_find list "$1" > /dev/null 2>&1 || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive list $1 exited with $rc"
}

# cc2_press presses one prompt button. After exit 5 it presses --index 0 once, and
# the caller checks the pairing outcome, so a wrong pick fails the step.
cc2_press() {
  local name=$1 rc=0 list
  cc2_find press "$name" >> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  case $rc in
    0) return 0 ;;
    5) ;;
    *) m1_fail "uidrive press $name exited with $rc" ;;
  esac
  list=$LBA_GATE_OUT/press-$name-$SECONDS.list
  cc2_ui list --role AXButton --name "$name" > "$list" || true
  printf 'NOTE more than one %s button, see %s\n' "$name" "$list"
  rc=0
  cc2_ui press --role AXButton --name "$name" --index 0 >> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive press $name --index 0 exited with $rc"
}

# cc2_probe starts one probe in the background, on lba mcp with the flags that follow
# the list. The list ends in a wait_file, because a probe must not cancel: a cancel in
# the window opens no prompt. cc2_probe_stop releases it.
cc2_probe() {
  local name=$1 list=$2
  shift 2
  CC2_OUT=$LBA_GATE_OUT/$name.out
  CC2_DONE=$LBA_GATE_OUT/$name.done
  rm -f -- "$CC2_DONE"
  : > "$CC2_OUT" # cc2_block must find the file.
  printf '[%s,{"wait_file":"%s","timeout":"180s"}]\n' "$list" "$CC2_DONE" > "$LBA_GATE_OUT/$name.json"
  "$M1_BIN/probe" --calls "$LBA_GATE_OUT/$name.json" -- "$M1_BIN/lba" mcp "$@" \
    < /dev/null > "$CC2_OUT" 2> "$LBA_GATE_OUT/$name.err" &
  CC2_PROBE_PID=$!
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

# cc2_probe_stop stops the probe of the step by its recorded pid. It is the EXIT trap
# of a step, so a failed step leaves no probe. It returns the exit code of the probe.
cc2_probe_stop() {
  local pid=$CC2_PROBE_PID rc=0 n=0
  [ -n "$pid" ] || return 0
  CC2_PROBE_PID=
  : > "$CC2_DONE"
  while kill -0 "$pid" 2> /dev/null && [ "$n" -lt "$CC2_STOP_TRIES" ]; do
    sleep 0.2
    n=$((n + 1))
  done
  if kill -0 "$pid" 2> /dev/null; then
    kill -TERM "$pid" 2> /dev/null || true
  fi
  wait "$pid" 2> /dev/null || rc=$?
  return "$rc"
}

cc2_probe_end() {
  local rc=0
  cc2_probe_stop || rc=$?
  [ "$rc" = 0 ] || m1_fail "probe exited with $rc, see $CC2_OUT"
}

# cc2_block prints the block of one list step, counted from 1. It waits, because the
# probe runs in the background. 70 s is above the 60 s limit of a call.
cc2_block() {
  local step=$1 line end=$((SECONDS + 70))
  while :; do
    line=$(/usr/bin/jq -R -c --argjson s "$step" 'fromjson? | select(.kind == "call" and .step == $s)' "$CC2_OUT")
    [ -z "$line" ] || break
    [ "$SECONDS" -lt "$end" ] || m1_fail "no reply to probe step $step in $CC2_OUT"
    sleep 1
  done
  printf '%s\n' "$line" | /usr/bin/jq -e -c 'select(.status == "result") | .text | fromjson' ||
    m1_fail "probe step $step: $line"
}

# cc2_want fails the step unless the JSON fits the jq filter.
cc2_want() {
  printf '%s\n' "$1" | /usr/bin/jq -e "$2" > /dev/null || m1_fail "$3: $1"
}

# cc2_want_step is cc2_want on the block of one list step.
cc2_want_step() {
  local block
  block=$(cc2_block "$1")
  cc2_want "$block" "$2" "$3"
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

cc2_server() {
  local err=$LBA_GATE_OUT/server.err n=0
  "$M1_BIN/server" --addr 127.0.0.1:0 --pages "$M1_ROOT/test/pages" --log "$LBA_GATE_OUT/server.log" \
    < /dev/null > /dev/null 2> "$err" &
  CC2_SERVER_PID=$!
  trap cc2_server_stop EXIT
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

# T19: a launch with Chrome closed gives a normal Chrome.
cc2_t19() {
  local line tab='"$tab.tab_id"'
  cc2_probe t19 "$CC2_LAUNCH,$CC2_LAUNCH,{\"call\":\"tab_open\",\"timeout\":\"30s\",\"save\":\"tab\"},\
{\"call\":\"navigate\",\"args\":{\"tab_id\":$tab,\"url\":\"http://127.0.0.1:$CC2_PORT/state.html\"},\"timeout\":\"30s\"},\
{\"call\":\"page_text\",\"args\":{\"tab_id\":$tab},\"timeout\":\"30s\"}" --profile Default
  cc2_adopt
  cc2_press Confirm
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
  cc2_press Decline
  cc2_want_step 1 '.code == "bind_declined" and .source == "user"' "Decline"
  cc2_no_record
  cc2_probe_end
  cc2_settled uc7-confirm "$CC2_LAUNCH" --profile Default
  cc2_press Confirm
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
  cc2_press Confirm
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
  cc2_press Confirm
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
  cc2_press Decline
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
  local origin="chrome-extension://$CC2_EXT_ID/" parent exports id
  local reg="$LBA_TEST_CHROME_HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json"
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

m1_main() {
  case ${1:-} in
    '') ;;
    --dry-run) M1_DRY=1 ;;
    *)
      printf 'usage: %s [--dry-run]\n' "$0" >&2
      exit 2
      ;;
  esac
  if [ "$M1_DRY" = 0 ]; then
    if [ -z "$M1_BIN" ]; then
      m1_build
    fi
    m1_prereqs
    cc2_prepare
  fi
  local section
  for section in $M1_SECTIONS; do
    "${section}_steps"
  done
  m1_step END "scratch stop --pass shows that the real Chrome stayed untouched" m1_end
}

m1_main "$@"

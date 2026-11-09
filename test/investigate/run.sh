#!/bin/bash
# The M1 investigation kit: gate G2 runs it on a scratch Chrome, and no person acts
# (spec 17.1, "Gate runs"). README.md in this folder has the 23 items, the form of a
# record, and the snippets.
#
# Usage: test/investigate/run.sh [--dry-run]
#        test/investigate/run.sh --snippets <dir>
#
# --dry-run prints the prerequisites and each step, and touches no tool. --snippets
# writes each snippet of the README to <dir>/<name>.js, and touches no tool. A real
# run starts Chrome, and make investigate is the way to it.
#
# This is the section inv of the frame in m1_chrome.sh, so all safety code stays there.
# Each item is one m1_step with M1_SOFT on: a failed item stops its Chrome, writes a
# blocked row, and the run goes on. The rows go out as the items end.
#
# M1_BIN         As in m1_chrome.sh. A real run also uses investigate from this folder.
# INV_HOST_WAIT  The seconds to wait for a host process, a host end, a server line, a
#                visible height, or a read of the typed tab or of History.
# INV_QUIT_WAIT  The seconds that Chrome has to end after the menu press.
# INV_SQLITE     The sqlite3 program.
# INV_HISTORY_WAIT
#                The seconds that Chrome keeps running after the typed visit, so that it
#                writes History.
# INV_FRONT_TRIES
#                The reads of the front guard after an activate, 0.1 s apart, before
#                the key goes anyway.
#
# Bash 3.2: no associative arrays, and no empty arrays under set -u.

. "$(dirname "$0")/../acceptance/m1_chrome.sh"

M1_SECTIONS=inv
M1_SOFT=1 # A failed bind must not stop the items that need no bind.
M1_NOTE_MAX=800

INV_README=$M1_ROOT/test/investigate/README.md
INV_HOST_WAIT=${INV_HOST_WAIT:-20}
INV_QUIT_WAIT=${INV_QUIT_WAIT:-15}
INV_SQLITE=${INV_SQLITE:-/usr/bin/sqlite3}
INV_HISTORY_WAIT=${INV_HISTORY_WAIT:-12} # Above the 10 s commit of History, from general knowledge.
INV_FRONT_TRIES=${INV_FRONT_TRIES:-30} # Over 3 s, the fixed wait before #106.
INV_ITEM= # The item of the step that runs.
INV_STARTED=0
INV_CLOSED=
INV_RC=0    # The exit code of the last inv_part.
INV_HOSTS=0 # The count of the last inv_wait_hosts.

# The one list of items, in run order: id|kind|snippet|title. A kind is debug, uidrive,
# proof, or local. Debug items come first, because they need neither a pairing nor the
# unproven uidrive. enable-column comes after each other Chrome item, because the whole
# log counts.
INV_ITEMS='page-text-method|debug|page-text-method|Compare the AX tree and DOMSnapshot on the test pages and three real pages
focus-emulation|debug|focus-emulation|Read a background tab before and after focus emulation
event-order|debug|event-order|Order the navigate reply and the load events
data-error-text|debug|data-error-text|Capture what Chrome says to a data url
ax-values|debug|ax-values|Read the AX values of each field
ax-search-combobox|debug|ax-values|Read the AX roles of search, combobox, and select fields
ax-editable|debug|ax-values|Read the AX facts of a contenteditable
group-move|debug|group-move|Move a tab group to another window through the API
tab-replaced|debug|tab-replaced|Discard a tab and look for onReplaced
complete-fires|debug|complete-fires|Look for complete on about:blank, a same-document url, a 204, and back
tab-read-drag|debug|tab-read-drag|Read a tab while the API moves it
history-dead-page|debug|history-dead-page|Go back to the history entry of an error page
debugger-bar|uidrive|bar-height|Record the debugger bar and a press of Cancel
navigate-method|uidrive|navigate-method|Compare a typed url, Page.navigate, and chrome.tabs.update
oi4-second-process|proof|-|Run a second Chrome process for an open and a closed profile
oi5-wake|proof|-|Find what wakes the extension at the start of Chrome
onstartup-connect|proof|-|A host starts with no tool call
quit-eof|proof|-|The host ends when Chrome ends
host-per-profile|proof|-|Count the hosts of two open profiles
last-active-profiles|proof|-|Read the profile keys of Local State
enable-column|proof|-|Read the CDP list of each M1 tool from the audit log
singleton-exit|local|-|Read the exit codes of the second process
tool-list-size|local|-|Measure tools/list and project the P0 list'

# inv_column prints column $1 of each item.
inv_column() { printf '%s\n' "$INV_ITEMS" | cut -d'|' -f"$1"; }

inv_ids() { inv_column 1; }

# inv_fences prints the name of each snippet fence of the README.
inv_fences() { sed -n 's/^```js snippet=//p' "$INV_README"; }

# inv_field prints column $2 of item $1, or nothing for a frame step.
inv_field() { printf '%s\n' "$INV_ITEMS" | awk -F'|' -v id="$1" -v n="$2" '$1 == id { print $n }'; }

# inv_spec prints the Spec column of item $1, from its one record line.
inv_spec() { awk -F ' [|] ' -v p="Record: \`$1\`" '$1 == p { print $2 }' "$INV_README"; }

# inv_count counts the README lines that start with $1.
inv_count() { awk -v p="$1" 'index($0, p) == 1 { n++ } END { print n + 0 }' "$INV_README"; }

# inv_shape prints the name of each fence that breaks the shape rule. Runtime.evaluate
# refuses a top-level return, and node --check passes it in a .js file.
inv_shape() {
  awk '
    function check() {
      if (first !~ /^\(async \(\) => \{$/ && first !~ /^\(\(\) => \{$/ || last != "})();" || flat) print name
    }
    /^```js snippet=/ { name = substr($0, 15); first = ""; last = ""; flat = 0; inside = 1; next }
    inside && /^```$/ { check(); inside = 0; next }
    inside {
      if (first == "" && $0 !~ /^ *$/ && $0 !~ /^ *\/\//) first = $0
      if ($0 !~ /^ *$/) last = $0
      if ($0 ~ /^return/) flat = 1
    }
    END { if (inside) print name }
  ' "$INV_README"
}

# inv_check_readme lists every fault at once, so one run shows them all.
inv_check_readme() {
  local faults= ids id n name fences
  [ -f "$INV_README" ] || m1_fail "no file $INV_README"
  ids=$(inv_ids)
  for id in $ids; do
    n=$(inv_count "## \`$id\`:")
    [ "$n" = 1 ] || faults="$faults; $n sections for $id"
    n=$(inv_count "Record: \`$id\` | ")
    [ "$n" = 1 ] || faults="$faults; $n record lines for $id"
  done
  for id in $(sed -n 's/^Record: `\([^`]*\)`.*/\1/p' "$INV_README"); do
    printf '%s\n' "$ids" | grep -qxF -- "$id" || faults="$faults; record line with unknown id $id"
  done
  fences=$(inv_fences)
  for name in prelude $(inv_column 3 | grep -vx -- '-' | sort -u); do
    n=$(printf '%s\n' "$fences" | grep -cx -- "$name" || true)
    [ "$n" != 0 ] || faults="$faults; no fence for snippet $name"
    [ "$n" -le 1 ] || faults="$faults; $n fences for snippet $name"
  done
  for name in $fences; do
    { printf 'prelude\n'; inv_column 3; } | grep -qxF -- "$name" || faults="$faults; fence $name has no user"
  done
  for name in $(inv_shape); do
    faults="$faults; fence $name breaks the shape rule"
  done
  [ -z "$faults" ] || m1_fail "README:${faults#;}"
}

inv_prereqs() {
  printf 'PREREQ tool investigate: %s/investigate, for tool-list-size and enable-column\n' "$M1_BIN"
  printf 'PREREQ network: https://example.com/, https://www.apache.org/licenses/LICENSE-2.0, and https://en.wikipedia.org/wiki/Web_browser for page-text-method\n'
  printf 'PREREQ sqlite3: %s for navigate-method. With none, typed_type is not measured\n' "$INV_SQLITE"
  inv_check_readme
}

# inv_snippets writes each fence of the README to its own file.
inv_snippets() {
  mkdir -p -- "$1"
  awk -v dir="$1" '
    /^```js snippet=/ { file = dir "/" substr($0, 15) ".js"; printf "" > file; next }
    file != "" && /^```$/ { close(file); file = ""; next }
    file != "" { print > file }
  ' "$INV_README"
}

# inv_render fills the two tokens. Both sit in string literals, so the raw text also
# passes node --check. inv_start emptied the folder, so the glob holds only the fences.
# -i '' is the form of BSD sed, and a GNU sed can come first in PATH.
inv_render() {
  local dir=$LBA_GATE_OUT/snippets
  inv_snippets "$dir"
  /usr/bin/sed -i '' -e "s|__LBA_BASE__|http://127.0.0.1:$CC2_PORT|g" -e "s|__LBA_CLOSED__|$INV_CLOSED|g" "$dir"/*.js
}

# inv_start clears what an earlier run left, so no old row or result counts here.
inv_start() {
  rm -f -- "${LBA_GATE_OUT:?}/records.md"
  rm -rf -- "${LBA_GATE_OUT:?}/evidence" "${LBA_GATE_OUT:?}/snippets"
  : > "${LBA_GATE_OUT:?}/server.log" # The server appends, so its open file stays good.
  mkdir -- "${LBA_GATE_OUT:?}/evidence"
  INV_STARTED=1
  INV_CLOSED=$(cc1_closed_port) || m1_fail "no closed port from 48650 to 48700"
  inv_render
}

# inv_ev prints the path of one evidence file. It goes in a subfolder, because a test
# runs probe on each *.json in LBA_GATE_OUT.
inv_ev() { printf '%s/evidence/%s' "$LBA_GATE_OUT" "$1"; }

# inv_set adds one field to the record of the item. The step is a subshell and a failed
# step keeps its fields, so they live in a file. A row holds no guess, so an empty value
# says that it has no measure.
inv_set() { printf '%s=%s; ' "$1" "${2:-not measured: no value}" >> "$(inv_ev "$INV_ITEM.fields")"; }

# inv_fields prints the fields of item $1 as one line, whatever newlines a value holds.
inv_fields() {
  local file
  file=$(inv_ev "$1.fields")
  [ -s "$file" ] || return 0
  tr '\n' ' ' < "$file" | sed 's/; *$//'
}

inv_done() { m1_note "$(inv_fields "$INV_ITEM")"; }

# A DEFECT keeps the status verified: the measure worked, and the gate files the defect.
inv_defect() {
  inv_set DEFECT "$*"
  printf 'NOTE DEFECT %s: %s\n' "$INV_ITEM" "$*"
}

# m1_row replaces the row of the frame. PASS is verified and FAIL is blocked. A blocked
# row keeps the fields so far. Each text goes through m1_scrub.
m1_row() {
  local id=$1 status=verified text=$3 file=$LBA_GATE_OUT/records.md kind spec
  if [ "$2" != PASS ]; then
    status=blocked
    text=$(m1_scrub "BLOCKED: ${text%.}. $(inv_fields "$id")")
  fi
  kind=$(inv_field "$id" 2)
  spec=$(inv_spec "$id")
  if [ ! -e "$file" ]; then
    printf '| Date | Chrome | ID | Kind | Spec | Status | Record |\n|---|---|---|---|---|---|---|\n' > "$file"
  fi
  printf '| %s | %s | %s | %s | %s | %s | %s |\n' \
    "$(date +%F)" "$M1_CHROME_VERSION" "$id" "${kind:--}" "${spec:--}" "$status" "$text" >> "$file"
}

# m1_at_exit replaces the hook of the frame. An item with no row gets a blocked row, so
# a run that stopped early still shows each item.
m1_at_exit() {
  local id file
  cc2_server_stop
  [ -d "${LBA_GATE_OUT:-}" ] || return 0
  file=$LBA_GATE_OUT/records.md
  [ "$INV_STARTED" = 1 ] || rm -f -- "$file"
  for id in $(inv_ids); do
    grep -qsF "| $id |" "$file" || m1_row "$id" FAIL "the run stopped before this item"
  done
  printf 'RECORDS %s\n' "$file"
}

# inv_part runs one part of an item, so a failed part leaves the rest of the item. Its
# exit code is in INV_RC. set -e is off inside any condition, so this is no condition.
inv_part() {
  set +e
  ( set -e; "$@" )
  INV_RC=$?
  set -e
}

# inv_ui_log is cc2_ui with its output in the log.
inv_ui_log() { cc2_ui "$@" >> "$LBA_GATE_OUT/uidrive.log" 2>&1; }

# inv_ui is cc2_ui for a step that must end on a failure.
inv_ui() {
  local rc=0
  inv_ui_log "$@" || rc=$?
  [ "$rc" = 0 ] || m1_fail "uidrive $1 exited with $rc"
}

# inv_wait_front waits for the front pid after an activate, because it changes some time
# after activate returns. It reads uidrive guard on CC2_PID every 0.1 s, and it ends at
# the first read that passes, at a code other than 3, or after INV_FRONT_TRIES reads.
# It never fails, and its code goes nowhere: the key comes next in any case, and the
# guards of the key give the code. guard reads only the front pid, so the key-focus
# check runs at the key. A refusal of guard has the same text as a refusal of a key, so
# the log gets one line for the wait, with the last read, and not a line for each read.
inv_wait_front() {
  local n=1 rc out
  while :; do
    rc=0
    out=$(cc2_ui guard 2>&1) || rc=$?
    [ "$rc" = 3 ] && [ "$n" -lt "$INV_FRONT_TRIES" ] || break
    sleep 0.1
    n=$((n + 1))
  done
  printf 'wait_front: %s reads of guard, last exit %s%s\n' "$n" "$rc" "${out:+: $out}" >> "$LBA_GATE_OUT/uidrive.log"
}

# inv_key_front presses one key with Chrome in front, and returns the last code of
# activate or key that is not 0. inv_wait_front comes between the two, so the key goes
# once the front guard passes, with a limit and no fixed sleep. uidrive sends the key
# only to CC2_PID, the scratch Chrome, and its guards can still refuse it with exit 3,
# as at the limit. test/gate/README.md has their rules under Key focus.
inv_key_front() {
  local rc=0
  inv_ui_log activate || rc=$?
  inv_wait_front
  inv_ui_log key "$1" || rc=$?
  return "$rc"
}

# inv_front_tab brings the last tab to the front. A miss is a note, because the flagged
# run of bar-height stands in for it.
inv_front_tab() {
  local rc=0
  inv_key_front cmd+9 || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE %s: the tab may stay in the back, uidrive exited with %s\n' "$INV_ITEM" "$rc"
}

# inv_snippet_fail ends a step on a run that gave its answer, a throw or ok:false. A new
# run gives the same one, so the file keeps the text for the items that share the snippet.
inv_snippet_fail() {
  printf '%s\n' "$2" > "$(inv_ev "$1.failed")"
  m1_fail "$2"
}

# inv_debug runs one snippet in its own flagged Chrome. An evaluate past the limit is a
# transport error that ends that Chrome, so each snippet gets its own run and a late one
# costs no other. The limit of a snippet is above the deadline of its inv.item.
inv_debug() {
  local name=$1 limit=$2 dir=$LBA_GATE_OUT/snippets lines why line rc=0
  lines=$(inv_ev "$name.lines")
  m1_scratch debug --timeout "$limit" --profile Default "$dir/prelude.js" "$dir/$name.js" \
    > "$lines" 2> "$lines.err" || rc=$?
  why=$(/usr/bin/jq -r 'select(.exception != null) | .exception' "$lines" 2> /dev/null | head -n 1)
  [ -z "$why" ] || inv_snippet_fail "$name" "snippet $name threw: $why"
  line=$(/usr/bin/jq -c --arg f "$dir/$name.js" 'select(.file == $f)' "$lines" 2> /dev/null) || line=
  [ -n "$line" ] || m1_fail "scratch debug exited with $rc and no line for $name: $(head -c 300 "$lines.err")"
  if ! printf '%s\n' "$line" | /usr/bin/jq -e '.value.ok == true' > /dev/null 2>&1; then
    inv_snippet_fail "$name" "snippet $name: $(printf '%s\n' "$line" | /usr/bin/jq -c '[.value.error, .value.log]')"
  fi
  printf '%s\n' "$line" | /usr/bin/jq -c .value > "$(inv_ev "$name.result")"
}

# inv_take_record adds the record of this item from a result file. A snippet names a
# finding under defects, and a finding is no failure.
inv_take_record() {
  local result=$1 defect
  /usr/bin/jq -e --arg id "$INV_ITEM" '.records[$id] | type == "object"' "$result" > /dev/null 2>&1 ||
    m1_fail "no record for $INV_ITEM in ${result##*/}"
  /usr/bin/jq -j --arg id "$INV_ITEM" \
    '.records[$id] | to_entries[] | "\(.key)=\(.value | if . == null then "not measured: the snippet gave null" elif type == "string" then . else tojson end); "' \
    "$result" >> "$(inv_ev "$INV_ITEM.fields")"
  defect=$(/usr/bin/jq -r --arg id "$INV_ITEM" '(.defects // {})[$id] // empty' "$result")
  [ -z "$defect" ] || inv_defect "$defect"
}

# inv_debug_take adds the record of a debug item. Items that share a snippet share its
# one good run and its one answer. Only a transport fault, with no result line, gets a
# new try from the next item.
inv_debug_take() {
  local snippet result failed
  snippet=$(inv_field "$INV_ITEM" 3)
  result=$(inv_ev "$snippet.result")
  failed=$(inv_ev "$snippet.failed")
  [ ! -s "$failed" ] || m1_fail "$(cat "$failed")"
  [ -s "$result" ] || inv_debug "$snippet" 60s
  inv_take_record "$result"
}

inv_debug_item() {
  inv_debug_take
  inv_done
}

# inv_ax_editable saves the raw nodes for issue 60 from the one run of ax-values. The
# snippet reads only the two test pages, so no other page data reaches the file.
inv_ax_editable() {
  local file miss
  inv_debug_take
  file=$(inv_ev ax-editable-nodes.json)
  inv_result ax-values '.detail.editable_nodes // []' > "$file"
  miss=$(/usr/bin/jq -r '[.[] | select(.node == null or (.text_children | length) == 0) | .marker] | join(",")' "$file")
  if [ "$(/usr/bin/jq 'length' "$file")" = 0 ]; then
    inv_set raw_nodes "not measured: the snippet gave no node"
  elif [ -n "$miss" ]; then
    inv_set raw_nodes "not measured: no node or text child for $miss"
  else
    inv_set raw_nodes evidence/ax-editable-nodes.json
  fi
  inv_done
}

# inv_need_pid ends a step with no Chrome. Call it as a plain command, never in $( ),
# because m1_fail must end the step. In inv_children it only keeps the list from an
# empty pid, so each caller outside $( ) runs it first.
inv_need_pid() { [ -n "$CC2_PID" ] || m1_fail "a child list with an empty pid"; }

# inv_children prints the child pids of the Chrome of this step, and inv_hosts keeps
# those that run our binary. A pid from here gets kill -0 and a count, and nothing else.
inv_children() {
  inv_need_pid
  pgrep -P "$CC2_PID" || true
}

inv_hosts() {
  local child
  for child in $(inv_children); do
    [ "$(ps -o comm= -p "$child")" -ef "$M1_BIN/lba" ] || continue
    printf '%s\n' "$child"
  done
}

# inv_wait_hosts sets INV_HOSTS once the count reaches $1 or the wait ends.
inv_wait_hosts() {
  local end=$((SECONDS + INV_HOST_WAIT))
  inv_need_pid
  while :; do
    INV_HOSTS=$(inv_hosts | wc -l | tr -d ' ')
    [ "$INV_HOSTS" -lt "$1" ] || return 0
    [ "$SECONDS" -lt "$end" ] || return 0
    sleep 1
  done
}

# inv_save_children keeps the evidence of a host that is not a direct child.
inv_save_children() {
  local child
  inv_need_pid
  for child in $(inv_children); do
    printf '%s %s\n' "$child" "$(ps -o comm= -p "$child")"
  done > "$(inv_ev "$1-children.txt")"
}

# inv_no_host ends a step that found no host. A host that is not a direct child shows as
# no host, so the file of children names that case.
inv_no_host() {
  inv_save_children "$1"
  m1_fail "hosts=0: no direct child of Chrome runs lba, see evidence/$1-children.txt"
}

# inv_gone waits up to $2 seconds for pid $1 to end. Signal 0 sends nothing.
inv_gone() {
  local end=$((SECONDS + $2))
  while kill -0 "$1" 2> /dev/null; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.2
  done
}

# jq -R damages a long line of multi-byte text (issue 61). It is safe in these two
# readers, because each server.log line is a short ASCII line: a test page URL and its
# headers. They use it to skip a line that is still being written.

# inv_headers prints the headers of the last request of one via value, or missing. A
# line that is still being written gets skipped.
inv_headers() {
  /usr/bin/jq -R -r -n --arg v "via=$1" '
    [inputs | fromjson? | select((.path // "") | endswith($v))] | last
    | if . == null then "missing"
      else "sfu=\(.sec_fetch_user),sfs=\(.sec_fetch_site),ref=\(.referer)" end' "$LBA_GATE_OUT/server.log"
}

# inv_wait_via waits for the server line of one via value.
inv_wait_via() {
  local end=$((SECONDS + INV_HOST_WAIT))
  until [ "$(inv_headers "$1")" != missing ]; do
    [ "$SECONDS" -lt "$end" ] || m1_fail "no server line for via=$1"
    sleep 1
  done
}

# inv_inners prints the innerHeight of each line of one run of viewport.html with the
# tab visible, in order. The load line of a background tab has another height.
inv_inners() {
  /usr/bin/jq -R -r -n --arg p "/204?page=viewport&run=$1&" '
    inputs | fromjson? | (.path // "") | select(startswith($p) and endswith("&vis=visible"))
    | capture("&inner=(?<n>[0-9]+)&").n' "$LBA_GATE_OUT/server.log"
}

# inv_history sets typed_type to the core type of the typed visit, the low byte of the
# stored transition, or to not measured with the reason. Chrome has ended, but a helper
# can hold the file for a moment, so a failed read gets a new try. The last error stays
# in evidence/history.err.
inv_history() {
  local value rc err end=$((SECONDS + INV_HOST_WAIT))
  err=$(inv_ev history.err)
  m1_scratch_file investigate Default/History
  if [ ! -f "$M1_FILE" ]; then
    inv_set typed_type "not measured: no file Default/History"
    return 0
  fi
  while :; do
    rc=0
    value=$("$INV_SQLITE" -readonly "$M1_FILE" \
      "select v.transition & 255 from visits v join urls u on v.url = u.id where u.url like '%via=typed' order by v.id desc limit 1" \
      2> "$err") || rc=$?
    [ "$rc" != 0 ] || break
    [ "$SECONDS" -lt "$end" ] || break
    sleep 1
  done
  if [ "$rc" != 0 ]; then
    inv_set typed_type "not measured: sqlite3 exited with $rc: $(head -n 1 "$err" | tr ';' ',')"
  else
    inv_set typed_type "${value:-not measured: History has no visit of via=typed}"
  fi
}

# inv_typed_tab shows that the typed keys landed in the scratch Chrome. The server line
# shows only that some browser made the request. uidrive reads the window of the
# recorded pid, so this cannot read another Chrome. The probe cannot do it, because
# tab_list gives only the tabs of its client, and a Chrome with no flags has no CDP.
# A prefetch can send a server line before the return key lands, so the page title of
# the front tab must show too.
inv_typed_tab() {
  local file url rc end=$((SECONDS + INV_HOST_WAIT))
  file=$(inv_ev nav-typed.ax)
  url=$(cc1_page 'text.html?via=typed')
  while :; do
    rc=0
    cc1_save_ax evidence/nav-typed || rc=$?
    if [ "$rc" = 0 ] && grep -F 'role=AXTextField' "$file" | grep -qF "${url#http://}\"" &&
      grep -F 'role=AXWebArea' "$file" | grep -qF 'AXTitle="LBA text"'; then
      inv_set typed_tab yes
      return 0
    fi
    [ "$SECONDS" -lt "$end" ] || break
    sleep 1
  done
  if [ "$rc" != 0 ]; then
    inv_set typed_tab "not measured: uidrive list exited with $rc"
    m1_fail "no read of the typed tab: uidrive list exited with $rc"
  fi
  inv_set typed_tab no
  m1_fail "the typed URL is in no tab of the scratch Chrome, see evidence/nav-typed.ax"
}

# inv_second runs one more Chrome process and keeps its result. A refused verb names
# the case, and so does a process that stayed, because its exit code shows nothing.
inv_second() {
  local name=$1 profile=$2 file
  file=$(inv_ev "$name.result")
  if ! m1_scratch second --profile "$profile" > "$file.tmp" 2> "$file.err"; then
    m1_fail "scratch second refused the case $name: $(cat "$file.err")"
  fi
  /usr/bin/jq -e '.stayed == false' "$file.tmp" > /dev/null 2>&1 ||
    m1_fail "the case $name: the process was still running at the limit: $(cat "$file.tmp")"
  mv -- "$file.tmp" "$file"
}

# inv_result prints one jq value of one result file, with no quotes around a string.
inv_result() { /usr/bin/jq -r "$2" "$(inv_ev "$1.result")"; }

# inv_output prints the output of a second process. No output is a result.
inv_output() { inv_result "$1" '.output | if . == "" then "no output" else . end'; }

# inv_windows sets one field to the count of on-screen windows of layer 0. The list also
# has each hidden window of the pid, and a tooltip or a bubble in another layer. A miss
# is a result, not a failure.
inv_windows() {
  local out rc=0
  out=$(cc2_ui windows 2>> "$LBA_GATE_OUT/uidrive.log") || rc=$?
  if [ "$rc" = 0 ]; then
    printf '%s\n' "$out" > "$(inv_ev "$1.txt")"
    inv_set "$1" "$(printf '%s\n' "$out" | grep -c 'layer=0 onscreen=true' || true)"
  else
    inv_set "$1" "not measured: uidrive windows exited with $rc"
  fi
}

# inv_bar_heights sets the height fields from the lines of one run. The bar opens and
# closes on a visible tab, so the first and last lines have no bar and must agree. If
# they differ, the tab came to the front while the bar was open, and the first line is
# not a height with no bar.
inv_bar_heights() {
  local run=$1 lines before after end
  lines=$(inv_inners "$run")
  before=$(printf '%s\n' "$lines" | head -n 1)
  after=$(printf '%s\n' "$lines" | sort -n | head -n 1)
  end=$(printf '%s\n' "$lines" | tail -n 1)
  [ -n "$before" ] || m1_fail "no visible lines for run $run in server.log"
  inv_set inner_end "$end"
  if [ "$after" = "$before" ] && [ "$after" = "$end" ]; then
    inv_set inner_after "not measured: each visible line is $after, so no line shows the bar"
    inv_set inner_before "not measured: no line shows the bar"
    inv_set inner_delta "not measured: no line shows the bar"
    return 0
  fi
  inv_set inner_after "$after"
  if [ "$before" = "$end" ]; then
    inv_set inner_before "$before"
    inv_set inner_delta $((before - after))
  else
    inv_set inner_before "not measured: the first visible line is $before, the last $end, the lowest $after"
    inv_set inner_delta "not measured: no height with no bar before the attach"
  fi
}

# inv_wait_visible waits for the first visible height of a run. The bar must open after
# it, or the first line is not a height with no bar.
inv_wait_visible() {
  local end=$((SECONDS + INV_HOST_WAIT))
  until [ -n "$(inv_inners "$1")" ] || [ "$SECONDS" -ge "$end" ]; do
    sleep 1
  done
}

# The bar gets its before value from viewport.html, which reports before the attach.
inv_debugger_bar() {
  local go1=$LBA_GATE_OUT/bar-1.go go2=$LBA_GATE_OUT/bar-2.go list text run=bar source=proof
  rm -f -- "$go1" "$go2"
  cc1_open
  list="{\"call\":\"tab_open\",\"args\":{\"url\":\"$(cc1_page 'viewport.html?run=bar')\"},\"timeout\":\"40s\",\"save\":\"tab\"},\
{\"wait_file\":\"$go1\",\"timeout\":\"120s\"},$CC1_TEXT,{\"wait_file\":\"$go2\",\"timeout\":\"120s\"},$CC2_STATUS,$CC1_TEXT"
  cc2_probe bar "$list" --profile Default
  cc2_want_step 1 '(.tab_id|type) == "number"' "tab_open"
  inv_front_tab
  inv_wait_visible bar
  : > "$go1"
  cc2_want_step 3 '.page.text|contains("LBA-VIEWPORT-MARKER")' "page_text"
  inv_part cc2_wait_button Cancel
  if [ "$INV_RC" != 0 ]; then
    cc1_save_ax evidence/bar-no-cancel || true
    m1_fail "no Cancel button, see evidence/bar-no-cancel.ax"
  fi
  cc1_dump evidence/bar-on
  cc1_shot evidence/bar-on
  cc2_ui windows > "$(inv_ev bar-windows.txt)" 2>> "$LBA_GATE_OUT/uidrive.log" || true
  text=$(grep -i debugging "$(inv_ev bar-on.ax)" | head -n 1 | sed 's/^\[[0-9]*\] //')
  inv_set bar_text "${text:-not measured: no line with debugging in evidence/bar-on.ax}"
  inv_set position "read evidence/bar-on.png"
  cc2_press Cancel
  sleep "$CC2_SETTLE"
  cc1_dump evidence/bar-off
  cc1_shot evidence/bar-off
  : > "$go2"
  cc2_want_step 5 '[.events[]?|select(.name == "debugger_detached")|.reason] | index("canceled_by_user") != null' "browser_status after Cancel"
  inv_set detach canceled_by_user
  cc2_want_step 6 '.code == "debugger_detached"' "page_text after Cancel"
  if grep -qi debugging "$(inv_ev bar-off.ax)"; then
    inv_set bar_after_cancel yes
  else
    inv_set bar_after_cancel no
  fi
  inv_set images evidence/bar-on.png,evidence/bar-off.png
  cc1_close
  if [ -z "$(inv_inners bar)" ]; then
    printf 'NOTE debugger-bar: no visible line, so the tab stayed in the back. A flagged run gives the height\n'
    inv_debug bar-height 60s
    run=bar-height
    source=flagged
  fi
  inv_bar_heights "$run"
  inv_set inner_source "$source"
  inv_done
}

# The verb refuses unless a recorded Chrome holds the scratch lock, so the process
# cannot reach the real Chrome.
inv_oi4_second_process() {
  cc1_open
  inv_windows windows_before
  inv_second oi4-open Default
  inv_set open_exit "$(inv_result oi4-open .exit_code)"
  inv_set open_output "$(inv_output oi4-open)"
  inv_second oi4-closed "Profile 1"
  inv_set closed_exit "$(inv_result oi4-closed .exit_code)"
  inv_set closed_output "$(inv_output oi4-closed)"
  sleep "$CC2_SETTLE" # The process ends before the new window opens.
  inv_windows windows_after
  m1_scratch stop
  if [ "$(inv_result oi4-open .lock_kept)" = true ] && [ "$(inv_result oi4-closed .lock_kept)" = true ]; then
    inv_set lock_kept yes
  else
    inv_set lock_kept no
  fi
  inv_done
}

# inv_wake_try presses one key and looks for a browser three times. The step that calls
# it owns the probe, so this one is a foreground list of its own.
inv_wake_try() {
  inv_key_front "$1" || printf 'NOTE oi5-wake: uidrive key %s failed\n' "$1"
  cc1_try_ready "oi5-$2" 3 --profile Default
}

# The launch is the first Chrome of this step, so it takes the pid with cc2_adopt.
# The probe goes on to the launch after a bad first status, and that Chrome needs a
# record too, or the stop of a failed step leaves it and each later item is refused.
inv_oi5_wake() {
  local code started block wake=none
  cc2_probe oi5 "$CC2_STATUS,$CC2_LAUNCH,$CC2_STATUS" --profile Default
  code=$(cc1_field oi5 1 .code | tr -d '"')
  inv_set status_before "$code"
  if [ "$code" != no_browser ]; then
    inv_part cc2_adopt
    m1_fail "browser_status before the launch gave $code"
  fi
  cc2_adopt
  block=$(cc1_block oi5 2)
  started=$(printf '%s\n' "$block" | /usr/bin/jq -c '.result.started // false')
  code=$(printf '%s\n' "$block" | /usr/bin/jq -r '.code // "none"')
  inv_set started "$started"
  if [ "$code" = none ] && [ "$started" = true ]; then
    wake=onStartup
  elif [ "$code" = extension_missing ]; then
    if inv_wake_try cmd+n first-window; then
      wake=first-window
    elif inv_wake_try cmd+t first-tab; then
      wake=first-tab
    fi
  else
    m1_fail "browser_launch gave $code and started $started"
  fi
  inv_wait_hosts 1
  inv_set host "$INV_HOSTS"
  inv_set wake "$wake"
  if [ "$wake" = none ]; then
    inv_set hello no
    m1_fail "no hello after the launch, a first window, or a first tab"
  fi
  inv_set hello yes
  cc1_close
  inv_done
}

# inv_code_nav names the method of navigate in the code now.
inv_code_nav() {
  local file=$M1_ROOT/extension/src/nav_method.ts
  if grep -qF '"Page.navigate"' "$file" && grep -qF 'transitionType: "typed"' "$file"; then
    printf 'page-navigate\n'
  elif grep -qF 'chrome.tabs.update(' "$file"; then
    printf 'tabs-update\n'
  else
    printf 'unknown\n'
  fi
}

# inv_nav_proof is the part of navigate-method on a Chrome with no flags: a url typed
# in the address bar, then a navigate of the product.
inv_nav_proof() {
  cc1_open
  inv_ui activate
  inv_wait_front
  inv_ui key cmd+l
  inv_ui type "$(cc1_page 'text.html?via=typed')"
  inv_ui key return
  inv_wait_via typed
  inv_typed_tab
  cc1_once nav-proof "$CC1_OPEN,$(cc1_nav "$(cc1_page 'text.html?via=page-navigate-proof')")" --profile Default
  cc1_want_once nav-proof 2 '.result.status == "complete"' "navigate in the proof part"
  sleep "$INV_HISTORY_WAIT" # Chrome writes History late.
  m1_scratch stop
}

# inv_set_line sets field $1 to the headers $2 of a server line of via=$3.
inv_set_line() {
  if [ "$2" = missing ]; then
    inv_set "$1" "not measured: no server line for via=$3"
  else
    inv_set "$1" "$2"
  fi
}

# inv_set_code sets the field code to the method $1, or ends the step if source file $2
# names none.
inv_set_code() {
  if [ "$1" = unknown ]; then
    inv_set code "not measured: no method in $2"
    m1_fail "no method in $2"
  fi
  inv_set code "$1"
}

# The rule of spec 18, item 9.3. A failed proof part leaves the flagged part, so the
# row keeps those values, and the checks after the fields decide the block.
inv_navigate_method() {
  local code why= typed proof flagged tabs pn winner diff=no effect tab=no
  code=$(inv_code_nav)
  inv_set_code "$code" extension/src/nav_method.ts
  inv_part inv_nav_proof
  if [ "$INV_RC" != 0 ]; then
    why=$(cat "$M1_NOTE")
    : > "$M1_NOTE"
    printf 'NOTE navigate-method: the proof part failed: %s\n' "$why"
    m1_scratch stop || true
  fi
  typed=$(inv_headers typed)
  if grep -qF 'typed_tab=yes; ' "$(inv_ev "$INV_ITEM.fields")"; then
    tab=yes
  fi
  if [ "$typed" != missing ] && [ "$tab" != yes ]; then
    inv_set typed "not measured: the server line of via=typed can be from a prefetch or another browser"
  else
    inv_set_line typed "$typed" typed
  fi
  inv_history
  inv_debug navigate-method 60s
  inv_take_record "$(inv_ev navigate-method.result)"
  proof=$(inv_headers page-navigate-proof)
  flagged=$(inv_headers page-navigate)
  tabs=$(inv_headers tabs-update)
  pn=$proof
  if [ "$proof" = missing ]; then
    pn=$flagged
    effect='not measured: no line from the proof part'
  elif [ "$flagged" = missing ]; then
    effect='not measured: no line from the flagged part'
  elif [ "$proof" = "$flagged" ]; then
    effect=no
  else
    effect=yes
  fi
  inv_set_line page_navigate "$pn" page-navigate
  inv_set_line tabs_update "$tabs" tabs-update
  inv_set flag_effect "$effect"
  [ "$typed" != missing ] || m1_fail "no server line for via=typed. ${why:-The proof part ended with no fault}"
  [ "$tab" = yes ] || m1_fail "${why:-no read of the typed tab}"
  [ "$pn" != missing ] || m1_fail "no server line for via=page-navigate"
  [ "$tabs" != missing ] || m1_fail "no server line for via=tabs-update"
  if [ "$typed" = "$pn" ] && [ "$typed" = "$tabs" ]; then
    winner=$code
  elif [ "$typed" = "$pn" ]; then
    winner=page-navigate
  elif [ "$typed" = "$tabs" ]; then
    winner=tabs-update
  else
    diff=yes
    case $tabs in
      sfu='?1',*) winner=tabs-update ;;
      *) winner=page-navigate ;;
    esac
  fi
  inv_set winner "$winner"
  inv_set diff_12_5 "$diff"
  [ "$winner" = "$code" ] || inv_defect "the code uses $code and the rule of spec 18, item 9.3 picks $winner"
  inv_done
}

# inv_code_text names the method of page_text in the code now.
inv_code_text() {
  local file=$M1_ROOT/extension/src/tools/pageText.ts
  if grep -qF "\"$CC1_AX_TREE\"" "$file"; then
    printf 'ax\n'
  elif grep -qF '"DOMSnapshot.captureSnapshot"' "$file"; then
    printf 'snapshot\n'
  else
    printf 'unknown\n'
  fi
}

# Fewer leaks plus lost markers win. On a tie the code method stays.
inv_page_text_method() {
  local code result ax snap winner real
  code=$(inv_code_text)
  inv_set_code "$code" extension/src/tools/pageText.ts
  inv_debug page-text-method 180s
  result=$(inv_ev page-text-method.result)
  inv_take_record "$result"
  ax=$(/usr/bin/jq -e --arg id "$INV_ITEM" '.records[$id] | .ax_leaks + .ax_lost | numbers' "$result") ||
    m1_fail "no AX counts in the result"
  snap=$(/usr/bin/jq -e --arg id "$INV_ITEM" '.records[$id] | .snap_leaks + .snap_lost | numbers' "$result") ||
    m1_fail "no snapshot counts in the result"
  winner=$code
  if [ "$ax" -lt "$snap" ]; then
    winner=ax
  elif [ "$snap" -lt "$ax" ]; then
    winner=snapshot
  fi
  inv_set winner "$winner"
  [ "$winner" = "$code" ] || inv_defect "the code uses $code and $winner has fewer leaks and lost markers"
  real=$(/usr/bin/jq -r --arg id "$INV_ITEM" '.records[$id].real_pages' "$result")
  [ "$real" = 3/3 ] || m1_fail "real_pages $real, want 3/3"
  inv_done
}

# The audit file of the whole run counts, so this runs after each other Chrome item.
inv_enable_column() {
  local audit=$LBA_TEST_ROOT/state/audit.jsonl copy=$LBA_GATE_OUT/audit.jsonl report rows unknown list
  report=$(inv_ev enable.txt)
  [ -x "$M1_BIN/investigate" ] || m1_fail "no tool $M1_BIN/investigate"
  list="$CC2_STATUS,$CC2_LAUNCH,$CC1_OPEN,$CC1_LIST,$(cc1_nav "$(cc1_page text.html)"),$(cc1_nav "$(cc1_page state.html)"),$(cc1_nav back),$CC1_TEXT,$(cc1_tab_call tab_close '"$tab.tab_id"')"
  cc1_open
  cc1_once inv-enable "$list" --profile Default --client-name inv-enable
  m1_scratch stop
  [ -f "$audit" ] || m1_fail "no file $audit"
  cp -- "$audit" "$copy"
  "$M1_BIN/investigate" enable "$copy" > "$report" 2> "$report.err" ||
    m1_fail "investigate enable: $(cat "$report.err")"
  rows=$(awk '/^tool=/ {
    tool = ""; cdp = ""; enable = ""
    for (i = 1; i <= NF; i++) {
      if ($i ~ /^tool=/) tool = substr($i, 6)
      if ($i ~ /^cdp=/) cdp = substr($i, 5)
      if ($i ~ /^enable=/) enable = substr($i, 8)
    }
    gsub(/,/, "+", cdp)
    printf "%s%s:%s:%s", sep, tool, (cdp == "" ? "-" : cdp), enable
    sep = ","
  }' "$report")
  unknown=$(awk '/^tool=/ && / enable=unknown / { printf "%s%s", sep, substr($1, 6); sep = "," }' "$report")
  inv_set rows "$rows"
  inv_set unknown "${unknown:-none}"
  inv_set note "browser_launch has no row in spec 18.1, a fixed fact and not a measure"
  inv_set file evidence/enable.txt
  [ -z "$unknown" ] || m1_fail "no known CDP list for $unknown"
  inv_done
}

# inv_report prints the value of key $3 on the line of $1 in report $2.
inv_report() {
  awk -v head="$1" -v key="$3=" 'index($0, head " ") == 1 {
    for (i = 1; i <= NF; i++) {
      if (index($i, key) == 1) print substr($i, length(key) + 1)
    }
  }' "$2"
}

# The tool makes its own root, so this needs no Chrome and leaves the run alone.
inv_tool_list_size() {
  local report on off note
  report=$(inv_ev toolsize.txt)
  [ -x "$M1_BIN/investigate" ] || m1_fail "no tool $M1_BIN/investigate"
  "$M1_BIN/investigate" toolsize --lba "$M1_BIN/lba" --probe "$M1_BIN/probe" > "$report" 2> "$report.err" ||
    m1_fail "investigate toolsize: $(cat "$report.err")"
  on='projection screenshot=on'
  off='projection screenshot=off'
  inv_set bytes "$(inv_report measured "$report" bytes)"
  inv_set tokens "$(inv_report measured "$report" tokens)"
  inv_set method bytes/4
  inv_set projection_on "$(inv_report "$on" "$report" tokens)"
  inv_set projection_off "$(inv_report "$off" "$report" tokens)"
  note=$(sed -n '/^REPORT/p' "$report") # The tool prints this line only over the budget.
  if [ -n "$note" ]; then
    inv_set over_budget yes
    printf 'NOTE %s\n' "$note"
  else
    inv_set over_budget no
  fi
  inv_done
}

# No tool call comes before the host, because that is what this item shows.
inv_onstartup_connect() {
  local begin=$SECONDS
  cc2_start Default
  inv_wait_hosts 1
  inv_set host "$INV_HOSTS"
  if [ "$INV_HOSTS" != 0 ]; then
    inv_set s_to_host $((SECONDS - begin))
  else
    inv_set s_to_host "not measured: no host came"
  fi
  inv_set first_tool none
  [ "$INV_HOSTS" != 0 ] || inv_no_host onstartup
  cc1_ready --profile Default
  inv_set hello yes
  m1_scratch stop
  inv_done
}

# The press takes the pid of the Chrome that this step started, through cc2_ui. The
# pid of the host only gets signal 0.
inv_quit_eof() {
  local go=$LBA_GATE_OUT/quit.go host how=menu begin code rc=0
  rm -f -- "$go"
  cc1_open
  inv_need_pid
  host=$(inv_hosts | head -n 1)
  [ -n "$host" ] || inv_no_host quit
  cc2_probe quit "$CC2_STATUS,{\"wait_file\":\"$go\",\"timeout\":\"120s\"},$CC2_STATUS" --profile Default
  cc2_want_step 1 '.code == null and .browser.name != null' "browser_status while Chrome runs"
  cc2_ui press --menu --name Quit >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  if [ "$rc" != 0 ] || ! inv_gone "$CC2_PID" "$INV_QUIT_WAIT"; then
    printf 'NOTE quit-eof: the menu press gave %s or Chrome stayed, so scratch stop ends it\n' "$rc"
    how=sigterm
    m1_scratch stop
  fi
  inv_set how "$how"
  begin=$SECONDS
  if inv_gone "$host" "$INV_HOST_WAIT"; then
    inv_set host_gone_s $((SECONDS - begin))
  else
    inv_set host_gone_s never
    inv_defect "the host stayed for $INV_HOST_WAIT s after the end of Chrome (spec 17.1, host duty 6)"
  fi
  : > "$go"
  code=$(cc1_field quit 3 .code | tr -d '"')
  inv_set daemon_after "$code"
  [ "$code" = no_browser ] || m1_fail "browser_status after the end of Chrome gave $code"
  cc1_close
  inv_done
}

# It reads the results of oi4-second-process, so it starts no Chrome.
inv_singleton_exit() {
  local open closed nonzero=no
  if [ ! -s "$(inv_ev oi4-open.result)" ] || [ ! -s "$(inv_ev oi4-closed.result)" ]; then
    m1_fail "no result from oi4-second-process"
  fi
  open=$(inv_result oi4-open .exit_code)
  closed=$(inv_result oi4-closed .exit_code)
  inv_set open_exit "$open"
  inv_set closed_exit "$closed"
  if [ "$open" != 0 ] || [ "$closed" != 0 ]; then
    nonzero=yes
  fi
  inv_set nonzero "$nonzero"
  inv_set message "$(inv_output oi4-open)"
  inv_done
}

inv_host_per_profile() {
  local one=no
  cc1_open
  inv_second hosts-second "Profile 1"
  inv_wait_hosts 2
  inv_set profiles 2
  inv_set hosts "$INV_HOSTS"
  [ "$INV_HOSTS" != 0 ] || inv_no_host hosts
  [ "$INV_HOSTS" != 2 ] || one=yes
  inv_set one_per_profile "$one"
  m1_scratch stop
  inv_done
}

# Chrome writes the file at its end, so the read comes after the stop. A missing
# key prints as null, which is a result.
inv_last_active_profiles() {
  cc1_open
  inv_second profiles-second "Profile 1"
  sleep "$CC2_SETTLE"
  m1_scratch stop
  m1_scratch_file investigate "Local State"
  [ -f "$M1_FILE" ] || m1_fail "no file Local State in the scratch home"
  /usr/bin/jq -e . "$M1_FILE" > /dev/null 2>&1 || m1_fail "Local State is not JSON"
  inv_set last_used "$(/usr/bin/jq -c .profile.last_used "$M1_FILE")"
  inv_set last_active_profiles "$(/usr/bin/jq -c .profile.last_active_profiles "$M1_FILE")"
  inv_set info_cache "$(/usr/bin/jq -c '.profile.info_cache | if . == null then null else keys end' "$M1_FILE")"
  inv_done
}

inv_steps() {
  local id kind title fn
  [ "$M1_DRY" = 1 ] || inv_start
  m1_step INV-BIND "A record exists for the items that name a profile" cc1_bind
  for id in $(inv_ids); do
    kind=$(inv_field "$id" 2)
    title=$(inv_field "$id" 4)
    fn=inv_$(printf '%s' "$id" | tr - _)
    if [ "$kind" = debug ] && ! declare -F "$fn" > /dev/null; then
      fn=inv_debug_item
    fi
    INV_ITEM=$id
    m1_step "$id" "[$kind] $title" "$fn"
  done
}

case ${1:-} in
  --snippets)
    if [ $# != 2 ]; then
      printf 'usage: %s --snippets <dir>\n' "$0" >&2
      exit 2
    fi
    inv_snippets "$2"
    exit 0
    ;;
esac

m1_main "$@"

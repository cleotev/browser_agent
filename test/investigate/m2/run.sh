#!/bin/bash
# The M2.1 investigation kit (#123): items I1 to I12 of spec 17.3, "Investigation", on a
# scratch Chrome, and no person acts (spec 17.1, "Gate runs"). README.md in this folder
# has the items, the record form, the shell help, and the snippets.
#
# Usage: test/investigate/m2/run.sh [--dry-run]
#        test/investigate/m2/run.sh --snippets <dir>
#
# --dry-run prints the prerequisites and each step, checks README.md, and touches no
# tool. --snippets writes each snippet of the README to <dir>/<name>.js, and touches no
# tool. A real run starts Chrome, and make investigate-m2 is the way to it.
#
# This is the section inv2 of the frame in test/acceptance/m1_chrome.sh, so all safety
# code stays there: the one uidrive caller, the pid rule, soft steps, END, and the lock
# read. Each item is one m1_step with M1_SOFT on: a blocked item stops its Chrome, writes
# a failed row, and the run goes on. The M1 kit (test/investigate/run.sh) does not change
# for M2.1 and runs m1_main when sourced, so its README check has a copy here.
#
# M1_BIN     As in m1_chrome.sh.
# INV2_POLL  The seconds between two reads of the server log for a request of a snippet.
# INV2_ONLY  The ids of the items to run, split by spaces, for a rerun of some items.
#            Each other item gets a failed row that says it did not run. Empty runs all.
#
# Bash 3.2: no associative arrays, and no empty arrays under set -u.

. "$(dirname "$0")/../../acceptance/m1_chrome.sh"

M1_SECTIONS=inv2
M1_SOFT=1 # A blocked item must not stop the others.
M1_NOTE_MAX=4000

INV2_README=$M1_ROOT/test/investigate/m2/README.md
INV2_SEAM=$M1_ROOT/test/investigate/m2/seam.js
INV2_POLL=${INV2_POLL:-0.3}
INV2_ONLY=${INV2_ONLY:-}
INV2_ITEM= # The item of the step that runs.
INV2_STARTED=0

# The one list of items, in run order: id|kind|snippet|limit in seconds|owner|title. The
# limit is that of the evaluate in scratch debug, above the limit of inv.item in the
# snippet. The owner is the issue that owns the defaults of the item (#123).
INV2_ITEMS='I1|debug+ui|i1|240|#131|Input to a background tab, a covered window, and a native menu
I2|debug|i2|240|#135|Dialogs: replies, reports, frames, beforeunload, and Stop
I3|debug|i3|150|#129|Frames, nested frames, and shadow roots
I4|debug|i4|90|#131|The point of DOM.getNodeForLocation on a scrolled page
I5|debug|i5|90|#131|isTrusted of CDP mouse and key events
I6|debug|i6|120|#133|DOM.describeNode with no DOM.enable
I7|debug+ui|i7|180|#134|A drag with mouse events only
I8|debug+ui|i8|150|#134|Type-ahead on a select
I9|debug|i9|90|#133|macOS chords with commands
I10|debug+ui|i10|180|#136|Opener, groups, and focus of new tabs and popups
I11|debug+ui|i11|180|#138|The stop-agent shortcut and the toolbar menu
I12|debug|i12|120|#126|A page-visible trace of Page.enable, and the enable column'

# inv2_column prints column $1 of each item.
inv2_column() { printf '%s\n' "$INV2_ITEMS" | cut -d'|' -f"$1"; }

inv2_ids() { inv2_column 1; }

# inv2_field prints column $2 of item $1.
inv2_field() { printf '%s\n' "$INV2_ITEMS" | awk -F'|' -v id="$1" -v n="$2" '$1 == id { print $n }'; }

# inv2_fences prints the name of each snippet fence of the README.
inv2_fences() { sed -n 's/^```js snippet=//p' "$INV2_README"; }

# inv2_spec prints the Spec column of item $1, from its one record line.
inv2_spec() { awk -F ' [|] ' -v p="Record: \`$1\`" '$1 == p { print $2 }' "$INV2_README"; }

# inv2_keys prints the keys of the record line of item $1, one on each line.
inv2_keys() {
  awk -F ' [|] ' -v p="Record: \`$1\`" '
    $1 == p { n = split($3, f, "; "); for (i = 1; i <= n; i++) { sub(/=.*/, "", f[i]); print f[i] } }
  ' "$INV2_README"
}

# inv2_count counts the README lines that start with $1.
inv2_count() { awk -v p="$1" 'index($0, p) == 1 { n++ } END { print n + 0 }' "$INV2_README"; }

# inv2_shape prints the name of each fence that breaks the shape rule. Runtime.evaluate
# refuses a top-level return, and node --check passes it in a .js file.
inv2_shape() {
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
  ' "$INV2_README"
}

# inv2_check_readme lists every fault at once, so one run shows them all.
inv2_check_readme() {
  local faults= ids id n name fences
  [ -f "$INV2_README" ] || m1_fail "no file $INV2_README"
  ids=$(inv2_ids)
  for id in $ids; do
    n=$(inv2_count "## \`$id\`:")
    [ "$n" = 1 ] || faults="$faults; $n sections for $id"
    n=$(inv2_count "Record: \`$id\` | ")
    [ "$n" = 1 ] || faults="$faults; $n record lines for $id"
  done
  for id in $(sed -n 's/^Record: `\([^`]*\)`.*/\1/p' "$INV2_README"); do
    printf '%s\n' "$ids" | grep -qxF -- "$id" || faults="$faults; record line with unknown id $id"
  done
  fences=$(inv2_fences)
  for name in prelude $(inv2_column 3 | sort -u); do
    n=$(printf '%s\n' "$fences" | grep -cx -- "$name" || true)
    [ "$n" != 0 ] || faults="$faults; no fence for snippet $name"
    [ "$n" -le 1 ] || faults="$faults; $n fences for snippet $name"
  done
  for name in $fences; do
    { printf 'prelude\n'; inv2_column 3; } | grep -qxF -- "$name" || faults="$faults; fence $name has no user"
  done
  for name in $(inv2_shape); do
    faults="$faults; fence $name breaks the shape rule"
  done
  [ -z "$faults" ] || m1_fail "README:${faults#;}"
}

inv2_prereqs() {
  printf 'PREREQ tool rsync: for the test copy of the extension\n'
  printf 'PREREQ seam: %s, for the test copy\n' "$INV2_SEAM"
  printf 'PREREQ network: https://example.com/ for the frame of frame_foreign, which no item reads\n'
  [ -f "$INV2_SEAM" ] || m1_fail "no file $INV2_SEAM"
  inv2_check_readme
  # A wrong id would skip every item, and the run would pass with no item run.
  local id
  for id in $INV2_ONLY; do
    inv2_ids | grep -qxF -- "$id" || m1_fail "INV2_ONLY names no item $id"
  done
}

# inv2_snippets writes each fence of the README to its own file.
inv2_snippets() {
  mkdir -p -- "$1"
  awk -v dir="$1" '
    /^```js snippet=/ { file = dir "/" substr($0, 15) ".js"; printf "" > file; next }
    file != "" && /^```$/ { close(file); file = ""; next }
    file != "" { print > file }
  ' "$INV2_README"
}

# inv2_ev prints the path of one evidence file.
inv2_ev() { printf '%s/evidence/%s' "$LBA_GATE_OUT" "$1"; }

# inv2_set adds one field to the record of the item. The step is a subshell and a failed
# step keeps its fields, so they live in a file. A row holds no guess, so an empty value
# says that it has no measure.
inv2_set() { printf '%s=%s; ' "$1" "${2:-not measured: no value}" >> "$(inv2_ev "$INV2_ITEM.fields")"; }

# inv2_fields prints the fields of item $1 as one line, whatever newlines a value holds.
inv2_fields() {
  local file
  file=$(inv2_ev "$1.fields")
  [ -s "$file" ] || return 0
  tr '\n' ' ' < "$file" | sed 's/; *$//'
}

# The rows go to records-m2.rows as the items end, and m1_at_exit writes records-m2.md:
# the table, then the line of END, so the table has one row for each item and no other.
m1_row() {
  local id=$1 status=verified text=$3 kind spec
  if [ "$id" = END ]; then
    printf 'END %s: %s\n' "$2" "$(m1_scrub "$text")" > "$LBA_GATE_OUT/records-m2.end"
    return 0
  fi
  if [ "$2" != PASS ]; then
    status=failed
    text=$(m1_scrub "BLOCKED: ${text%.}. $(inv2_fields "$id")")
  elif [ -e "$(inv2_ev "$id.failed")" ]; then
    status=failed
  fi
  kind=$(inv2_field "$id" 2)
  spec=$(inv2_spec "$id")
  printf '| %s | %s | %s | %s | %s | %s | %s |\n' \
    "$(date +%F)" "$M1_CHROME_VERSION" "$id" "${kind:--}" "${spec:--}" "$status" "$text" >> "$LBA_GATE_OUT/records-m2.rows"
}

# m1_at_exit replaces the hook of the frame. An item with no row gets a failed row, so a
# run that stopped early still shows each item.
m1_at_exit() {
  local id rows file
  cc2_server_stop
  [ -d "${LBA_GATE_OUT:-}" ] || return 0
  [ "$INV2_STARTED" = 1 ] || return 0
  rows=$LBA_GATE_OUT/records-m2.rows
  file=$LBA_GATE_OUT/records-m2.md
  for id in $(inv2_ids); do
    grep -qsF "| $id |" "$rows" && continue
    if inv2_skipped "$id"; then
      m1_row "$id" FAIL "not run: INV2_ONLY is $INV2_ONLY"
    else
      m1_row "$id" FAIL "the run stopped before this item"
    fi
  done
  {
    printf '| Date | Chrome | ID | Kind | Spec | Status | Record |\n|---|---|---|---|---|---|---|\n'
    cat -- "$rows"
    printf '\n'
    if [ -s "$LBA_GATE_OUT/records-m2.end" ]; then
      cat -- "$LBA_GATE_OUT/records-m2.end"
    else
      printf 'END: it did not run.\n'
    fi
  } > "$file"
  printf 'RECORDS %s\n' "$file"
}

# inv2_copy makes the test copy of README.md, "The test copy": the seam goes first in the
# worker, and the manifest gets the stop-agent command, two permissions, and the server.
inv2_copy() {
  local dest=$1 tmp
  cp -- "$INV2_SEAM" "$dest/dist/inv_seam.js" || return 1
  tmp=$dest/dist/worker.js.inv
  { printf 'import "./inv_seam.js";\n' && cat "$dest/dist/worker.js"; } > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/dist/worker.js" || return 1
  tmp=$dest/manifest.json.inv
  /usr/bin/jq '
    .permissions = ((.permissions // []) + ["contextMenus", "webNavigation"] | unique)
    | .host_permissions = ["http://127.0.0.1/*", "http://localhost/*"]
    | .commands = {"stop-agent": {"suggested_key": {"default": "Alt+Shift+S", "mac": "MacCtrl+Shift+S"}, "description": "Stop agent"}}
  ' "$dest/manifest.json" > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/manifest.json"
}

# inv2_server serves a copy of test/pages, so the shell help can add its answers in inv/
# with no write to the repository. It parses the first listening line: the second is the
# listener on [::1], on the same port.
inv2_server() {
  local err=$LBA_GATE_OUT/server.err pages=$LBA_GATE_OUT/pages n=0
  rm -rf -- "$pages"
  mkdir -p -- "$pages"
  rsync -a "$M1_ROOT/test/pages/" "$pages/" || m1_fail "no copy of test/pages in $pages"
  mkdir -p -- "$pages/inv"
  : > "$LBA_GATE_OUT/server.log" # The server appends, and a request of an earlier run must not count.
  "$M1_BIN/server" --addr 127.0.0.1:0 --pages "$pages" --log "$LBA_GATE_OUT/server.log" \
    < /dev/null > /dev/null 2> "$err" &
  CC2_SERVER_PID=$!
  while [ -z "$CC2_PORT" ]; do
    [ "$n" -lt 100 ] || m1_fail "no port in $err"
    sleep 0.1
    n=$((n + 1))
    CC2_PORT=$(sed -n 's|^listening on http://127\.0\.0\.1:\([0-9][0-9]*\)$|\1|p' "$err" | head -n 1)
  done
}

# cc2_prepare replaces the prepare of the frame: one setup of the test copy, the pin of
# its toolbar button for I11, and the server. m1_main runs it in the main shell, so the
# export lines stay for each step.
cc2_prepare() {
  local exports dest
  exports=$(m1_scratch prepare) || m1_fail "scratch prepare failed"
  eval "$exports"
  : "${LBA_TEST_CHROME_HOME:?}" "${LBA_TEST_ROOT:?}" "${LBA_GATE_OUT:?}"
  dest=$LBA_GATE_OUT/ext-inv
  rm -rf -- "$dest"
  rsync -a --exclude=/node_modules "$M1_ROOT/extension/" "$dest/" || m1_fail "no copy of the extension in $dest"
  inv2_copy "$dest" || m1_fail "no test copy in $dest"
  CC2_EXT_ID=$(m1_scratch setup --ext "$dest") || m1_fail "scratch setup failed for the test copy"
  [ -n "$CC2_EXT_ID" ] || m1_fail "scratch setup gave no extension ID"
  cc1_pin
  "$M1_BIN/lba" register || m1_fail "lba register failed"
  inv2_server
}

# inv2_start clears what an earlier run left, so no old row, answer, or result counts.
inv2_start() {
  local dir=$LBA_GATE_OUT/snippets
  rm -f -- "$LBA_GATE_OUT/records-m2.md" "$LBA_GATE_OUT/records-m2.rows" "$LBA_GATE_OUT/records-m2.end"
  rm -rf -- "$LBA_GATE_OUT/evidence" "$dir"
  mkdir -- "$LBA_GATE_OUT/evidence"
  INV2_STARTED=1
  inv2_snippets "$dir"
  # -i '' is the form of BSD sed, and a GNU sed can come first in PATH.
  /usr/bin/sed -i '' -e "s|__LBA_BASE__|http://127.0.0.1:$CC2_PORT|g" "$dir"/*.js
}

# === The shell help (README.md, "Shell help") ===

# inv2_wants prints each request of a snippet in the server log as <item>-<n> <action>.
# The path is a query that the snippet wrote, so each value is parsed and checked later.
inv2_wants() {
  /usr/bin/jq -R -r -n '
    inputs | fromjson? | (.path // "") | select(startswith("/204?page=inv&ev=want&"))
    | ltrimstr("/204?") | split("&") | map(split("=") | {key: .[0], value: (.[1] // "")}) | from_entries
    | "\(.id // "")-\(.n // "") \(.v // "")"' "$LBA_GATE_OUT/server.log" 2> /dev/null || true
}

# inv2_answer writes the answer of request $1 from the key and value pairs that follow.
# The move makes the file whole when the snippet reads it.
inv2_answer() {
  local key=$1 file tmp
  shift
  file=$LBA_GATE_OUT/pages/inv/$key.json
  tmp=$LBA_GATE_OUT/pages/inv/.$key.tmp
  /usr/bin/jq -n -c '$ARGS.positional as $a | [range(0; $a | length; 2) | {key: $a[.], value: $a[. + 1]}] | from_entries' \
    --args "$@" > "$tmp"
  mv -f -- "$tmp" "$file"
  printf '%s %s\n' "$key" "$(cat -- "$file")" >> "$(inv2_ev wants.log)"
}

# inv2_pid takes the pid of the debug Chrome from scratch pid: the process that holds the
# lock of the scratch home, so never the user's Chrome. cc2_take_pid stays the one place
# that sets CC2_PID.
inv2_pid() {
  local out
  out=$(m1_scratch pid 2> /dev/null) || return 1
  case $out in '' | 0* | *[!0-9]*) return 1 ;; esac
  cc2_take_pid "$out"
}

# inv2_ui runs one uidrive call with its output in the log, and returns its exit code.
inv2_ui() { cc2_ui "$@" >> "$LBA_GATE_OUT/uidrive.log" 2>&1; }

# inv2_seen reads one select in the whole tree of the debug Chrome: yes, no, or not
# measured. A no match on a tree of CC1_DARK_ROWS nodes or less read no window.
inv2_seen() {
  local stem=$1 file err rc=0 nodes
  shift
  file=$(inv2_ev "$stem.ax")
  err=$file.err
  cc2_ui list "$@" > "$file" 2> "$err" || rc=$?
  cat -- "$err" >> "$LBA_GATE_OUT/uidrive.log"
  case $rc in
    0) printf 'yes' ;;
    4)
      nodes=$(sed -n 's/^uidrive: no match in \([0-9][0-9]*\) nodes$/\1/p' "$err")
      if [ -n "$nodes" ] && [ "$nodes" -gt "$CC1_DARK_ROWS" ]; then
        printf 'no'
      else
        printf 'not measured: a dark tree'
      fi
      ;;
    *) printf 'not measured: uidrive list exited with %s' "$rc" ;;
  esac
}

# inv2_key activates the debug Chrome and sends one key. A refused activate is no
# failure here: the key has its own guards, and they decide (cc2_activate).
inv2_key() {
  local rc=0
  cc2_activate || rc=$?
  [ "$rc" != 0 ] || inv2_ui key "$2" || rc=$?
  inv2_answer "$1" rc "$rc"
}

# inv2_cursor puts the cursor of the system over the page with one click at the bottom
# middle of the front window, in window points. That is the body of each page here. With
# --right it is a right click, the control of the native menu of I1.
inv2_cursor() {
  local rc=0 row w h
  cc2_activate || rc=$?
  row=$(cc2_ui windows 2>> "$LBA_GATE_OUT/uidrive.log" | grep -m 1 'layer=0 onscreen=true') || row=
  w=$(printf '%s\n' "$row" | sed -n 's/.* w=\([0-9][0-9]*\).*/\1/p')
  h=$(printf '%s\n' "$row" | sed -n 's/.* h=\([0-9][0-9]*\).*/\1/p')
  if [ -z "$w" ] || [ -z "$h" ]; then
    inv2_answer "$1" rc "no window"
    return 0
  fi
  [ "$rc" != 0 ] || inv2_ui click "$((w / 2))" "$((h - 60))" ${2:+"$2"} || rc=$?
  inv2_answer "$1" rc "$rc"
}

# inv2_windows lists the windows of the debug Chrome. A drag image of the system shows as
# a window above layer 0.
inv2_windows() {
  local file rc=0 rows above
  file=$(inv2_ev "$1-windows.txt")
  cc2_ui windows > "$file" 2>> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  rows=$(grep -c 'onscreen=true' "$file" || true)
  above=$(grep 'onscreen=true' "$file" | grep -vc 'layer=0 ' || true)
  inv2_answer "$1" rc "$rc" rows "$rows" above "$above"
}

# inv2_action_menu opens the menu of the toolbar button. AXShowMenu prints AXError -25204
# and the menu opens all the same (test/gate/README.md, "A press is no proof"), so only a
# read of the item counts.
inv2_action_menu() {
  local rc=0 item
  # Each window has the button, and the window of the snippet is in front, so its match
  # comes first in the list, as cc2_act takes it.
  inv2_ui press --role AXPopUpButton --name "Local Browser Agent" --action AXShowMenu || rc=$?
  if [ "$rc" = 5 ]; then
    rc=0
    inv2_ui press --role AXPopUpButton --name "Local Browser Agent" --action AXShowMenu --index 0 || rc=$?
  fi
  sleep 1
  item=$(inv2_seen "$1-menu" --role AXMenuItem --name "Stop agent")
  [ "$item" = yes ] || cc1_save_ax "evidence/$1-no-item" || true
  inv2_answer "$1" rc "$rc" item "$item"
}

# inv2_act does one request. The key and the action come from the server log, so both are
# checked, and an unknown action gets rc=refused.
inv2_act() {
  local key=$1 action=$2 rc=0
  case $key in I[0-9]*-[0-9]*) ;; *) return 0 ;; esac
  case $key in *[!A-Za-z0-9-]*) return 0 ;; esac
  if ! inv2_pid; then
    inv2_answer "$key" rc "no pid"
    return 0
  fi
  case $action in
    menu-read) inv2_answer "$key" rc 0 menu "$(inv2_seen "$key" --role AXMenu)" ;;
    escape) inv2_key "$key" escape ;;
    cmd-t) inv2_key "$key" cmd+t ;;
    stop-key) inv2_key "$key" ctrl+shift+s ;;
    cursor) inv2_cursor "$key" ;;
    right-click) inv2_cursor "$key" --right ;;
    windows) inv2_windows "$key" ;;
    action-menu) inv2_action_menu "$key" ;;
    stop-item)
      inv2_ui press --role AXMenuItem --name "Stop agent" || rc=$?
      inv2_answer "$key" rc "$rc"
      ;;
    *) inv2_answer "$key" rc refused ;;
  esac
}

# inv2_serve answers each new request of the item that runs until the debug run $1 ends.
# It reads the state of the run before the log, so a request of the last moment gets one
# more read. The log holds the requests of the earlier items too, and those get nothing.
inv2_serve() {
  local seen= key action alive
  while :; do
    alive=1
    kill -0 "$1" 2> /dev/null || alive=0
    while read -r key action; do
      [ -n "$key" ] || continue
      case $key in "$INV2_ITEM"-*) ;; *) continue ;; esac
      case " $seen " in *" $key "*) continue ;; esac
      seen="$seen $key"
      inv2_act "$key" "$action" < /dev/null
    done << EOF
$(inv2_wants)
EOF
    [ "$alive" = 1 ] || return 0
    sleep "$INV2_POLL"
  done
}

# inv2_debug runs one snippet in its own flagged Chrome, in the background, and serves
# its requests. An evaluate past the limit is a transport error that ends that Chrome, so
# each item gets its own run, and a late one costs no other.
inv2_debug() {
  local name=$1 limit=$2 dir=$LBA_GATE_OUT/snippets lines why line bg rc=0
  lines=$(inv2_ev "$name.lines")
  m1_scratch debug --timeout "$limit" --profile Default "$dir/prelude.js" "$dir/$name.js" \
    > "$lines" 2> "$lines.err" &
  bg=$!
  # Only a debug+ui item asks for shell help, and a test holds the kind to the snippet.
  [ "$(inv2_field "$INV2_ITEM" 2)" != debug+ui ] || inv2_serve "$bg"
  wait "$bg" || rc=$?
  why=$(/usr/bin/jq -r 'select(.exception != null) | .exception' "$lines" 2> /dev/null | head -n 1)
  [ -z "$why" ] || m1_fail "snippet $name threw: $why"
  line=$(/usr/bin/jq -c --arg f "$dir/$name.js" 'select(.file == $f)' "$lines" 2> /dev/null) || line=
  [ -n "$line" ] || m1_fail "scratch debug exited with $rc and no line for $name: $(head -c 300 "$lines.err")"
  if ! printf '%s\n' "$line" | /usr/bin/jq -e '.value.ok == true' > /dev/null 2>&1; then
    m1_fail "snippet $name: $(printf '%s\n' "$line" | /usr/bin/jq -c '[.value.error, .value.log]')"
  fi
  printf '%s\n' "$line" | /usr/bin/jq -c .value > "$(inv2_ev "$name.result")"
}

# inv2_take adds the record of the item from its result. A key of the record line that the
# snippet left out says not measured, so a row never loses a field. A failed check is a
# finding, not a failure: the row keeps it with FAIL and the owner, and the status file
# makes the row failed.
inv2_take() {
  local result=$1 fails owner keys
  /usr/bin/jq -e --arg id "$INV2_ITEM" '.records[$id] | type == "object"' "$result" > /dev/null 2>&1 ||
    m1_fail "no record for $INV2_ITEM in ${result##*/}"
  keys=$(inv2_keys "$INV2_ITEM" | /usr/bin/jq -R -s -c 'split("\n") | map(select(. != ""))')
  /usr/bin/jq -j --arg id "$INV2_ITEM" --argjson keys "$keys" '
    .records[$id] as $r
    | ($r | to_entries[] | "\(.key)=\(.value | if . == null then "not measured: the snippet gave null" elif type == "string" then . else tojson end); "),
      ($keys[] | select(. as $k | $r | has($k) | not) | "\(.)=not measured: the snippet gave no value; ")' \
    "$result" >> "$(inv2_ev "$INV2_ITEM.fields")"
  fails=$(/usr/bin/jq -r --arg id "$INV2_ITEM" '(.fails // {})[$id] // [] | join(" / ")' "$result")
  [ -n "$fails" ] || return 0
  owner=$(inv2_field "$INV2_ITEM" 5)
  inv2_set FAIL "$fails"
  inv2_set owner "$owner"
  : > "$(inv2_ev "$INV2_ITEM.failed")"
  printf 'NOTE FAIL %s (%s): %s\n' "$INV2_ITEM" "$owner" "$fails"
}

# inv2_d4 is the stop rule of D4 (spec 17.3, Click, item 1).
inv2_d4() {
  [ "$INV2_ITEM" = I1 ] || return 0
  grep -qF 'b_background=no; ' "$(inv2_ev I1.fields)" || return 0
  inv2_set D4_STOP yes
  printf 'NOTE D4-STOP: input does not reach a tab in the back under option (b). The plan stops and asks the person (spec 17.3, Click, item 1)\n'
}

inv2_item() {
  local name limit
  name=$(inv2_field "$INV2_ITEM" 3)
  limit=$(inv2_field "$INV2_ITEM" 4)
  inv2_debug "$name" "${limit}s"
  inv2_take "$(inv2_ev "$name.result")"
  inv2_d4
  m1_note "$(inv2_fields "$INV2_ITEM")"
}

# inv2_skipped is true for an item that INV2_ONLY leaves out.
inv2_skipped() {
  [ -n "$INV2_ONLY" ] || return 1
  case " $INV2_ONLY " in *" $1 "*) return 1 ;; esac
  return 0
}

inv2_steps() {
  local id
  [ "$M1_DRY" = 1 ] || inv2_start
  for id in $(inv2_ids); do
    inv2_skipped "$id" && continue
    INV2_ITEM=$id
    m1_step "$id" "[$(inv2_field "$id" 2)] $(inv2_field "$id" 6)" inv2_item
  done
}

case ${1:-} in
  --snippets)
    if [ $# != 2 ]; then
      printf 'usage: %s --snippets <dir>\n' "$0" >&2
      exit 2
    fi
    inv2_snippets "$2"
    exit 0
    ;;
esac

m1_main "$@"

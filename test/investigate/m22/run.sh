#!/bin/bash
# The M2.2 investigation kit (#244): rows J1 to J12 of spec 17.4 on a scratch Chrome
# beside the real Chrome, and no person acts (spec 17.1, "Gate runs"). README.md in this
# folder has the rows, the record form, the shell help, and the snippets.
#
# Usage: test/investigate/m22/run.sh [--dry-run]
#        test/investigate/m22/run.sh --snippets <dir>
#
# --dry-run prints the prerequisites and each row, checks README.md and the files of the
# kit, runs node --check on each snippet and on the boot file when node is on the PATH,
# and touches no tool. --snippets writes each snippet of the README to <dir>/<name>.js,
# and touches no tool. A real run starts Chrome, and make investigate-m22 is the way to it.
#
# This is the section inv22 of the frame in test/acceptance/m1_chrome.sh, on the model of
# test/investigate/m2/run.sh, so all safety code stays there: the one uidrive caller, the
# pid rule, soft steps, END, and the lock read. Each row is one m1_step with M1_SOFT on: a
# blocked row stops its Chrome, writes a failed row, and the run goes on.
#
# A row has steps. A start step writes the plan file, starts a normal scratch Chrome
# (scratch start), where the boot file of the test copy runs the part of the row and
# posts its result, serves the shell help, and stops that Chrome. A debug step runs a
# snippet in a flagged Chrome (scratch debug), as in M2.1.
#
# M1_BIN      As in m1_chrome.sh.
# INV22_POLL  The seconds between two reads of the server log.
# INV22_ONLY  The ids of the rows to run, split by spaces, for a rerun of some rows. Each
#             other row gets a failed row that says it did not run. Empty runs all. J1 and
#             J2 need J3 in the same run, and J4 too (README.md, "Download safety").
#
# Bash 3.2: no associative arrays, and no empty arrays under set -u.

. "$(dirname "$0")/../../acceptance/m1_chrome.sh"

M1_SECTIONS=inv22
M1_SOFT=1 # A blocked row must not stop the others.
M1_NOTE_MAX=12000

INV22_DIR=$M1_ROOT/test/investigate/m22
INV22_README=$INV22_DIR/README.md
INV22_POLL=${INV22_POLL:-0.3}
INV22_ONLY=${INV22_ONLY:-}
INV22_ITEM= # The row of the step that runs.
INV22_KIND= # start or debug, for the step that runs.
INV22_RUN=  # The run id of the plan that runs.
INV22_NONCE=
INV22_LOG_FROM=0
INV22_STARTED=0
# The permissions that the test copy adds where the manifest lacks them. #253, #254, and
# #260 add them to the product.
INV22_PERMS='["downloads", "notifications", "declarativeNetRequest"]'
# The one host of the test copy: the page server. localhost stays out, so a block rule of
# J5 has no host permission for the host that it blocks.
INV22_HOST='http://127.0.0.1/*'
# A 48 by 48 PNG of one color, the icon of the notification of J7.
INV22_ICON='iVBORw0KGgoAAAANSUhEUgAAADAAAAAwCAYAAABXAvmHAAAARElEQVR42u3PQREAAAQAMDnUVFoLKvi622MBFlk9n4WAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAwNUCSt0VSwT9lZgAAAAASUVORK5CYII='

# The one list of rows, in run order: id|kind|steps|limit in seconds|owner|title. A step
# is s:<part> (a part of the start fence of the row, in a new normal Chrome that the step
# stops), s:<part>+ (the same, and the Chrome keeps running), o:<part> (a part on the
# Chrome that keeps running, after a new window from scratch second, and then the stop),
# or d:<fence> (a debug fence). The limit holds for each step. J3 runs first: the download safety rule of README.md needs
# its record before J1, J2, and J4. The owner is the issue that owns the defaults of the
# row (#244).
INV22_ITEMS='J3|start+debug|s:path,s:after,d:j3_debug|150|#260|The download folder, and a paused item at a quit
J1|start|s:main|280|#260|The download hold: pause in onCreated, and a late suggest
J2|start+ui|s:main|240|#260|The source tab of a download
J4|debug|d:j4|90|#260|Page.setDownloadBehavior through chrome.debugger
J5|start|s:main|360|#253|Block rules for a navigation that no call names
J6|debug|d:j6|150|#255|The form of a button from one DOMSnapshot.captureSnapshot
J7|start+ui|s:main|90|#254|chrome.notifications
J8|start|s:write+,o:reopen,s:after|90|#252|chrome.storage.session after the last window closes
J9|debug|d:j9|300|#257|The live CAPTCHA widgets
J10|start+ui|s:main|120|#250|Four buttons in the panel and in the window
J11|start+debug|s:write,s:read,d:j11_debug,s:final|90|#242|A seed answer after a restart
J12|start|s:main|150|#251|A typed value after back'

# The files of the kit beside this script, which the test copy gets.
INV22_FILES='inv22_boot.js inv22_buttons.html inv22_buttons.js'

inv22_column() { printf '%s\n' "$INV22_ITEMS" | cut -d'|' -f"$1"; }

inv22_ids() { inv22_column 1; }

# inv22_order prints the ids in the order of their numbers, the order of the table.
inv22_order() { inv22_ids | sed 's/^J//' | sort -n | sed 's/^/J/'; }

# inv22_field prints column $2 of row $1.
inv22_field() { printf '%s\n' "$INV22_ITEMS" | awk -F'|' -v id="$1" -v n="$2" '$1 == id { print $n }'; }

# inv22_steps_of prints the steps of row $1, one on each line.
inv22_steps_of() { inv22_field "$1" 3 | tr ',' '\n'; }

# inv22_lower prints the name of the start fence of row $1: the id in lower case.
inv22_lower() { printf '%s' "$1" | tr 'A-Z' 'a-z'; }

# inv22_names prints the name of each fence that a step names, with no repeat.
inv22_names() {
  local id step
  for id in $(inv22_ids); do
    for step in $(inv22_steps_of "$id"); do
      case $step in
        s:* | o:*) inv22_lower "$id" && printf '\n' ;;
        d:*) printf '%s\n' "${step#d:}" ;;
      esac
    done
  done | awk '!seen[$0]++'
}

# inv22_start_names prints the start fences, in the order of the rows.
inv22_start_names() {
  local id
  for id in $(inv22_ids); do
    inv22_steps_of "$id" | grep -q '^[so]:' && inv22_lower "$id" && printf '\n'
  done
  return 0
}

# inv22_fences prints the name of each snippet fence of the README.
inv22_fences() { sed -n 's/^```js snippet=//p' "$INV22_README"; }

# inv22_spec prints the Spec column of row $1, from its one record line.
inv22_spec() { awk -F ' [|] ' -v p="Record: \`$1\`" '$1 == p { print $2 }' "$INV22_README"; }

# inv22_keys prints the keys of the record line of row $1, one on each line.
inv22_keys() {
  awk -F ' [|] ' -v p="Record: \`$1\`" '
    $1 == p { n = split($3, f, "; "); for (i = 1; i <= n; i++) { sub(/=.*/, "", f[i]); print f[i] } }
  ' "$INV22_README"
}

# inv22_count counts the README lines that start with $1.
inv22_count() { awk -v p="$1" 'index($0, p) == 1 { n++ } END { print n + 0 }' "$INV22_README"; }

# inv22_shape prints the name of each fence that breaks the shape rule. Runtime.evaluate
# refuses a top-level return, and node --check passes it in a .js file.
inv22_shape() {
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
  ' "$INV22_README"
}

# inv22_check_readme lists every fault at once, so one run shows them all.
inv22_check_readme() {
  local faults= ids id n name fences names file
  [ -f "$INV22_README" ] || m1_fail "no file $INV22_README"
  for file in $INV22_FILES; do
    [ -f "$INV22_DIR/$file" ] || faults="$faults; no file $file"
  done
  ids=$(inv22_ids)
  for id in $ids; do
    n=$(inv22_count "## \`$id\`:")
    [ "$n" = 1 ] || faults="$faults; $n sections for $id"
    n=$(inv22_count "Record: \`$id\` | ")
    [ "$n" = 1 ] || faults="$faults; $n record lines for $id"
  done
  for id in $(sed -n 's/^Record: `\([^`]*\)`.*/\1/p' "$INV22_README"); do
    printf '%s\n' "$ids" | grep -qxF -- "$id" || faults="$faults; record line with unknown id $id"
  done
  fences=$(inv22_fences)
  names=$(inv22_names)
  for name in prelude $names; do
    n=$(printf '%s\n' "$fences" | grep -cx -- "$name" || true)
    [ "$n" != 0 ] || faults="$faults; no fence for snippet $name"
    [ "$n" -le 1 ] || faults="$faults; $n fences for snippet $name"
  done
  for name in $fences; do
    printf 'prelude\n%s\n' "$names" | grep -qxF -- "$name" || faults="$faults; fence $name has no user"
  done
  for name in $(inv22_shape); do
    faults="$faults; fence $name breaks the shape rule"
  done
  [ -z "$faults" ] || m1_fail "README:${faults#;}"
}

# inv22_node runs node --check on each snippet, the boot file, and the module of the
# buttons page (as .mjs, since it imports), in a new folder of the temp dir.
inv22_node() {
  local dir file n=0 faults=
  if ! command -v node > /dev/null 2>&1; then
    printf 'NOTE node: not on the PATH, so no node --check of the snippets\n'
    return 0
  fi
  dir=$(mktemp -d "${TMPDIR:-/tmp}/inv22-check.XXXXXX") || m1_fail "no temp folder for node --check"
  inv22_snippets "$dir"
  cp -- "$INV22_DIR/inv22_boot.js" "$dir/inv22_boot.js"
  cp -- "$INV22_DIR/inv22_buttons.js" "$dir/inv22_buttons.mjs"
  for file in "$dir"/*.js "$dir"/*.mjs; do
    n=$((n + 1))
    node --check "$file" > /dev/null 2>&1 || faults="$faults ${file##*/}"
  done
  rm -rf -- "$dir"
  [ -z "$faults" ] || m1_fail "node --check failed for:$faults"
  printf 'PREREQ node --check: %s files pass\n' "$n"
}

inv22_prereqs() {
  printf 'PREREQ tool rsync: for the test copy of the extension\n'
  printf 'PREREQ tools perl, base64, find, stat, curl: in /usr/bin, for the shell help and the network check\n'
  printf 'PREREQ network: https://challenges.cloudflare.com/ and https://www.google.com/recaptcha/ for J9\n'
  inv22_check_readme
  # A wrong id would skip every row, and the run would pass with no row run.
  local id
  for id in $INV22_ONLY; do
    inv22_ids | grep -qxF -- "$id" || m1_fail "INV22_ONLY names no row $id"
  done
  inv22_node
}

# inv22_snippets writes each fence of the README to its own file.
inv22_snippets() {
  mkdir -p -- "$1"
  awk -v dir="$1" '
    /^```js snippet=/ { file = dir "/" substr($0, 15) ".js"; printf "" > file; next }
    file != "" && /^```$/ { close(file); file = ""; next }
    file != "" { print > file }
  ' "$INV22_README"
}

# inv22_ev prints the path of one evidence file.
inv22_ev() { printf '%s/evidence/%s' "$LBA_GATE_OUT" "$1"; }

# inv22_set adds one field to the record of the row. The step is a subshell and a failed
# step keeps its fields, so they live in a file. A row holds no guess, so an empty value
# says that it has no measure.
inv22_set() {
  printf '%s=%s; ' "$1" "${2:-not measured: no value}" >> "$(inv22_ev "$INV22_ITEM.fields")"
  printf '%s\n' "$1" >> "$(inv22_ev "$INV22_ITEM.keys")"
}

# inv22_fields prints the fields of row $1 as one line, whatever newlines a value holds.
inv22_fields() {
  local file
  file=$(inv22_ev "$1.fields")
  [ -s "$file" ] || return 0
  tr '\n' ' ' < "$file" | sed 's/; *$//'
}

# The rows go to records-m22.rows as the rows end, and m1_at_exit writes records-m22.md:
# the table in the order of the ids, then the line of END, so the table has one row for
# each row of the list and no other.
m1_row() {
  local id=$1 status=verified text=$3 kind spec
  if [ "$id" = END ]; then
    printf 'END %s: %s\n' "$2" "$(m1_scrub "$text")" > "$LBA_GATE_OUT/records-m22.end"
    return 0
  fi
  if [ "$2" != PASS ]; then
    status=failed
    text=$(m1_scrub "BLOCKED: ${text%.}. $(inv22_fields "$id")")
  elif [ -e "$(inv22_ev "$id.failed")" ]; then
    status=failed
  fi
  kind=$(inv22_field "$id" 2)
  spec=$(inv22_spec "$id")
  printf '| %s | %s | %s | %s | %s | %s | %s |\n' \
    "$(date +%F)" "$M1_CHROME_VERSION" "$id" "${kind:--}" "${spec:--}" "$status" "$text" >> "$LBA_GATE_OUT/records-m22.rows"
}

# m1_at_exit replaces the hook of the frame. A row with no record gets a failed row, so a
# run that stopped early still shows each row.
m1_at_exit() {
  local id rows file
  cc2_server_stop
  [ "$INV22_STARTED" = 1 ] || return 0 # inv22_start made the evidence folder first.
  rows=$LBA_GATE_OUT/records-m22.rows
  file=$LBA_GATE_OUT/records-m22.md
  for id in $(inv22_ids); do
    grep -qsF "| $id |" "$rows" && continue
    if inv22_skipped "$id"; then
      m1_row "$id" FAIL "not run: INV22_ONLY is $INV22_ONLY"
    else
      m1_row "$id" FAIL "the run stopped before this row"
    fi
  done
  {
    printf '| Date | Chrome | ID | Kind | Spec | Status | Record |\n|---|---|---|---|---|---|---|\n'
    for id in $(inv22_order); do
      grep -F "| $id |" "$rows" | head -n 1
    done
    printf '\n'
    if [ -s "$LBA_GATE_OUT/records-m22.end" ]; then
      cat -- "$LBA_GATE_OUT/records-m22.end"
    else
      printf 'END: it did not run.\n'
    fi
    [ ! -s "$LBA_GATE_OUT/records-m22.real" ] || cat -- "$LBA_GATE_OUT/records-m22.real"
  } > "$file"
  printf 'RECORDS %s\n' "$file"
}

# === The real Downloads folder ===

# inv22_real_downloads prints the count of the names in ~/Downloads, a hash of the sorted
# names, and the names that a download of the run would have. The other names stay out of
# every file of the run.
inv22_real_downloads() {
  local dir=${HOME:?}/Downloads list
  [ -d "$dir" ] || {
    printf 'absent\n'
    return 0
  }
  # ls on its own: in a pipe its exit code is lost, and a refused read would list no name.
  list=$(ls -A -- "$dir") || return 1
  list=$(printf '%s\n' "$list" | LC_ALL=C sort)
  printf 'count %s\n' "$(printf '%s' "$list" | grep -c '' || true)"
  printf 'hash %s\n' "$(printf '%s' "$list" | /usr/bin/shasum -a 256 | cut -d' ' -f1)"
  printf '%s\n' "$list" | grep -E '^(report-|j1-|Unconfirmed )|\.crdownload$' | sed 's/^/name /' || true
}

# inv22_after runs after END: the real Downloads folder must be as it was before the run.
inv22_after() {
  local before after line
  [ "$M1_DRY" = 0 ] || return 0
  before=$LBA_GATE_OUT/real-downloads.before
  after=$LBA_GATE_OUT/real-downloads.after
  [ -f "$before" ] || return 0
  inv22_real_downloads > "$after" || {
    line="FAIL real-downloads: no listing of the real Downloads folder after the run"
    printf '%s\n' "$line" | tee "$LBA_GATE_OUT/records-m22.real"
    M1_FAILED=$((M1_FAILED + 1))
    return 0
  }
  if cmp -s -- "$before" "$after"; then
    line="PASS real-downloads: the listing of the real Downloads folder is the same before and after the run ($(sed -n 's/^count //p' "$after") names)."
  else
    line="FAIL real-downloads: the listing of the real Downloads folder changed. Names of the run after it: $(grep '^name ' "$after" | sed 's/^name //' | tr '\n' ',' || true)"
    M1_FAILED=$((M1_FAILED + 1))
  fi
  printf '%s\n' "$line" | tee "$LBA_GATE_OUT/records-m22.real"
}

# === The test copy and the server ===

# inv22_rows_file prints the rows file of the test copy: the start fences, in the order
# of the rows. Each fence registers the parts of its row with inv22.row.
inv22_rows_file() {
  local dir=$1 name
  printf '// The start snippets of test/investigate/m22/README.md (#244), written by run.sh.\n'
  for name in $(inv22_start_names); do
    printf '\n'
    cat -- "$dir/$name.js"
  done
}

# inv22_copy makes the test copy of README.md, "The test copy". Only the copy changes.
inv22_copy() {
  local dest=$1 tmp base tap
  tmp=$dest/manifest.json.inv22
  /usr/bin/jq --argjson add "$INV22_PERMS" --arg host "$INV22_HOST" \
    '.permissions = (.permissions + ($add - .permissions)) | .host_permissions = [$host]' \
    "$dest/manifest.json" > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/manifest.json"
  base="const BASE = \"http://127.0.0.1:$CC2_PORT\";"
  sed "s|^const BASE = \"http://127\\.0\\.0\\.1:8765\";\$|$base|" "$INV22_DIR/inv22_boot.js" > "$dest/dist/inv22_boot.js" || return 1
  [ "$(grep -cxF -- "$base" "$dest/dist/inv22_boot.js")" = 1 ] || return 1
  tap="const TAP = \"http://127.0.0.1:$CC2_PORT/gate-tap/\";"
  sed "s|^const TAP = \"http://127\\.0\\.0\\.1:8765/gate-tap/\";\$|$tap|" "$M1_ROOT/test/gate/tap/gate_tap.js" > "$dest/dist/gate_tap.js" || return 1
  [ "$(grep -cxF -- "$tap" "$dest/dist/gate_tap.js")" = 1 ] || return 1
  inv22_rows_file "$LBA_GATE_OUT/snippets" > "$dest/dist/inv22_rows.js" || return 1
  tmp=$dest/dist/worker.js.inv22
  { printf 'import "./inv22_boot.js";\nimport "./gate_tap.js";\nimport "./inv22_rows.js";\n' && cat -- "$dest/dist/worker.js"; } > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/dist/worker.js"
  cp -- "$INV22_DIR/inv22_buttons.html" "$INV22_DIR/inv22_buttons.js" "$dest/" || return 1
  printf '%s' "$INV22_ICON" | /usr/bin/base64 -D > "$dest/inv22_icon.png" || return 1
  [ -s "$dest/inv22_icon.png" ]
}

# inv22_idle writes a plan that runs nothing, for each Chrome between two steps.
inv22_idle() {
  local file=$LBA_GATE_OUT/pages/inv22/plan.json
  printf '{"kind":"idle"}\n' > "$file.tmp" && mv -f -- "$file.tmp" "$file"
}

# inv22_server serves a copy of test/pages through the server of the frame, so the shell
# help adds its answers and the plan in inv22/ with no write to the repository.
inv22_server() {
  local pages=$LBA_GATE_OUT/pages
  rm -rf -- "$pages"
  mkdir -p -- "$pages"
  rsync -a "$M1_ROOT/test/pages/" "$pages/" || m1_fail "no copy of test/pages in $pages"
  mkdir -p -- "$pages/inv22"
  inv22_idle
  : > "$LBA_GATE_OUT/server.log" # The server appends, and a request of an earlier run must not count.
  cc2_server "$pages"
}

# cc2_prepare replaces the prepare of the frame: the server first, because the test copy
# holds its port, then one setup of the test copy, the pin of its toolbar button for J10,
# and lba register. m1_main runs it in the main shell, so the export lines stay for each
# step.
cc2_prepare() {
  local exports dest
  exports=$(m1_scratch prepare) || m1_fail "scratch prepare failed"
  eval "$exports"
  : "${LBA_TEST_CHROME_HOME:?}" "${LBA_TEST_ROOT:?}" "${LBA_GATE_OUT:?}"
  inv22_real_downloads > "$LBA_GATE_OUT/real-downloads.before" || m1_fail "no listing of the real Downloads folder"
  inv22_server
  inv22_start
  dest=$LBA_GATE_OUT/ext-inv22
  rm -rf -- "$dest"
  rsync -a --exclude=/node_modules "$M1_ROOT/extension/" "$dest/" || m1_fail "no copy of the extension in $dest"
  inv22_copy "$dest" || m1_fail "no test copy in $dest"
  CC2_EXT_ID=$(m1_scratch setup --ext "$dest") || m1_fail "scratch setup failed for the test copy"
  [ -n "$CC2_EXT_ID" ] || m1_fail "scratch setup gave no extension ID"
  cc1_pin
  "$M1_BIN/lba" register || m1_fail "lba register failed"
}

# inv22_start clears what an earlier run left, so no old row, answer, or result counts.
inv22_start() {
  local dir=$LBA_GATE_OUT/snippets
  rm -f -- "$LBA_GATE_OUT/records-m22.md" "$LBA_GATE_OUT/records-m22.rows" "$LBA_GATE_OUT/records-m22.end" \
    "$LBA_GATE_OUT/records-m22.real"
  rm -rf -- "$LBA_GATE_OUT/evidence" "$dir"
  mkdir -- "$LBA_GATE_OUT/evidence"
  INV22_STARTED=1
  inv22_snippets "$dir"
}

# === The plan, the server log, and the result ===

# inv22_plan writes the plan of one step. The run id names the answers and the result,
# so a request of an earlier step never counts.
inv22_plan() {
  local kind=$1 part=$2 limit=$3 file=$LBA_GATE_OUT/pages/inv22/plan.json real
  INV22_RUN=$INV22_ITEM-$part-$(date +%s)
  real=$(cd "$LBA_TEST_CHROME_HOME" && pwd -P) || m1_fail "no scratch home $LBA_TEST_CHROME_HOME"
  /usr/bin/jq -n --arg kind "$kind" --arg run "$INV22_RUN" --arg row "$INV22_ITEM" --arg part "$part" \
    --arg nonce "$INV22_NONCE" --arg home "$LBA_TEST_CHROME_HOME" --arg home_real "$real" \
    --argjson port "$CC2_PORT" --argjson limit_ms "$(((limit - 10) * 1000))" \
    '{kind: $kind, run: $run, row: $row, part: $part, nonce: $nonce, home: $home, home_real: $home_real,
      port: $port, limit_ms: $limit_ms}' > "$file.tmp" || m1_fail "no plan for $INV22_RUN"
  mv -f -- "$file.tmp" "$file"
}

# inv22_lines prints the server log from the start of the step.
inv22_lines() { m1_since "$LBA_GATE_OUT/server.log" "$INV22_LOG_FROM"; }

# inv22_paths prints the path of each log line of the step that starts with $1. This is a
# stream parse and not jq -R, as in cc2_step_line: only the last line can be a part, and
# jq then stops after the lines before it, so its exit code means nothing.
inv22_paths() {
  inv22_lines | /usr/bin/jq -r --arg p "$1" 'select((.path // "") | startswith($p)) | .path' 2> /dev/null || true
}

# inv22_query prints the value of key $2 in the query of path $1, as the snippet sent it.
inv22_query() {
  printf '%s\n' "$1" | /usr/bin/jq -R -r --arg k "$2" \
    'ltrimstr("/204?") | split("&") | map(split("=") | {key: .[0], value: (.[1] // "")}) | from_entries | .[$k] // ""'
}

# inv22_wants prints each request of the run as <n> <action> <arg>, from one parse. The
# values are as the snippet sent them, and run.sh checks each one where it uses it.
inv22_wants() {
  inv22_lines | /usr/bin/jq -r --arg p "/204?page=inv22&ev=want&id=$INV22_RUN&" '
    select((.path // "") | startswith($p)) | .path | ltrimstr("/204?") | split("&")
    | map(split("=") | {key: .[0], value: (.[1] // "")}) | from_entries
    | "\(.n // "") \(.v // "-") \(.a // "")"' 2> /dev/null || true
}

inv22_has_done() { [ -n "$(inv22_paths "/204?page=inv22&ev=done&run=$INV22_RUN&")" ]; }

inv22_begun() { [ -n "$(inv22_paths "/204?page=inv22&ev=begin&run=$INV22_RUN")" ]; }

# inv22_assemble prints the result of a start step: the chunks in order, each one time,
# then a decode of the base64.
inv22_assemble() {
  local done n got prefix="/204?page=inv22&ev=chunk&run=$INV22_RUN&i="
  done=$(inv22_paths "/204?page=inv22&ev=done&run=$INV22_RUN&" | head -n 1)
  n=$(inv22_query "$done" n)
  case $n in '' | *[!0-9]*) m1_fail "a done line of $INV22_RUN with no count: $done" ;; esac
  inv22_lines | /usr/bin/jq -r --arg p "$prefix" \
    'select((.path // "") | startswith($p)) | "\(.path | ltrimstr($p)) \(.form.d // "")"' 2> /dev/null |
    sort -n -k1,1 -u > "$(inv22_ev "$INV22_RUN.chunks")" || true
  got=$(grep -c '' "$(inv22_ev "$INV22_RUN.chunks")" || true)
  [ "$got" = "$n" ] || m1_fail "$got of $n chunks of $INV22_RUN in the server log"
  cut -d' ' -f2 "$(inv22_ev "$INV22_RUN.chunks")" | tr -d '\n' | /usr/bin/base64 -D
}

# inv22_check_result fails the step for a result with no ok.
inv22_check_result() {
  local file=$1
  /usr/bin/jq -e 'type == "object"' "$file" > /dev/null 2>&1 || m1_fail "the result of $INV22_RUN is not JSON"
  if ! /usr/bin/jq -e '.ok == true' "$file" > /dev/null 2>&1; then
    m1_fail "the part $INV22_RUN: $(/usr/bin/jq -c '[.error, .log]' "$file")"
  fi
}

# inv22_tap keeps the tap lines of the step, as evidence.
inv22_tap() {
  inv22_paths "/gate-tap/" > "$(inv22_ev "$INV22_RUN.tap")"
}

# === The shell help (README.md, "Shell help") ===

# inv22_answer writes the answer of request $1 from the key and value pairs that follow.
# The move makes the file whole when the snippet reads it.
inv22_answer() {
  local key=$1 file tmp
  shift
  file=$LBA_GATE_OUT/pages/inv22/$key.json
  tmp=$LBA_GATE_OUT/pages/inv22/.$key.tmp
  /usr/bin/jq -n -c '$ARGS.positional as $a | [range(0; $a | length; 2) | {key: $a[.], value: $a[. + 1]}] | from_entries' \
    --args "$@" > "$tmp"
  mv -f -- "$tmp" "$file"
  printf '%s %s\n' "$key" "$(cat -- "$file")" >> "$(inv22_ev wants.log)"
}

# inv22_ms prints the epoch time in milliseconds, the unit of Date.now() in the worker.
inv22_ms() { /usr/bin/perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'; }

# inv22_pid takes the pid of the debug Chrome from scratch pid: the process that holds the
# lock of the scratch home, so never the user's Chrome. A start step has the pid of
# scratch start. cc2_take_pid stays the one place that sets CC2_PID.
inv22_pid() {
  local out
  [ "$INV22_KIND" = debug ] || return 0
  out=$(m1_scratch pid 2> /dev/null) || return 1
  case $out in '' | 0* | *[!0-9]*) return 1 ;; esac
  cc2_take_pid "$out"
}

inv22_ui() { cc2_ui "$@" >> "$LBA_GATE_OUT/uidrive.log" 2>&1; }

# inv22_seen reads one select in the whole tree of the scratch Chrome: yes, no, or not
# measured. A no match on a tree of CC1_DARK_ROWS nodes or less read no window.
inv22_seen() {
  local stem=$1 file err rc=0 nodes
  shift
  file=$(inv22_ev "$stem.ax")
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

# inv22_downloads_list lists the Downloads folder of the scratch home, and no other folder.
inv22_downloads_list() {
  local key=$1 dir files
  m1_scratch_home downloads-list
  dir=$LBA_TEST_CHROME_HOME/Downloads
  if [ ! -d "$dir" ]; then
    inv22_answer "$key" rc 0 dir absent files '[]'
    return 0
  fi
  files=$(/usr/bin/find "$dir" -mindepth 1 -maxdepth 1 -exec /usr/bin/stat -f '%z %N' {} + 2> /dev/null |
    /usr/bin/jq -R -s -c 'split("\n") | map(select(. != "") | capture("^(?<size>[0-9]+) (?<path>.*)$")
      | {name: (.path | split("/") | last), size: (.size | tonumber)}) | sort_by(.name)') || files='[]'
  inv22_answer "$key" rc 0 dir present files "$files"
}

# inv22_press presses one control by name with the role $3, and takes the first match when
# more than one shows: each window has the toolbar button and the debugger bar, and the
# window of the snippet is in front, so its match comes first.
inv22_press() {
  local key=$1 name=$2 role=$3 rc=0
  inv22_ui press --role "$role" --name "$name" || rc=$?
  if [ "$rc" = 5 ]; then
    rc=0
    inv22_ui press --role "$role" --name "$name" --index 0 || rc=$?
  fi
  inv22_answer "$key" rc "$rc" t_ms "$(inv22_ms)"
}

# inv22_panel_open presses the toolbar button, which opens the side panel (the product
# sets openPanelOnActionClick). The name of the button is the name of the extension.
inv22_panel_open() {
  local key=$1 rc=0
  cc2_activate || rc=$?
  [ "$rc" != 0 ] || inv22_press "$key" "Local Browser Agent" AXPopUpButton
  [ "$rc" = 0 ] || inv22_answer "$key" rc "activate $rc"
}

# inv22_ui_click clicks one control of download.html with uidrive, as a person does, in
# the front tab: the forms A to D of README.md, J2.
inv22_ui_click() {
  local key=$1 form=$2 name role=AXLink rc=0 start
  case $form in
    a) name="Report A" ;;
    b) name="Report B" ;;
    c) name="Report C" ;;
    d) name="Report D" role=AXButton ;;
    *)
      inv22_answer "$key" rc refused why "no form $form"
      return 0
      ;;
  esac
  cc2_activate || rc=$?
  # The time of the act is its start, as for an act of the product: the download can
  # start before uidrive exits.
  start=$(inv22_ms)
  [ "$rc" != 0 ] || inv22_ui click-on --role "$role" --name "$name" || rc=$?
  inv22_answer "$key" rc "$rc" t_ms "$start" t_after "$(inv22_ms)"
}

# inv22_frame prints the frame of the first line of file $1 with the quoted text $2.
inv22_frame() {
  grep -F "=\"$2\"" "$1" | head -n 1 | sed -n 's/.* frame=\([0-9.,-]*\)$/\1/p'
}

# inv22_buttons_read reads the frames of the four buttons of the site prompt, of each web
# area, and of the front window, with uidrive.
inv22_buttons_read() {
  local key=$1 file areas name frames= area win
  file=$(inv22_ev "$key-buttons.ax")
  cc2_ui list --role AXButton > "$file" 2>> "$LBA_GATE_OUT/uidrive.log" || true
  for name in "Allow once" "Allow for this session" "Always allow" "Decline"; do
    frames="$frames$name=$(inv22_frame "$file" "$name");"
  done
  areas=$(inv22_ev "$key-areas.ax")
  cc2_ui list --role AXWebArea > "$areas" 2>> "$LBA_GATE_OUT/uidrive.log" || true
  area=$(inv22_frame "$areas" "LBA")
  win=$(cc2_ui windows 2>> "$LBA_GATE_OUT/uidrive.log" | grep -m 1 'layer=0 onscreen=true') || win=
  inv22_answer "$key" rc 0 buttons "${frames%;}" area "${area:-none}" window "${win:-none}"
}

# inv22_shot takes one image of the front window of the scratch Chrome as evidence/$2.png.
inv22_shot() {
  local key=$1 name=$2 rc=0
  case $name in '' | *[!a-z0-9-]*) inv22_answer "$key" rc refused why "bad image name" && return 0 ;; esac
  cc2_ui shot "$(inv22_ev "$name.png")" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  inv22_answer "$key" rc "$rc" file "evidence/$name.png"
}

# inv22_windows lists the windows of the scratch Chrome. A window above layer 0 shows a
# system item.
inv22_windows() {
  local key=$1 file rc=0 rows above
  file=$(inv22_ev "$key-windows.txt")
  cc2_ui windows > "$file" 2>> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  rows=$(grep -c 'onscreen=true' "$file" || true)
  above=$(grep 'onscreen=true' "$file" | grep -vc 'layer=0 ' || true)
  inv22_answer "$key" rc "$rc" rows "$rows" above "$above"
}

# inv22_key activates the scratch Chrome and sends one key. A refused activate is no
# failure here: the key has its own guards, and they decide (cc2_activate).
inv22_key() {
  local key=$1 rc=0
  cc2_activate || rc=$?
  [ "$rc" != 0 ] || inv22_ui key escape || rc=$?
  inv22_answer "$key" rc "$rc"
}

# inv22_log_has prints the host and the path of each log line of the step whose path has
# the marker $2. A marker has letters, digits, dots, and hyphens, so it reads the same in
# a query and in an encoded query.
inv22_log_has() {
  local key=$1 marker=$2 lines
  case $marker in '' | *[!A-Za-z0-9.-]*) inv22_answer "$key" rc refused why "bad marker" && return 0 ;; esac
  lines=$(inv22_lines | /usr/bin/jq -c --arg m "$marker" 'select((.path // "") | contains($m)) | {host, path}' 2> /dev/null |
    /usr/bin/jq -s -c '.') || lines='[]'
  inv22_answer "$key" rc 0 lines "${lines:-[]}"
}

# inv22_act does one request. An unknown action gets rc=refused.
inv22_act() {
  local key=$1 action=$2 arg=$3
  if ! inv22_pid; then
    inv22_answer "$key" rc "no pid"
    return 0
  fi
  case $action in
    downloads-list) inv22_downloads_list "$key" ;;
    save-panel)
      inv22_answer "$key" rc 0 sheet "$(inv22_seen "$key-sheet" --role AXSheet)" \
        save "$(inv22_seen "$key-save" --role AXButton --name Save)"
      ;;
    panel-open) inv22_panel_open "$key" ;;
    buttons-read) inv22_buttons_read "$key" ;;
    shot) inv22_shot "$key" "$arg" ;;
    windows) inv22_windows "$key" ;;
    key-escape) inv22_key "$key" ;;
    ui-click) inv22_ui_click "$key" "$arg" ;;
    cancel-bar) inv22_press "$key" Cancel AXButton ;;
    log-has) inv22_log_has "$key" "$arg" ;;
    *) inv22_answer "$key" rc refused ;;
  esac
}

# inv22_serve answers each new request of the run, one time. It returns 0 when the test
# $1 holds, and it fails the step at the limit $2 or when the process $3 ends first.
inv22_serve() {
  local until=$1 limit=$2 pid=$3 end=$((SECONDS + $2)) seen= n action arg key alive
  while :; do
    alive=1
    kill -0 "$pid" 2> /dev/null || alive=0
    while read -r n action arg; do
      case $n in '' | *[!0-9]*) continue ;; esac
      key=$INV22_RUN-$n
      case " $seen " in *" $key "*) continue ;; esac
      seen="$seen $key"
      inv22_act "$key" "$action" "$arg" < /dev/null
    done << EOF
$(inv22_wants)
EOF
    "$until" && return 0
    [ "$alive" = 1 ] || return 1
    [ "$SECONDS" -lt "$end" ] || return 2
    sleep "$INV22_POLL"
  done
}

# inv22_start_step runs part $1 of the row in a normal scratch Chrome: a new one, or with
# open as $3 the one of the step before, after a new window. With keep as $3 that Chrome
# keeps running for the next step.
inv22_start_step() {
  local part=$1 limit=$2 how=${3:-} rc=0 result
  inv22_plan start "$part" "$limit"
  INV22_LOG_FROM=$(m1_size "$LBA_GATE_OUT/server.log")
  if [ "$how" = open ]; then
    inv22_open
  else
    cc2_start Default
  fi
  inv22_serve inv22_has_done "$limit" "$CC2_PID" || rc=$?
  inv22_idle
  inv22_tap
  case $rc in
    0) ;;
    1) m1_fail "the scratch Chrome $CC2_PID ended before the result of $INV22_RUN" ;;
    *)
      inv22_begun || m1_fail "no result of $INV22_RUN in $limit s: the worker never began the part"
      m1_fail "no result of $INV22_RUN in $limit s"
      ;;
  esac
  [ "$how" = keep ] || m1_scratch stop > /dev/null 2>&1 || m1_fail "scratch stop failed after $INV22_RUN"
  result=$(inv22_ev "$INV22_RUN.result")
  inv22_assemble > "$result"
  inv22_check_result "$result"
}

# inv22_open opens a new window in the scratch Chrome that still runs, as a person does
# from the Dock: one more Chrome process with --profile-directory as its only flag, which
# hands off to the running Chrome (scratch second, with its guards). The wait of 5 s comes
# first, as J8 asks.
inv22_open() {
  local out
  [ -n "$CC2_PID" ] && kill -0 "$CC2_PID" 2> /dev/null || m1_fail "no running scratch Chrome for $INV22_RUN"
  sleep 5
  out=$(m1_scratch second --profile Default 2>&1) || m1_fail "scratch second failed for $INV22_RUN: $out"
  printf '%s\n' "$out" > "$(inv22_ev "$INV22_RUN.second")"
}

inv22_false() { return 1; }

# inv22_debug_step runs one snippet in its own flagged Chrome, in the background, and
# serves its requests. An evaluate past the limit is a transport error that ends that
# Chrome, so each step gets its own run, and a late one costs no other.
inv22_debug_step() {
  local name=$1 limit=$2 dir=$LBA_GATE_OUT/snippets lines why line bg rc=0
  inv22_plan debug "$name" "$limit"
  INV22_LOG_FROM=$(m1_size "$LBA_GATE_OUT/server.log")
  lines=$(inv22_ev "$INV22_RUN.lines")
  m1_scratch debug --timeout "${limit}s" --profile Default "$dir/prelude.js" "$dir/$name.js" \
    > "$lines" 2> "$lines.err" &
  bg=$!
  inv22_serve inv22_false "$((limit + 60))" "$bg" || true
  wait "$bg" || rc=$?
  inv22_idle
  inv22_tap
  why=$(/usr/bin/jq -r 'select(.exception != null) | .exception' "$lines" 2> /dev/null | head -n 1)
  [ -z "$why" ] || m1_fail "snippet $name threw: $why"
  line=$(/usr/bin/jq -c --arg f "$dir/$name.js" 'select(.file == $f)' "$lines" 2> /dev/null) || line=
  [ -n "$line" ] || m1_fail "scratch debug exited with $rc and no line for $name: $(head -c 300 "$lines.err")"
  printf '%s\n' "$line" | /usr/bin/jq -c .value > "$(inv22_ev "$INV22_RUN.result")"
  inv22_check_result "$(inv22_ev "$INV22_RUN.result")"
}

# inv22_take adds the record of one step from its result. A failed check is a finding,
# not a failure: the row keeps it with FAIL and the owner at its end.
inv22_take() {
  local result=$1
  /usr/bin/jq -e --arg id "$INV22_ITEM" '.records[$id] | type == "object"' "$result" > /dev/null 2>&1 ||
    m1_fail "no record for $INV22_ITEM in ${result##*/}"
  /usr/bin/jq -j --arg id "$INV22_ITEM" '
    .records[$id] | to_entries[]
    | "\(.key)=\(.value | if . == null then "not measured: the snippet gave null" elif type == "string" then . else tojson end); "' \
    "$result" >> "$(inv22_ev "$INV22_ITEM.fields")"
  /usr/bin/jq -r --arg id "$INV22_ITEM" '.records[$id] | keys_unsorted[]' "$result" >> "$(inv22_ev "$INV22_ITEM.keys")"
  /usr/bin/jq -r --arg id "$INV22_ITEM" '(.fails // {})[$id] // [] | .[]' "$result" >> "$(inv22_ev "$INV22_ITEM.fails")"
}

# inv22_row_end gives each key of the record line that no step gave a not measured value,
# so a row never loses a field, and it adds FAIL and the owner for a failed check.
inv22_row_end() {
  local key fails owner
  for key in $(inv22_keys "$INV22_ITEM"); do
    grep -qxF -- "$key" "$(inv22_ev "$INV22_ITEM.keys")" 2> /dev/null ||
      inv22_set "$key" "not measured: the snippet gave no value"
  done
  fails=$(awk 'NF' "$(inv22_ev "$INV22_ITEM.fails")" 2> /dev/null | awk '{ printf "%s%s", sep, $0; sep = " / " }')
  [ -n "$fails" ] || return 0
  owner=$(inv22_field "$INV22_ITEM" 5)
  inv22_set FAIL "$fails"
  inv22_set owner "$owner"
  : > "$(inv22_ev "$INV22_ITEM.failed")"
  printf 'NOTE FAIL %s (%s): %s\n' "$INV22_ITEM" "$owner" "$fails"
}

# inv22_has is true when the fields of the row have k=v; with the key $1 and the value $2.
# The key must start a field, so download_safe does not match debug_download_safe.
inv22_has() {
  local file
  file=$(inv22_ev "$INV22_ITEM.fields")
  [ -f "$file" ] || return 1
  { printf '; ' && cat -- "$file"; } | grep -qF -- "; $1=$2; "
}

# The download safety rule (README.md, "Download safety"). J3 writes the files that let
# J1, J2, and J4 run. With no such file, the row is blocked, also when J3 did not run.
inv22_safety_after() {
  [ "$INV22_ITEM" = J3 ] || return 0
  if inv22_has download_safe yes; then
    : > "$(inv22_ev download-safe)"
  fi
  if inv22_has debug_download_safe yes; then
    : > "$(inv22_ev debug-download-safe)"
  fi
}

inv22_safety_before() {
  case $INV22_ITEM in
    J1 | J2) [ -e "$(inv22_ev download-safe)" ] ||
      m1_fail "the download safety rule: J3 did not show that a download of a normal Chrome stays in the scratch home with no Save panel" ;;
    J4) [ -e "$(inv22_ev debug-download-safe)" ] ||
      m1_fail "the download safety rule: J3 did not show that a download of a debug Chrome stays in the scratch home" ;;
  esac
}

# inv22_d37 is the stop rule of D37 (spec 17.4, Downloads, item 3).
inv22_d37() {
  [ "$INV22_ITEM" = J2 ] || return 0
  inv22_has D37_STOP yes || return 0
  printf 'NOTE D37-STOP: no signal ties a download to its tab in the four forms of download.html. The plan stops and asks the person (spec 17.4, Downloads, item 3)\n'
}

# inv22_network is the network check of J9, so a run with no network gives one clear
# reason.
inv22_network() {
  [ "$INV22_ITEM" = J9 ] || return 0
  /usr/bin/curl -s -o /dev/null --max-time 10 https://challenges.cloudflare.com/turnstile/v0/api.js &&
    /usr/bin/curl -s -o /dev/null --max-time 10 https://www.google.com/recaptcha/api.js ||
    m1_fail "no network"
}

inv22_item() {
  local step limit
  INV22_NONCE=$(date +%s)
  inv22_safety_before
  inv22_network
  limit=$(inv22_field "$INV22_ITEM" 4)
  for step in $(inv22_steps_of "$INV22_ITEM"); do
    case $step in
      s:*+)
        INV22_KIND=start
        step=${step#s:}
        inv22_start_step "${step%+}" "$limit" keep
        ;;
      s:*)
        INV22_KIND=start
        inv22_start_step "${step#s:}" "$limit"
        ;;
      o:*)
        INV22_KIND=start
        inv22_start_step "${step#o:}" "$limit" open
        ;;
      d:*)
        INV22_KIND=debug
        inv22_debug_step "${step#d:}" "$limit"
        ;;
      *) m1_fail "row $INV22_ITEM has a bad step $step" ;;
    esac
    inv22_take "$(inv22_ev "$INV22_RUN.result")"
    inv22_safety_after
  done
  inv22_row_end
  inv22_d37
  m1_note "$(inv22_fields "$INV22_ITEM")"
}

# inv22_skipped is true for a row that INV22_ONLY leaves out.
inv22_skipped() {
  [ -n "$INV22_ONLY" ] || return 1
  case " $INV22_ONLY " in *" $1 "*) return 1 ;; esac
  return 0
}

inv22_steps() {
  local id
  for id in $(inv22_ids); do
    inv22_skipped "$id" && continue
    INV22_ITEM=$id
    m1_step "$id" "[$(inv22_field "$id" 2)] $(inv22_field "$id" 6) (steps $(inv22_field "$id" 3))" inv22_item
  done
}

case ${1:-} in
  --snippets)
    if [ $# != 2 ]; then
      printf 'usage: %s --snippets <dir>\n' "$0" >&2
      exit 2
    fi
    inv22_snippets "$2"
    exit 0
    ;;
esac

m1_main "$@"

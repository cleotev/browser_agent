#!/bin/bash
# The M4 investigation kit (#400): rows J1 to J10 of gate step INV (plan 9.3, spec 17.5), and
# row J11 of #416 (the clipboard read that the person chose in #528), on scratch Chromes
# beside the real Chrome, and no person acts (plan D4). README.md in this
# folder has the rows, the record form, the shell help, the pasteboard rule, and the
# snippets.
#
# Usage: test/investigate/m4/run.sh [--dry-run]
#        test/investigate/m4/run.sh --snippets <dir>
#
# --dry-run prints the prerequisites and each row, checks README.md and the files of the
# kit, runs node --check on each snippet and on the boot file when node is on the PATH,
# and touches no tool and no pasteboard. --snippets writes each snippet of the README to
# <dir>/<name>.js, and touches no tool. A real run starts Chrome, and make investigate-m4
# is the way to it.
#
# This is the section inv4 of the frame in test/acceptance/m1_chrome.sh, on the model of
# test/investigate/m22/run.sh, so all safety code stays there: the one uidrive caller, the
# pid rule, soft steps, END, and the lock read. Each row is one m1_step with M1_SOFT on: a
# blocked row stops its Chrome, writes a failed row, and the run goes on.
#
# Every row is a start row (decision 1 of #400): a start step writes the plan file,
# starts a normal scratch Chrome (scratch start), where the boot file of the test copy
# runs the part of the row and posts its result, serves the shell help, and stops that
# Chrome. The kit has no debug step and no scratch debug.
#
# M1_BIN     As in m1_chrome.sh.
# INV4_POLL  The seconds between two reads of the server log.
# INV4_ONLY  The ids of the rows to run, split by spaces, for a rerun of some rows. Each
#            other row gets a failed row that says it did not run. Empty runs all.
#
# Bash 3.2: no associative arrays, and no empty arrays under set -u.

. "$(dirname "$0")/../../acceptance/m1_chrome.sh"

M1_SECTIONS=inv4
M1_SOFT=1 # A blocked row must not stop the others.
# The record of J2 holds up to three bubble reads of 10 AX lines of 240 characters, and its
# FAIL field repeats two of them, so 12000 could cut FAIL and owner, which come last.
M1_NOTE_MAX=32000

INV4_DIR=$M1_ROOT/test/investigate/m4
INV4_README=$INV4_DIR/README.md
INV4_POLL=${INV4_POLL:-0.3}
INV4_ONLY=${INV4_ONLY:-}
INV4_ITEM= # The row of the step that runs.
INV4_RUN=  # The run id of the plan that runs.
INV4_LOG_FROM=0
INV4_STARTED=0
# The one host of the test copy: the page server, for the reports of the boot file
# (decision 6 of #400). localhost, the host of the frame of J4 and J5, stays out.
INV4_HOST='http://127.0.0.1/*'
# The files of the kit beside this script that the README check requires.
INV4_FILES='inv4_boot.js'
# The rows that touch the pasteboard (D35), and the two fixed texts that they use.
INV4_CLIP='J2 J3 J11'
INV4_CLIP1=lba-inv-clip-1
INV4_CLIP2=lba-inv-clip-2
INV4_PB_SAVED=0 # 1 after inv4_pb_save, in the main shell.
INV4_CALL_LIMIT_MS= # CALL_LIMIT_MS of extension/src/dispatch.ts, for the wait of J4.
# The file facts of J7 and J9, from inv4_files.
INV4_FILE_ABS=
INV4_FILE_LINK=
INV4_FILE_REL=
INV4_FILE_MISSING=
INV4_FILE_SHA=
INV4_FILE_SIZE=
# The lines of a full AX list of the scratch Chrome that show a prompt of Chrome itself:
# the bubble of a site permission, or a note of the clipboard. The page title alone never
# matches, and no other window of the scratch Chrome has an Allow or a Block button while
# no product call runs.
INV4_BUBBLE_RE='wants to|copied to the clipboard|clipboard (blocked|access)|role=AXButton [^"]*="(Allow|Block|Never allow)'

# The one list of rows, in run order: id|kind|steps|limit in seconds|owner|title. A step
# is s:<part> (a part of the start fence of the row, in a new normal Chrome that the step
# stops), s:<part>+ (the same, and the Chrome keeps running), or o:<part> (a part on the
# Chrome that keeps running, after a new window from scratch second, and then the stop).
# The limit holds for each step. The owner is the issue that owns the defaults of the row.
INV4_ITEMS='J1|start|s:main|90|#405|The console replay of Runtime.enable and Log.enable
J2|start+ui|s:j2+,o:j2b|150|#416|navigator.clipboard under focus emulation in a background agent window
J3|start|s:main|90|#419|The copy, cut, and paste chords and the pasteboard
J4|start|s:main|120|#401|An off command after the time limit
J5|start|s:main|90|#405, #414|Network and Runtime in a frame session
J6|start|s:main|60|#414|The headers that Network shows
J7|start|s:main|90|#404|DOM.setFileInputFiles with the gate extension
J8|start|s:main|90|#415|Page.captureScreenshot on a background tab
J9|start+ui|s:main|90|#404|The file chooser intercept
J10|start|s:main|90|#406, #416|Runtime.evaluate with no Runtime.enable
J11|start+ui|s:j11+,o:j11b|150|#416|The clipboard read through the offscreen document in a background agent window'

inv4_column() { printf '%s\n' "$INV4_ITEMS" | cut -d'|' -f"$1"; }

inv4_ids() { inv4_column 1; }

# inv4_order prints the ids in the order of their numbers, the order of the table.
inv4_order() { inv4_ids | sed 's/^J//' | sort -n | sed 's/^/J/'; }

# inv4_field prints column $2 of row $1.
inv4_field() { printf '%s\n' "$INV4_ITEMS" | awk -F'|' -v id="$1" -v n="$2" '$1 == id { print $n }'; }

# inv4_steps_of prints the steps of row $1, one on each line.
inv4_steps_of() { inv4_field "$1" 3 | tr ',' '\n'; }

# inv4_lower prints the name of the start fence of row $1: the id in lower case.
inv4_lower() { printf '%s' "$1" | tr 'A-Z' 'a-z'; }

# inv4_names prints the name of each fence that a step names, with no repeat. A start or
# open step names the start fence of its row. The kit has no debug step, so a d: step
# names no fence, and inv4_check_readme reports it.
inv4_names() {
  local id step
  for id in $(inv4_ids); do
    for step in $(inv4_steps_of "$id"); do
      case $step in
        s:* | o:*) inv4_lower "$id" && printf '\n' ;;
      esac
    done
  done | awk '!seen[$0]++'
}

# inv4_start_names prints the start fences, in the order of the rows.
inv4_start_names() {
  local id
  for id in $(inv4_ids); do
    inv4_steps_of "$id" | grep -q '^[so]:' && inv4_lower "$id" && printf '\n'
  done
  return 0
}

# inv4_fences prints the name of each snippet fence of the README.
inv4_fences() { sed -n 's/^```js snippet=//p' "$INV4_README"; }

# inv4_spec prints the Spec column of row $1, from its one record line.
inv4_spec() { awk -F ' [|] ' -v p="Record: \`$1\`" '$1 == p { print $2 }' "$INV4_README"; }

# inv4_keys prints the keys of the record line of row $1, one on each line.
inv4_keys() {
  awk -F ' [|] ' -v p="Record: \`$1\`" '
    $1 == p { n = split($3, f, "; "); for (i = 1; i <= n; i++) { sub(/=.*/, "", f[i]); print f[i] } }
  ' "$INV4_README"
}

# inv4_count counts the README lines that start with $1.
inv4_count() { awk -v p="$1" 'index($0, p) == 1 { n++ } END { print n + 0 }' "$INV4_README"; }

# inv4_shape prints the name of each fence that breaks the shape rule. inv4_rows.js holds
# the fences as module code, where a top-level return is a syntax error, and node --check
# of a .js file passes it.
inv4_shape() {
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
  ' "$INV4_README"
}

# inv4_form prints a fault for each record line that inv4_spec and inv4_keys would read
# wrong: three fields split by " | ", and each "; " piece of the third has the form key=<...>
# with a key of letters, digits, and _. So no description holds "; " or " | ".
inv4_form() {
  awk '
    index($0, "Record: `") == 1 {
      id = substr($0, 10); sub(/`.*/, "", id)
      n = split($0, f, " [|] ")
      if (n != 3) { print "record line of " id " has " n " fields split by \" | \", want 3"; next }
      m = split(f[3], k, "; ")
      for (i = 1; i <= m; i++) {
        if (k[i] !~ /^[A-Za-z0-9_]+=/) print "record line of " id " has a piece with no key: " substr(k[i], 1, 40)
      }
    }
  ' "$INV4_README"
}

# inv4_check_readme lists every fault at once, so one run shows them all.
inv4_check_readme() {
  local faults= ids id n name fences names file line
  [ -f "$INV4_README" ] || m1_fail "no file $INV4_README"
  for file in $INV4_FILES; do
    [ -f "$INV4_DIR/$file" ] || faults="$faults; no file $file"
  done
  ids=$(inv4_ids)
  for id in $ids; do
    if inv4_steps_of "$id" | grep -q '^d:'; then
      faults="$faults; row $id has a debug step, and the M4 kit has none (decision 1)"
    fi
    n=$(inv4_count "## \`$id\`:")
    [ "$n" = 1 ] || faults="$faults; $n sections for $id"
    n=$(inv4_count "Record: \`$id\` | ")
    [ "$n" = 1 ] || faults="$faults; $n record lines for $id"
  done
  for id in $(sed -n 's/^Record: `\([^`]*\)`.*/\1/p' "$INV4_README"); do
    printf '%s\n' "$ids" | grep -qxF -- "$id" || faults="$faults; record line with unknown id $id"
  done
  while IFS= read -r line; do
    [ -z "$line" ] || faults="$faults; $line"
  done << EOF
$(inv4_form)
EOF
  fences=$(inv4_fences)
  names=$(inv4_names)
  for name in $names; do
    n=$(printf '%s\n' "$fences" | grep -cx -- "$name" || true)
    [ "$n" != 0 ] || faults="$faults; no fence for snippet $name"
    [ "$n" -le 1 ] || faults="$faults; $n fences for snippet $name"
  done
  for name in $fences; do
    printf '%s\n' "$names" | grep -qxF -- "$name" || faults="$faults; fence $name has no user"
  done
  for name in $(inv4_shape); do
    faults="$faults; fence $name breaks the shape rule"
  done
  [ -z "$faults" ] || m1_fail "README:${faults#;}"
}

# inv4_node runs node --check on each snippet and on the boot file, in a new folder of
# the temp dir.
inv4_node() {
  local dir file n=0 faults=
  if ! command -v node > /dev/null 2>&1; then
    printf 'NOTE node: not on the PATH, so no node --check of the snippets\n'
    return 0
  fi
  dir=$(mktemp -d "${TMPDIR:-/tmp}/inv4-check.XXXXXX") || m1_fail "no temp folder for node --check"
  inv4_snippets "$dir"
  cp -- "$INV4_DIR/inv4_boot.js" "$dir/inv4_boot.js"
  for file in "$dir"/*.js; do
    n=$((n + 1))
    node --check "$file" > /dev/null 2>&1 || faults="$faults ${file##*/}"
  done
  rm -rf -- "$dir"
  [ -z "$faults" ] || m1_fail "node --check failed for:$faults"
  printf 'PREREQ node --check: %s files pass\n' "$n"
}

# inv4_call_limit reads CALL_LIMIT_MS of the extension, the time limit of a call, which J4
# waits past.
inv4_call_limit() {
  INV4_CALL_LIMIT_MS=$(sed -n 's/^export const CALL_LIMIT_MS = \([0-9_]*\);$/\1/p' "$M1_ROOT/extension/src/dispatch.ts" | tr -d _)
  case $INV4_CALL_LIMIT_MS in
    '' | *[!0-9]*) m1_fail "no CALL_LIMIT_MS in extension/src/dispatch.ts" ;;
  esac
  printf 'PREREQ call limit: %s ms (CALL_LIMIT_MS of extension/src/dispatch.ts), for the wait of J4\n' "$INV4_CALL_LIMIT_MS"
}

inv4_prereqs() {
  printf 'PREREQ tool rsync: for the test copy of the extension\n'
  printf 'PREREQ tools perl, base64, shasum, stat: in /usr/bin, for the shell help, the result, and the file of J7\n'
  printf 'PREREQ tools pbpaste, pbcopy: in /usr/bin, for the pasteboard rule of J2, J3, and J11 (D35)\n'
  printf 'PREREQ network: none, no row leaves the computer\n'
  inv4_call_limit
  inv4_check_readme
  # A wrong id would skip every row, and the run would pass with no row run.
  local id
  for id in $INV4_ONLY; do
    inv4_ids | grep -qxF -- "$id" || m1_fail "INV4_ONLY names no row $id"
  done
  inv4_node
}

# inv4_snippets writes each fence of the README to its own file.
inv4_snippets() {
  mkdir -p -- "$1"
  awk -v dir="$1" '
    /^```js snippet=/ { file = dir "/" substr($0, 15) ".js"; printf "" > file; next }
    file != "" && /^```$/ { close(file); file = ""; next }
    file != "" { print > file }
  ' "$INV4_README"
}

# inv4_ev prints the path of one evidence file.
inv4_ev() { printf '%s/evidence/%s' "$LBA_GATE_OUT" "$1"; }

# inv4_set adds one field to the record of the row. The step is a subshell and a failed
# step keeps its fields, so they live in a file. A row holds no guess, so an empty value
# says that it has no measure.
inv4_set() {
  printf '%s=%s; ' "$1" "${2:-not measured: no value}" >> "$(inv4_ev "$INV4_ITEM.fields")"
  printf '%s\n' "$1" >> "$(inv4_ev "$INV4_ITEM.keys")"
}

# inv4_fields prints the fields of row $1 as one line, whatever newlines a value holds.
inv4_fields() {
  local file
  file=$(inv4_ev "$1.fields")
  [ -s "$file" ] || return 0
  tr '\n' ' ' < "$file" | sed 's/; *$//'
}

# The rows go to records-m4.rows as the rows end, and m1_at_exit writes records-m4.md:
# the table in the order of the ids, then the line of END, then the line of the
# pasteboard, so the table has one row for each row of the list and no other.
m1_row() {
  local id=$1 status=verified text=$3 kind spec
  if [ "$id" = END ]; then
    printf 'END %s: %s\n' "$2" "$(m1_scrub "$text")" > "$LBA_GATE_OUT/records-m4.end"
    return 0
  fi
  if [ "$2" != PASS ]; then
    status=failed
    text=$(m1_scrub "BLOCKED: ${text%.}. $(inv4_fields "$id")")
  elif [ -e "$(inv4_ev "$id.failed")" ]; then
    status=failed
  fi
  kind=$(inv4_field "$id" 2)
  spec=$(inv4_spec "$id")
  printf '| %s | %s | %s | %s | %s | %s | %s |\n' \
    "$(date +%F)" "$M1_CHROME_VERSION" "$id" "${kind:--}" "${spec:--}" "$status" "$text" >> "$LBA_GATE_OUT/records-m4.rows"
}

# m1_at_exit replaces the hook of the frame. The pasteboard goes back first, before any
# return, whatever ended the run. A row with no record gets a failed row, so a run that
# stopped early still shows each row. The hook runs under set -e, so each command that
# can fail is guarded.
m1_at_exit() {
  local id rows file
  # A signal can cut a clipboard row while its Chrome still runs, and the watcher stops
  # that Chrome only after this shell ends. Stop it first, so no copy, cut, or write of a
  # part reaches the pasteboard after the restore.
  if [ "$INV4_PB_SAVED" = 1 ] && [ -f "${LBA_GATE_OUT:-}/pasteboard.saved" ]; then
    m1_scratch stop > /dev/null 2>&1 || true
  fi
  inv4_pb_restore exit || true
  cc2_server_stop || true
  [ "$INV4_STARTED" = 1 ] || return 0 # inv4_start made the evidence folder first.
  rows=$LBA_GATE_OUT/records-m4.rows
  file=$LBA_GATE_OUT/records-m4.md
  for id in $(inv4_ids); do
    if grep -qsF "| $id |" "$rows"; then
      continue
    fi
    if inv4_skipped "$id"; then
      m1_row "$id" FAIL "not run: INV4_ONLY is $INV4_ONLY" || true
    else
      m1_row "$id" FAIL "the run stopped before this row" || true
    fi
  done
  {
    printf '| Date | Chrome | ID | Kind | Spec | Status | Record |\n|---|---|---|---|---|---|---|\n'
    for id in $(inv4_order); do
      grep -F "| $id |" "$rows" | head -n 1
    done
    printf '\n'
    if [ -s "$LBA_GATE_OUT/records-m4.end" ]; then
      cat -- "$LBA_GATE_OUT/records-m4.end"
    else
      printf 'END: it did not run.\n'
    fi
    if [ -s "$LBA_GATE_OUT/records-m4.pb" ]; then
      cat -- "$LBA_GATE_OUT/records-m4.pb"
    else
      printf 'pasteboard: no clipboard row ran, so the kit did not touch it.\n'
    fi
  } > "$file" || true
  printf 'RECORDS %s\n' "$file"
}

# === The pasteboard (README.md, "The pasteboard"; plan D35) ===

# inv4_clip_row is true for a row that touches the pasteboard.
inv4_clip_row() {
  case " $INV4_CLIP " in *" $1 "*) return 0 ;; esac
  return 1
}

# inv4_pb_save keeps the text of the pasteboard in a file of mode 0600, before the first
# clipboard row of the run. The main shell runs it, so the exit trap sees INV4_PB_SAVED.
# A failed pbpaste leaves INV4_PB_SAVED at 0, so each clipboard row is blocked and no
# pb-write runs.
inv4_pb_save() {
  local file=$LBA_GATE_OUT/pasteboard.saved line
  if [ "$INV4_PB_SAVED" = 1 ]; then
    return 0
  fi
  if (umask 077 && LC_ALL=en_US.UTF-8 /usr/bin/pbpaste > "$file.tmp") && chmod 600 "$file.tmp" && mv -f -- "$file.tmp" "$file"; then
    INV4_PB_SAVED=1
    printf 'PASTEBOARD saved before %s (mode 0600)\n' "$1"
    return 0
  fi
  rm -f -- "$file.tmp"
  line="pasteboard: pbpaste failed before $1, so the clipboard rows are blocked and the kit did not change the pasteboard."
  printf 'NOTE %s\n' "$line"
  printf '%s\n' "$line" >> "$LBA_GATE_OUT/records-m4.pb"
}

# inv4_pb_before is the first check of a clipboard row, in its step: with no saved
# pasteboard the row is blocked, so it changes nothing.
inv4_pb_before() {
  inv4_clip_row "$INV4_ITEM" || return 0
  [ "$INV4_PB_SAVED" = 1 ] && [ -f "$LBA_GATE_OUT/pasteboard.saved" ] ||
    m1_fail "the pasteboard rule (D35): no saved pasteboard"
}

# inv4_pb_restore puts the saved text back with pbcopy and checks it with pbpaste. It
# runs after the last clipboard row of the run, and again at the exit, where it does
# nothing if the first one put the text back. A good restore removes the file, so the
# evidence folder holds no text of the person. No line names the text or its size.
inv4_pb_restore() {
  local when=$1 file line note=
  [ -n "${LBA_GATE_OUT:-}" ] || return 0
  [ "$INV4_PB_SAVED" = 1 ] || return 0
  file=$LBA_GATE_OUT/pasteboard.saved
  [ -f "$file" ] || return 0
  if LC_ALL=en_US.UTF-8 /usr/bin/pbcopy < "$file" && LC_ALL=en_US.UTF-8 /usr/bin/pbpaste | cmp -s - "$file"; then
    [ -s "$file" ] || note=" (saved: no text, so an item of the pasteboard that is not text was not kept, a limit of D35)"
    rm -f -- "$file"
    line="PASS pasteboard: put back at the $when, the same text as before the first clipboard row$note"
  else
    line=$(m1_scrub "FAIL pasteboard: not put back at the $when; the saved text stays in $file (mode 0600)")
    M1_FAILED=$((M1_FAILED + 1))
  fi
  printf '%s\n' "$line" | tee -a "$LBA_GATE_OUT/records-m4.pb"
}

# inv4_pb_class prints the class of the text on the pasteboard: one of the two fixed
# texts, empty, or other. It prints no text of the pasteboard, and it returns 1 when
# pbpaste fails. The x keeps trailing newlines, so the compare is byte for byte.
inv4_pb_class() {
  local t
  t=$(LC_ALL=en_US.UTF-8 /usr/bin/pbpaste 2> /dev/null && printf x) || return 1
  t=${t%x}
  case $t in
    "$INV4_CLIP1") printf '%s' "$INV4_CLIP1" ;;
    "$INV4_CLIP2") printf '%s' "$INV4_CLIP2" ;;
    '') printf 'empty' ;;
    *) printf 'other' ;;
  esac
}

# === The test copy and the server ===

# inv4_rows_file prints the rows file of the test copy: the start fences, in the order
# of the rows. Each fence registers the parts of its row with inv4.row. It first imports
# the shipped read of the clipboard for J11 (#416): a module worker has no import().
inv4_rows_file() {
  local dir=$1 name
  printf '// The start snippets of test/investigate/m4/README.md (#400), written by run.sh.\n'
  printf 'import { readClipboard } from "./clipboard_read.js";\n'
  printf 'globalThis.inv4_read_clipboard = readClipboard;\n'
  for name in $(inv4_start_names); do
    printf '\n'
    cat -- "$dir/$name.js"
  done
}

# inv4_copy makes the test copy of README.md, "The test copy". Only the copy changes. The
# rows file imports dist/clipboard_read.js, and J11 opens offscreen.html.
inv4_copy() {
  local dest=$1 tmp base
  [ -f "$dest/offscreen.html" ] && [ -f "$dest/dist/offscreen.js" ] && [ -f "$dest/dist/clipboard_read.js" ] || return 1
  tmp=$dest/manifest.json.inv4
  /usr/bin/jq --arg host "$INV4_HOST" 'del(.content_security_policy) | .host_permissions = [$host]' "$dest/manifest.json" > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/manifest.json"
  base="const BASE = \"http://127.0.0.1:$CC2_PORT\";"
  sed "s|^const BASE = \".*|$base|" "$INV4_DIR/inv4_boot.js" > "$dest/dist/inv4_boot.js" || return 1
  [ "$(grep -cxF -- "$base" "$dest/dist/inv4_boot.js")" = 1 ] || return 1
  inv4_rows_file "$LBA_GATE_OUT/snippets" > "$dest/dist/inv4_rows.js" || return 1
  tmp=$dest/dist/worker.js.inv4
  { printf 'import "./inv4_boot.js";\nimport "./inv4_rows.js";\n' && cat -- "$dest/dist/worker.js"; } > "$tmp" || return 1
  mv -f -- "$tmp" "$dest/dist/worker.js"
}

# inv4_idle writes a plan that runs nothing, for each Chrome between two steps.
inv4_idle() {
  local file=$LBA_GATE_OUT/pages/inv4/plan.json
  printf '{"kind":"idle"}\n' > "$file.tmp" && mv -f -- "$file.tmp" "$file"
}

# inv4_server serves a copy of test/pages through the server of the frame, so the shell
# help adds its answers and the plan in inv4/ with no write to the repository. Then the
# file facts of J7 and J9, from that copy.
inv4_server() {
  local pages=$LBA_GATE_OUT/pages
  rm -rf -- "$pages"
  mkdir -p -- "$pages"
  rsync -a "$M1_ROOT/test/pages/" "$pages/" || m1_fail "no copy of test/pages in $pages"
  mkdir -p -- "$pages/inv4"
  inv4_idle
  : > "$LBA_GATE_OUT/server.log" # The server appends, and a request of an earlier run must not count.
  cc2_server "$pages"
  inv4_files
}

# inv4_files sets the four paths of J7 and the facts of note.txt. Each path is resolved
# (/var is a link on macOS), and only the last part of the link path is a link. The
# relative path is relative to LBA_GATE_OUT, which is not the working folder of Chrome,
# so the row records what Chrome does with it.
inv4_files() {
  local dir out
  dir=$(cd "$LBA_GATE_OUT/pages/m4/files" && pwd -P) || m1_fail "no folder pages/m4/files in $LBA_GATE_OUT"
  INV4_FILE_ABS=$dir/note.txt
  [ -f "$INV4_FILE_ABS" ] && [ ! -L "$INV4_FILE_ABS" ] || m1_fail "no regular file $INV4_FILE_ABS"
  out=$(cd "$LBA_GATE_OUT" && pwd -P) || m1_fail "no folder $LBA_GATE_OUT"
  INV4_FILE_LINK=$out/note-link.txt
  rm -f -- "$INV4_FILE_LINK"
  ln -s "$INV4_FILE_ABS" "$INV4_FILE_LINK" || m1_fail "no link $INV4_FILE_LINK"
  INV4_FILE_REL=pages/m4/files/note.txt
  INV4_FILE_MISSING=$dir/lba-inv-missing.txt
  [ ! -e "$INV4_FILE_MISSING" ] && [ ! -L "$INV4_FILE_MISSING" ] || m1_fail "$INV4_FILE_MISSING exists, and J7 needs a path that does not"
  INV4_FILE_SHA=$(/usr/bin/shasum -a 256 "$INV4_FILE_ABS" | cut -d' ' -f1)
  INV4_FILE_SIZE=$(/usr/bin/stat -f %z "$INV4_FILE_ABS")
  case $INV4_FILE_SHA in '' | *[!0-9a-f]*) m1_fail "no SHA-256 of $INV4_FILE_ABS" ;; esac
  case $INV4_FILE_SIZE in '' | *[!0-9]*) m1_fail "no size of $INV4_FILE_ABS" ;; esac
  printf 'PREREQ J7 file: note.txt, %s bytes, sha256 %s\n' "$INV4_FILE_SIZE" "$INV4_FILE_SHA"
}

# cc2_prepare replaces the prepare of the frame: the signal traps first, so a signal runs
# the exit hook and the pasteboard goes back (decision 4 of #400), then the server,
# because the test copy holds its port, then one setup of the test copy and lba
# register. m1_main runs it in the main shell, so the export lines stay for each step.
cc2_prepare() {
  local exports dest
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  exports=$(m1_scratch prepare) || m1_fail "scratch prepare failed"
  eval "$exports"
  : "${LBA_TEST_CHROME_HOME:?}" "${LBA_TEST_ROOT:?}" "${LBA_GATE_OUT:?}"
  inv4_server
  inv4_start
  dest=$LBA_GATE_OUT/ext-inv4
  rm -rf -- "$dest"
  rsync -a --exclude=/node_modules "$M1_ROOT/extension/" "$dest/" || m1_fail "no copy of the extension in $dest"
  inv4_copy "$dest" || m1_fail "no test copy in $dest"
  CC2_EXT_ID=$(m1_scratch setup --ext "$dest") || m1_fail "scratch setup failed for the test copy"
  [ -n "$CC2_EXT_ID" ] || m1_fail "scratch setup gave no extension ID"
  "$M1_BIN/lba" register || m1_fail "lba register failed"
}

# inv4_start clears what an earlier run left, so no old row, answer, or result counts. A
# saved pasteboard of an earlier run stops the run: a new save would overwrite it, and a
# restore would put back an old text.
inv4_start() {
  local dir=$LBA_GATE_OUT/snippets
  [ ! -e "$LBA_GATE_OUT/pasteboard.saved" ] && [ ! -e "$LBA_GATE_OUT/pasteboard.saved.tmp" ] ||
    m1_fail "a saved pasteboard of an earlier run is in $LBA_GATE_OUT: put it back with pbcopy and remove it, or use a new LBA_GATE_OUT"
  rm -f -- "$LBA_GATE_OUT/records-m4.md" "$LBA_GATE_OUT/records-m4.rows" "$LBA_GATE_OUT/records-m4.end" \
    "$LBA_GATE_OUT/records-m4.pb"
  rm -rf -- "$LBA_GATE_OUT/evidence" "$dir"
  mkdir -- "$LBA_GATE_OUT/evidence"
  INV4_STARTED=1
  inv4_snippets "$dir"
}

# === The plan, the server log, and the result ===

# inv4_plan writes the plan of one step. The run id names the answers and the result, so
# a request of an earlier step never counts.
inv4_plan() {
  local kind=$1 part=$2 limit=$3 file=$LBA_GATE_OUT/pages/inv4/plan.json
  INV4_RUN=$INV4_ITEM-$part-$(date +%s)
  /usr/bin/jq -n --arg kind "$kind" --arg run "$INV4_RUN" --arg row "$INV4_ITEM" --arg part "$part" \
    --argjson port "$CC2_PORT" --argjson limit_ms "$(((limit - 10) * 1000))" \
    --argjson call_limit_ms "$INV4_CALL_LIMIT_MS" \
    --arg abs "$INV4_FILE_ABS" --arg link "$INV4_FILE_LINK" --arg rel "$INV4_FILE_REL" \
    --arg missing "$INV4_FILE_MISSING" --argjson size "$INV4_FILE_SIZE" --arg sha "$INV4_FILE_SHA" \
    '{kind: $kind, run: $run, row: $row, part: $part, port: $port, limit_ms: $limit_ms, call_limit_ms: $call_limit_ms,
      files: {abs: $abs, link: $link, rel: $rel, missing: $missing, name: "note.txt", size: $size, sha256: $sha}}' \
    > "$file.tmp" || m1_fail "no plan for $INV4_RUN"
  mv -f -- "$file.tmp" "$file"
}

# inv4_lines prints the server log from the start of the step.
inv4_lines() { m1_since "$LBA_GATE_OUT/server.log" "$INV4_LOG_FROM"; }

# inv4_paths prints the path of each log line of the step that starts with $1. This is a
# stream parse and not jq -R, as in cc2_step_line: only the last line can be a part, and
# jq then stops after the lines before it, so its exit code means nothing.
# A literal grep first keeps the other lines out of jq: the server writes the path with no
# escape of "&", and jq still checks the start.
inv4_paths() {
  inv4_lines | grep -F -- "$1" | /usr/bin/jq -r --arg p "$1" 'select((.path // "") | startswith($p)) | .path' 2> /dev/null || true
}

# inv4_wants prints each request of the run as <n> <action> <arg>, from one parse. The
# values are as the snippet sent them, and run.sh checks each one where it uses it.
inv4_wants() {
  inv4_lines | grep -F -- "/204?page=inv4&ev=want&id=$INV4_RUN&" | /usr/bin/jq -r --arg p "/204?page=inv4&ev=want&id=$INV4_RUN&" '
    select((.path // "") | startswith($p)) | .path | ltrimstr("/204?") | split("&")
    | map(split("=") | {key: .[0], value: (.[1] // "")}) | from_entries
    | "\(.n // "") \(.v // "-") \(.a // "")"' 2> /dev/null || true
}

inv4_has_done() { [ -n "$(inv4_paths "/204?page=inv4&ev=done&run=$INV4_RUN&")" ]; }

inv4_begun() { [ -n "$(inv4_paths "/204?page=inv4&ev=begin&run=$INV4_RUN")" ]; }

# inv4_assemble prints the result of a start step: the chunks in order, each one time,
# then a decode of the base64.
inv4_assemble() {
  local done n got prefix="/204?page=inv4&ev=chunk&run=$INV4_RUN&i="
  done=$(inv4_paths "/204?page=inv4&ev=done&run=$INV4_RUN&" | head -n 1)
  n=${done##*&n=}
  case $n in '' | *[!0-9]*) m1_fail "a done line of $INV4_RUN with no count: $done" ;; esac
  inv4_lines | /usr/bin/jq -r --arg p "$prefix" \
    'select((.path // "") | startswith($p)) | "\(.path | ltrimstr($p)) \(.form.d // "")"' 2> /dev/null |
    sort -n -k1,1 -u > "$(inv4_ev "$INV4_RUN.chunks")" || true
  got=$(grep -c '' "$(inv4_ev "$INV4_RUN.chunks")" || true)
  [ "$got" = "$n" ] || m1_fail "$got of $n chunks of $INV4_RUN in the server log"
  cut -d' ' -f2 "$(inv4_ev "$INV4_RUN.chunks")" | tr -d '\n' | /usr/bin/base64 -D
}

# inv4_check_result fails the step for a result with no ok.
inv4_check_result() {
  local file=$1
  /usr/bin/jq -e 'type == "object"' "$file" > /dev/null 2>&1 || m1_fail "the result of $INV4_RUN is not JSON"
  if ! /usr/bin/jq -e '.ok == true' "$file" > /dev/null 2>&1; then
    m1_fail "the part $INV4_RUN: $(/usr/bin/jq -c '[.error, .log]' "$file")"
  fi
}

# === The shell help (README.md, "Shell help") ===

# inv4_answer writes the answer of request $1 from the key and value pairs that follow.
# The move makes the file whole when the snippet reads it.
inv4_answer() {
  local key=$1 file tmp
  shift
  file=$LBA_GATE_OUT/pages/inv4/$key.json
  tmp=$LBA_GATE_OUT/pages/inv4/.$key.tmp
  /usr/bin/jq -n -c '$ARGS.positional as $a | [range(0; $a | length; 2) | {key: $a[.], value: $a[. + 1]}] | from_entries' \
    --args "$@" > "$tmp"
  mv -f -- "$tmp" "$file"
  printf '%s %s\n' "$key" "$(cat -- "$file")" >> "$(inv4_ev wants.log)"
}

# inv4_ms prints the epoch time in milliseconds, the unit of Date.now() in the worker.
inv4_ms() { /usr/bin/perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'; }

inv4_ui() { cc2_ui "$@" >> "$LBA_GATE_OUT/uidrive.log" 2>&1; }

# inv4_scrub_lines replaces the home path and the short host name in each line, as
# m1_scrub does, and keeps the lines apart.
inv4_scrub_lines() {
  local home=${HOME:-} host
  host=$(/bin/hostname 2> /dev/null) || host=
  host=${host%%.*}
  home=${home%/}
  INV4_SCRUB_HOME=$home INV4_SCRUB_HOST=$host /usr/bin/perl -pe '
    BEGIN { $h = $ENV{INV4_SCRUB_HOME}; $n = $ENV{INV4_SCRUB_HOST} }
    s/\Q$h\E/[home]/g if length $h;
    s/\Q$n\E/[host]/g if length $n;
  '
}

# inv4_windows lists the windows of the scratch Chrome. A window above layer 0 shows a
# system item. A file panel of Chrome is a window of the Chrome pid (test/gate/README.md).
inv4_windows() {
  local key=$1 file rc=0 rows above
  file=$(inv4_ev "$key-windows.txt")
  cc2_ui windows > "$file" 2>> "$LBA_GATE_OUT/uidrive.log" || rc=$?
  rows=$(grep -c 'onscreen=true' "$file" || true)
  above=$(grep 'onscreen=true' "$file" | grep -vc 'layer=0 ' || true)
  inv4_answer "$key" rc "$rc" rows "$rows" above "$above"
}

# inv4_key activates the scratch Chrome and sends one key. A refused activate is no
# failure here: the key has its own guards, and they decide (cc2_activate).
inv4_key() {
  local key=$1 rc=0
  cc2_activate || rc=$?
  [ "$rc" != 0 ] || inv4_ui key escape || rc=$?
  inv4_answer "$key" rc "$rc"
}

# inv4_bubble reads the whole AX tree of the scratch Chrome, as cc1_save_ax does, and
# keeps the lines of a prompt of Chrome itself (INV4_BUBBLE_RE). A tree of CC1_DARK_ROWS
# rows or less read no window, so it says nothing.
inv4_bubble() {
  local key=$1 file rc=0 rows shown nodes='[]'
  file=$(inv4_ev "$key-bubble.ax")
  cc2_ui list > "$file.raw" 2> "$file.err" || rc=$?
  cat -- "$file.err" >> "$LBA_GATE_OUT/uidrive.log" 2> /dev/null || true
  inv4_scrub_lines < "$file.raw" > "$file" || : > "$file"
  rm -f -- "$file.raw" "$file.err"
  rows=$(grep -c '^\[' "$file" || true)
  if [ "$rc" != 0 ]; then
    shown="not measured: uidrive list exited with $rc"
  elif [ "$rows" -le "$CC1_DARK_ROWS" ]; then
    shown="not measured: a dark tree"
  else
    nodes=$(grep -i -E -- "$INV4_BUBBLE_RE" "$file" | head -n 10 | cut -c1-240 |
      /usr/bin/jq -R -s -c 'split("\n") | map(select(. != ""))') || nodes='[]'
    if [ "${nodes:-[]}" = '[]' ]; then
      shown=no
    else
      shown=yes
    fi
  fi
  inv4_answer "$key" rc "$rc" shown "$shown" rows "$rows" nodes "${nodes:-[]}"
}

# inv4_log_form prints the host, the path, and the form of each log line of the step
# whose path has the marker $2. A marker has letters, digits, dots, and hyphens, so it
# reads the same in a query and in an encoded query.
inv4_log_form() {
  local key=$1 marker=$2 lines
  case $marker in '' | *[!A-Za-z0-9.-]*) inv4_answer "$key" rc refused why "bad marker" && return 0 ;; esac
  lines=$(inv4_lines | /usr/bin/jq -c --arg m "$marker" 'select((.path // "") | contains($m)) | {host, path, form}' 2> /dev/null |
    /usr/bin/jq -s -c '.') || lines='[]'
  inv4_answer "$key" rc 0 lines "${lines:-[]}"
}

# inv4_pb_read answers only the class of the pasteboard text, in a clipboard row.
inv4_pb_read() {
  local key=$1 class
  if ! inv4_clip_row "$INV4_ITEM"; then
    inv4_answer "$key" rc refused why "not a clipboard row"
    return 0
  fi
  if class=$(inv4_pb_class); then
    inv4_answer "$key" rc 0 class "$class"
  else
    inv4_answer "$key" rc 1 why "pbpaste failed"
  fi
}

# inv4_pb_write puts one of the two fixed texts on the pasteboard, in a clipboard row,
# and only while the text of the person is saved.
inv4_pb_write() {
  local key=$1 text=$2 rc=0
  case $text in
    "$INV4_CLIP1" | "$INV4_CLIP2") ;;
    *)
      inv4_answer "$key" rc refused why "not a fixed text"
      return 0
      ;;
  esac
  if ! inv4_clip_row "$INV4_ITEM"; then
    inv4_answer "$key" rc refused why "not a clipboard row"
    return 0
  fi
  if [ "$INV4_PB_SAVED" != 1 ] || [ ! -f "$LBA_GATE_OUT/pasteboard.saved" ]; then
    inv4_answer "$key" rc refused why "no saved pasteboard"
    return 0
  fi
  printf '%s' "$text" | LC_ALL=en_US.UTF-8 /usr/bin/pbcopy || rc=$?
  inv4_answer "$key" rc "$rc" t_ms "$(inv4_ms)"
}

# inv4_act does one request. An unknown action gets rc=refused.
inv4_act() {
  local key=$1 action=$2 arg=$3
  case $action in
    windows) inv4_windows "$key" ;;
    key-escape) inv4_key "$key" ;;
    bubble) inv4_bubble "$key" ;;
    log-form) inv4_log_form "$key" "$arg" ;;
    pb-read) inv4_pb_read "$key" ;;
    pb-write) inv4_pb_write "$key" "$arg" ;;
    *) inv4_answer "$key" rc refused ;;
  esac
}

# inv4_serve answers each new request of the run, one time. It returns 0 when the test
# $1 holds, and it fails the step at the limit $2 or when the process $3 ends first.
inv4_serve() {
  local until=$1 limit=$2 pid=$3 end=$((SECONDS + $2)) seen= n action arg key alive
  while :; do
    alive=1
    kill -0 "$pid" 2> /dev/null || alive=0
    while read -r n action arg; do
      case $n in '' | *[!0-9]*) continue ;; esac
      key=$INV4_RUN-$n
      case " $seen " in *" $key "*) continue ;; esac
      seen="$seen $key"
      inv4_act "$key" "$action" "$arg" < /dev/null
    done << EOF
$(inv4_wants)
EOF
    "$until" && return 0
    [ "$alive" = 1 ] || return 1
    [ "$SECONDS" -lt "$end" ] || return 2
    sleep "$INV4_POLL"
  done
}

# inv4_start_step runs part $1 of the row in a normal scratch Chrome: a new one, or with
# open as $3 the one of the step before, after a new window. With keep as $3 that Chrome
# keeps running for the next step.
inv4_start_step() {
  local part=$1 limit=$2 how=${3:-} rc=0 result
  inv4_plan start "$part" "$limit"
  INV4_LOG_FROM=$(m1_size "$LBA_GATE_OUT/server.log")
  if [ "$how" = open ]; then
    inv4_open
  else
    cc2_start Default
  fi
  inv4_serve inv4_has_done "$limit" "$CC2_PID" || rc=$?
  inv4_idle
  case $rc in
    0) ;;
    1) m1_fail "the scratch Chrome $CC2_PID ended before the result of $INV4_RUN" ;;
    *)
      inv4_begun || m1_fail "no result of $INV4_RUN in $limit s: the worker never began the part"
      m1_fail "no result of $INV4_RUN in $limit s"
      ;;
  esac
  [ "$how" = keep ] || m1_scratch stop > /dev/null 2>&1 || m1_fail "scratch stop failed after $INV4_RUN"
  result=$(inv4_ev "$INV4_RUN.result")
  inv4_assemble > "$result"
  inv4_check_result "$result"
}

# inv4_open opens a new window in the scratch Chrome that still runs, as a person does
# from the Dock: one more Chrome process with --profile-directory as its only flag, which
# hands off to the running Chrome (scratch second, with its guards). The wait of 5 s comes
# first, as in M2.2.
inv4_open() {
  local out
  [ -n "$CC2_PID" ] && kill -0 "$CC2_PID" 2> /dev/null || m1_fail "no running scratch Chrome for $INV4_RUN"
  sleep 5
  out=$(m1_scratch second --profile Default 2>&1) || m1_fail "scratch second failed for $INV4_RUN: $out"
  printf '%s\n' "$out" > "$(inv4_ev "$INV4_RUN.second")"
}

# inv4_take adds the record of one step from its result. A failed check is a finding,
# not a failure: the row keeps it with FAIL and the owner at its end.
inv4_take() {
  local result=$1
  /usr/bin/jq -e --arg id "$INV4_ITEM" '.records[$id] | type == "object"' "$result" > /dev/null 2>&1 ||
    m1_fail "no record for $INV4_ITEM in ${result##*/}"
  /usr/bin/jq -j --arg id "$INV4_ITEM" '
    .records[$id] | to_entries[]
    | "\(.key)=\(.value | if . == null then "not measured: the snippet gave null" elif type == "string" then . else tojson end); "' \
    "$result" >> "$(inv4_ev "$INV4_ITEM.fields")"
  /usr/bin/jq -r --arg id "$INV4_ITEM" '.records[$id] | keys_unsorted[]' "$result" >> "$(inv4_ev "$INV4_ITEM.keys")"
  /usr/bin/jq -r --arg id "$INV4_ITEM" '(.fails // {})[$id] // [] | .[]' "$result" >> "$(inv4_ev "$INV4_ITEM.fails")"
}

# inv4_row_end gives each key of the record line that no step gave a not measured value,
# so a row never loses a field, and it adds FAIL and the owner for a failed check.
inv4_row_end() {
  local key fails owner
  for key in $(inv4_keys "$INV4_ITEM"); do
    grep -qxF -- "$key" "$(inv4_ev "$INV4_ITEM.keys")" 2> /dev/null ||
      inv4_set "$key" "not measured: the snippet gave no value"
  done
  fails=$(awk 'NF' "$(inv4_ev "$INV4_ITEM.fails")" 2> /dev/null | awk '{ printf "%s%s", sep, $0; sep = " / " }')
  [ -n "$fails" ] || return 0
  owner=$(inv4_field "$INV4_ITEM" 5)
  inv4_set FAIL "$fails"
  inv4_set owner "$owner"
  : > "$(inv4_ev "$INV4_ITEM.failed")"
  printf 'NOTE FAIL %s (%s): %s\n' "$INV4_ITEM" "$owner" "$fails"
}

# inv4_has is true when the fields of the row have k=v; with the key $1 and the value $2.
# The key must start a field.
inv4_has() {
  local file
  file=$(inv4_ev "$INV4_ITEM.fields")
  [ -f "$file" ] || return 1
  { printf '; ' && cat -- "$file"; } | grep -qF -- "; $1=$2; "
}

# inv4_d33 is the stop rule of D33 (plan D33, AM30): a refused or unheard clipboard call,
# or a prompt of Chrome itself, in a background agent window.
inv4_d33() {
  [ "$INV4_ITEM" = J2 ] || return 0
  inv4_has D33_STOP yes || return 0
  printf 'NOTE D33-STOP: Chrome refused the clipboard read or write, or showed its own prompt, in a background agent window. Issue #400 halts before its PR, and the orchestrator asks the person (plan D33, AM30)\n'
}

inv4_item() {
  local step limit
  inv4_pb_before
  limit=$(inv4_field "$INV4_ITEM" 4)
  for step in $(inv4_steps_of "$INV4_ITEM"); do
    case $step in
      s:*+)
        step=${step#s:}
        inv4_start_step "${step%+}" "$limit" keep
        ;;
      s:*) inv4_start_step "${step#s:}" "$limit" ;;
      o:*) inv4_start_step "${step#o:}" "$limit" open ;;
      *) m1_fail "row $INV4_ITEM has a bad step $step (the M4 kit has no debug step)" ;;
    esac
    inv4_take "$(inv4_ev "$INV4_RUN.result")"
  done
  inv4_row_end
  inv4_d33
  m1_note "$(inv4_fields "$INV4_ITEM")"
}

# inv4_skipped is true for a row that INV4_ONLY leaves out.
inv4_skipped() {
  [ -n "$INV4_ONLY" ] || return 1
  case " $INV4_ONLY " in *" $1 "*) return 1 ;; esac
  return 0
}

# inv4_steps runs the rows. The pasteboard is saved before the first clipboard row that
# runs and put back after the last one, whatever its status: a failed check and a blocked
# step both come back here. A dry run touches no pasteboard.
inv4_steps() {
  local id last=
  for id in $(inv4_ids); do
    if ! inv4_skipped "$id" && inv4_clip_row "$id"; then
      last=$id
    fi
  done
  for id in $(inv4_ids); do
    inv4_skipped "$id" && continue
    INV4_ITEM=$id
    if [ "$M1_DRY" = 0 ] && inv4_clip_row "$id"; then
      inv4_pb_save "$id"
    fi
    m1_step "$id" "[$(inv4_field "$id" 2)] $(inv4_field "$id" 6) (steps $(inv4_field "$id" 3))" inv4_item
    if [ "$M1_DRY" = 0 ] && [ "$id" = "$last" ]; then
      inv4_pb_restore "end of $id"
    fi
  done
}

case ${1:-} in
  --snippets)
    if [ $# != 2 ]; then
      printf 'usage: %s --snippets <dir>\n' "$0" >&2
      exit 2
    fi
    inv4_snippets "$2"
    exit 0
    ;;
esac

m1_main "$@"

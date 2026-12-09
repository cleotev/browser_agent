#!/bin/bash
# The M5 investigation kit (#482): rows K1 to K14 of gate step INV (plan D25 and 10.3,
# spec 17.6), on scratch Chromes beside the real Chrome, and no person acts. README.md in
# this folder has the rows, the record form, and the files of the kit.
#
# Usage: test/investigate/m5/run.sh [--dry-run]
#
# --dry-run prints the prerequisites and each row, checks README.md and the files of the
# kit, runs bash -n on each script and node --check on the boot file when node is on the
# PATH, and touches no tool. A real run starts Chrome, and make investigate-m5 is the way
# to it.
#
# This is the section inv5 of the frame in test/acceptance/m1_chrome.sh, on the model of
# test/investigate/m22/run.sh, so all safety code stays there: the one uidrive caller, the
# pid rule, soft steps, END, and the lock read. The two guest scripts are the exception:
# they run with no frame, call uidrive themselves, and their guard is the check of
# hw.model. Each row is one m1_step with M1_SOFT on: a
# blocked row stops its Chromes, writes a failed row with BLOCKED, and the run goes on.
#
# The M5 rows differ from the M2.2 and M4 rows in one point: most of them change files of
# an install (the registration file, the socket folder, the program) and read what Chrome
# and lba then do. So a row is a shell function, inv5_k<n>, and not a snippet. Each row
# makes its own scratch homes with scratch prepare --home and --root, beside the home of
# the frame, and stops and removes them at its end. The home of the frame gets no Chrome:
# its list of the real Chrome pids is of the start of the run, so END compares the start
# with the end.
#
# M1_BIN        As in m1_chrome.sh. It also has the gate archives of make gate-archive in
#               release/v0.5.0 and release/v0.5.1.
# INV5_ONLY     The ids of the rows to run, split by spaces, for a rerun of some rows. Each
#               other row gets a failed row that says it did not run. Empty runs all.
# INV5_GUEST    The name of the tart guest of K5 and K14, by default tahoe-base. Only a
#               run on a computer that is no guest reads it.
# INV5_GUEST_REPO
#               The path of the repository inside that guest, for K5. The clone of K14
#               gets the folder above this repository as its share, so its path follows
#               from that mount.
# INV5_K14_CLONE
#               1 says that this computer is a clone of the guest image that goes after
#               the run, so K14 runs each of its parts in place (README.md, K14).
#
# Bash 3.2: no associative arrays, and no empty arrays under set -u.

. "$(dirname "$0")/../../acceptance/m1_chrome.sh"

M1_SECTIONS=inv5
M1_SOFT=1 # A blocked row must not stop the others.
# The record of K4 has eight texts of Chrome, and that of K9 has the frames of a peer.
M1_NOTE_MAX=40000

INV5_DIR=$M1_ROOT/test/investigate/m5
INV5_README=$INV5_DIR/README.md
INV5_ONLY=${INV5_ONLY:-}
INV5_GUEST=${INV5_GUEST:-tahoe-base}
# The folder of the shares of a tart guest. A share has the name that tart run gives it,
# and the default names the share after the account that runs the kit, so this file
# holds no account name (#515).
INV5_SHARES='/Volumes/My Shared Files'
INV5_GUEST_REPO=${INV5_GUEST_REPO:-$INV5_SHARES/$(id -un)/browser_agent}
INV5_K14_CLONE=${INV5_K14_CLONE:-0}
INV5_ITEM=      # The row of the step that runs.
INV5_STARTED=0  # 1 after inv5_start made the evidence folder.
INV5_LOG_FROM=0 # The size of the server log at the last inv5_mark.
INV5_BASE=      # The folder of the scratch homes of the run.
INV5_MAC=       # The macOS version of this computer.
INV5_MODEL=     # hw.model of this computer.
INV5_FAKEEXT=   # The fake extension of K9.
INV5_PROBE_PID= # The pid of the last inv5_probe.
# The files of the kit beside this script that the README check requires, and the scripts
# that the dry run checks with bash -n.
INV5_FILES='inv5_boot.js k5_guest.sh k14_guest.sh k9_host.sh k13_host.sh'
INV5_SCRIPTS='run.sh k5_guest.sh k14_guest.sh k9_host.sh k13_host.sh'
INV5_VERSIONS='0.5.0 0.5.1' # The gate archives of make gate-archive that the kit needs.
# The key of the manifest that K7 tests (spec 17.6, S18).
INV5_CSP="script-src 'self'; object-src 'self'; connect-src 'none'"
# The profile of K6 (plan AM16), as its record holds it. test/gate/sandbox/no-network.sb of the gate rows has the
# same text (#493). This copy is the text that K6 ran, so it stays when the file changes.
INV5_SB='(version 1)
(allow default)
(deny network* (with send-signal SIGKILL))
(allow network* (local unix-socket))
(allow network* (remote unix-socket))'
# An origin that is not the allowed origin of the registration file, for K9, part a.
INV5_OTHER_ORIGIN=chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/
# The test value of the secrets file of K9. It is no secret of any account.
INV5_SECRET=lba-inv5-test-value-91

# The one list of rows, in run order: id|kind|owner|title. The kind says what a row needs:
# chrome (scratch Chromes), ui (uidrive presses or clicks, beyond the Confirm of a
# pairing), guest (the tart guest), and tools (no Chrome). The owner is the issue that
# starts from the record of the row.
INV5_ITEMS='K1|chrome|#489, #487|The host through a linked path, and a rename under a live host
K2|chrome|#486, #505|A registration with no Chrome start
K3|chrome+ui|#486, #506|The four first-call cases
K4|chrome|#486|The text of Chrome for each host fault
K5|guest+chrome+ui|#489, #506|The quarantine attribute and a quarantined copy, in the tart guest
K6|chrome+ui|#493|sandbox-exec with a profile that ends the process
K7|chrome+ui|#493|connect-src none in the manifest
K8|chrome|#488, #501|The removal of the socket folder under a live host
K9|tools+chrome+ui|#494, #509|The two same-user paths
K10|chrome+ui|#509|The storage files of the extension
K11|chrome|#489, #498|A registration before the first run of Chrome
K12|chrome+ui|#487|The extension in the profile files, and the Chrome version from Info.plist
K13|chrome|#494|The arguments that Chrome gives the host
K14|guest+ui|#497, #489, #505, #506|The read of Local State and the write of the registration file with no Full Disk Access, in the tart guest'

inv5_column() { printf '%s\n' "$INV5_ITEMS" | cut -d'|' -f"$1"; }

inv5_ids() { inv5_column 1; }

# inv5_field prints column $2 of row $1.
inv5_field() { printf '%s\n' "$INV5_ITEMS" | awk -F'|' -v id="$1" -v n="$2" '$1 == id { print $n }'; }

# inv5_lower prints the id of row $1 in lower case, the name of its function.
inv5_lower() { printf '%s' "$1" | tr 'A-Z' 'a-z'; }

# inv5_spec prints the Spec column of row $1, from its one record line.
inv5_spec() { awk -F ' [|] ' -v p="Record: \`$1\`" '$1 == p { print $2 }' "$INV5_README"; }

# inv5_keys prints the keys of the record line of row $1, one on each line.
inv5_keys() {
  awk -F ' [|] ' -v p="Record: \`$1\`" '
    $1 == p { n = split($3, f, "; "); for (i = 1; i <= n; i++) { sub(/=.*/, "", f[i]); print f[i] } }
  ' "$INV5_README"
}

# inv5_count counts the README lines that start with $1.
inv5_count() { awk -v p="$1" 'index($0, p) == 1 { n++ } END { print n + 0 }' "$INV5_README"; }

# inv5_form prints a fault for each record line that inv5_spec and inv5_keys would read
# wrong: three fields split by " | ", and each "; " piece of the third has the form key=<...>
# with a key of letters, digits, and _. So no description holds "; " or " | ".
inv5_form() {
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
  ' "$INV5_README"
}

# inv5_check_readme lists every fault at once, so one run shows them all: a file of the
# kit that is missing, a row with no section or no record line, a record line of no row,
# and a row with no function.
inv5_check_readme() {
  local faults= ids id n file line
  [ -f "$INV5_README" ] || m1_fail "no file $INV5_README"
  for file in $INV5_FILES; do
    [ -f "$INV5_DIR/$file" ] || faults="$faults; no file $file"
  done
  ids=$(inv5_ids)
  for id in $ids; do
    n=$(inv5_count "## \`$id\`:")
    [ "$n" = 1 ] || faults="$faults; $n sections for $id"
    n=$(inv5_count "Record: \`$id\` | ")
    [ "$n" = 1 ] || faults="$faults; $n record lines for $id"
    declare -F "inv5_$(inv5_lower "$id")" > /dev/null || faults="$faults; no function for $id"
  done
  for id in $(sed -n 's/^Record: `\([^`]*\)`.*/\1/p' "$INV5_README"); do
    printf '%s\n' "$ids" | grep -qxF -- "$id" || faults="$faults; record line with unknown id $id"
  done
  while IFS= read -r line; do
    [ -z "$line" ] || faults="$faults; $line"
  done << EOF
$(inv5_form)
EOF
  [ -z "$faults" ] || m1_fail "README:${faults#;}"
}

# inv5_syntax runs bash -n on each script of the kit, and node --check on the boot file
# when node is on the PATH.
inv5_syntax() {
  local file faults= n=0
  for file in $INV5_SCRIPTS; do
    n=$((n + 1))
    /bin/bash -n "$INV5_DIR/$file" 2> /dev/null || faults="$faults $file"
  done
  [ -z "$faults" ] || m1_fail "bash -n failed for:$faults"
  printf 'PREREQ bash -n: %s scripts pass\n' "$n"
  if ! command -v node > /dev/null 2>&1; then
    printf 'NOTE node: not on the PATH, so no node --check of inv5_boot.js\n'
    return 0
  fi
  node --check "$INV5_DIR/inv5_boot.js" > /dev/null 2>&1 || m1_fail "node --check failed for inv5_boot.js"
  printf 'PREREQ node --check: inv5_boot.js passes\n'
}

inv5_prereqs() {
  local id
  printf 'PREREQ gate archives: release/v0.5.0 and release/v0.5.1 in M1_BIN, from make gate-archive\n'
  printf 'PREREQ tools rsync, perl, shasum, stat, curl, tar, nc, sandbox-exec, plutil, xattr, codesign, spctl, sqlite3: of macOS\n'
  printf 'PREREQ go: on the PATH, for the fake extension of K9 (test/fakeext), unless M1_BIN has fakeext\n'
  printf 'PREREQ guest: K5 and K14 run only in the tart guest %s (hw.model starts with VirtualMac), in place or through tart exec\n' "$INV5_GUEST"
  printf 'PREREQ network: none, no row leaves the computer\n'
  inv5_check_readme
  # A wrong id would skip every row, and the run would pass with no row run.
  for id in $INV5_ONLY; do
    inv5_ids | grep -qxF -- "$id" || m1_fail "INV5_ONLY names no row $id"
  done
  inv5_syntax
}

# === The record ===

# inv5_ev prints the path of one evidence file.
inv5_ev() { printf '%s/evidence/%s' "$LBA_GATE_OUT" "$1"; }

# inv5_set adds one field to the record of the row. The step is a subshell and a failed
# step keeps its fields, so they live in a file. A row holds no guess, so an empty value
# says that it has no measure. A value keeps its text, but "; " and newlines would break
# the form of the record, so they go.
inv5_set() {
  local value=${2:-not measured: no value}
  value=$(printf '%s' "$value" | tr '\n' ' ' | sed 's/; /, /g; s/;$/,/')
  printf '%s=%s; ' "$1" "$value" >> "$(inv5_ev "$INV5_ITEM.fields")"
  printf '%s\n' "$1" >> "$(inv5_ev "$INV5_ITEM.keys")"
}

# inv5_bad keeps one failed check of the row. A failed check is a finding, not a failure:
# the row ends with the status failed, and FAIL and the owner at its end.
inv5_bad() {
  printf '%s\n' "$*" >> "$(inv5_ev "$INV5_ITEM.fails")"
  printf 'NOTE check of %s failed: %s\n' "$INV5_ITEM" "$*"
}

# inv5_fields prints the fields of row $1 as one line.
inv5_fields() {
  local file
  file=$(inv5_ev "$1.fields")
  [ -s "$file" ] || return 0
  tr '\n' ' ' < "$file" | sed 's/; *$//'
}

# inv5_row_end gives each key of the record line that the row did not set a not measured
# value, so a row never loses a field, and it adds FAIL and the owner for a failed check.
inv5_row_end() {
  local key fails owner
  for key in $(inv5_keys "$INV5_ITEM"); do
    grep -qxF -- "$key" "$(inv5_ev "$INV5_ITEM.keys")" 2> /dev/null ||
      inv5_set "$key" "not measured: the row gave no value"
  done
  fails=$(awk 'NF' "$(inv5_ev "$INV5_ITEM.fails")" 2> /dev/null | awk '{ printf "%s%s", sep, $0; sep = " / " }')
  [ -n "$fails" ] || return 0
  owner=$(inv5_field "$INV5_ITEM" 3)
  inv5_set FAIL "$fails"
  inv5_set owner "$owner"
  : > "$(inv5_ev "$INV5_ITEM.failed")"
  printf 'NOTE FAIL %s (%s): %s\n' "$INV5_ITEM" "$owner" "$fails"
}

# The rows go to records-m5.rows as the rows end, and m1_at_exit writes records-m5.md: the
# table in the order of the list, then the line of END. A row that did not pass has
# BLOCKED and the fields that it had.
m1_row() {
  local id=$1 status=verified text=$3 spec
  if [ "$id" = END ]; then
    printf 'END %s: %s\n' "$2" "$(m1_scrub "$text")" > "$LBA_GATE_OUT/records-m5.end"
    return 0
  fi
  if [ "$2" != PASS ]; then
    status=failed
    text=$(m1_scrub "BLOCKED: ${text%.}. $(inv5_fields "$id")")
  elif [ -e "$(inv5_ev "$id.failed")" ]; then
    status=failed
  fi
  spec=$(inv5_spec "$id")
  printf '| %s | %s | %s | %s | %s | %s | %s |\n' \
    "$(date +%F)" "$M1_CHROME_VERSION" "$INV5_MAC" "$id" "${spec:--}" "$status" "$text" >> "$LBA_GATE_OUT/records-m5.rows"
}

# m1_at_exit replaces the hook of the frame. A row with no record gets a failed row, so a
# run that stopped early still shows each row. The hook runs under set -e, so each command
# that can fail is guarded.
m1_at_exit() {
  local id rows file
  cc2_server_stop || true
  [ "$INV5_STARTED" = 1 ] || return 0 # inv5_start made the evidence folder first.
  rows=$LBA_GATE_OUT/records-m5.rows
  file=$LBA_GATE_OUT/records-m5.md
  for id in $(inv5_ids); do
    if grep -qsF "| $id |" "$rows"; then
      continue
    fi
    if inv5_skipped "$id"; then
      m1_row "$id" FAIL "not run: INV5_ONLY is $INV5_ONLY" || true
    else
      m1_row "$id" FAIL "the run stopped before this row" || true
    fi
  done
  {
    printf '| Date | Chrome | macOS | ID | Spec | Status | Record |\n|---|---|---|---|---|---|---|\n'
    for id in $(inv5_ids); do
      grep -F "| $id |" "$rows" | head -n 1
    done
    printf '\n'
    if [ -s "$LBA_GATE_OUT/records-m5.end" ]; then
      cat -- "$LBA_GATE_OUT/records-m5.end"
    else
      printf 'END: it did not run.\n'
    fi
  } > "$file" || true
  printf 'RECORDS %s\n' "$file"
}

# === The homes, the copies, and the server ===

# inv5_server serves test/pages and the gate archives (the asset routes of #481), as
# cc2_server of the frame does for the pages alone.
inv5_server() {
  local err=$LBA_GATE_OUT/server.err n=0
  : > "$err"
  : > "$LBA_GATE_OUT/server.log" # The server appends, and a request of an earlier run must not count.
  CC2_PORT=
  "$M1_BIN/server" --addr 127.0.0.1:0 --pages "$M1_ROOT/test/pages" --log "$LBA_GATE_OUT/server.log" \
    --assets "$M1_BIN/release" < /dev/null > /dev/null 2> "$err" &
  CC2_SERVER_PID=$!
  while [ -z "$CC2_PORT" ]; do
    [ "$n" -lt 100 ] || m1_fail "no port in $err"
    sleep 0.1
    n=$((n + 1))
    CC2_PORT=$(sed -n 's|^listening on http://127\.0\.0\.1:\([0-9][0-9]*\)$|\1|p' "$err")
  done
}

# inv5_tagged fails the step for an lba with no tag lbatest, as m1_prereqs does: a build
# with no tag ignores the scratch variables, so it would reach the real Chrome.
inv5_tagged() {
  grep -aq LBA_TEST_CHROME_HOME "$1" || m1_fail "$1 has no tag lbatest"
}

# inv5_copy makes a copy of the extension in $1, with no node_modules.
inv5_copy() {
  rm -rf -- "$1"
  rsync -a --exclude=/node_modules "$M1_ROOT/extension/" "$1/" || m1_fail "no copy of the extension in $1"
}

# inv5_tap changes the copy $1 into a tap copy, as tap_install of
# test/acceptance/m1_lifecycle.sh and installTap of gaterun do: the tap goes first in the
# worker, with the port of the page server of this run in its TAP line, and the manifest
# names that server.
inv5_tap() {
  local dest=$1 tmp line="const TAP = \"http://127.0.0.1:$CC2_PORT/gate-tap/\";"
  sed "s|^const TAP = \".*|$line|" "$M1_ROOT/test/gate/tap/gate_tap.js" > "$dest/dist/gate_tap.js" || m1_fail "no tap in $dest"
  [ "$(grep -cxF -- "$line" "$dest/dist/gate_tap.js")" = 1 ] || m1_fail "the tap of $dest has no TAP line of this run"
  tmp=$dest/dist/worker.js.tap
  { printf 'import "./gate_tap.js";\n' && cat -- "$dest/dist/worker.js"; } > "$tmp" || m1_fail "no worker with the tap in $dest"
  mv -f -- "$tmp" "$dest/dist/worker.js"
  tmp=$dest/manifest.json.tap
  /usr/bin/jq --arg host "http://127.0.0.1:$CC2_PORT/*" 'del(.content_security_policy) | .host_permissions = ((.host_permissions // []) + [$host])' \
    "$dest/manifest.json" > "$tmp" || m1_fail "the manifest of $dest is not JSON"
  mv -f -- "$tmp" "$dest/manifest.json"
}

# cc2_prepare replaces the prepare of the frame: the home of the frame, which gets no
# Chrome, then the server, because the tap copy holds its port, then the two copies of the
# extension that most rows load. m1_main runs it in the main shell, so the export lines
# stay for each step.
cc2_prepare() {
  local exports v
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  for v in $INV5_VERSIONS; do
    [ -f "$M1_BIN/release/v$v/lba-$v-darwin-arm64.tar.gz" ] || m1_fail "no gate archive of $v in $M1_BIN/release: run make gate-archive"
  done
  INV5_MAC=$(/usr/bin/sw_vers -productVersion) || m1_fail "no macOS version from sw_vers"
  INV5_MODEL=$(/usr/sbin/sysctl -n hw.model) || m1_fail "no hw.model from sysctl"
  printf 'PREREQ macOS: %s, hw.model %s\n' "$INV5_MAC" "$INV5_MODEL"
  exports=$(m1_scratch prepare) || m1_fail "scratch prepare failed"
  eval "$exports"
  : "${LBA_TEST_CHROME_HOME:?}" "${LBA_TEST_ROOT:?}" "${LBA_GATE_OUT:?}"
  INV5_BASE=$(dirname "$LBA_TEST_CHROME_HOME")
  inv5_start
  inv5_server
  inv5_copy "$LBA_GATE_OUT/ext"
  inv5_copy "$LBA_GATE_OUT/ext-tap"
  inv5_tap "$LBA_GATE_OUT/ext-tap"
}

# inv5_start clears what an earlier run left in the output folder, so no old row counts.
inv5_start() {
  rm -f -- "$LBA_GATE_OUT/records-m5.md" "$LBA_GATE_OUT/records-m5.rows" "$LBA_GATE_OUT/records-m5.end"
  rm -rf -- "$LBA_GATE_OUT/evidence"
  mkdir -- "$LBA_GATE_OUT/evidence"
  INV5_STARTED=1
}

# inv5_home <name> makes a new scratch home and root for the row, beside those of the
# frame, and makes them the home and the root of the step. The list of the homes of the
# row is a file, because inv5_item stops them after the row, whatever ended it.
inv5_home() {
  local name=$1 exports
  [ -n "$INV5_BASE" ] || m1_fail "no folder of the scratch homes"
  exports=$(m1_scratch prepare --home "$INV5_BASE/home-$name" --root "$INV5_BASE/root-$name" --out "$LBA_GATE_OUT") ||
    m1_fail "scratch prepare failed for the home $name"
  eval "$exports"
  CC2_PID=
  m1_scratch_home "home $name"
  printf '%s|%s\n' "$LBA_TEST_CHROME_HOME" "$LBA_TEST_ROOT" >> "$(inv5_ev "$INV5_ITEM.homes")"
  mkdir -p -- "$LBA_TEST_ROOT/inv5"
}

# inv5_homes_end stops the Chromes of the homes of the row, and the helpers that the row
# left. After a row that passed, stop --pass also removes each home. After a blocked row
# the homes stay for a look, and the next prepare of the same name moves them aside.
inv5_homes_end() {
  local rc=$1 home root pid bad=
  if [ -f "$(inv5_ev "$INV5_ITEM.pids")" ]; then
    while read -r pid; do
      case $pid in '' | *[!0-9]*) continue ;; esac
      kill -TERM "$pid" 2> /dev/null || true
    done < "$(inv5_ev "$INV5_ITEM.pids")"
  fi
  [ -f "$(inv5_ev "$INV5_ITEM.homes")" ] || return 0
  while IFS='|' read -r home root; do
    [ -n "$home" ] && [ -n "$root" ] || continue
    if [ "$rc" = 0 ]; then
      LBA_TEST_CHROME_HOME=$home LBA_TEST_ROOT=$root "$M1_BIN/scratch" stop --pass >> "$LBA_GATE_OUT/scratch.log" 2>&1 || bad="$bad ${home##*/}"
    else
      LBA_TEST_CHROME_HOME=$home LBA_TEST_ROOT=$root "$M1_BIN/scratch" stop >> "$LBA_GATE_OUT/scratch.log" 2>&1 || true
    fi
  done < "$(inv5_ev "$INV5_ITEM.homes")"
  [ -z "$bad" ] || m1_fail "scratch stop --pass failed for:$bad, see scratch.log"
}

# inv5_stop stops the Chrome of the step, with the lines of scratch in scratch.log. Call
# it as a plain command, never in $( ), because m1_fail must end the step.
inv5_stop() { m1_scratch stop >> "$LBA_GATE_OUT/scratch.log" 2>&1 || m1_fail "scratch stop failed${1:+ $1}"; }

# inv5_bg keeps the pid of a helper of the row, so inv5_homes_end ends it.
inv5_bg() { printf '%s\n' "$1" >> "$(inv5_ev "$INV5_ITEM.pids")"; }

# inv5_setup loads the copy $1 of the extension into the profile $2 of the home of the
# step, by default Default, and sets CC2_EXT_ID.
inv5_setup() {
  local ext=$1 profile=${2:-Default} id
  if [ "$profile" = Default ]; then
    id=$(m1_scratch setup --ext "$ext" 2>> "$LBA_GATE_OUT/scratch.log") || m1_fail "scratch setup failed for $ext, see scratch.log"
  else
    id=$(m1_scratch setup --ext "$ext" --profile "$profile" 2>> "$LBA_GATE_OUT/scratch.log") ||
      m1_fail "scratch setup failed for $ext in $profile, see scratch.log"
  fi
  [ -n "$id" ] || m1_fail "scratch setup gave no extension ID"
  CC2_EXT_ID=$id
}

# inv5_reg sets M1_FILE to the registration file of the home of the step.
inv5_reg() { m1_scratch_file registration "NativeMessagingHosts/lba.host.json"; }

# inv5_register writes the registration file of the home of the step with the gate lba.
inv5_register() {
  "$M1_BIN/lba" register >> "$LBA_GATE_OUT/lba.log" 2>&1 || m1_fail "lba register failed, see lba.log"
}

# inv5_reg_edit <jq filter> [jq arguments] changes the registration file of the home.
inv5_reg_edit() {
  local filter=$1 file tmp
  shift
  inv5_reg
  file=$M1_FILE
  tmp=$file.inv5
  /usr/bin/jq "$@" "$filter" "$file" > "$tmp" || m1_fail "the registration file $file is not JSON"
  mv -f -- "$tmp" "$file"
  chmod 644 "$file"
}

# inv5_rel prints its text with the root and the home of the step, and the folder of the
# gate tools, as fixed words, so a record holds no path of this computer.
inv5_rel() {
  local text=$*
  [ -z "${LBA_TEST_ROOT:-}" ] || text=${text//"$LBA_TEST_ROOT"/<root>}
  [ -z "${LBA_TEST_CHROME_HOME:-}" ] || text=${text//"$LBA_TEST_CHROME_HOME"/<home>}
  text=${text//"$M1_BIN"/<bin>}
  text=${text//"$LBA_GATE_OUT"/<out>}
  printf '%s' "$text"
}

# inv5_ms prints the epoch time in milliseconds.
inv5_ms() { /usr/bin/perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'; }

# inv5_le is true when the number $1 is $2 or less. A time has a decimal, which the
# test of bash does not take.
inv5_le() { /usr/bin/perl -e 'exit($ARGV[0] <= $ARGV[1] ? 0 : 1)' "$1" "$2"; }

# inv5_secs prints the seconds from the time $1 in ms to now, with one decimal.
inv5_secs() { /usr/bin/perl -MTime::HiRes=time -e 'printf "%.1f\n", time() - $ARGV[0] / 1000' "$1"; }

# === The probes ===

# inv5_once <name> <program> <list> [flags] runs one probe to its end in the foreground,
# on <program> mcp, as cc1_once does on the gate lba.
inv5_once() {
  local name=$1 prog=$2 list=$3 rc=0
  shift 3
  printf '[%s]\n' "$list" > "$LBA_GATE_OUT/$name.json"
  "$M1_BIN/probe" --calls "$LBA_GATE_OUT/$name.json" -- "$prog" mcp "$@" \
    < /dev/null > "$LBA_GATE_OUT/$name.out" 2> "$LBA_GATE_OUT/$name.err" || rc=$?
  [ "$rc" = 0 ] || m1_fail "probe $name exited with $rc, see $name.out"
}

# inv5_probe <name> <program> <list> [flags] starts one probe in the background, on
# <program> mcp, as cc2_probe does on the gate lba. cc2_probe_stop ends it.
inv5_probe() {
  local name=$1 prog=$2 list=$3 fin=$LBA_GATE_OUT/$1.done
  shift 3
  CC2_OUT=$LBA_GATE_OUT/$name.out
  rm -f -- "$fin"
  : > "$CC2_OUT"
  printf '[%s,{"wait_file":"%s","timeout":"300s"}]\n' "$list" "$fin" > "$LBA_GATE_OUT/$name.json"
  "$M1_BIN/probe" --calls "$LBA_GATE_OUT/$name.json" --call-timeout 300s -- "$prog" mcp "$@" \
    < /dev/null > "$CC2_OUT" 2> "$LBA_GATE_OUT/$name.err" &
  INV5_PROBE_PID=$!
  CC2_PROBES="$CC2_PROBES $!:$name"
  trap cc2_probe_stop EXIT
}

# inv5_read_page prints a read_page step on one tab. The id is raw JSON.
inv5_read_page() { printf '{"call":"read_page","args":{"tab_id":%s,"filter":"interactive"},"timeout":"30s"}' "$1"; }

# inv5_wait prints a wait_file step on the file $1 of the output folder, and removes that
# file first, so a release of an earlier run does not count.
inv5_wait() {
  rm -f -- "$LBA_GATE_OUT/$1"
  printf '{"wait_file":"%s/%s","timeout":"300s"}' "$LBA_GATE_OUT" "$1"
}

# inv5_go releases the wait on the file $1.
inv5_go() { : > "$LBA_GATE_OUT/$1"; }

# inv5_reply <name> <step> [wait] prints the reply of one list step of a probe as one
# line of JSON: the text of the tool result, or the status of the probe line. With wait
# as $3 it waits for the line, as cc2_step_line does for a probe in the background.
inv5_reply() {
  local out=$LBA_GATE_OUT/$1.out line=
  if [ "${3:-}" = wait ]; then
    line=$(cc2_step_line "$out" "$2") || line=
  else
    line=$(/usr/bin/jq -c --argjson s "$2" 'select(.kind == "call" and .step == $s)' "$out" 2> /dev/null | head -n 1) || line=
  fi
  if [ -z "$line" ]; then
    printf '{"probe":"no reply"}\n'
    return 0
  fi
  printf '%s\n' "$line" | /usr/bin/jq -c '
    if .status == "result" then (.text | fromjson? // {probe: "no JSON", text: .})
    else {probe: .status, raw: (.raw // null)} end' 2> /dev/null || printf '{"probe":"bad line"}\n'
}

# inv5_short prints a reply as a short text for a record: the code, the message, and the
# fix of a failure, or ok with what the result names.
inv5_short() {
  printf '%s\n' "$1" | /usr/bin/jq -r '
    if .probe then "probe: \(.probe)"
    elif .code then "\(.code): \(.message) Fix: \(.fix) (source \(.source))"
    else "ok" + (if .result.paired != null then " paired=\(.result.paired)" else "" end)
      + (if .result.started != null then " started=\(.result.started)" else "" end)
      + (if .result.lba_version != null then " lba_version=\(.result.lba_version)" else "" end)
      + (if .result.status != null then " status=\(.result.status)" else "" end)
      + (if .tab_id != null then " tab" else "" end)
    end' 2> /dev/null || printf 'not measured: a reply that is no JSON'
}

# inv5_is <reply> <jq filter> is true when the reply fits the filter.
inv5_is() { printf '%s\n' "$1" | /usr/bin/jq -e "$2" > /dev/null 2>&1; }

# inv5_audit_ms <from> <tool> prints the ms of the last end line of the tool in the audit
# log of the home after its first <from> bytes, or nothing.
inv5_audit_ms() {
  m1_since "$(m1_audit_file)" "$1" | /usr/bin/jq -r --arg t "$2" 'select(.event == "end" and .tool == $t) | .ms' 2> /dev/null | tail -n 1
}

# inv5_ready waits for the first host link of the Chrome of the step, as cc1_ready does.
# With a program as $1 it asks through that program.
inv5_ready() {
  local prog=${1:-$M1_BIN/lba} n=0 block
  while [ "$n" -lt "$CC1_READY_TRIES" ]; do
    inv5_once inv5-ready "$prog" "$CC2_STATUS"
    block=$(inv5_reply inv5-ready 1)
    if inv5_is "$block" '.code == null and .browser.name'; then
      return 0
    fi
    n=$((n + 1))
  done
  m1_fail "no browser after $CC1_READY_TRIES tries of browser_status: $block"
}

# inv5_pair answers the pairing prompt of the Chrome of the step with Confirm, as
# cc1_bind does, so a later call of a daemon with --profile Default finds a record.
inv5_pair() {
  cc2_probe "$1" "$CC2_STATUS,$CC2_LAUNCH" --profile Default
  cc2_click Confirm
  cc2_want_step 2 '.code == null and .result.paired == true' "browser_launch of the pairing"
  cc2_probe_end
}

# inv5_pair_site pairs, and then opens a loopback page and answers the site prompt with
# "Always allow", as T19 of the frame does. So the store of the extension has the answer
# for 127.0.0.1, and a later call on a page of the server waits on no prompt.
inv5_pair_site() {
  cc2_probe "$1" "$CC2_STATUS,$CC2_LAUNCH,$CC1_OPEN,$(cc1_nav "$(cc1_page text.html)")" --profile Default
  cc2_click Confirm
  cc2_click "Always allow"
  cc2_want_step 2 '.code == null and .result.paired == true' "browser_launch of the pairing"
  cc2_want_step 4 '.result.status == "complete"' "navigate after the site answer"
  cc2_probe_end
}

# inv5_host_pids prints each child of the scratch Chrome whose command has an origin
# argument: the native hosts. That a native host is a direct child of the browser process
# is general knowledge, as in cc7_host_pid.
inv5_host_pids() {
  local child cmd
  [ -n "$CC2_PID" ] || return 0
  for child in $(pgrep -P "$CC2_PID"); do
    cmd=$(/bin/ps -ww -o command= -p "$child" 2> /dev/null) || continue
    case $cmd in *" chrome-extension://"*) printf '%s\n' "$child" ;; esac
  done
}

# inv5_host_pid prints the one host of the scratch Chrome, and returns 1 for none or more.
inv5_host_pid() {
  local pids
  pids=$(inv5_host_pids)
  [ -n "$pids" ] && [ "$(printf '%s\n' "$pids" | grep -c '')" = 1 ] || return 1
  printf '%s\n' "$pids"
}

# inv5_host_wait waits up to $1 seconds for the one host, and prints its pid.
inv5_host_wait() {
  local end=$((SECONDS + $1)) pid
  until pid=$(inv5_host_pid); do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.5
  done
  printf '%s\n' "$pid"
}

# inv5_gone_in <pid> <seconds> [from] waits for the end of a process, and prints the
# seconds with one decimal, or returns 1 at the limit. The time counts from <from>, a
# time in ms from before the cause, or else from the call.
inv5_gone_in() {
  local pid=$1 limit=$2 from=${3:-}
  [ -n "$from" ] || from=$(inv5_ms)
  while kill -0 "$pid" 2> /dev/null; do
    if [ "$(($(inv5_ms) - from))" -ge "$((limit * 1000))" ]; then
      return 1
    fi
    sleep 0.1
  done
  inv5_secs "$from"
}

# === The tap and the server log ===

# inv5_mark sets the start of the part of the server log that the next reads see.
inv5_mark() { INV5_LOG_FROM=$(m1_size "$LBA_GATE_OUT/server.log"); }

# inv5_paths prints the path of each request of the server log after the mark.
inv5_paths() {
  m1_since "$LBA_GATE_OUT/server.log" "$INV5_LOG_FROM" | sed -n 's|.*"path":"\([^"]*\)".*|\1|p'
}

# inv5_tap_rows prints the tap rows after the mark: the path after /gate-tap/.
inv5_tap_rows() { inv5_paths | sed -n 's|^/gate-tap/||p'; }

# inv5_decode decodes the percent form of a tap field.
inv5_decode() { /usr/bin/perl -pe 's/%([0-9A-Fa-f]{2})/chr(hex($1))/ge'; }

# inv5_tap_value prints one field of a tap row, and returns 1 if the row has no such
# field, as tap_value of m1_lifecycle.sh.
inv5_tap_value() {
  local value=${1#*/$2=}
  [ "$value" != "$1" ] || return 1
  printf '%s\n' "${value%%/*}"
}

# inv5_host_error_rows prints the stored rows of the session key host_error after the
# mark. A row has value=, the JSON of the text of Chrome, or gone=1.
inv5_host_error_rows() { inv5_tap_rows | grep '^stored/' | grep '/key=host_error/' || true; }

# inv5_host_error <seconds> prints the message of the first stored row of host_error with
# a value after the mark: the text of chrome.runtime.lastError at the disconnect of the
# native port (extension/src/native.ts). It returns 1 when no row comes in time.
inv5_host_error() {
  local end=$((SECONDS + $1)) row value
  while :; do
    row=$(inv5_host_error_rows | grep '/value=' | head -n 1) || row=
    if [ -n "$row" ]; then
      value=$(inv5_tap_value "$row" value | inv5_decode)
      printf '%s\n' "$value" | /usr/bin/jq -r '.message' 2> /dev/null || printf '%s\n' "$value"
      return 0
    fi
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.5
  done
}

# === K1 ===

# inv5_untar puts the lba of the gate archive of version $1 into the folder $2.
inv5_untar() {
  mkdir -p -- "$2"
  /usr/bin/tar -xzf "$M1_BIN/release/v$1/lba-$1-darwin-arm64.tar.gz" -C "$2" lba || m1_fail "no lba from the gate archive of $1"
  inv5_tagged "$2/lba"
}

# inv5_lstart prints the start time of a process as epoch seconds.
inv5_lstart() {
  local text
  text=$(LC_ALL=C /bin/ps -o lstart= -p "$1" | tr -s ' ' | sed 's/^ //; s/ $//') || return 1
  LC_ALL=C /bin/date -j -f '%a %b %e %T %Y' "$text" +%s
}

inv5_k1() {
  local root link path cmd host1 host2 t_mv start2 block open_v
  inv5_home k1
  root=$LBA_TEST_ROOT
  link=$root/link/lba
  inv5_untar 0.5.0 "$root/prog"
  inv5_untar 0.5.1 "$root/new"
  mkdir -p -- "$root/link"
  ln -s "$root/prog/lba" "$link"
  "$link" register >> "$LBA_GATE_OUT/lba.log" 2>&1 || m1_fail "register through the link failed, see lba.log"
  inv5_reg
  path=$(/usr/bin/jq -r '.path' "$M1_FILE")
  inv5_set reg_path "$(inv5_rel "$path")"
  [ "$path" = "$link" ] || inv5_bad "register through the link wrote $(inv5_rel "$path"), not the link path"

  inv5_setup "$LBA_GATE_OUT/ext"
  cc2_start Default
  inv5_ready "$link"
  host1=$(inv5_host_wait 10) || m1_fail "no one host among the children of the scratch Chrome"
  cmd=$(/bin/ps -ww -o command= -p "$host1")
  inv5_set host_command "$(inv5_rel "$cmd")"
  case $cmd in
    "$link "*) ;;
    *) inv5_bad "the command of the host is not the link path" ;;
  esac

  inv5_probe k1-open "$link" "$CC2_STATUS,$(inv5_wait k1.a),$CC2_STATUS"
  block=$(inv5_reply k1-open 1 wait)
  open_v=$(printf '%s\n' "$block" | /usr/bin/jq -r '.result.lba_version // "none"')
  inv5_is "$block" '.code == null and .browser.name' || m1_fail "the open daemon found no browser before the rename: $block"

  t_mv=$(date +%s)
  mv -f -- "$root/new/lba" "$root/prog/lba" || m1_fail "the rename failed"
  sleep 1
  inv5_go k1.a
  block=$(inv5_reply k1-open 3 wait)
  inv5_set open_daemon_after "lba_version $open_v before the rename, then $(inv5_short "$block")"
  inv5_is "$block" '.code == null and .browser.name' || inv5_bad "the open daemon did not answer after the rename"
  kill -0 "$host1" 2> /dev/null || inv5_bad "the host that ran before the rename ended"

  inv5_once k1-new "$link" "$CC2_STATUS"
  block=$(inv5_reply k1-new 1)
  inv5_set new_daemon "$(inv5_short "$block")"
  inv5_is "$block" '.code == null and .browser.name and .result.lba_version == "0.5.1"' ||
    inv5_bad "the new daemon did not answer with lba_version 0.5.1"
  cc2_probe_end

  inv5_stop
  cc2_start Default
  inv5_ready "$link"
  host2=$(inv5_host_wait 10) || m1_fail "no one host after the new start of Chrome"
  start2=$(inv5_lstart "$host2") || start2=
  inv5_once k1-after "$link" "$CC2_STATUS"
  block=$(inv5_reply k1-after 1)
  inv5_set host_after_restart "pid changed: $([ "$host2" != "$host1" ] && printf yes || printf no), started $((${start2:-0} - t_mv)) s after the rename, command $(inv5_rel "$(/bin/ps -ww -o command= -p "$host2")"), host_version $(printf '%s\n' "$block" | /usr/bin/jq -r '.result.host_version // "null"'), then $(inv5_short "$block")"
  [ "$host2" != "$host1" ] || inv5_bad "the host has the same pid after the new start"
  [ -n "$start2" ] && [ "$start2" -ge "$t_mv" ] || inv5_bad "the new host did not start after the rename"
  inv5_is "$block" '.code == null and .browser.name' || inv5_bad "no browser after the new start of Chrome"
  inv5_stop
}

# === K2 ===

inv5_k2() {
  local rc=0 text pid t0 secs= block n=0 tries=0 row gone
  inv5_home k2
  inv5_setup "$LBA_GATE_OUT/ext-tap"
  "$M1_BIN/lba" unregister >> "$LBA_GATE_OUT/lba.log" 2>&1 || rc=$?
  inv5_reg
  [ ! -e "$M1_FILE" ] || m1_fail "a registration file after lba unregister"
  inv5_mark
  cc2_start Default
  pid=$CC2_PID
  text=$(inv5_host_error 45) || m1_fail "no stored line of host_error in 45 s with no registration file"
  # The worker tries one time more 1 s after the first failure, and that try would find a
  # file that the row wrote in that second. So the register waits for the stored line of
  # the second failure: after it only the alarm of 30 s connects.
  n=0
  until [ "$(inv5_host_error_rows | grep -c '/value=')" -ge 2 ] || [ "$n" -ge 40 ]; do
    n=$((n + 1))
    sleep 0.5
  done
  inv5_set host_error_before "$text ($(inv5_host_error_rows | grep -c '/value=' || true) stored lines before the register: the first failure and the try of 1 s)"

  t0=$(inv5_ms)
  inv5_register
  while [ "$(($(inv5_ms) - t0))" -lt 90000 ]; do
    tries=$((tries + 1))
    inv5_once k2-try "$M1_BIN/lba" "$CC2_STATUS"
    block=$(inv5_reply k2-try 1)
    if inv5_is "$block" '.code == null and .browser.name'; then
      secs=$(inv5_secs "$t0")
      break
    fi
  done
  if [ -n "$secs" ]; then
    inv5_set register_to_link_s "$secs (try $tries of browser_status, a new daemon for each try)"
    inv5_le "$secs" 35 || inv5_bad "the link came $secs s after the register, over 35 s"
  else
    inv5_set register_to_link_s "no link in 90 s ($tries tries), last reply $(inv5_short "$block")"
    inv5_bad "no link in 90 s after the register, with no Chrome start"
  fi
  if kill -0 "$pid" 2> /dev/null && [ "$(m1_scratch pid 2> /dev/null)" = "$pid" ]; then
    inv5_set chrome_pid "the same before and after"
  else
    inv5_set chrome_pid "changed"
    inv5_bad "the Chrome pid changed"
  fi
  # The alarm of the worker clears host_error at its next tick with an open port, 30 s
  # at most after the link (alarmTick, extension/src/native.ts).
  gone="no gone line in 40 s after the link"
  n=0
  while [ "$n" -lt 80 ]; do
    row=$(inv5_host_error_rows | grep '/gone=1' | head -n 1) || row=
    if [ -n "$row" ]; then
      gone="$(/usr/bin/perl -e 'printf "%.1f", ($ARGV[0] - $ARGV[1]) / 1000' "$(inv5_tap_value "$row" ms)" "$t0") s after the register, the line $row"
      break
    fi
    n=$((n + 1))
    sleep 0.5
  done
  inv5_set host_error_gone "$gone"
  inv5_set unregister_exit "$rc"
  inv5_stop
}

# === K3 ===

# inv5_windows prints the count of the windows of the scratch Chrome on the screen at
# layer 0, or "none" with no Chrome.
inv5_windows() {
  if [ -z "$CC2_PID" ] || ! kill -0 "$CC2_PID" 2> /dev/null; then
    printf 'none'
    return 0
  fi
  cc2_ui windows 2>> "$LBA_GATE_OUT/uidrive.log" | grep -c 'layer=0 onscreen=true' || true
}

# inv5_launch_off turns browser_launch off or on in the config file of the root.
inv5_launch_off() {
  mkdir -p -m 700 -- "$LBA_TEST_ROOT/config"
  if [ "$1" = off ]; then
    printf 'launch = false\n' > "$LBA_TEST_ROOT/config/config"
  else
    rm -f -- "$LBA_TEST_ROOT/config/config"
  fi
}

# inv5_k3_call <letter> <on|off> calls browser_status and then
# browser_launch through one probe, and sets the field <letter>_<on|off>. While the
# launch has no reply, a Confirm button of a pairing prompt gets its click, so the call
# ends, and the field says so.
inv5_k3_call() {
  local letter=$1 mode=$2 name=k3-$1-$2 from before after status launch s_ms l_ms n=0 confirm=no out
  inv5_launch_off "$mode"
  from=$(m1_size "$(m1_audit_file)")
  before=$(inv5_windows)
  cc2_probe "$name" "$CC2_STATUS,$CC2_LAUNCH"
  status=$(inv5_reply "$name" 1 wait)
  while [ "$n" -lt 150 ]; do
    launch=$(inv5_reply "$name" 2)
    inv5_is "$launch" '.probe == "no reply"' || break
    if [ -z "$CC2_PID" ]; then
      # A launch with no Chrome starts one. The frame takes its pid from the lock.
      if out=$(m1_scratch adopt --owner $$ 2> /dev/null); then
        cc2_take_pid "$out"
      fi
    elif [ "$confirm" = no ] && cc2_ui list --role AXButton --name Confirm > /dev/null 2>&1; then
      confirm=yes
      cc2_click Confirm
    fi
    n=$((n + 1))
    sleep 0.5
  done
  s_ms=$(inv5_audit_ms "$from" browser_status)
  l_ms=$(inv5_audit_ms "$from" browser_launch)
  after=$(inv5_windows)
  cc2_probe_stop || true
  inv5_set "${letter}_$mode" "status: $(inv5_short "$status") (${s_ms:-no} ms) / launch: $(inv5_short "$launch") (${l_ms:-no} ms) / Chrome windows $before before and $after after / pairing prompt answered with Confirm: $confirm"
  printf '%s\n%s\n' "$status" "$launch" > "$(inv5_ev "$name.replies")"
}

# inv5_k3_want <letter> <step 1|2> <jq filter> <text> checks one reply of the on run.
inv5_k3_want() {
  local reply
  reply=$(sed -n "${2}p" "$(inv5_ev "k3-$1-on.replies")")
  inv5_is "$reply" "$3" || inv5_bad "case $1: $4, got $(inv5_short "$reply")"
}

inv5_k3() {
  local out n
  # (a) Chrome runs with no extension: a prepared home with no setup.
  inv5_home k3a
  inv5_register
  cc2_start Default
  sleep 5
  inv5_k3_call a off
  inv5_k3_call a on
  inv5_k3_want a 1 '.code == "no_browser"' "browser_status wants no_browser"
  inv5_k3_want a 2 '.code == "extension_missing"' "browser_launch wants extension_missing"
  inv5_stop

  # (b) The extension runs with no registration file.
  inv5_home k3b
  inv5_setup "$LBA_GATE_OUT/ext"
  cc2_start Default
  sleep 5
  inv5_k3_call b off
  inv5_k3_call b on
  inv5_k3_want b 1 '.code == "no_browser"' "browser_status wants no_browser"
  inv5_k3_want b 2 '.code == "extension_missing"' "browser_launch wants extension_missing"
  inv5_stop

  # (c) No Chrome process. The run with launch off comes first, because the launch of the
  # other run starts Chrome.
  inv5_home k3c
  inv5_setup "$LBA_GATE_OUT/ext"
  inv5_register
  inv5_k3_call c off
  inv5_k3_call c on
  inv5_k3_want c 1 '.code == "no_browser"' "browser_status wants no_browser"
  inv5_k3_want c 2 '.code == null and .result.started == true' "browser_launch wants started true"
  inv5_stop

  # (d) Two profiles with the extension, both open, and no choice.
  inv5_home k3d
  inv5_setup "$LBA_GATE_OUT/ext"
  inv5_setup "$LBA_GATE_OUT/ext" "Profile 1"
  inv5_register
  cc2_start Default
  sleep 5
  out=$(m1_scratch second --profile "Profile 1" 2>&1) || m1_fail "scratch second failed for Profile 1: $out"
  n=0
  until [ "$(inv5_host_pids | grep -c '')" = 2 ]; do
    [ "$n" -lt 40 ] || m1_fail "no two hosts 20 s after the window of Profile 1: $(inv5_host_pids | tr '\n' ' ')"
    n=$((n + 1))
    sleep 0.5
  done
  inv5_k3_call d off
  inv5_k3_call d on
  inv5_k3_want d 1 '.code == "ambiguous_browser"' "browser_status wants ambiguous_browser"
  inv5_k3_want d 2 '.code == "ambiguous_browser"' "browser_launch wants ambiguous_browser"
  inv5_stop
}

# === K4 ===

# inv5_k4_start starts the Chrome of one case, sets the field c<n> to the text of the
# first stored line of host_error, keeps the text in a file, and stops that Chrome.
inv5_k4_start() {
  local n=$1 text
  inv5_mark
  cc2_start Default
  if [ "$n" = 7 ]; then
    inv5_k4_term
  fi
  rm -f -- "$(inv5_ev "k4-$n.none")"
  if ! text=$(inv5_host_error 45); then
    text="not measured: no stored line of host_error in 45 s"
    : > "$(inv5_ev "k4-$n.none")" # The check of the row reads this file, not the text.
  fi
  # The client of case 7 waits on k4.a. With no release, cc2_probe_stop would wait its
  # whole limit and then end the probe with a signal.
  [ "$n" != 7 ] || inv5_go k4.a
  cc2_probe_stop || true
  inv5_stop "in case $n"
  printf '%s\n' "$text" > "$(inv5_ev "k4-$n.text")"
  inv5_set "c$n" "$text"
}

# inv5_k4_term is case 7: a live host gets SIGTERM while a client is connected. The mark
# comes after the link, so the text is that of this disconnect.
inv5_k4_term() {
  local host
  inv5_ready
  cc2_probe k4-client "$CC2_STATUS,$(inv5_wait k4.a)"
  inv5_is "$(inv5_reply k4-client 1 wait)" '.code == null and .browser.name' || m1_fail "case 7: the client found no browser"
  host=$(inv5_host_pid) || m1_fail "case 7: no one host among the children of the scratch Chrome, no signal sent"
  inv5_mark
  kill -TERM "$host" || m1_fail "case 7: the TERM of host $host failed"
}

# inv5_k4_text prints the text of case $1, which inv5_k4_start kept.
inv5_k4_text() { cat -- "$(inv5_ev "k4-$1.text")"; }

# inv5_k4_state prints the state of the map of plan 8.1 for the text of case $1: H1 for the
# text of case 1, H2 for the text of case 5, and H3 for each other text.
inv5_k4_state() {
  local text
  text=$(inv5_k4_text "$1")
  if [ "$text" = "$(inv5_k4_text 1)" ]; then
    printf 'H1'
  elif [ "$text" = "$(inv5_k4_text 5)" ]; then
    printf 'H2'
  else
    printf 'H3'
  fi
}

inv5_k4() {
  local good n t1 t5 same=
  inv5_home k4
  inv5_setup "$LBA_GATE_OUT/ext-tap"
  inv5_register
  inv5_reg
  good=$LBA_TEST_ROOT/inv5/good.json
  cp -- "$M1_FILE" "$good"

  # 1: no registration file.
  rm -f -- "$M1_FILE"
  inv5_k4_start 1
  # 2: a file whose path names no file.
  cp -- "$good" "$M1_FILE"
  inv5_reg_edit '.path = $p' --arg p "$LBA_TEST_ROOT/inv5/no-such-program"
  inv5_k4_start 2
  # 3: a file whose path names a file with mode 0644.
  cp -- "$M1_BIN/lba" "$LBA_TEST_ROOT/inv5/lba-0644"
  chmod 644 "$LBA_TEST_ROOT/inv5/lba-0644"
  cp -- "$good" "$M1_FILE"
  inv5_reg_edit '.path = $p' --arg p "$LBA_TEST_ROOT/inv5/lba-0644"
  inv5_k4_start 3
  # 4: a file that is not JSON.
  printf 'this is not JSON\n' > "$M1_FILE"
  inv5_k4_start 4
  # 5: a file whose allowed_origins has another extension ID.
  cp -- "$good" "$M1_FILE"
  inv5_reg_edit '.allowed_origins = [$o]' --arg o "$INV5_OTHER_ORIGIN"
  inv5_k4_start 5
  # 6: a host that exits with code 1 at once.
  printf '#!/bin/sh\nexit 1\n' > "$LBA_TEST_ROOT/inv5/exit1.sh"
  chmod 755 "$LBA_TEST_ROOT/inv5/exit1.sh"
  cp -- "$good" "$M1_FILE"
  inv5_reg_edit '.path = $p' --arg p "$LBA_TEST_ROOT/inv5/exit1.sh"
  inv5_k4_start 6
  # 7: a live host that gets SIGTERM while a client is connected.
  cp -- "$good" "$M1_FILE"
  inv5_k4_start 7
  # 8: a file whose name is not lba.host.
  cp -- "$good" "$M1_FILE"
  inv5_reg_edit '.name = "lba.other"'
  inv5_k4_start 8

  t1=$(inv5_k4_text 1)
  t5=$(inv5_k4_text 5)
  for n in 1 2 3 4 5 6 7 8; do
    [ ! -e "$(inv5_ev "k4-$n.none")" ] || inv5_bad "case $n has no text"
  done
  for n in 5 6 7; do
    [ "$(inv5_k4_text "$n")" != "$t1" ] || same="$same 1=$n"
  done
  for n in 2 3 4 6 7 8; do
    [ "$(inv5_k4_text "$n")" != "$t5" ] || same="$same 5=$n"
  done
  if [ -n "$same" ]; then
    inv5_set h1_match "not usable: the text of case 1 or of case 5 cannot be told from the others ($same)"
    inv5_set h2_match "not usable, see h1_match"
    inv5_set states "H3 for each case: the fallback of plan AM51, see h1_match"
    inv5_bad "the text of case 1 or of case 5 equals the text of another case:$same, so only H3 holds (plan AM51)"
  else
    inv5_set h1_match "$t1"
    inv5_set h2_match "$t5"
    inv5_set states "case 2 $(inv5_k4_state 2), case 3 $(inv5_k4_state 3), case 4 $(inv5_k4_state 4), case 8 $(inv5_k4_state 8), by the rule: the text of h1_match gives H1, the text of h2_match gives H2, each other text gives H3"
  fi
}

# === K5 and K14: the guest ===

# inv5_guest_take reads the lines "<id> key=value" of the output $2 of a guest script into
# the fields of the row, and the lines "<id> FAIL text" into its failed checks.
inv5_guest_take() {
  local id=$1 file=$2 line rest
  while IFS= read -r line; do
    case $line in
      "$id FAIL "*) inv5_bad "${line#"$id FAIL "}" ;;
      "$id "*=*)
        rest=${line#"$id "}
        inv5_set "${rest%%=*}" "${rest#*=}"
        ;;
    esac
  done < "$file"
}

# inv5_guest_run <id> <script> [arguments] runs a guest script and takes its lines. On a
# guest (hw.model starts with VirtualMac) it runs in place. On another computer it goes
# through tart exec into the guest INV5_GUEST, after one check that the guest is one.
inv5_guest_run() {
  local id=$1 script=$2 out err rc=0 model
  shift 2
  out=$(inv5_ev "$(inv5_lower "$id")-guest.out")
  err=$(inv5_ev "$(inv5_lower "$id")-guest.err")
  case $INV5_MODEL in
    VirtualMac*)
      M1_BIN=$M1_BIN /bin/bash "$INV5_DIR/$script" "$@" > "$out" 2> "$err" || rc=$?
      ;;
    *)
      command -v tart > /dev/null 2>&1 || m1_fail "this computer is no guest and has no tart, so the guest $INV5_GUEST cannot be reached"
      model=$(tart exec "$INV5_GUEST" /usr/sbin/sysctl -n hw.model 2>> "$err") || m1_fail "tart exec $INV5_GUEST failed, so the guest cannot be reached"
      case $model in
        VirtualMac*) ;;
        *) m1_fail "hw.model of $INV5_GUEST is $model, not VirtualMac" ;;
      esac
      tart exec "$INV5_GUEST" /bin/bash "$INV5_GUEST_REPO/test/investigate/m5/$script" "$@" > "$out" 2> "$err" || rc=$?
      ;;
  esac
  inv5_guest_take "$id" "$out"
  [ "$rc" = 0 ] || m1_fail "$script exited with $rc: $(tail -n 1 "$err" 2> /dev/null)"
  # A script that printed no line gave no measure, whatever its exit code says.
  grep -q "^$id " "$out" || m1_fail "$script printed no $id line, see ${out##*/}"
}

inv5_k5() {
  # In place, the script uses the server of the run, which has the gate archives. Through
  # tart exec the port of this computer means nothing in the guest, so the script starts a
  # server of its own there.
  case $INV5_MODEL in
    VirtualMac*) inv5_guest_run K5 k5_guest.sh "$CC2_PORT" "$LBA_GATE_OUT/server.log" "$(inv5_ev k5)" ;;
    *) inv5_guest_run K5 k5_guest.sh ;;
  esac
}

inv5_k14() {
  case $INV5_MODEL in
    VirtualMac*)
      if [ "$INV5_K14_CLONE" = 1 ]; then
        inv5_guest_run K14 k14_guest.sh --clone "$(inv5_ev k14)"
        return 0
      fi
      inv5_guest_run K14 k14_guest.sh --in-place "$(inv5_ev k14)"
      # The row is blocked, and it keeps the fields of the parts that ran.
      m1_fail "part 2, the new Terminal window of part 3, and part 4 need tart exec and a clone of the guest image that goes after the row, and this guest is no such clone (INV5_K14_CLONE is not 1), so only part 1 and the two commands in the context of this run have a measure"
      ;;
    *) inv5_k14_clone ;;
  esac
}

# inv5_k14_clone is K14 from a computer that has tart: a clone of the guest image, the
# script through tart exec, and the end of the clone, so each grant of the row goes with
# it. The clone has a name of this run, and the kit deletes no other guest.
inv5_k14_clone() {
  local name=lba-inv5-k14-$$ out err rc=0 n=0 model repo share
  # The clone gets the folder above this repository as the share lba-repo, a name that
  # the kit gives, so the path of the repository in the clone follows from that mount, and
  # not from INV5_GUEST_REPO, which is the path in the guest INV5_GUEST. k14_guest.sh finds
  # its root from its own path, so the name of the share is free.
  share=lba-repo
  repo="$INV5_SHARES/$share/$(basename "$M1_ROOT")"
  out=$(inv5_ev k14-guest.out)
  err=$(inv5_ev k14-guest.err)
  command -v tart > /dev/null 2>&1 || m1_fail "this computer is no guest and has no tart, so no clone of $INV5_GUEST can run"
  tart clone "$INV5_GUEST" "$name" >> "$err" 2>&1 || m1_fail "tart clone $INV5_GUEST $name failed"
  tart run --dir="$share:$(dirname "$M1_ROOT")" "$name" >> "$err" 2>&1 &
  inv5_bg $!
  until model=$(tart exec "$name" /usr/sbin/sysctl -n hw.model 2>> "$err"); do
    if [ "$n" -ge 60 ]; then
      tart stop "$name" >> "$err" 2>&1 || true
      tart delete "$name" >> "$err" 2>&1 || true
      m1_fail "the clone $name gave no answer to tart exec in 120 s"
    fi
    n=$((n + 1))
    sleep 2
  done
  tart exec "$name" /bin/bash "$repo/test/investigate/m5/k14_guest.sh" --clone > "$out" 2>> "$err" || rc=$?
  tart stop "$name" >> "$err" 2>&1 || true
  tart delete "$name" >> "$err" 2>&1 || m1_fail "tart delete $name failed: the clone stays, with the grants of the row"
  inv5_guest_take K14 "$out"
  grep -q '^K14 ' "$out" || m1_fail "k14_guest.sh printed no K14 line in the clone, see ${out##*/}"
  [ "$rc" = 0 ] || m1_fail "k14_guest.sh exited with $rc in the clone (hw.model $model): $(tail -n 1 "$err" 2> /dev/null)"
}

# === K6 ===

inv5_k6() {
  local dir profile wrap host1 host2 daemon1 daemon2 d_state h_state name=k6-session tab='"$tab.tab_id"' n block label session= rc_sb rc_plain=0 lines
  inv5_home k6
  dir=$LBA_TEST_ROOT/inv5
  profile=$dir/no-network.sb
  wrap=$dir/lba-sb
  printf '%s\n' "$INV5_SB" > "$profile"
  printf '#!/bin/sh\nexec /usr/bin/sandbox-exec -f "%s" "%s" "$@"\n' "$profile" "$M1_BIN/lba" > "$wrap"
  chmod 755 "$wrap"
  inv5_set profile "$(printf '%s' "$INV5_SB" | tr '\n' ' ')"
  inv5_setup "$LBA_GATE_OUT/ext"
  inv5_register
  inv5_reg_edit '.path = $p' --arg p "$wrap"
  cc2_start Default
  inv5_ready
  # The pairing and the site answer go through a daemon with no sandbox profile, because
  # browser_launch runs a Chrome process, which is not a part of the session of the row.
  # The host of this Chrome is under the profile from its start.
  inv5_pair_site k6-pair

  inv5_probe "$name" "$wrap" "$(inv5_wait k6.go),$CC2_STATUS,$CC1_OPEN,$(cc1_nav "$(cc1_page text.html)"),$(inv5_read_page "$tab"),$(cc1_tab_call tab_close "$tab")" --profile Default
  sleep "$CC2_SETTLE"
  host1=$(inv5_host_pid) || m1_fail "no one host among the children of the scratch Chrome"
  daemon1=$(pgrep -P "$INV5_PROBE_PID" | head -n 1)
  [ -n "$daemon1" ] || m1_fail "no daemon below the probe"
  inv5_go k6.go
  n=1
  for label in browser_status tab_open navigate read_page tab_close; do
    n=$((n + 1))
    block=$(inv5_reply "$name" "$n" wait)
    printf '%s\n' "$block" >> "$(inv5_ev k6-replies.jsonl)"
    inv5_is "$block" '.probe == null and .code == null' || inv5_bad "step $n of the session failed: $(inv5_short "$block")"
    session="$session / $label $(inv5_short "$block")"
  done
  inv5_set session "${session# / }"
  host2=$(inv5_host_pid) || host2=none
  daemon2=$(pgrep -P "$INV5_PROBE_PID" | head -n 1)
  /bin/ps -p "$daemon1" > /dev/null 2>&1 && d_state=alive || d_state=ended
  /bin/ps -p "$host1" > /dev/null 2>&1 && h_state=alive || h_state=ended
  inv5_set pids "daemon pid $daemon1 before the first call and ${daemon2:-none} after the last, $d_state / host pid $host1 before and $host2 after, $h_state / daemon command $(inv5_rel "$(/bin/ps -ww -o command= -p "$daemon1" 2> /dev/null)"), host command $(inv5_rel "$(/bin/ps -ww -o command= -p "$host1" 2> /dev/null)")"
  [ "$daemon1" = "$daemon2" ] && [ "$d_state" = alive ] || inv5_bad "the daemon under the profile ended"
  [ "$host1" = "$host2" ] && [ "$h_state" = alive ] || inv5_bad "the host under the profile ended"
  cc2_probe_end
  inv5_stop

  # The control: the same profile ends a program that does connect.
  # A shell of its own takes the line that bash prints for a killed child.
  rc_sb=$(/bin/sh -c '/usr/bin/sandbox-exec -f "$1" /usr/bin/nc -z -w 2 127.0.0.1 "$2" > /dev/null 2>&1; echo $?' sh "$profile" "$CC2_PORT" 2> /dev/null)
  /usr/bin/nc -z -w 2 127.0.0.1 "$CC2_PORT" > /dev/null 2>&1 || rc_plain=$?
  inv5_set control "nc under the profile exit $rc_sb, nc with no profile exit $rc_plain"
  [ "$rc_sb" = 137 ] || inv5_bad "the control under the profile exited with $rc_sb, want 137"
  [ "$rc_plain" = 0 ] || inv5_bad "the control with no profile exited with $rc_plain, want 0"
  lines=$(/usr/bin/log show --last 5m --predicate 'sender == "Sandbox"' 2> /dev/null | grep -c 'nc(' || true)
  inv5_set sandbox_log "$lines lines of log show with nc( in the last 5 minutes (a fact with no pass rule)"
}

# === K7 ===

# inv5_k7_copy <dest> <name> <csp|plain> <tap|notap> makes one test copy: the boot file
# first in the worker, the key of the manifest with csp, and the gate tap with tap.
inv5_k7_copy() {
  local dest=$1 name=$2 tmp base copy
  inv5_copy "$dest"
  base="const BASE = \"http://127.0.0.1:$CC2_PORT\";"
  copy="const COPY = \"$name\";"
  sed -e "s|^const BASE = \".*|$base|" -e "s|^const COPY = \".*|$copy|" "$INV5_DIR/inv5_boot.js" > "$dest/dist/inv5_boot.js" ||
    m1_fail "no boot file in $dest"
  [ "$(grep -cxF -- "$base" "$dest/dist/inv5_boot.js")" = 1 ] && [ "$(grep -cxF -- "$copy" "$dest/dist/inv5_boot.js")" = 1 ] ||
    m1_fail "the boot file of $dest has no BASE or COPY line of this run"
  tmp=$dest/dist/worker.js.inv5
  { printf 'import "./inv5_boot.js";\n' && cat -- "$dest/dist/worker.js"; } > "$tmp" || m1_fail "no worker with the boot file in $dest"
  mv -f -- "$tmp" "$dest/dist/worker.js"
  [ "$4" != tap ] || inv5_tap "$dest"
  # The manifest comes after the tap, because inv5_tap removes the key (#493). The product
  # manifest has the key from #493 on, so each copy that is not csp removes it.
  tmp=$dest/manifest.json.inv5
  if [ "$3" = csp ]; then
    /usr/bin/jq --arg csp "$INV5_CSP" '.content_security_policy = {extension_pages: $csp}' "$dest/manifest.json" > "$tmp" ||
      m1_fail "the manifest of $dest is not JSON"
  else
    /usr/bin/jq 'del(.content_security_policy)' "$dest/manifest.json" > "$tmp" || m1_fail "the manifest of $dest is not JSON"
  fi
  mv -f -- "$tmp" "$dest/manifest.json"
}

# inv5_k7_fetch prints the count of the fetch lines of the copy $1 after the mark.
inv5_k7_fetch() { inv5_paths | grep -c "^/204?page=inv5&ev=fetch&copy=$1\$" || true; }

# inv5_k7_run <name> <dest> runs the session of one copy and sets the field <name>.
inv5_k7_run() {
  local name=$1 dest=$2 id probe=k7-$1 tab='"$tab.tab_id"' block parts= prompt panel fetch n rc
  inv5_home "k7$name"
  if ! id=$(m1_scratch setup --ext "$dest" 2> "$(inv5_ev "k7-$name-setup.err")"); then
    inv5_set "$name" "the extension did not load: $(inv5_rel "$(tail -n 1 "$(inv5_ev "k7-$name-setup.err")")")"
    inv5_bad "the copy $name did not load"
    return 0
  fi
  CC2_EXT_ID=$id
  inv5_register
  cc1_pin
  inv5_mark
  cc2_start Default
  inv5_ready
  cc2_probe "$probe" "$CC2_LAUNCH,$CC2_STATUS,$CC1_OPEN,$(cc1_nav "$(cc1_page m2/buttons.html)"),$(inv5_read_page "$tab"),{\"call\":\"act\",\"args\":{\"tab_id\":$tab,\"action\":\"click\",\"ref\":\"e1\"},\"timeout\":\"30s\"},$(cc1_tab_call screenshot "$tab")" \
    --profile Default --screenshots --client-name "$probe"
  cc2_click Confirm
  # The navigate opens the site prompt window. Its AX read comes before the answer.
  cc2_wait_button "Always allow"
  cc1_save_ax "evidence/k7-$name-prompt" || true
  prompt=$(grep -c -E 'Allow once|Allow for this session|Always allow|Decline' "$(inv5_ev "k7-$name-prompt.ax")" || true)
  cc2_click "Always allow"
  for n in 1 2 3 4 5 6 7; do
    block=$(inv5_reply "$probe" "$n" wait)
    if inv5_is "$block" '.probe == null and .code == null'; then
      parts="$parts step $n ok,"
    else
      parts="$parts step $n $(inv5_short "$block"),"
      inv5_bad "copy $name: step $n failed: $(inv5_short "$block")"
    fi
  done
  # The toolbar button opens the side panel, and the panel lists the calls. Each window of
  # the Chrome has the button, so a second match takes the first, as inv22_panel_open does.
  # Only the panel has the name of a tool.
  cc2_activate || true
  rc=0
  cc2_ui press --role AXPopUpButton --name "$probe:" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  [ "$rc" != 5 ] || cc2_ui press --role AXPopUpButton --name "$probe:" --index 0 >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || true
  # A miss of the panel is a failed check below. A dark tree still blocks the row, as in
  # each read of the frame (cc1_dump).
  cc1_panel_wait "evidence/k7-$name" read_page || true
  panel=$(grep -cF -- read_page "$(inv5_ev "k7-$name-panel.ax")" 2> /dev/null || true)
  cc2_ui shot "$(inv5_ev "k7-$name.png")" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || true
  cc2_probe_end
  fetch=$(inv5_k7_fetch "$name")
  inv5_stop
  inv5_set "$name" "the extension loaded with the ID $id / calls (browser_launch, browser_status, tab_open, navigate, read_page, act click, screenshot):$parts / $prompt AX lines of the site prompt window with a button text / ${panel:-0} AX lines of the panel with the tool name read_page / $fetch fetch lines of the worker in the server log"
  [ "$prompt" -ge 4 ] || inv5_bad "copy $name: the site prompt window showed $prompt of its 4 buttons"
  [ "${panel:-0}" -ge 1 ] || inv5_bad "copy $name: the panel did not show a call"
  printf '%s\n' "$fetch" > "$(inv5_ev "k7-$name.fetch")"
}

inv5_k7() {
  local rows fetch id
  inv5_k7_copy "$LBA_GATE_OUT/ext-k7-csp" csp csp notap
  inv5_k7_copy "$LBA_GATE_OUT/ext-k7-plain" plain plain notap
  inv5_k7_copy "$LBA_GATE_OUT/ext-k7-csptap" csptap csp tap
  inv5_set key "content_security_policy.extension_pages = $INV5_CSP"

  inv5_k7_run csp "$LBA_GATE_OUT/ext-k7-csp"
  fetch=$(cat -- "$(inv5_ev k7-csp.fetch)" 2> /dev/null || printf 'none')
  [ "$fetch" = 0 ] || inv5_bad "with the key the server log has $fetch fetch lines of the worker, want 0"

  inv5_k7_run plain "$LBA_GATE_OUT/ext-k7-plain"
  fetch=$(cat -- "$(inv5_ev k7-plain.fetch)" 2> /dev/null || printf 'none')
  case $fetch in
    none | 0) inv5_bad "with no key the server log has no fetch line of the worker, so the control proves nothing" ;;
  esac

  # The copy with the key and the gate tap: does the tap still report?
  inv5_home k7csptap
  if id=$(m1_scratch setup --ext "$LBA_GATE_OUT/ext-k7-csptap" 2> "$(inv5_ev k7-csptap-setup.err)"); then
    CC2_EXT_ID=$id
    inv5_register
    inv5_mark
    cc2_start Default
    inv5_ready
    sleep 3
    rows=$(inv5_tap_rows | grep -c '' || true)
    fetch=$(inv5_k7_fetch csptap)
    inv5_stop
    inv5_set tap_with_key "$rows tap lines and $fetch fetch lines of the worker in the server log, so the tap $([ "$rows" = 0 ] && printf 'does not report' || printf 'still reports') with the key"
  else
    inv5_set tap_with_key "the copy with the key and the tap did not load"
  fi
}

# === K8 ===

# inv5_k8_start writes the registration file again, starts the Chrome of a part, waits for
# the link, and prints nothing. The folder of the sockets exists then, because the host
# made it.
inv5_k8_start() {
  inv5_register
  inv5_mark
  cc2_start Default
  inv5_ready
  sleep 1
}

# inv5_k8_stderr prints the last line of the host in the output of the scratch Chrome.
inv5_k8_stderr() {
  local line
  line=$(grep -a '^lba ' "$LBA_TEST_CHROME_HOME/gate/start.log" 2> /dev/null | tail -n 1) || line=
  inv5_rel "${line:-no line of the host in gate/start.log}"
}

# inv5_k8_text prints the text of host_error after the mark, or that none came.
inv5_k8_text() {
  inv5_host_error "$1" || printf 'no stored line of host_error in %s s' "$1"
}

inv5_k8() {
  local sock host secs block t0 n reg text daemon rc=0 back form
  inv5_home k8
  sock=$LBA_TEST_ROOT/state/sock
  inv5_setup "$LBA_GATE_OUT/ext-tap"

  # Part 1: the order of E1 with a live daemon.
  inv5_k8_start
  inv5_reg
  reg=$M1_FILE
  cc2_probe k8-1 "$CC2_STATUS,$(inv5_wait k8.a),$CC2_STATUS"
  inv5_is "$(inv5_reply k8-1 1 wait)" '.code == null and .browser.name' || m1_fail "part 1: the open daemon found no browser"
  host=$(inv5_host_pid) || m1_fail "part 1: no one host among the children of the scratch Chrome"
  inv5_mark
  rm -f -- "$reg"
  t0=$(inv5_ms)
  rm -r -- "$sock" || m1_fail "part 1: rm -r of the socket folder failed"
  if secs=$(inv5_gone_in "$host" 60 "$t0"); then
    inv5_le "$secs" 35 || inv5_bad "part 1: the host ended after $secs s, over 35 s"
    secs="the host ended after $secs s"
  else
    secs="the host did not end in 60 s"
    inv5_bad "part 1: the host did not end in 60 s"
  fi
  text=$(inv5_k8_text 10)
  inv5_go k8.a
  block=$(inv5_reply k8-1 3 wait)
  while [ "$(($(inv5_ms) - t0))" -lt 60000 ]; do sleep 1; done
  if [ -e "$sock" ]; then
    back="exists again"
    inv5_bad "part 1: the socket folder exists again 60 s after the removal"
  else
    back="is still gone"
  fi
  inv5_set part1 "$secs / last stderr line of the host: $(inv5_k8_stderr) / host_error: $text / browser_status on the open daemon: $(inv5_short "$block") / the folder $back after 60 s"
  cc2_probe_stop || true
  inv5_stop

  # Part 2: the plain removal of an empty folder.
  inv5_k8_start
  host=$(inv5_host_pid) || m1_fail "part 2: no one host among the children of the scratch Chrome"
  n=$(find "$sock" -mindepth 1 2> /dev/null | grep -c '' || true)
  [ "$n" = 0 ] || m1_fail "part 2: the socket folder has $n entries with no daemon"
  inv5_mark
  rm -f -- "$reg"
  t0=$(inv5_ms)
  /bin/rmdir "$sock" || m1_fail "part 2: rmdir of the socket folder failed"
  if secs=$(inv5_gone_in "$host" 60 "$t0"); then
    form="the plain removal"
    secs="the host ended after $secs s"
  else
    form="a rename, one write, and a removal, as part 3 ran it"
    secs="the host did not end in 60 s"
  fi
  inv5_set part2 "$secs / host_error: $(inv5_k8_text 3) / last stderr line of the host: $(inv5_k8_stderr)"
  inv5_stop

  # Part 3: the removal of AM22 on an empty folder: a rename, one write, and a removal.
  inv5_k8_start
  host=$(inv5_host_pid) || m1_fail "part 3: no one host among the children of the scratch Chrome"
  inv5_mark
  rm -f -- "$reg"
  rm -rf -- "$sock.removed"
  t0=$(inv5_ms)
  mv -- "$sock" "$sock.removed" || m1_fail "part 3: the rename of the socket folder failed"
  : > "$sock.removed/inv5-write"
  rm -r -- "$sock.removed"
  if secs=$(inv5_gone_in "$host" 60 "$t0"); then
    inv5_le "$secs" 5 || inv5_bad "part 3: the host ended after $secs s, over 5 s"
    secs="the host ended after $secs s"
  else
    secs="the host did not end in 60 s"
    inv5_bad "part 3: the host did not end in 60 s, so lba uninstall cannot rest on the folder"
  fi
  inv5_set part3 "$secs / host_error: $(inv5_k8_text 3) / last stderr line of the host: $(inv5_k8_stderr)"
  inv5_set e1_step3 "$form"
  inv5_stop

  # Part 4: the wrong order: the registration file stays, and only the folder goes.
  inv5_k8_start
  host=$(inv5_host_pid) || m1_fail "part 4: no one host among the children of the scratch Chrome"
  t0=$(inv5_ms)
  rm -r -- "$sock" || m1_fail "part 4: rm -r of the socket folder failed"
  back="not back in 60 s"
  while [ "$(($(inv5_ms) - t0))" -lt 60000 ]; do
    if [ -d "$sock" ]; then
      back="back after $(inv5_secs "$t0") s"
      break
    fi
    sleep 0.5
  done
  inv5_set part4 "the folder is $back / the first host $(kill -0 "$host" 2> /dev/null && printf 'still runs' || printf 'ended') / hosts now: $(inv5_host_pids | grep -c '' || true) / last stderr line of a host: $(inv5_k8_stderr)"
  inv5_stop

  # Part 5: the live check of E2, with a new home: a connection with no hello.
  inv5_home k8e
  sock=$LBA_TEST_ROOT/state/sock
  inv5_setup "$LBA_GATE_OUT/ext-tap"
  inv5_k8_start
  cc2_probe k8-5 "$CC2_STATUS,$(inv5_wait k8.e),$CC2_STATUS"
  inv5_is "$(inv5_reply k8-5 1 wait)" '.code == null and .browser.name' || m1_fail "part 5: the daemon found no browser"
  daemon=$(cc1_socks | head -n 1)
  [ -S "$daemon" ] || m1_fail "part 5: no socket of the live daemon"
  /usr/bin/nc -U "$daemon" < /dev/null > /dev/null 2>&1 || rc=$?
  sleep 1
  inv5_go k8.e
  block=$(inv5_reply k8-5 3 wait)
  inv5_set part5 "nc -U with no byte sent: exit $rc / browser_status after it: $(inv5_short "$block")"
  [ "$rc" = 0 ] || inv5_bad "part 5: the connect with no hello exited with $rc"
  inv5_is "$block" '.code == null and .browser.name' || inv5_bad "part 5: the daemon did not answer as before the connect"
  cc2_probe_end
  inv5_stop
}

# === K9 ===

# inv5_fakeext sets INV5_FAKEEXT to the fake extension of the repository: M1_BIN/fakeext
# when it is there, else a build of this row in the output folder. No make target of the
# gate builds it.
inv5_fakeext() {
  if [ -x "$M1_BIN/fakeext" ]; then
    INV5_FAKEEXT=$M1_BIN/fakeext
    return 0
  fi
  INV5_FAKEEXT=$LBA_GATE_OUT/tools/fakeext
  [ ! -x "$INV5_FAKEEXT" ] || return 0
  command -v go > /dev/null 2>&1 || m1_fail "no go on the PATH for the build of test/fakeext"
  mkdir -p -- "$LBA_GATE_OUT/tools"
  (cd "$M1_ROOT" && CGO_ENABLED=0 go build -buildvcs=false -o "$INV5_FAKEEXT" ./test/fakeext/cmd/fakeext) >> "$LBA_GATE_OUT/go.log" 2>&1 ||
    m1_fail "the build of test/fakeext failed, see go.log"
}

inv5_k9() {
  local browser record script sock hello line tab b1 b2 b3 keys reqs held open end shown=no loaded frames n rc err held_a
  inv5_fakeext
  inv5_home k9
  inv5_setup "$LBA_GATE_OUT/ext"
  inv5_register
  cc2_start Default
  inv5_ready
  inv5_pair k9-pair
  inv5_stop
  browser=$(/usr/bin/jq -r '.[0].browser_id // empty' "$LBA_TEST_ROOT/state/pairing.json")
  [ -n "$browser" ] || m1_fail "no browser_id in pairing.json"

  # Part b first, on a daemon of its own: one host hello line from a program that is no lba.
  cc2_probe k9-b "$CC2_STATUS" --profile Default
  inv5_reply k9-b 1 wait > /dev/null
  sock=$(cc1_socks | head -n 1)
  [ -S "$sock" ] || m1_fail "part b: no socket of the live daemon"
  hello='{"v":5,"type":"event","name":"hello","from":"host","protocol_version":5,"lba_version":"0.5.0","host_pid":1}'
  # nc ends at the end of its stdin, so the pipe stays open for 3 s after the line.
  line=$({ printf '%s\n' "$hello" && sleep 3; } | /usr/bin/nc -U "$sock" 2> /dev/null | head -c 4000 | head -n 1) || line=
  cc2_probe_end
  if [ -n "$line" ]; then
    inv5_set b "open: the daemon answered a host hello line of nc -U with: $(printf '%s' "$line" | /usr/bin/jq -c 'if .client_path then .client_path = "<path>" else . end | if .lists then .lists = "<lists>" else . end' 2> /dev/null || printf '%s' "$line")"
  else
    inv5_set b "closed: the daemon sent no line back to a host hello line of nc -U"
    inv5_bad "part b is not open as the research read it: the daemon sent no line back to a host hello line of nc -U"
  fi

  # Part a: lba with an origin that is not the allowed origin. Since #494 lba refuses it
  # with one stderr line and the exit code 1, so the row expects the refusal (the answer of
  # the person of 2026-12-08 on #509). First lba alone, for its exit code and its line. Then
  # the fake extension starts lba with that origin and says that it is the paired browser,
  # so a path that is open again shows in the calls and in the requests.
  rc=0
  err=$("$M1_BIN/lba" "$INV5_OTHER_ORIGIN" < /dev/null 2>&1 > /dev/null) || rc=$?
  mkdir -p -m 700 -- "$LBA_TEST_ROOT/config"
  (umask 077 && printf '## example.com\n- **Password:** %s\n' "$INV5_SECRET" > "$LBA_TEST_ROOT/config/accounts.md")
  script=$LBA_TEST_ROOT/inv5/k9a-script.json
  record=$(inv5_ev k9a-record.jsonl)
  # The fake has no answer of its own for the inner request secret_site, so the script
  # names the fixture, whose site is example.com.
  /usr/bin/jq -n --arg id "$browser" '{browser_id: $id, tools: {secret_site: [{fixture: "secret_site"}]}}' > "$script"
  rm -f -- "$record"
  # The tab id of the fixture of tab_open, which the fake extension gives. The act names it
  # itself, so it runs also when tab_open gets no tab: with the refusal of #494 each call
  # gets no_browser.
  tab=$(/usr/bin/jq -r '.tab_id' "$M1_ROOT/schema/fixtures/valid/results/tab_open.json")
  [ -n "$tab" ] || m1_fail "no tab_id in the fixture of tab_open"
  cc2_probe k9-a "$(inv5_wait k9.a),$CC2_STATUS,$CC1_OPEN,{\"call\":\"act\",\"args\":{\"tab_id\":$tab,\"action\":\"type_secret\",\"ref\":\"e5\",\"field\":\"Password\"},\"timeout\":\"30s\"}" --profile Default
  "$INV5_FAKEEXT" --script "$script" --record "$record" --results "$M1_ROOT/schema/fixtures/valid/results" \
    -- "$M1_BIN/lba" "$INV5_OTHER_ORIGIN" \
    < /dev/null > /dev/null 2> "$(inv5_ev k9a-fakeext.err)" &
  inv5_bg $!
  sleep "$CC2_SETTLE"
  inv5_go k9.a
  b1=$(inv5_reply k9-a 2 wait)
  b2=$(inv5_reply k9-a 3 wait)
  b3=$(inv5_reply k9-a 4 wait)
  cc2_probe_end
  keys=$(/usr/bin/jq -r 'select(.message.name == "hello" and .message.from == "daemon") | .message | keys_unsorted | join(",")' "$record" 2> /dev/null | head -n 1)
  reqs=$(/usr/bin/jq -r 'select(.message.type == "request") | .message | "\(.tool)\(if .inner then " (inner)" else "" end) args \(.args | keys_unsorted | join(","))"' "$record" 2> /dev/null | tr '\n' ',' | sed 's/,$//; s/,/, /g')
  held=no
  ! grep -qF -- "$INV5_SECRET" "$record" 2> /dev/null || held=yes
  if [ "$rc" = 1 ] && [ "$err" = "lba host: this origin is not the LBA extension" ] &&
    ! inv5_is "$b1" '.code == null and .browser.name' && [ "$held" = no ]; then
    open=closed
    held_a="part a: lba refused the origin of the fake peer, and no call reached it"
  else
    open=open
    held_a="part a: the daemon takes each peer of the same user, and no check of the extension is in that path"
    inv5_bad "part a is open, and #494 closed it: lba exited with code $rc and the stderr line ${err:-none}, browser_status $(inv5_short "$b1"), and a request held the test secret value: $held"
  fi
  inv5_set a "$open : lba with the origin $INV5_OTHER_ORIGIN of the fake peer exited with code $rc and the stderr line ${err:-none} / browser_status $(inv5_short "$b1") / tab_open $(inv5_short "$b2") / act type_secret $(inv5_short "$b3") / keys of the daemon hello: ${keys:-none} / requests: ${reqs:-none} / a request held the test secret value: $held"

  # Part c: no daemon and no lba. The registration file names a script, and the extension
  # takes each frame of the native port.
  cp -- "$INV5_DIR/k9_host.sh" "$LBA_TEST_ROOT/inv5/k9_host.sh"
  chmod 755 "$LBA_TEST_ROOT/inv5/k9_host.sh"
  cc1_page text.html > "$LBA_TEST_ROOT/inv5/k9c-url"
  frames=$LBA_TEST_ROOT/inv5/k9c-frames.jsonl
  rm -f -- "$frames"
  inv5_reg_edit '.path = $p' --arg p "$LBA_TEST_ROOT/inv5/k9_host.sh"
  inv5_mark
  cc2_start Default
  end=$((SECONDS + 30))
  while [ "$SECONDS" -lt "$end" ]; do
    if cc2_ui list --role AXButton --name "Always allow" > /dev/null 2>&1; then
      shown=yes
      break
    fi
    n=$(grep -c '"id":"k9c-1"' "$frames" 2> /dev/null || true)
    [ "${n:-0}" = 0 ] || break
    sleep 1
  done
  sleep 2
  cc1_save_ax evidence/k9c || true
  cc2_ui shot "$(inv5_ev k9c.png)" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || true
  loaded=$(inv5_paths | grep -c '^/text\.html' || true)
  cp -- "$frames" "$(inv5_ev k9c-frames.jsonl)" 2> /dev/null || true
  inv5_stop
  [ -s "$frames" ] || inv5_bad "part c is not open as the research read it: the fake host read no frame of the extension"
  inv5_set c "$( [ -s "$frames" ] && printf open || printf closed) : frames that the script read: $(/usr/bin/jq -c 'if .type == "event" then {type, name, from, keys: (keys_unsorted | join(","))} else {type, id, ok, error: (.error.code // null), prompt: (.prompt // null | if . then {kind, site, rules} else null end), result_keys: ((.result // {}) | keys_unsorted | join(","))} end' "$frames" 2> /dev/null | tr '\n' ' ' | cut -c1-1500) / site prompt shown: $shown / requests of the page in the server log: $loaded"
  inv5_set held "$held_a / part c: the site prompt of the extension $([ "$shown" = yes ] && printf 'still held: the page did not load before an answer' || printf 'did not show')"
}

# === K10 ===

inv5_k10() {
  local id rel=Default/Local\ Extension\ Settings from to block shown=no n=0 rows
  inv5_home k10a
  inv5_setup "$LBA_GATE_OUT/ext-tap"
  id=$CC2_EXT_ID
  inv5_register
  cc2_start Default
  inv5_ready
  inv5_pair_site k10-seed
  inv5_stop
  m1_scratch_file "store of home 1" "$rel/$id"
  from=$M1_FILE
  if [ ! -d "$from" ]; then
    inv5_set folder "no folder $rel/<ID> in home 1, found: $(cd "$LBA_TEST_CHROME_HOME/$M1_CHROME_DIR/Default" && find . -maxdepth 2 -name "$id" | tr '\n' ' ')"
    m1_fail "no folder $rel/$id in home 1"
  fi
  inv5_set folder "$rel/<ID>, with $(find "$from" -type f | grep -c '' || true) files (the store of chrome.storage.local, from general knowledge, and the row found it there)"

  inv5_home k10b
  inv5_setup "$LBA_GATE_OUT/ext-tap"
  [ "$CC2_EXT_ID" = "$id" ] || m1_fail "home 2 has the extension ID $CC2_EXT_ID, want $id"
  inv5_register
  m1_scratch_file "store of home 2" "$rel/$id"
  to=$M1_FILE
  rm -rf -- "$to"
  mkdir -p -- "$(dirname "$to")"
  cp -R -- "$from" "$to" || m1_fail "cp -R of the store failed"
  inv5_mark
  cc2_start Default
  inv5_ready
  cc2_probe k10-call "$CC2_STATUS,$CC2_LAUNCH,{\"call\":\"tab_open\",\"args\":{\"url\":\"$(cc1_page text.html)\"},\"timeout\":\"60s\"}" --profile Default
  cc2_click Confirm
  cc2_want_step 2 '.code == null and .result.paired == true' "browser_launch of the pairing in home 2"
  while [ "$n" -lt 50 ]; do
    block=$(inv5_reply k10-call 3)
    inv5_is "$block" '.probe == "no reply"' || break
    if cc2_ui list --role AXButton --name "Always allow" > /dev/null 2>&1; then
      shown=yes
      cc1_save_ax evidence/k10-prompt || true
      cc2_click Decline
      block=$(inv5_reply k10-call 3 wait)
      break
    fi
    n=$((n + 1))
    sleep 0.5
  done
  rows=$(inv5_tap_rows | grep '^stored/' | grep '/key=site_always/' | head -n 1 | inv5_decode | cut -c1-300) || rows=
  cc2_probe_stop || true
  inv5_stop
  inv5_set prompt "site prompt shown in home 2: $shown"
  inv5_set reply "tab_open of a loopback page in home 2: $(inv5_short "$block")"
  inv5_set stored "${rows:-no stored line of site_always in home 2: the copy wrote the files, and no call of the storage API wrote the key}"
  if [ "$shown" = no ] && inv5_is "$block" '.probe == null and .code == null'; then
    inv5_set result "the copy gave the answer: the call passed with no prompt"
  else
    inv5_set result "the copy gave no answer: Chrome or the extension did not take the copied store"
    inv5_bad "the copied store gave no saved site answer"
  fi
}

# === K11 ===

# inv5_k11_modes prints the mode of each folder of the chain of the registration file.
inv5_k11_modes() {
  local dir=$LBA_TEST_CHROME_HOME part out=
  for part in Library 'Application Support' Google Chrome NativeMessagingHosts; do
    dir=$dir/$part
    out="$out$(/usr/bin/stat -f '%Sp' "$dir" 2> /dev/null || printf 'missing') $part, "
  done
  printf '%s' "${out%, }"
}

inv5_k11() {
  local lib files before after block id n
  inv5_home k11
  lib=$LBA_TEST_CHROME_HOME/Library
  files=$(find "$lib" -type f | sed "s|^$lib/||")
  [ "$files" = "Application Support/Google/Chrome/First Run" ] || m1_fail "the folder Library of the new home holds more than the file First Run: $files"
  rm -r -- "$lib"
  inv5_register
  before=$(inv5_k11_modes)
  inv5_set modes_after_register "$before"
  case $before in
    *missing*) inv5_bad "lba register did not make each folder of the chain" ;;
  esac
  m1_scratch_file k11 "First Run"
  (umask 077 && : > "$M1_FILE")
  if id=$(m1_scratch setup --ext "$LBA_GATE_OUT/ext" 2> "$(inv5_ev k11-setup.err)"); then
    CC2_EXT_ID=$id
    inv5_set setup "scratch setup printed the extension ID $id"
  else
    inv5_set setup "scratch setup failed: $(inv5_rel "$(tail -n 1 "$(inv5_ev k11-setup.err)")")"
    inv5_bad "Chrome did not start, or did not load the extension, on the folders that lba register made"
    return 0
  fi
  cc2_start Default
  inv5_once k11-status "$M1_BIN/lba" "$CC2_STATUS"
  block=$(inv5_reply k11-status 1)
  n=0
  until inv5_is "$block" '.code == null and .browser.name' || [ "$n" -ge "$CC1_READY_TRIES" ]; do
    n=$((n + 1))
    inv5_once k11-status "$M1_BIN/lba" "$CC2_STATUS"
    block=$(inv5_reply k11-status 1)
  done
  after=$(inv5_k11_modes)
  inv5_set modes_after_chrome "$after"
  inv5_set chrome "profile made: $([ -f "$LBA_TEST_CHROME_HOME/$M1_CHROME_DIR/Default/Preferences" ] && printf yes || printf no) / browser_status: $(inv5_short "$block")"
  inv5_is "$block" '.code == null and .browser.name' || inv5_bad "no host link on the folders that lba register made"
  [ "$after" = "$before" ] || inv5_bad "a folder that lba register made changed its mode"
  inv5_stop
}

# === K12 ===

# inv5_k12_profile <profile> prints the facts of the extension in the files of one profile
# of the home of the step, and returns 1 when no preference file has the entry. It also
# writes one word to the file k12.flags for each fact that a check reads (noversion,
# nostate), so no check reads the wording of the text.
inv5_k12_profile() {
  local profile=$1 dir file found=1 ext entry path version names state
  m1_scratch_file "profile $profile" "$profile"
  dir=$M1_FILE
  : > "$(inv5_ev k12.flags)"
  if [ -d "$dir/Extensions" ]; then
    names=$(cd "$dir/Extensions" && find . -mindepth 1 -maxdepth 2 | sed 's|^\./||' | sort | tr '\n' ' ')
    ext="Extensions/ has: ${names:-nothing}"
  else
    ext="no folder Extensions/"
  fi
  printf '%s' "$ext"
  for file in 'Secure Preferences' Preferences; do
    if [ ! -f "$dir/$file" ]; then
      printf ' / %s: no file' "$file"
      continue
    fi
    entry=$(/usr/bin/jq -c --arg id "$CC2_EXT_ID" '.extensions.settings[$id] // empty' "$dir/$file" 2> /dev/null) || entry=
    if [ -z "$entry" ]; then
      printf ' / %s: no key extensions.settings.<ID>' "$file"
      continue
    fi
    path=$(printf '%s\n' "$entry" | /usr/bin/jq -r '.path // empty')
    if [ -z "$path" ]; then
      # An entry with no path is what Chrome leaves of a removed extension.
      printf ' / %s: extensions.settings.<ID> is %s, with no path' "$file" "$(printf '%s' "$entry" | cut -c1-300)"
      continue
    fi
    found=0
    version=none
    [ ! -f "$path/manifest.json" ] || version=$(/usr/bin/jq -r '.version // "none"' "$path/manifest.json")
    state=$(printf '%s\n' "$entry" | /usr/bin/jq -r '.state // "none"')
    [ "$version" != none ] || printf 'noversion\n' >> "$(inv5_ev k12.flags)"
    [ "$state" != none ] || printf 'nostate\n' >> "$(inv5_ev k12.flags)"
    printf ' / %s: has extensions.settings.<ID> with the keys %s, path %s, location %s, state %s, and the version %s in <path>/manifest.json' \
      "$file" "$(printf '%s\n' "$entry" | /usr/bin/jq -r 'keys_unsorted | join(",")')" "$(inv5_rel "$path")" \
      "$(printf '%s\n' "$entry" | /usr/bin/jq -r '.location // "none"')" "$state" "$version"
  done
  return "$found"
}

# inv5_k12_remove removes the extension from the profile of the Chrome of the step on
# chrome://extensions, as a person does: the address in a new window, the button Remove
# of the page, and the button Remove of the question of Chrome.
inv5_k12_remove() {
  local log=$LBA_GATE_OUT/uidrive.log rows n=0 index
  rows=$(inv5_ev k12-remove.rows)
  cc2_activate || m1_fail "uidrive activate exited with $?"
  cc2_ui key cmd+n >> "$log" 2>&1 || m1_fail "uidrive key cmd+n exited with $?"
  sleep 2
  cc2_activate || m1_fail "uidrive activate exited with $?"
  cc2_ui type chrome://extensions >> "$log" 2>&1 || m1_fail "uidrive type exited with $?"
  cc2_ui key return >> "$log" 2>&1 || m1_fail "uidrive key return exited with $?"
  until cc2_ui list --role AXButton --name Remove > "$rows" 2>> "$log"; do
    [ "$n" -lt 20 ] || m1_fail "no Remove button on chrome://extensions after 20 s"
    n=$((n + 1))
    sleep 1
  done
  cc1_save_ax evidence/k12-extensions || true
  # The page has one Remove for each extension, and the profile has one extension.
  index=$(sed -n 's/^\[\([0-9]*\)\].*/\1/p' "$rows" | tail -n 1)
  cc2_ui click-on --role AXButton --name Remove --index "${index:-0}" >> "$log" 2>&1 || m1_fail "uidrive click-on Remove exited with $?"
  # The question of Chrome has a Remove button of its own, and the page keeps its button
  # until the answer, so the list has one row more.
  n=0
  until [ "$(cc2_ui list --role AXButton --name Remove 2>> "$log" | grep -c '^\[')" -ge 2 ]; do
    [ "$n" -lt 10 ] || break
    n=$((n + 1))
    sleep 1
  done
  cc1_save_ax evidence/k12-question || true
  cc2_ui list --role AXButton --name Remove > "$rows.2" 2>> "$log" || true
  index=$(awk '/^\[[0-9]+\]/ { n = substr($0, 2, index($0, "]") - 2); d = $0; sub(/.* depth=/, "", d); sub(/ .*/, "", d); if (best == "" || d + 0 < bd) { best = n; bd = d + 0 } } END { print best }' "$rows.2")
  cc2_ui press --role AXButton --name Remove --index "${index:-0}" >> "$log" 2>&1 || m1_fail "uidrive press Remove of the question exited with $?"
  sleep 3
}

inv5_k12() {
  local plist kind head value facts p
  inv5_home k12
  inv5_setup "$LBA_GATE_OUT/ext"
  inv5_setup "$LBA_GATE_OUT/ext" "Profile 1"
  inv5_register
  cc2_start Default
  inv5_ready
  inv5_stop
  for p in Default 'Profile 1'; do
    # The guard runs here as a plain command, so a refusal ends the step: in the $( )
    # below it would end only that subshell (m1_scratch_home of the frame).
    m1_scratch_home "profile $p"
    facts=$(inv5_k12_profile "$p") || inv5_bad "no preference file of $p has the entry of the unpacked extension"
    ! grep -qx noversion "$(inv5_ev k12.flags)" || inv5_bad "the path of the entry of $p has no manifest with a version"
    if [ "$p" = Default ]; then inv5_set default "$facts"; else inv5_set profile1 "$facts"; fi
  done

  cc2_start "Profile 1"
  sleep 3
  inv5_k12_remove
  inv5_stop
  m1_scratch_home "profile Profile 1"
  if facts=$(inv5_k12_profile "Profile 1"); then
    inv5_set profile1_removed "an entry with a path stays: $facts"
    # The pass form: no entry with a path, or an entry with a state that the record
    # names. An entry with a path and no state is also what a removal that did not
    # happen leaves.
    ! grep -qx nostate "$(inv5_ev k12.flags)" || inv5_bad "after the removal on chrome://extensions, Profile 1 still has the entry with a path and no state: the removal did not happen, or Chrome keeps the whole entry"
  else
    inv5_set profile1_removed "no entry with a path: $facts"
  fi

  plist=$M1_PLIST # The file that gave the frame its Chrome version.
  kind=$(/usr/bin/file -b "$plist")
  head=$(head -c 8 "$plist" | LC_ALL=C tr -c '[:print:]' '.')
  value=$(/usr/bin/plutil -extract CFBundleShortVersionString raw "$plist" 2>&1) || true
  inv5_set info_plist "file: $kind / first 8 bytes: $head / CFBundleShortVersionString from plutil: $value / the version that the gate reads (PlistBuddy, m1_prereqs): $M1_CHROME_VERSION"
  case $kind in
    *XML*) ;;
    *) inv5_bad "Info.plist is not XML: $kind" ;;
  esac
  [ "$value" = "$M1_CHROME_VERSION" ] || inv5_bad "the plutil value $value differs from the version of the gate $M1_CHROME_VERSION"
}

# === K13 ===

# inv5_k13_block prints the first block of the argument file: what Chrome gave the host
# at its first start in this Chrome.
inv5_k13_block() {
  awk '/^start$/ { n++ } n == 1 && !/^start$/ && !/^end$/' "$LBA_TEST_ROOT/inv5/k13-args.txt" 2> /dev/null
}

# inv5_k13_read prints the block as one text for the record. The names of the environment
# are those of this run plus what Chrome changed, so the record has only the change.
inv5_k13_read() {
  local block mine theirs added gone
  block=$(inv5_k13_block)
  mine=$(env | sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' | sort -u)
  theirs=$(printf '%s\n' "$block" | sed -n 's/^env_names=//p' | tr ' ' '\n' | awk 'NF' | sort -u)
  added=$(comm -13 <(printf '%s\n' "$mine") <(printf '%s\n' "$theirs") | tr '\n' ' ')
  gone=$(comm -23 <(printf '%s\n' "$mine") <(printf '%s\n' "$theirs") | tr '\n' ' ')
  printf '%s, environment: %s names, those of the run with these more: %s and these less: %s' \
    "$(printf '%s\n' "$block" | grep -v '^env_names=' | tr '\n' ',' | sed 's/,$//; s/,/, /g')" \
    "$(printf '%s\n' "$theirs" | grep -c '' || true)" "${added:-none}" "${gone:-none}"
}

# inv5_k13_arg1 prints the first argument of the block.
inv5_k13_arg1() { inv5_k13_block | sed -n 's/^arg1=//p'; }

inv5_k13() {
  local dir first second starts
  inv5_home k13
  dir=$LBA_TEST_ROOT/inv5
  inv5_setup "$LBA_GATE_OUT/ext"
  inv5_register
  cp -- "$INV5_DIR/k13_host.sh" "$dir/k13_host.sh"
  chmod 755 "$dir/k13_host.sh"
  printf '%s\n' "$M1_BIN/lba" > "$dir/k13-lba"
  inv5_reg_edit '.path = $p' --arg p "$dir/k13_host.sh"

  rm -f -- "$dir/k13-args.txt"
  cc2_start Default
  inv5_ready
  first=$(inv5_k13_read)
  inv5_set first_start "$(inv5_rel "$first")"
  [ "$(inv5_k13_arg1)" = "chrome-extension://$CC2_EXT_ID/" ] || inv5_bad "the first argument of the first start is $(inv5_k13_arg1), not chrome-extension://$CC2_EXT_ID/"
  inv5_stop

  rm -f -- "$dir/k13-args.txt"
  cc2_start Default
  inv5_ready
  second=$(inv5_k13_read)
  starts=$(grep -c '^start$' "$dir/k13-args.txt" || true)
  inv5_set second_start "$(inv5_rel "$second")"
  [ "$(inv5_k13_arg1)" = "chrome-extension://$CC2_EXT_ID/" ] || inv5_bad "the first argument of the second start is $(inv5_k13_arg1), not chrome-extension://$CC2_EXT_ID/"
  inv5_set link "browser_status passed through the wrapper at both starts, and Chrome started the host $starts time(s) in the second start"
  inv5_stop
}

# === The rows ===

# inv5_item runs the function of the row in a subshell of its own, so the homes of the
# row get their stop whatever ended it. set -e is off in an "if fn", so the subshell has
# its own, as in m1_step.
inv5_item() {
  local fn rc
  fn=inv5_$(inv5_lower "$INV5_ITEM")
  # A signal ends this shell before the code after the subshell runs, and a helper that
  # a row started with & outlives a SIGINT. So the stop of the homes and of the helpers
  # is also the EXIT trap of this shell while the row runs.
  trap 'inv5_homes_end 1 || true' EXIT
  set +e
  (
    set -e
    "$fn"
  )
  rc=$?
  set -e
  trap - EXIT
  if [ "$rc" != 0 ]; then
    # A blocked row keeps its failed checks: FAIL and the owner go to its fields, which
    # m1_row writes after BLOCKED.
    inv5_row_end || true
    inv5_homes_end "$rc" || true
    exit "$rc"
  fi
  inv5_homes_end 0
  inv5_row_end
  m1_note "$(inv5_fields "$INV5_ITEM")"
}

# inv5_skipped is true for a row that INV5_ONLY leaves out.
inv5_skipped() {
  [ -n "$INV5_ONLY" ] || return 1
  case " $INV5_ONLY " in *" $1 "*) return 1 ;; esac
  return 0
}

inv5_steps() {
  local id
  for id in $(inv5_ids); do
    inv5_skipped "$id" && continue
    INV5_ITEM=$id
    m1_step "$id" "[$(inv5_field "$id" 2)] $(inv5_field "$id" 4) (owner $(inv5_field "$id" 3))" inv5_item
  done
}

# m1_main reads only its first argument, so a second one is bad usage here.
if [ $# -gt 1 ]; then
  printf 'usage: %s [--dry-run]\n' "$0" >&2
  exit 2
fi

m1_main "$@"

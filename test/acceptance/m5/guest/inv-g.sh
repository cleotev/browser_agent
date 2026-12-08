#!/bin/bash
# The kit of gate step INV-G of M5 (#512; plan AM71, 14.4, and 14.6): the rows KS4, KS6,
# KS7, KS8, and KS9 in a new tart guest, with the release 0.5.0 of the public repository
# and the copy of the extension from the release zip. INV-G.md in this folder is the
# written script: a gate subagent follows it, on the host of the guest, with real clicks
# through uidrive in the guest. This script is the small runner of the host, on the model
# of test/investigate/m22/run.sh. It starts no Chrome on the host, and it runs no release
# build on the host (plan AM2): each step of a row runs in the guest, through the verb guest.
#
# Usage: inv-g.sh --dry-run
#        inv-g.sh stage <dir>
#        inv-g.sh guest <vm> <command...>
#        inv-g.sh record <id> <verified|failed|blocked> <text> [<decides>]
#
# --dry-run  Checks the kit: each row of inv-g-rows.json with its keys and its place in the
#            run order, one section of INV-G.md for each row with the texts of the row, the
#            five call lists, and bash -n of this script. It reads only the files of this
#            folder: it starts no guest and no Chrome, runs no tart, and writes no file. Exit
#            0, or 1 with the first fault.
# stage      Makes the stage folder <dir> that the guest sees read-only (INV-G.md, "The
#            stage"): uidrive, probe, and server from test/gate/bin, pages/ (a copy of
#            test/pages), guest/ (a copy of the five call lists), and no-network.sb (a copy
#            of test/gate/sandbox/no-network.sb of #493). It refuses a <dir> inside this
#            repository, and it puts no lba and no extension in the stage.
# guest      Runs tart exec <vm> with the command. In the guest, a login zsh first checks
#            that the computer is the new guest of INV-G (hw.model, the stage, no other
#            share), else it prints one line and exits 1. Then it goes to the home folder,
#            exports S (the stage), O (the share out), and P (the pid of Chrome, or empty),
#            and runs the command with its words as they are.
# record     Adds one line to $LBA_GATE_OUT/records-inv-g.md with the date, the Chrome
#            version of the guest, the id, the status, the text, and what the record
#            decides: <decides>, or else the "goes" text of each pair of the row with that
#            status (INV-G.md, "The record").
#
# LBA_GATE_OUT  The folder of the run, a new, empty folder outside the repository:
#               ~/lba-gate-evidence/m5/inv-g-<UTC>/. record writes there.
# INV_G_VM      The guest that record reads the Chrome version from. Default lba-inv-g.
# INV_G_CHROME  The Chrome version for record, in the place of the read in the guest.
# INV_G_BIN     The folder of the gate tools for stage. Default test/gate/bin.
#
# Bash 3.2: no associative arrays, and no empty arrays under set -u.

set -u

KIT=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
ROOT=$(cd "$KIT/../../../.." && pwd -P)
# The main checkout, when ROOT is a linked worktree (such as one below .claude/worktrees/
# of the main checkout): a folder of the main checkout is a folder of the repository too.
MAIN=$(git -C "$ROOT" rev-parse --path-format=absolute --git-common-dir 2> /dev/null)
case $MAIN in
  */.git) MAIN=$(cd "${MAIN%/.git}" 2> /dev/null && pwd -P) || MAIN=$ROOT ;;
  *) MAIN=$ROOT ;;
esac
ME=$KIT/$(basename "${BASH_SOURCE[0]}")
ROWS=$KIT/inv-g-rows.json
DOC=$KIT/INV-G.md
JQ=/usr/bin/jq
# The five call lists of test/probe, in the order of INV-G.md, "The call lists".
LISTS='inv-pair.json inv-status.json inv-ban.json inv-sandbox.json inv-session.json'
# The rows in run order, and the label of the defect issue of each (AM56, AM71, plan 14.6).
ORDER='KS4 KS6 KS7 KS8 KS9'
LABELS='KS4:found-by:UC10 KS6:found-by:UC20 KS7:found-by:UC12 KS8:found-by:UC7 KS9:found-by:UC11'
KEYS='id order title question research before expected decides owner'
# The labels of the parts of the section of a row in INV-G.md.
PARTS='Question Research Before Steps Expected Record Decides After the row'
# The places in the guest (INV-G.md, "The helpers").
STAGE_IN_GUEST='/Volumes/My Shared Files/stage'
OUT_IN_GUEST='/Volumes/My Shared Files/out'

die() {
  printf 'inv-g.sh: %s\n' "$*" >&2
  exit 1
}

usage() {
  cat >&2 << 'EOF'
usage: inv-g.sh --dry-run
       inv-g.sh stage <dir>
       inv-g.sh guest <vm> <command...>
       inv-g.sh record <id> <verified|failed|blocked> <text> [<decides>]
EOF
  exit 2
}

fail() {
  printf 'FAIL %s\n' "$*"
  exit 1
}

pass() { printf 'PASS %s\n' "$*"; }

# label_of <id> prints the found-by label of the row.
label_of() {
  local pair
  for pair in $LABELS; do
    [ "${pair%%:*}" != "$1" ] || printf '%s' "${pair#*:}"
  done
}

# section <id> prints the section "## <id>: ..." of INV-G.md, up to the next "## " heading.
section() {
  awk -v id="$1" '
    /^## / { on = (index($0, "## " id ":") == 1) }
    on { print }
  ' "$DOC"
}

# inside_repo <path> succeeds when the absolute path is the repository or below it, in
# this checkout or in the main checkout.
inside_repo() {
  case $1/ in
    "$ROOT"/* | "$MAIN"/*) return 0 ;;
  esac
  return 1
}

# === --dry-run ===

dry_rows() {
  local n ids keys key id title want
  "$JQ" -e 'type == "array"' "$ROWS" > /dev/null 2>&1 || fail "rows: $ROWS is not one JSON array"
  n=$("$JQ" 'length' "$ROWS")
  [ "$n" = 5 ] || fail "rows: $n rows in inv-g-rows.json, want 5 (KS4, KS6, KS7, KS8, KS9)"
  for key in $KEYS; do
    id=$("$JQ" -r --arg k "$key" '[.[] | select(has($k) | not) | (.id // "a row with no id")] | first // empty' "$ROWS")
    [ -z "$id" ] || fail "rows: $id has no key $key"
  done
  keys=$(printf '%s\n' $KEYS | "$JQ" -R . | "$JQ" -s -c .)
  id=$("$JQ" -r --argjson k "$keys" '[.[] | select((keys - $k) != []) | "\(.id) has the key \((keys - $k) | join(", "))"] | first // empty' "$ROWS")
  [ -z "$id" ] || fail "rows: $id, which is no key of step 2"
  id=$("$JQ" -r '[.[] | select((.id | type) != "string" or (.order | type) != "number" or ([.title, .question, .research, .before, .owner] | map(type == "string" and . != "" and (test("\n") | not)) | all | not)) | (.id | tostring)] | first // empty' "$ROWS")
  [ -z "$id" ] || fail "rows: $id has a key of the wrong kind, an empty text, or a text with a line break"
  id=$("$JQ" -r '[.[] | select((.expected | type) != "array" or (.expected | length) == 0 or (.expected | map(type == "string" and . != "" and (test("\n") | not)) | all | not)) | .id] | first // empty' "$ROWS")
  [ -z "$id" ] || fail "rows: the expected of $id is no list of texts on one line"
  id=$("$JQ" -r '[.[] | select((.decides | type) != "array" or (.decides | length) == 0 or (.decides | map(type == "object" and (keys == ["goes", "outcome", "status"]) and ([.outcome, .goes] | map(type == "string" and . != "" and (test("\n") | not)) | all) and (.status | IN("verified", "failed", "blocked"))) | all | not)) | .id] | first // empty' "$ROWS")
  [ -z "$id" ] || fail "rows: a decides entry of $id is no pair {status, outcome, goes} with a status of verified, failed, or blocked"
  id=$("$JQ" -r '[.[] | select(([.decides[].status] | index("verified")) == null or ([.decides[].status] | index("failed")) == null) | .id] | first // empty' "$ROWS")
  [ -z "$id" ] || fail "rows: $id has no decides entry for verified, or none for failed"
  id=$("$JQ" -r '[.[] | .id as $id | .decides[] | select(.goes | test("record is the|proof|defect issue|[Tt]o the person|Phase 5\\.5") | not) | "\($id): \(.outcome)"] | first // empty' "$ROWS")
  [ -z "$id" ] || fail "rows: the decides entry $id names no proof, no defect issue, not the person, and no issue through Phase 5.5"
  ids=$("$JQ" -r 'sort_by(.order) | map(.id) | join(" ")' "$ROWS")
  [ "$ids" = "$ORDER" ] || fail "rows: the run order is $ids, want $ORDER"
  n=$("$JQ" -r '[.[].order] | sort | map(tostring) | join(" ")' "$ROWS")
  [ "$n" = "1 2 3 4 5" ] || fail "rows: the orders are $n, want 1 2 3 4 5"
  for id in $ORDER; do
    want=$(label_of "$id")
    "$JQ" -e --arg id "$id" --arg l "$want" '.[] | select(.id == $id) | [.decides[].goes] | map(contains("`" + $l + "`")) | any' "$ROWS" > /dev/null ||
      fail "rows: no decides entry of $id names a defect issue of the gate with the label $want"
  done
  pass "rows: 5 rows, each with the keys of step 2 ($KEYS), and each decides entry names the proof, a defect issue with its label, the person, or Phase 5.5"
  for id in $ORDER; do
    title=$("$JQ" -r --arg id "$id" '.[] | select(.id == $id) | "\(.order) \(.id) \(.title) (owner \(.owner))"' "$ROWS")
    printf 'ROW %s\n' "$title"
  done
}

dry_doc() {
  local id text heading part line count
  [ -f "$DOC" ] || fail "INV-G.md: no file $DOC"
  for id in $ORDER; do
    text=$(section "$id")
    [ -n "$text" ] || fail "INV-G.md: no section \"## $id: ...\" for the row $id"
    count=$(grep -c "^## $id:" "$DOC")
    [ "$count" = 1 ] || fail "INV-G.md: $count sections for the row $id, want 1"
    heading=$("$JQ" -r --arg id "$id" '.[] | select(.id == $id) | "## \(.id): \(.title)"' "$ROWS")
    [ "$(printf '%s\n' "$text" | head -n 1)" = "$heading" ] || fail "INV-G.md: the heading of the section of $id is not \"$heading\""
    # Each part has its label, and the label of "After the row" has spaces.
    for part in Question Research Before Steps Expected Record Decides 'After the row'; do
      printf '%s\n' "$text" | grep -qF -- "**$part.**" || fail "INV-G.md: the section of $id has no part **$part.**"
    done
    # Each text of the row is in its section word for word.
    while IFS= read -r line; do
      # An empty line would match each section: it means that the read of the row failed.
      [ -n "$line" ] || fail "INV-G.md: no texts of the row $id to check"
      printf '%s\n' "$text" | grep -qF -- "$line" || fail "INV-G.md: the section of $id does not have the text of its row: $line"
    done << EOF
$("$JQ" -r --arg id "$id" '.[] | select(.id == $id) | (.question, .research, .before, .owner, .expected[], (.decides[] | .outcome, .goes))' "$ROWS")
EOF
  done
  line="Run order: $(printf '%s' "$ORDER" | sed 's/ /, /g')."
  grep -qxF -- "$line" "$DOC" || fail "INV-G.md: no line \"$line\""
  grep -qF -- 'bash test/acceptance/m5/guest/inv-g.sh stage <dir>' "$DOC" || fail "INV-G.md: no command bash test/acceptance/m5/guest/inv-g.sh stage <dir>"
  # The guest reads only the public repository (AM37): no address of the private one.
  line=$(grep -n -E '(https?://|github\.com/)[^ ]*browser_agent-dev' "$DOC" | head -n 1)
  [ -z "$line" ] || fail "INV-G.md: an address of the private repository, line $line"
  pass "INV-G.md: one section for each row, with the parts $PARTS and the texts of its row, the run order, and the stage command"
}

dry_lists() {
  local f path n extra
  for f in $LISTS; do
    path=$KIT/$f
    [ -f "$path" ] || fail "call lists: no file $f"
    "$JQ" -e 'type == "array" and length > 0 and all(.[]; type == "object")' "$path" > /dev/null 2>&1 || fail "call lists: $f is not one JSON array of step objects"
    # The rules of test/probe (test/README.md, "Call list").
    n=$("$JQ" -r 'to_entries[] | .key as $i | .value |
      ([has("call"), has("method"), has("raw"), has("wait_file")] | map(select(.)) | length) as $a |
      (keys - ["call", "method", "raw", "wait_file", "args", "params", "id", "no_wait", "timeout", "save"]) as $u |
      if $a != 1 then "step \($i + 1) has \($a) of call, method, raw, wait_file"
      elif $u != [] then "step \($i + 1) has the unknown key \($u | join(", "))"
      elif has("args") and (has("call") | not) then "step \($i + 1) has args with no call"
      elif has("params") and (has("method") | not) then "step \($i + 1) has params with no method"
      elif has("save") and ((has("call") or has("method")) | not) then "step \($i + 1) has save with no call or method"
      elif has("timeout") and ((.timeout | type) != "string") then "step \($i + 1) has a timeout that is no text"
      else empty end' "$path" | head -n 1)
    [ -z "$n" ] || fail "call lists: $f, $n"
    grep -qF -- "$f" "$DOC" || fail "call lists: INV-G.md does not name $f"
  done
  "$JQ" -e '(.[0].call == "browser_launch") and (.[-1].call == "tab_open") and (.[-1].args.url == "http://127.0.0.1:8765/m2/empty.html") and ([.[] | select(.call == "tab_open" and ((.args.url // "") | startswith("http://127.0.0.1:8765")))] | length == 1)' "$KIT/inv-pair.json" > /dev/null ||
    fail "call lists: inv-pair.json must call browser_launch first and end with the one tab_open of http://127.0.0.1:8765/m2/empty.html"
  "$JQ" -e 'any(.[]; .call == "browser_status")' "$KIT/inv-status.json" > /dev/null || fail "call lists: inv-status.json has no browser_status"
  "$JQ" -e 'any(.[]; .method == "tools/list") and any(.[]; .call == "browser_status") and any(.[]; .call == "navigate" and (.args.url | test("[?&]ks6=1")))' "$KIT/inv-ban.json" > /dev/null ||
    fail "call lists: inv-ban.json needs tools/list, browser_status, and a navigate with ks6=1"
  "$JQ" -e '[.[] | .call // .method // "-"] == ["browser_status", "tab_open", "navigate", "read_page", "browser_status"]' "$KIT/inv-sandbox.json" > /dev/null ||
    fail "call lists: inv-sandbox.json must call browser_status, tab_open, navigate, read_page, and browser_status, and no browser_launch"
  "$JQ" -e '([.[] | .call // .wait_file // "-"] == ["browser_status", "tab_open", "inv-tick-01", "browser_status"]) and (.[2] | has("wait_file"))' "$KIT/inv-session.json" > /dev/null ||
    fail "call lists: inv-session.json must call browser_status and tab_open, then wait for inv-tick-01, then call browser_status"
  # Bash 3.2 cannot parse a case inside $( ), so the loop is outside.
  extra=
  for path in "$KIT"/inv-*.json; do
    f=${path##*/}
    case " $LISTS inv-g-rows.json " in
      *" $f "*) ;;
      *) extra="$extra $f" ;;
    esac
  done
  [ -z "$extra" ] || fail "call lists:$extra is in no list of this script"
  pass "call lists: $LISTS"
}

dry_run() {
  [ -x "$JQ" ] || fail "no $JQ"
  printf 'inv-g.sh --dry-run: the kit of gate step INV-G in %s. No guest, no Chrome, no tart, and no file is written.\n' "${KIT#"$ROOT"/}"
  bash -n "$ME" || fail "bash -n $ME"
  pass "bash -n inv-g.sh"
  dry_rows
  dry_doc
  dry_lists
  # The sources of the stage are a note: a copy of the kit outside the repository has none.
  for f in test/gate/sandbox/no-network.sb test/pages/m2/empty.html; do
    if [ -f "$ROOT/$f" ]; then
      printf 'NOTE stage source %s: present\n' "$f"
    else
      printf 'NOTE stage source %s: absent, so the verb stage stops\n' "$f"
    fi
  done
  pass "dry run: the kit is whole"
}

# === stage <dir> ===

stage() {
  local dir=$1 parent base bin=${INV_G_BIN:-$ROOT/test/gate/bin} tool f found commit
  [ -n "$dir" ] || usage
  parent=$(dirname "$dir")
  base=$(basename "$dir")
  [ -d "$parent" ] || die "no folder $parent for the stage"
  parent=$(cd "$parent" && pwd -P)
  dir=$parent/$base
  [ ! -L "$dir" ] || die "the stage $dir is a link"
  [ -d "$dir" ] && dir=$(cd "$dir" && pwd -P)
  if inside_repo "$dir"; then
    die "the stage $dir is inside the repository $ROOT: the guest must see no file of the repository but the instruments (D26), so give a folder outside it"
  fi
  case $ROOT/ in
    "$dir"/*) die "the stage $dir holds the repository $ROOT: give a new folder outside it" ;;
  esac
  case $MAIN/ in
    "$dir"/*) die "the stage $dir holds the repository $MAIN: give a new folder outside it" ;;
  esac
  [ ! -e "$dir" ] || [ -d "$dir" ] || die "the stage $dir is no folder"
  for tool in uidrive probe server; do
    [ -x "$bin/$tool" ] || die "no $bin/$tool: run make gate-run-tools, which runs make gate-tools and builds probe and server"
  done
  [ -f "$ROOT/test/gate/sandbox/no-network.sb" ] ||
    die "no test/gate/sandbox/no-network.sb: #493 made no profile (row K6 of gate step INV failed), so row KS7 is blocked and the limit of AM16 stands; the stage stops"
  [ -f "$ROOT/test/pages/m2/empty.html" ] || die "no test/pages/m2/empty.html"
  for f in $LISTS; do
    [ -f "$KIT/$f" ] || die "no call list $KIT/$f"
  done
  # The stage holds instruments only: no lba and no extension, also from an earlier use.
  if [ -d "$dir" ]; then
    found=$(find "$dir" \( -name lba -o -name manifest.json -o -name '*.crx' -o -name 'lba-extension*' \) -print | head -n 1)
    [ -z "$found" ] || die "the stage $dir holds $found: a stage holds no lba and no extension (INV-G.md, \"The stage\")"
  fi
  mkdir -p "$dir/pages" "$dir/guest" || die "cannot make the folders of $dir"
  cp -f "$bin/uidrive" "$bin/probe" "$bin/server" "$dir/" || die "cannot copy the tools into $dir"
  cp -R "$ROOT/test/pages/." "$dir/pages/" || die "cannot copy test/pages into $dir/pages"
  for f in $LISTS; do
    cp -f "$KIT/$f" "$dir/guest/" || die "cannot copy $f into $dir/guest"
  done
  cp -f "$ROOT/test/gate/sandbox/no-network.sb" "$dir/" || die "cannot copy no-network.sb into $dir"
  found=$(find "$dir" \( -name lba -o -name manifest.json -o -name '*.crx' -o -name 'lba-extension*' \) -print | head -n 1)
  [ -z "$found" ] || die "the stage $dir holds $found after the copy"
  printf 'stage %s\n' "$dir"
  for f in uidrive probe server no-network.sb; do
    printf '  %s\n' "$f"
  done
  printf '  pages/ (%s files, with pages/m2/empty.html)\n' "$(find "$dir/pages" -type f | wc -l | tr -d ' ')"
  printf '  guest/ (%s)\n' "$LISTS"
  commit=$(git -C "$ROOT" rev-parse HEAD 2> /dev/null) || commit=unknown
  [ -z "$(git -C "$ROOT" status --porcelain 2> /dev/null)" ] || commit="$commit, with changes that are not committed"
  printf 'commit of the kit: %s\n' "$commit"
  # The lowest macOS of uidrive: a build on a newer macOS than the guest can refuse to start
  # there (INV-G.md, "The stage").
  printf 'uidrive minos: %s\n' "$(/usr/bin/vtool -show-build "$dir/uidrive" 2> /dev/null | awk '$1 == "minos" { print $2; exit }')"
  printf 'The guest sees the stage at %s, read-only: tart run --dir=stage:"%s":ro\n' "$STAGE_IN_GUEST" "$dir"
}

# === guest <vm> <command...> ===

# The prefix that runs in the guest before each command. $0 of the login zsh is inv-g, and
# "$@" is the command.
GUEST_PREFIX='m=$(/usr/sbin/sysctl -n hw.model 2> /dev/null)
case $m in
  VirtualMac*) ;;
  *) print -r -- "inv-g: this computer is no guest (hw.model ${m:-unknown}), so no step of INV-G runs on it" >&2; exit 1 ;;
esac
S="'"$STAGE_IN_GUEST"'"
O="'"$OUT_IN_GUEST"'"
if [ ! -f "$S/guest/inv-pair.json" ]; then
  print -r -- "inv-g: no stage of INV-G at $S, so this guest is not the guest of INV-G" >&2; exit 1
fi
for f in "${S%/*}"/*; do
  case ${f##*/} in
    stage|out) ;;
    *) print -r -- "inv-g: the guest has the share ${f##*/}, so it is no new guest of INV-G (D26)" >&2; exit 1 ;;
  esac
done
P=$(/usr/bin/pgrep -x "Google Chrome" | head -n 1)
export S O P
cd || exit 1
exec "$@"'

guest() {
  local vm=$1
  shift
  [ $# -ge 1 ] || usage
  command -v tart > /dev/null 2>&1 ||
    die "no tart on this computer: the verb guest runs on the Mac that hosts the guest of INV-G, and each step of a row runs in that guest (INV-G.md, \"The guest\")"
  exec tart exec "$vm" /bin/zsh -lc "$GUEST_PREFIX" inv-g "$@"
}

# === record <id> <status> <text> [<decides>] ===

record() {
  local id=$1 status=$2 text=$3 decides=${4:-} file chrome day vm=${INV_G_VM:-lba-inv-g}
  case " $ORDER " in *" $id "*) ;; *) die "no row $id: the rows are $ORDER" ;; esac
  case $status in verified | failed | blocked) ;; *) die "the status $status is not verified, failed, or blocked" ;; esac
  [ -n "$text" ] || die "a record with no text: name each observation of the row"
  [ -n "${LBA_GATE_OUT:-}" ] || die "LBA_GATE_OUT is not set: make a new, empty folder ~/lba-gate-evidence/m5/inv-g-<UTC>/ and export it"
  case $LBA_GATE_OUT in /*) ;; *) die "LBA_GATE_OUT is not an absolute path: $LBA_GATE_OUT" ;; esac
  [ -d "$LBA_GATE_OUT" ] || die "no folder LBA_GATE_OUT $LBA_GATE_OUT"
  ! inside_repo "$(cd "$LBA_GATE_OUT" && pwd -P)" || die "LBA_GATE_OUT is inside the repository: $LBA_GATE_OUT"
  [ -x "$JQ" ] || die "no $JQ"
  if [ -n "${INV_G_CHROME:-}" ]; then
    chrome=$INV_G_CHROME
  else
    command -v tart > /dev/null 2>&1 || die "no tart to read the Chrome version of the guest: set INV_G_CHROME"
    chrome=$(tart exec "$vm" /usr/bin/plutil -extract CFBundleShortVersionString raw "/Applications/Google Chrome.app/Contents/Info.plist" 2> /dev/null) ||
      die "no Chrome version from the guest $vm: start the guest, or set INV_G_CHROME"
  fi
  if [ -z "$decides" ]; then
    decides=$("$JQ" -r --arg id "$id" --arg s "$status" '[.[] | select(.id == $id) | .decides[] | select(.status == $s) | "\(.outcome): \(.goes)"] | join(" / ")' "$ROWS")
    [ -n "$decides" ] || decides="To the person with the facts: the row has no outcome for the status $status."
  fi
  day=$(date +%Y-%m-%d)
  file=$LBA_GATE_OUT/records-inv-g.md
  if [ ! -s "$file" ]; then
    {
      printf '| Date | Chrome | ID | Status | Record | Decides |\n'
      printf '|---|---|---|---|---|---|\n'
    } > "$file" || die "cannot write $file"
  fi
  # One line: no line break and no bare |, and ~ in the place of a home folder, because the
  # gate copies the line into test/acceptance/M5.md (TestPublicTree).
  cell() { printf '%s' "$1" | tr '\n\r' '  ' | sed -e 's/|/\\|/g' -e "s|$HOME|~|g" -e 's|/Users/[^/ ]*|~|g'; }
  printf '| %s | %s | %s | %s | %s | %s |\n' "$day" "$(cell "$chrome")" "$id" "$status" "$(cell "$text")" "$(cell "$decides")" >> "$file" ||
    die "cannot write $file"
  printf 'record %s %s in %s\n' "$id" "$status" "$file"
}

case ${1:-} in
  --dry-run)
    [ $# = 1 ] || usage
    dry_run
    ;;
  stage)
    [ $# = 2 ] || usage
    stage "$2"
    ;;
  guest)
    [ $# -ge 3 ] || usage
    shift
    guest "$@"
    ;;
  record)
    [ $# = 4 ] || [ $# = 5 ] || usage
    shift
    record "$@"
    ;;
  *) usage ;;
esac

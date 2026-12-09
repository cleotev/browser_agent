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
#            steps of the five call lists, and /bin/bash -n of this script. It reads only the
#            files of this folder: it starts no guest and no Chrome, runs no tart, and writes
#            no file. Exit 0, or 1 with the first fault.
# stage      Makes the stage folder <dir> that the guest sees read-only (INV-G.md, "The
#            stage"): uidrive, probe, and server from test/gate/bin, pages/ (a copy of
#            test/pages), guest/ (a copy of the five call lists), and no-network.sb (a copy
#            of test/gate/sandbox/no-network.sb of #493). It refuses a <dir> in a repository
#            and a <dir> that holds other entries than those of a stage, so the stage holds
#            no lba and no extension. It prints the tart run line of the guest.
# guest      Runs tart exec <vm> with the command. In the guest, a login zsh first checks
#            that the computer is the new guest of INV-G (the stage, the share out, and no
#            other share), else it prints one line and exits 1. Then it goes to the home
#            folder, exports S (the stage), O (the share out), and P (the pid of Chrome, or
#            empty), and runs the command with its words as they are.
# record     Adds one line to $LBA_GATE_OUT/records-inv-g.md with the date, the Chrome
#            version of the guest, the id, the status, the text, and what the record
#            decides: <decides>, or else the outcome of the one pair of the row with that
#            status. A row with two or more such pairs needs <decides> (INV-G.md, "The
#            record").
#
# LBA_GATE_OUT  The folder of the run, a new, empty folder outside the repository:
#               ~/lba-gate-evidence/m5/inv-g-<UTC>/. record writes there, and the guest
#               writes its images there through the share out.
# INV_G_VM      The guest that record reads the Chrome version from. Default lba-inv-g.
# INV_G_CHROME  The Chrome version for record, in the place of the read in the guest.
# INV_G_BIN     The folder of the gate tools for stage. Default test/gate/bin.
#
# Bash 3.2: no associative arrays, and no case inside $( ).

set -u

KIT=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
ROOT=$(cd "$KIT/../../../.." && pwd -P)
ME=$KIT/$(basename "${BASH_SOURCE[0]}")
ROWS=$KIT/inv-g-rows.json
DOC=$KIT/INV-G.md
JQ=/usr/bin/jq
# The five call lists of test/probe, each with its steps in order (the call, the method, or
# the wait_file path of each step), as INV-G.md, "The call lists", has them.
SEQS='inv-pair.json:browser_launch,tab_open
inv-status.json:tools/list,browser_status
inv-ban.json:tools/list,browser_status,tab_open,navigate
inv-sandbox.json:browser_status,tab_open,navigate,read_page,browser_status
inv-session.json:browser_status,tab_open,inv-tick-01,browser_status'
LISTS=$(printf '%s\n' "$SEQS" | cut -d: -f1 | paste -sd ' ' -)
# The rows in run order, and the label of the defect issue of each (AM56, AM71, plan 14.6).
ORDER='KS4 KS6 KS7 KS8 KS9'
LABELS='KS4:found-by:UC10 KS6:found-by:UC20 KS7:found-by:UC12 KS8:found-by:UC7 KS9:found-by:UC11'
KEYS='id order title question research before expected decides owner'
# The entries of a stage: those of the verb stage, and t8.json and t8_run.sh of the stage
# of #511, so that one stage serves both.
STAGE_ENTRIES='uidrive probe server no-network.sb pages guest t8.json t8_run.sh'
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

# repo_of <absolute path> prints the nearest folder at or above the path that holds .git or
# go.mod, and fails when there is none, as repoAbove of test/gate/scratch/prepare.go does.
# So it finds this checkout, the main checkout of a linked worktree, and any other clone,
# with no git command.
repo_of() {
  local p=$1
  while :; do
    if [ -e "$p/.git" ] || [ -e "$p/go.mod" ]; then
      printf '%s' "$p"
      return 0
    fi
    [ "$p" != / ] || return 1
    p=$(dirname "$p")
  done
}

# outside_repos <what> <absolute path> stops when the path is in a repository.
outside_repos() {
  local repo
  if repo=$(repo_of "$2"); then
    die "$1 $2 is inside the repository $repo: the guest sees no file of a repository but the instruments (D26), so give a folder outside it"
  fi
}

# cell <text> prints the text as one cell of a table line: no line break and no bare |, and
# ~ in the place of a home folder, because the gate copies the line into
# test/acceptance/M5.md, and TestPublicTree fails on a home path.
cell() { printf '%s' "$1" | tr '\n\r' '  ' | sed -e 's/|/\\|/g' -e 's|/Users/[^/ ]*|~|g'; }

# === --dry-run ===

dry_rows() {
  local n ids keys key fault id want
  "$JQ" -e 'type == "array"' "$ROWS" > /dev/null 2>&1 || fail "rows: $ROWS is not one JSON array"
  n=$("$JQ" 'length' "$ROWS")
  [ "$n" = 5 ] || fail "rows: $n rows in inv-g-rows.json, want 5 (KS4, KS6, KS7, KS8, KS9)"
  for key in $KEYS; do
    fault=$("$JQ" -r --arg k "$key" '[.[] | select(has($k) | not) | (.id // "a row with no id")] | first // empty' "$ROWS")
    [ -z "$fault" ] || fail "rows: $fault has no key $key"
  done
  keys=$(printf '%s\n' $KEYS | "$JQ" -R . | "$JQ" -s -c .)
  fault=$("$JQ" -r --argjson k "$keys" '[.[] | select((keys - $k) != []) | "\(.id) has the key \((keys - $k) | join(", "))"] | first // empty' "$ROWS")
  [ -z "$fault" ] || fail "rows: $fault, which is no key of step 2"
  # A text of a row is on one line, so the dry run can find it in INV-G.md.
  fault=$("$JQ" -r 'def line: type == "string" and . != "" and (test("\n") | not);
    [.[] | select((.id | type) != "string" or (.order | type) != "number" or ([.title, .question, .research, .before, .owner] | map(line) | all | not)) | (.id | tostring)] | first // empty' "$ROWS")
  [ -z "$fault" ] || fail "rows: $fault has a key of the wrong kind, an empty text, or a text with a line break"
  fault=$("$JQ" -r 'def line: type == "string" and . != "" and (test("\n") | not);
    [.[] | select((.expected | type) != "array" or (.expected | length) == 0 or (.expected | map(line) | all | not)) | .id] | first // empty' "$ROWS")
  [ -z "$fault" ] || fail "rows: the expected of $fault is no list of texts on one line"
  fault=$("$JQ" -r 'def line: type == "string" and . != "" and (test("\n") | not);
    [.[] | select((.decides | type) != "array" or (.decides | length) == 0 or (.decides | map(type == "object" and (keys == ["goes", "outcome", "status"]) and ([.outcome, .goes] | map(line) | all) and (.status | IN("verified", "failed", "blocked"))) | all | not)) | .id] | first // empty' "$ROWS")
  [ -z "$fault" ] || fail "rows: a decides entry of $fault is no pair {status, outcome, goes} with a status of verified, failed, or blocked"
  fault=$("$JQ" -r '[.[] | select(([.decides[].status] | index("verified")) == null or ([.decides[].status] | index("failed")) == null) | .id] | first // empty' "$ROWS")
  [ -z "$fault" ] || fail "rows: $fault has no decides entry for verified, or none for failed"
  fault=$("$JQ" -r '[.[] | .id as $id | .decides[] | select(.goes | test("record is the|proof|defect issue|[Tt]o the person|Phase 5\\.5") | not) | "\($id): \(.outcome)"] | first // empty' "$ROWS")
  [ -z "$fault" ] || fail "rows: the decides entry $fault names no proof, no defect issue, not the person, and no issue through Phase 5.5"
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
  "$JQ" -r 'sort_by(.order)[] | "ROW \(.order) \(.id) \(.title) (owner \(.owner))"' "$ROWS"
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
    for part in Question Research Before Steps Expected Record Decides 'After the row'; do
      case $text in
        *"**$part.**"*) ;;
        *) fail "INV-G.md: the section of $id has no part **$part.**" ;;
      esac
    done
    # Each text of the row is in its section word for word.
    while IFS= read -r line; do
      # An empty line would match each section: it means that the read of the row failed.
      [ -n "$line" ] || fail "INV-G.md: no texts of the row $id to check"
      case $text in
        *"$line"*) ;;
        *) fail "INV-G.md: the section of $id does not have the text of its row: $line" ;;
      esac
    done << EOF
$("$JQ" -r --arg id "$id" '.[] | select(.id == $id) | (.question, .research, .before, .owner, .expected[], (.decides[] | .outcome, .goes))' "$ROWS")
EOF
  done
  line="Run order: ${ORDER// /, }."
  grep -qxF -- "$line" "$DOC" || fail "INV-G.md: no line \"$line\""
  grep -qF -- 'bash test/acceptance/m5/guest/inv-g.sh stage <dir>' "$DOC" || fail "INV-G.md: no command bash test/acceptance/m5/guest/inv-g.sh stage <dir>"
  # The guest reads only the public repository (AM37): no address of the private one.
  line=$(grep -n -E '(https?://|github\.com/)[^ ]*browser_agent-dev' "$DOC" | head -n 1)
  [ -z "$line" ] || fail "INV-G.md: an address of the private repository, line $line"
  pass "INV-G.md: one section for each row, with its eight parts and the texts of its row, the run order, and the stage command"
}

dry_lists() {
  local f want path fault steps extra
  while IFS=: read -r f want; do
    path=$KIT/$f
    [ -f "$path" ] || fail "call lists: no file $f"
    # A part of the rules of test/probe (test/README.md, "Call list"): those that jq can
    # check with no run of probe.
    fault=$("$JQ" -r 'if type != "array" or length == 0 or (all(.[]; type == "object") | not) then "it is not one JSON array of step objects" else
      to_entries[] | .key as $i | .value |
      ([has("call"), has("method"), has("raw"), has("wait_file")] | map(select(.)) | length) as $a |
      (keys - ["call", "method", "raw", "wait_file", "args", "params", "id", "no_wait", "timeout", "save"]) as $u |
      if $a != 1 then "step \($i + 1) has \($a) of call, method, raw, wait_file"
      elif $u != [] then "step \($i + 1) has the unknown key \($u | join(", "))"
      elif has("args") and (has("call") | not) then "step \($i + 1) has args with no call"
      elif has("params") and (has("method") | not) then "step \($i + 1) has params with no method"
      elif has("save") and ((has("call") or has("method")) | not) then "step \($i + 1) has save with no call or method"
      elif has("id") and has("wait_file") then "step \($i + 1) has an id on a wait_file step"
      elif has("timeout") and ((.timeout | type) != "string") then "step \($i + 1) has a timeout that is no text"
      else empty end end' "$path" 2>&1 | head -n 1)
    [ -z "$fault" ] || fail "call lists: $f, $fault"
    steps=$("$JQ" -r 'map(.call // .method // .wait_file) | join(",")' "$path")
    [ "$steps" = "$want" ] || fail "call lists: $f has the steps $steps, want $want"
    grep -qF -- "$f" "$DOC" || fail "call lists: INV-G.md does not name $f"
  done << EOF
$SEQS
EOF
  "$JQ" -e '.[-1].args.url == "http://127.0.0.1:8765/m2/empty.html"' "$KIT/inv-pair.json" > /dev/null ||
    fail "call lists: inv-pair.json must end with the one tab_open of http://127.0.0.1:8765/m2/empty.html"
  "$JQ" -e 'any(.[]; .call == "navigate" and ((.args.url // "") | test("[?&]ks6=1")))' "$KIT/inv-ban.json" > /dev/null ||
    fail "call lists: the navigate of inv-ban.json has no ks6=1"
  extra=
  for path in "$KIT"/inv-*.json; do
    f=${path##*/}
    case " $LISTS inv-g-rows.json " in
      *" $f "*) ;;
      *) extra="$extra $f" ;;
    esac
  done
  [ -z "$extra" ] || fail "call lists:$extra is in no list of this script"
  pass "call lists: $LISTS, each with its steps in order and the rules of test/probe that jq can check"
}

dry_run() {
  local f
  [ -x "$JQ" ] || fail "no $JQ"
  printf 'inv-g.sh --dry-run: the kit of gate step INV-G in %s. No guest, no Chrome, no tart, and no file is written.\n' "${KIT#"$ROOT"/}"
  # The bash of macOS, also when the dry run started from another bash.
  /bin/bash -n "$ME" || fail "/bin/bash -n $ME"
  pass "/bin/bash -n inv-g.sh"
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
  local dir=$1 parent base bin=${INV_G_BIN:-$ROOT/test/gate/bin} tool f entry extra n found commit out
  [ -n "$dir" ] || usage
  parent=$(dirname "$dir")
  base=$(basename "$dir")
  [ -d "$parent" ] || die "no folder $parent for the stage: make it first"
  dir=$(cd "$parent" && pwd -P)/$base
  [ ! -L "$dir" ] || die "the stage $dir is a link"
  [ ! -e "$dir" ] || [ -d "$dir" ] || die "the stage $dir is no folder"
  outside_repos "the stage" "$dir"
  # The stage holds instruments only (D26): a new folder, or one with the entries of a stage.
  # That also refuses a folder that holds a repository.
  if [ -d "$dir" ]; then
    extra=
    n=0
    for entry in "$dir"/*; do
      [ -e "$entry" ] || continue
      case " $STAGE_ENTRIES " in
        *" ${entry##*/} "*) ;;
        *)
          n=$((n + 1))
          [ "$n" -gt 5 ] || extra="$extra ${entry##*/}"
          ;;
      esac
    done
    [ "$n" -le 5 ] || extra="$extra, and $((n - 5)) more"
    [ -z "$extra" ] || die "the stage $dir holds$extra, which is no entry of a stage ($STAGE_ENTRIES): give a new folder"
  fi
  # The share out of the guest is LBA_GATE_OUT, so it gets the same rule before the guest.
  if [ -n "${LBA_GATE_OUT:-}" ]; then
    case $LBA_GATE_OUT in /*) ;; *) die "LBA_GATE_OUT is not an absolute path: $LBA_GATE_OUT" ;; esac
    [ -d "$LBA_GATE_OUT" ] || die "no folder LBA_GATE_OUT $LBA_GATE_OUT"
    out=$(cd "$LBA_GATE_OUT" && pwd -P)
    outside_repos "LBA_GATE_OUT" "$out"
  else
    out='<the folder LBA_GATE_OUT of the run>'
  fi
  for tool in uidrive probe server; do
    [ -x "$bin/$tool" ] || die "no $bin/$tool: run make gate-run-tools, which runs make gate-tools and builds probe and server"
  done
  [ -f "$ROOT/test/gate/sandbox/no-network.sb" ] ||
    die "no test/gate/sandbox/no-network.sb: #493 made no profile (row K6 of gate step INV failed), so row KS7 is blocked and the limit of AM16 stands; the stage stops"
  [ -f "$ROOT/test/pages/m2/empty.html" ] || die "no test/pages/m2/empty.html"
  for f in $LISTS; do
    [ -f "$KIT/$f" ] || die "no call list $KIT/$f"
  done
  mkdir -p "$dir/pages" "$dir/guest" || die "cannot make the folders of $dir"
  cp -f "$bin/uidrive" "$bin/probe" "$bin/server" "$dir/" || die "cannot copy the tools into $dir"
  cp -R "$ROOT/test/pages/." "$dir/pages/" || die "cannot copy test/pages into $dir/pages"
  for f in $LISTS; do
    cp -f "$KIT/$f" "$dir/guest/" || die "cannot copy $f into $dir/guest"
  done
  cp -f "$ROOT/test/gate/sandbox/no-network.sb" "$dir/" || die "cannot copy no-network.sb into $dir"
  # A folder of an earlier stage can hold old files below pages/ or guest/.
  found=$(find "$dir" \( -name lba -o -name manifest.json -o -name '*.crx' -o -name 'lba-extension*' \) -print | head -n 1)
  [ -z "$found" ] || die "the stage $dir holds $found: a stage holds no lba and no extension (INV-G.md, \"The stage\")"
  printf 'stage %s\n' "$dir"
  printf '  %s\n' uidrive probe server no-network.sb
  printf '  pages/ (%s files, with pages/m2/empty.html)\n' "$(find "$dir/pages" -type f | wc -l | tr -d ' ')"
  printf '  guest/ (%s)\n' "$LISTS"
  commit=$(git -C "$ROOT" rev-parse HEAD 2> /dev/null) || commit=unknown
  [ -z "$(git -C "$ROOT" status --porcelain 2> /dev/null)" ] || commit="$commit, with changes that are not committed"
  printf 'commit of the kit: %s\n' "$commit"
  # The lowest macOS of uidrive: a build on a newer macOS than the guest can refuse to start
  # there (INV-G.md, "The stage").
  printf 'uidrive minos: %s\n' "$(/usr/bin/vtool -show-build "$dir/uidrive" 2> /dev/null | awk '$1 == "minos" { print $2; exit }')"
  printf 'The guest sees the stage at %s, read-only, and the share out:\n' "$STAGE_IN_GUEST"
  printf 'nohup tart run --dir=stage:"%s":ro --dir=out:"%s" lba-inv-g > "%s/tart-run.log" 2>&1 &\n' "$dir" "$out" "$out"
}

# === guest <vm> <command...> ===

# The prefix that runs in the guest before each command. $0 of the login zsh is inv-g, and
# "$@" is the command. tart exec reaches only a guest, so the check of hw.model is a second
# line of defense, and the stage and the shares tell the guest of INV-G from the guest of the
# agents, which has the share of the repository.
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
if [ ! -d "$O" ]; then
  print -r -- "inv-g: no share out at $O, so the images of a row have no place: start the guest with the tart run line of the verb stage" >&2; exit 1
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
  command -v tart > /dev/null 2>&1 ||
    die "no tart on this computer: the verb guest runs on the Mac that hosts the guest of INV-G, and each step of a row runs in that guest (INV-G.md, \"The guest\")"
  exec tart exec "$vm" /bin/zsh -lc "$GUEST_PREFIX" inv-g "$@"
}

# === record <id> <status> <text> [<decides>] ===

record() {
  local id=$1 status=$2 text=$3 decides=${4:-} file chrome day n vm=${INV_G_VM:-lba-inv-g}
  case " $ORDER " in *" $id "*) ;; *) die "no row $id: the rows are $ORDER" ;; esac
  case $status in verified | failed | blocked) ;; *) die "the status $status is not verified, failed, or blocked" ;; esac
  [ -n "$text" ] || die "a record with no text: name each observation of the row"
  [ -n "${LBA_GATE_OUT:-}" ] || die "LBA_GATE_OUT is not set: make a new, empty folder ~/lba-gate-evidence/m5/inv-g-<UTC>/ and export it"
  case $LBA_GATE_OUT in /*) ;; *) die "LBA_GATE_OUT is not an absolute path: $LBA_GATE_OUT" ;; esac
  [ -d "$LBA_GATE_OUT" ] || die "no folder LBA_GATE_OUT $LBA_GATE_OUT"
  outside_repos "LBA_GATE_OUT" "$(cd "$LBA_GATE_OUT" && pwd -P)"
  [ -x "$JQ" ] || die "no $JQ"
  if [ -z "$decides" ]; then
    n=$("$JQ" --arg id "$id" --arg s "$status" '[.[] | select(.id == $id) | .decides[] | select(.status == $s)] | length' "$ROWS")
    if [ "$n" = 0 ]; then
      decides="To the person with the facts: the row has no outcome for the status $status."
    elif [ "$n" = 1 ]; then
      decides=$("$JQ" -r --arg id "$id" --arg s "$status" '.[] | select(.id == $id) | .decides[] | select(.status == $s) | "\(.outcome): \(.goes)"' "$ROWS")
    else
      die "the row $id has $n outcomes for $status, so give the one that held as the fourth argument, with the number of a defect issue that the gate filed: $("$JQ" -r --arg id "$id" --arg s "$status" '[.[] | select(.id == $id) | .decides[] | select(.status == $s) | .outcome] | join(" / ")' "$ROWS")"
    fi
  fi
  # The Chrome version comes through the verb guest, so its checks hold for this read too.
  if [ -n "${INV_G_CHROME:-}" ]; then
    chrome=$INV_G_CHROME
  else
    chrome=$(bash "$ME" guest "$vm" /usr/bin/plutil -extract CFBundleShortVersionString raw "/Applications/Google Chrome.app/Contents/Info.plist") ||
      die "no Chrome version from the guest $vm: start the guest, or set INV_G_CHROME"
  fi
  day=$(date +%Y-%m-%d)
  file=$LBA_GATE_OUT/records-inv-g.md
  if [ ! -s "$file" ]; then
    {
      printf '| Date | Chrome | ID | Status | Record | Decides |\n'
      printf '|---|---|---|---|---|---|\n'
    } > "$file" || die "cannot write $file"
  fi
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

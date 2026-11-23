#!/bin/bash
# The stub of the CC7 stub runs (m2_cc7_test.go). The test copies it as uidrive, probe,
# pgrep, and ps, and m1stub.sh as m1/uidrive, m1/probe, and m1/ps in $M1STUB_DIR, with the
# samples of test/acceptance/m2/testdata/cc7 in canned/cc7. A probe of a part of cc7.sh
# replays the sample of the part: the line of each call step of the list that the script
# wrote, the waits of that list, and the audit lines and the server log of the part.
# uidrive models the routes of cc7.sh on the state files below, and a read of a group
# header gives the .ax files of the sample: the first read the one before, and each later
# read the one after. pgrep and ps prove a host: a sleep that the first pgrep starts, and
# the TERM of cc7.sh ends. Each other call goes to m1stub.sh, which logs it. A call that
# this stub models adds its own line to $M1STUB_DIR/log.
# $M1STUB_MODE names a FAIL sample of testdata/cc7, whose files replace those of pass.
# Three modes have no sample folder: no-ok (the OK button of the confirm never shows),
# sw-other-first (on chrome://serviceworker-internals, another worker and its Stop come
# first), and sw-hidden (the Stop of the extension keeps a frame of height 0 after its
# AXScrollToVisible).
# The state files in $M1STUB_DIR: cc7-menu (the menu of the toolbar button is open),
# cc7-stopped (the agent is stopped, which browser_status of the probe cc7-stop reads),
# cc7-front (the tab of the confirm is in front), cc7-bubble (the bubble of a group header
# is open), cc7-closed (the group of cc7-group left the strip), cc7-dragged, cc7-windows
# (the count of key cmd+n), cc7-ext (chrome://extensions shows), cc7-host (the pid of the
# host), cc7-chrome (the pid of the Chrome that pgrep was asked about), and
# cc7-reads-<client> (the count of the header reads of a client), and cc7-scrolled (the
# AXScrollToVisible of the Stop of the extension came).
set -eu

dir=$M1STUB_DIR
mode=${M1STUB_MODE:-}

log() { printf '%s\n' "$*" >> "$dir/log"; }

# sample <part> <file> prints the path of a file of the sample: from the FAIL sample of
# the mode when it has the file, else from pass.
sample() {
  local f=$dir/canned/cc7/$mode/$1/$2
  [ -n "$mode" ] && [ -e "$f" ] || f=$dir/canned/cc7/pass/$1/$2
  printf '%s\n' "$f"
}

# miss is a no match, with the text of the real tool.
miss() {
  echo 'uidrive: no match in 150 nodes' >&2
  exit 4
}

# next adds 1 to a counter file and prints it.
next() {
  local n=0
  [ ! -e "$dir/$1" ] || n=$(cat "$dir/$1")
  echo $((n + 1)) | tee "$dir/$1"
}

# shown prints the AXShowMenu failure that G3 saw with the menu open all the same.
shown() {
  echo 'uidrive: AXShowMenu failed: AXError -25204' >&2
  exit 1
}

# header <client> prints a read of the header of the group of a client. The first read of
# part client is the read after the exit of the first daemon, and each later read comes
# after the tab of the new daemon.
header() {
  local part=${1#cc7-} n
  n=$(next "cc7-reads-$1")
  case "$part:$n" in
    client:1) cat "$(sample client gone.ax)" ;;
    *:1) cat "$(sample "$part" before.ax)" ;;
    *) cat "$(sample "$part" after.ax)" ;;
  esac
}

# tree prints a whole read of the window on chrome://serviceworker-internals, which is
# also the tree that mode no-ok saves. As on Chrome 158, the scope of the extension (ID
# aaaa, from m1stub.sh setup) and its Stop come first, so its Stop has index 0, then
# another worker and its Stop. In mode sw-other-first the other worker comes first. The
# Stop of the extension is below the scroll area, with a frame of height 0, until its
# AXScrollToVisible, as on the window of 980 by 637 points of G2 on 2026-11-23; in mode
# sw-hidden it stays there.
tree() {
  local first=aaaa second=bbbb ext='35,667,62,0' other='35,300,62,31'
  [ ! -e "$dir/cc7-scrolled" ] || [ "$mode" = sw-hidden ] || ext='35,400,62,31'
  local one=$ext two=$other
  [ "$mode" != sw-other-first ] || { first=bbbb second=aaaa; one=$other two=$ext; }
  echo '[0] role=AXApplication depth=0 AXTitle="Google Chrome"'
  echo '[1] role=AXWindow depth=1 AXTitle="Service Worker Internals"'
  echo "[2] role=AXStaticText depth=12 AXValue=\"Scope: chrome-extension://$first/\""
  echo "[3] role=AXButton depth=13 AXTitle=\"Stop\" frame=$one"
  echo '[4] role=AXButton depth=13 AXTitle="Inspect"'
  echo "[5] role=AXStaticText depth=12 AXValue=\"Scope: chrome-extension://$second/\""
  echo "[6] role=AXButton depth=13 AXTitle=\"Stop\" frame=$two"
}

# windows lists the windows front first: one more for each key cmd+n, then the window
# of the drag, then the first window.
windows() {
  local n=0
  [ ! -e "$dir/cc7-windows" ] || n=$(cat "$dir/cc7-windows")
  while [ "$n" -gt 0 ]; do
    echo "id=$((20 + n)) x=100 y=125 w=1000 h=700 scale=2 layer=0 onscreen=true"
    n=$((n - 1))
  done
  [ ! -e "$dir/cc7-dragged" ] || echo 'id=12 x=300 y=225 w=1200 h=800 scale=2 layer=0 onscreen=true'
  echo 'id=7 x=0 y=25 w=1200 h=800 scale=2 layer=0 onscreen=true'
  echo 'id=9 x=1100 y=0 w=90 h=20 scale=2 layer=3 onscreen=true'
}

# ui models the presses and reads of cc7.sh, and of the routes of cc4.sh and cc5.sh that it
# runs. The pid follows the verb.
ui() {
  local verb=$1 args index want=0
  shift 2
  args="$*"
  case "$verb $args" in
    'press --role AXButton --name cancel') ;;
    # As on Chrome 158, the confirm shows only once its tab is in front.
    'press --role AXRadioButton --name LBA dialog') : > "$dir/cc7-front" ;;
    'list --role AXButton --name OK' | 'press --role AXButton --name OK')
      [ -e "$dir/cc7-front" ] && [ "$mode" != no-ok ] || miss
      [ "$verb" != list ] || echo '[0] role=AXButton depth=7 AXTitle="OK" AXDescription="OK"'
      ;;
    'press --role AXPopUpButton '*'--action AXShowMenu')
      : > "$dir/cc7-menu"
      shown
      ;;
    'press --role AXMenuItem --name Stop agent' | 'press --role AXMenuItem --name Resume agent')
      [ -e "$dir/cc7-menu" ] || miss
      rm -f "$dir/cc7-menu"
      case $args in *Stop*) : > "$dir/cc7-stopped" ;; *) rm -f "$dir/cc7-stopped" ;; esac
      ;;
    'press --role AXTabGroup --contains cc7-group --action AXShowMenu')
      # On Chrome 158 the header has a copy inside it (test/gate/README.md).
      echo 'uidrive: 2 matches, use --index' >&2
      exit 5
      ;;
    'press --role AXTabGroup --contains cc7-group --outer --action AXShowMenu')
      : > "$dir/cc7-bubble"
      shown
      ;;
    'list --role AXButton --name Close group')
      [ -e "$dir/cc7-bubble" ] || miss
      echo '[0] role=AXButton depth=4 AXTitle="Close group"'
      ;;
    'press --role AXButton --name Close group')
      [ -e "$dir/cc7-bubble" ] || miss
      rm -f "$dir/cc7-bubble"
      : > "$dir/cc7-closed"
      ;;
    'list --role AXRadioButton --name '* | 'list --role AXTab --name '*)
      [ ! -e "$dir/cc7-closed" ] || miss
      echo "[0] role=AXRadioButton depth=6 AXTitle=\"${args##*--name }\""
      ;;
    # A header select with no --outer lists the header and its copy, as on Chrome 158.
    'list --role AXTabGroup --contains cc7-group')
      [ ! -e "$dir/cc7-closed" ] || miss
      echo '[0] role=AXTabGroup depth=5 AXDescription=" group agent · cc7-group - 2 Tabs" frame=410,40,120,28'
      echo '[1] role=AXTabGroup depth=6 AXDescription=" group agent · cc7-group - 2 Tabs" frame=414,44,112,20'
      ;;
    'list --role AXTabGroup --contains cc7-drag --outer')
      echo '[0] role=AXTabGroup depth=5 AXDescription=" group agent · cc7-drag - 1 Tab" frame=410,40,120,28'
      ;;
    'list --role AXTabGroup --contains '*) header "${args##*--contains }" ;;
    'list --role AXTabGroup') cat "$(sample reload after.ax)" ;;
    'drag '*)
      echo 'held 600,265'
      echo 'released'
      : > "$dir/cc7-dragged"
      ;;
    'key cmd+n') next cc7-windows > /dev/null ;;
    'key return' | 'type chrome://'*) ;;
    # The AXScrollToVisible of the Stop after the scope of aaaa.
    'press --role AXButton --name Stop --index '*' --action AXScrollToVisible')
      index=${args##*--index }
      index=${index%% *}
      [ "$mode" != sw-other-first ] || want=1
      [ "$index" = "$want" ] || miss
      : > "$dir/cc7-scrolled"
      ;;
    # The Stop after the scope of aaaa. An empty index exits 2, as the real tool did (#206).
    # A frame of height 0 exits 4, as the real tool does.
    'click-on --role AXButton --name Stop --index '*)
      index=${args##*--index }
      [ -n "$index" ] || {
        echo 'uidrive: --index needs a value' >&2
        exit 2
      }
      [ "$mode" != sw-other-first ] || want=1
      [ "$index" = "$want" ] || miss
      [ -e "$dir/cc7-scrolled" ] && [ "$mode" != sw-hidden ] || miss
      ;;
    'list --menu --role AXMenuItem --name Extensions')
      echo '[0] role=AXMenuItem depth=2 AXTitle="Extensions"'
      echo '[1] role=AXMenuItem depth=4 AXTitle="Extensions"'
      ;;
    'press --menu --role AXMenuItem --name Extensions --index 0') : > "$dir/cc7-ext" ;;
    'list --role AXButton --name Reload')
      echo '[0] role=AXButton depth=9 AXDescription="Reload"'
      [ ! -e "$dir/cc7-ext" ] || echo '[1] role=AXButton depth=14 AXTitle="Reload"'
      ;;
    'click-on --role AXButton --name Reload --index 1') [ -e "$dir/cc7-ext" ] || miss ;;
    *) miss ;;
  esac
}

# stop_status prints the probe lines of a browser_status that reads the stop state.
stop_status() {
  local result='{}'
  [ ! -e "$dir/cc7-stopped" ] || result='{"stopped":true}'
  /usr/bin/jq -c -n --arg t "{\"events\":[],\"result\":$result}" \
    '{step: 1, kind: "call", name: "browser_status", id: 2, status: "result", is_error: false, text: $t}'
  echo '{"kind":"end","steps":1,"answered":1,"missing":0,"exit_code":0}'
}

# until_file <file> waits up to 30 s for a file.
until_file() {
  local n=0
  until [ -e "$1" ]; do
    [ "$n" -lt 1500 ] || exit 1
    n=$((n + 1))
    /bin/sleep 0.02
  done
}

wait_line() { /usr/bin/jq -c -n --argjson s "$1" --arg f "$2" --arg st "$3" '{step: $s, kind: "wait", name: $f, status: $st, detail: $f}'; }

# replay <part> <stem> <list> prints the lines of the sample <stem>.out of a part for the
# list, in the shape of test/probe. The first probe of a part adds the audit lines and the
# server log of the part.
replay() {
  local part=$1 out step=0 kind file
  out=$(sample "$part" "$2.out")
  if [ "$2" != second ]; then
    mkdir -p "$LBA_TEST_ROOT/state"
    cat "$(sample "$part" audit.jsonl)" >> "$LBA_TEST_ROOT/state/audit.jsonl"
    file=$(sample "$part" server.log)
    [ ! -e "$file" ] || cat "$file" >> "$LBA_GATE_OUT/server.log"
  fi
  /usr/bin/jq -c 'select(.step == 0)' "$out"
  while read -r kind file; do
    step=$((step + 1))
    if [ "$kind" = wait ]; then
      wait_line "$step" "$file" waiting
      until_file "$file"
      wait_line "$step" "$file" resumed
    else
      /usr/bin/jq -c --argjson s "$step" 'select(.kind == "call" and .step == $s)' "$out"
    fi
  done < <(/usr/bin/jq -r '.[] | if has("wait_file") then "wait \(.wait_file)" else "call -" end' "$3")
  /usr/bin/jq -c 'select(.kind == "end")' "$out"
}

case ${0##*/} in
  uidrive)
    case $1 in
      check | activate | shot) exec "$dir/m1/uidrive" "$@" ;;
    esac
    log "uidrive $*"
    case "$1 $#" in
      'list 2') tree ;;
      'windows 2') windows ;;
      *) ui "$@" ;;
    esac
    ;;
  probe) # probe --calls <list> -- lba mcp <flags>
    name=${2##*/}
    name=${name%.json}
    case $name in
      cc7-client-first | cc7-client-second) part=client stem=${name#cc7-client-} ;;
      cc7-ready) exec "$dir/m1/probe" "$@" ;;
      cc7-stop)
        log "probe $*"
        stop_status
        exit 0
        ;;
      cc7-*) part=${name#cc7-} stem=probe ;;
      *) exec "$dir/m1/probe" "$@" ;;
    esac
    log "probe $*"
    log "background pid $$"
    replay "$part" "$stem" "$2"
    ;;
  pgrep) # pgrep -P <pid>: the host is a sleep, which the TERM of cc7.sh ends.
    log "proof pgrep $*"
    [ "$1" = -P ] || exit 1
    printf '%s\n' "$2" > "$dir/cc7-chrome"
    /bin/sleep 30 < /dev/null > /dev/null 2>&1 &
    printf '%s\n' "$!" > "$dir/cc7-host"
    log "background pid $!"
    printf '%s\n' "$!"
    ;;
  ps) # ps -o comm= -p <pid> or ps -o ppid= -p <pid>, of the host.
    log "proof ps $*"
    [ "$4" = "$(cat "$dir/cc7-host" 2> /dev/null)" ] || exec "$dir/m1/ps" "$@"
    case $2 in
      comm=) printf '%s/lba\n' "$M1_BIN" ;;
      ppid=) printf '%6s\n' "$(cat "$dir/cc7-chrome")" ;; # ps pads the column.
      *) exit 1 ;;
    esac
    ;;
esac

#!/bin/bash
# The stub of the CC5 stub runs (m2_cc5_test.go). The test copies it as uidrive and probe,
# and m1stub.sh as m1/uidrive and m1/probe in $M1STUB_DIR. It models the strip and the
# two clients of cc5.sh, which m1stub.sh cannot do: m1stub.sh answers each list with rows.
# Each other call goes to m1stub.sh, which logs it. A call that this stub models adds its
# own line to $M1STUB_DIR/log. $M1STUB_MODE selects one case, and m1stub.sh has none of
# these names:
#   cc5-menu-by-click  AXShowMenu opens no bubble, and the right click opens it
#   cc5-press-many     two headers of A side by side, so the press of the header exits 5
#   cc5-route-fails    Close group has no effect
#   cc5-dark           each no match walks 2 nodes, as after the lock of G3
#   cc5-events-empty   the tab_list of A has events: [], the broken case of the claim
#   cc5-title-stays    the header of B keeps agent · cc5-bravo after B exits
# The state files in $M1STUB_DIR: cc5-menu (the bubble is open), cc5-closed (the group
# of A is closed), and cc5-b-gone (B has exited). A stub sends no signal. Each header is
# two nested AXTabGroup nodes with one title, as on Chrome 158 (#205), so a header select
# with no --outer lists both, and its press exits 5.
set -eu

dir=$M1STUB_DIR
mode=${M1STUB_MODE:-}

log() { printf '%s\n' "$*" >> "$dir/log"; }

# miss is a no match, with the text of the real tool.
miss() {
  if [ "$mode" = cc5-dark ]; then
    echo 'uidrive: no match in 2 nodes' >&2
  else
    echo 'uidrive: no match in 150 nodes' >&2
  fi
  exit 4
}

# header prints the rows of a group header, in the shape of a live read on Chrome 158: the
# outer node, then the node inside it. header_outer prints the outer one only.
header_outer() { printf '[0] role=AXTabGroup depth=5 AXDescription=" group %s" frame=10,20,30,40\n' "$1"; }
header() {
  header_outer "$1"
  printf '[1] role=AXTabGroup depth=6 AXDescription=" group %s" frame=14,25,22,30\n' "$1"
}

# headers_apart prints two headers of one name side by side, as two groups would show.
headers_apart() {
  header_outer "$1"
  printf '[1] role=AXTabGroup depth=5 AXDescription=" group %s" frame=210,20,30,40\n' "$1"
}

# many prints the rows of a select with two matches to stderr, and exits 5 as uidrive does.
many() {
  "$@" >&2
  echo 'uidrive: 2 matches, use --index' >&2
  exit 5
}

tab() { printf '[0] role=AXRadioButton depth=6 AXTitle="%s" frame=50,20,200,30\n' "$1"; }

# step_line prints the probe line of one call step with its text block.
step_line() {
  /usr/bin/jq -c -n --argjson s "$1" --arg n "$2" --arg t "$3" \
    '{step: $s, kind: "call", name: $n, id: ($s + 1), status: "result", is_error: false, text: $t}'
}

wait_line() {
  /usr/bin/jq -c -n --argjson s "$1" --arg f "$2" --arg st "$3" '{step: $s, kind: "wait", name: $f, status: $st, detail: $f}'
}

# ui models the reads and presses of cc5.sh. The pid follows the verb.
ui() {
  local verb=$1 args
  shift 2
  args="$*"
  case "$verb $args" in
    'press --role AXTabGroup --contains cc5-alpha --action AXShowMenu') many header 'agent · cc5-alpha - 2 Tabs' ;;
    'press --role AXTabGroup --contains cc5-alpha --outer --action AXShowMenu')
      [ "$mode" != cc5-press-many ] || many headers_apart 'agent · cc5-alpha - 2 Tabs'
      [ "$mode" = cc5-menu-by-click ] || : > "$dir/cc5-menu"
      echo 'uidrive: AXError -25204' >&2 # As on G3: the bubble opens all the same.
      exit 1
      ;;
    'click '*' --right') [ "$mode" != cc5-menu-by-click ] || : > "$dir/cc5-menu" ;;
    'list --role AXButton --name Close group')
      [ -e "$dir/cc5-menu" ] || miss
      echo '[0] role=AXButton depth=7 AXTitle="Close group ⌃⌘W"'
      ;;
    'press --role AXButton --name Close group')
      [ -e "$dir/cc5-menu" ] || miss
      rm -f "$dir/cc5-menu"
      [ "$mode" = cc5-route-fails ] || : > "$dir/cc5-closed"
      ;;
    'list --role AXTabGroup --contains cc5-alpha')
      [ ! -e "$dir/cc5-closed" ] || miss
      header 'agent · cc5-alpha - 2 Tabs'
      ;;
    'list --role AXTabGroup --contains cc5-alpha --outer')
      [ ! -e "$dir/cc5-closed" ] || miss
      header_outer 'agent · cc5-alpha - 2 Tabs'
      ;;
    'list --role AXRadioButton --name LBA state' | 'list --role AXRadioButton --name LBA hidden')
      [ ! -e "$dir/cc5-closed" ] || miss
      tab "${args#*--name }"
      ;;
    'list --role AXTabGroup --contains cc5-bravo')
      if [ -e "$dir/cc5-b-gone" ] && [ "$mode" != cc5-title-stays ]; then
        header 'disconnected · cc5-bravo - 1 Tab'
      else
        header 'agent · cc5-bravo - 1 Tab'
      fi
      ;;
    'list --role AXRadioButton --name LBA text') tab 'LBA text' ;;
    *) miss ;; # Each AXTab read misses, as does any other select.
  esac
}

# client runs the list of A or B. Each wait holds until its file exists, and each answer
# reads the state at that moment, so a script that reads in the wrong order fails. B
# exits at the end of its list, as lba mcp does at the stdin close.
client() {
  local name=$1 list=$2 steps=$dir/$1.steps step=0 id kind rest page waited events
  id=12
  [ "$name" = cc5-a ] || id=14
  /usr/bin/jq -r '.[] | if has("wait_file") then "wait \(.wait_file)" else "call \(.call) \(.args.url // "-")" end' "$list" > "$steps"
  while read -r kind rest; do
    step=$((step + 1))
    if [ "$kind" = wait ]; then
      wait_line "$step" "$rest" waiting
      waited=0
      until [ -e "$rest" ]; do
        [ "$waited" -lt 1500 ] || exit 1 # 30 s
        waited=$((waited + 1))
        /bin/sleep 0.02
      done
      wait_line "$step" "$rest" resumed
      continue
    fi
    case $rest in
      'tab_open '*)
        page=${rest##*/}
        step_line "$step" tab_open "$(/usr/bin/jq -c -n --argjson id "$id" --arg u "${rest#tab_open }" --arg t "LBA ${page%.html}" \
          '{events: [], tab_id: $id, page: {untrusted: true, url: $u, title: $t}, result: {}}')"
        id=$((id + 1))
        ;;
      'tab_list '*)
        events='[]'
        if [ -e "$dir/cc5-closed" ] && [ "$mode" != cc5-events-empty ]; then
          events='[{"name":"group_lost","tab_ids":[12,13]}]'
        fi
        step_line "$step" tab_list "{\"events\":$events,\"result\":{\"tabs\":[]}}"
        ;;
    esac
  done < "$steps"
  [ "$name" = cc5-a ] || : > "$dir/cc5-b-gone"
  printf '{"kind":"end","steps":%s,"answered":%s,"missing":0,"exit_code":0}\n' "$step" "$step"
}

case ${0##*/} in
  uidrive)
    case "$1 $#" in
      'list 2') exec "$dir/m1/uidrive" "$@" ;; # A full list of the window.
      'press '* | 'click '* | 'list '*) ;;
      *) exec "$dir/m1/uidrive" "$@" ;;
    esac
    log "uidrive $*"
    ui "$@"
    ;;
  probe) # probe --calls <list> -- lba mcp <flags>
    name=${2##*/}
    name=${name%.json}
    case $name in
      cc5-a | cc5-b) ;;
      *) exec "$dir/m1/probe" "$@" ;;
    esac
    log "probe $*"
    log "background pid $$"
    client "$name" "$2"
    ;;
esac

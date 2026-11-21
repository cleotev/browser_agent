#!/bin/bash
# The uidrive stub of the stub runs of m2_lifecycle.sh (m2_acceptance_test.go). It models
# the group route of row UC36, which m1stub.sh cannot do: m1stub.sh answers each list with
# rows. Each other call goes to m1stub.sh in $M1STUB_DIR/m1, which logs it. A call that
# this stub models adds its own line to $M1STUB_DIR/log. The press of Close group closes
# the group, as Chrome does, and the extension then ends the open wait_for of the client
# with unknown_tab: the stub writes that end line to the audit log at the press, with the
# time of the press. $M1STUB_MODE g2-route-fails gives a press with no effect, and
# g2-press-many a press of the header that exits 5, as for two groups of one name. The
# header has a copy inside it, as on Chrome 158 (test/gate/README.md), so a header select
# with no --outer lists both, and its press exits 5. The state files in $M1STUB_DIR:
# g2-menu (the bubble is open) and g2-closed (the group is closed). A stub sends no signal.
set -eu

dir=$M1STUB_DIR
mode=${M1STUB_MODE:-}
audit=${LBA_TEST_ROOT:-}/state/audit.jsonl

log() { printf '%s\n' "$*" >> "$dir/log"; }

miss() {
  echo 'uidrive: no match in 150 nodes' >&2
  exit 4
}

# many exits 5, as uidrive does for a select with two matches.
many() {
  echo 'uidrive: 2 matches, use --index' >&2
  exit 5
}

# end_wait writes the end line of the open wait_for of g2-uc36, by the id of its start line.
end_wait() {
  local id ts
  id=$(/usr/bin/jq -r 'select(.event == "start" and .client == "g2-uc36" and .tool == "wait_for") | .id' "$audit" | tail -n 1)
  ts=$(/usr/bin/perl -MTime::HiRes=time -e 'printf "%.3f", time')
  printf '{"event":"end","ts":%s,"id":"%s","client":"g2-uc36","client_path":"/gate/bin/probe","tool":"wait_for","url":"","ms":3210,"code":"unknown_tab","method":"","masked":false,"cdp":[]}\n' \
    "$ts" "$id" >> "$audit"
}

# The reads and presses of the route of UC36. The pid follows the verb, and each other call,
# such as a full list (list <pid>), goes to m1stub.sh.
case "$1 ${*:3}" in
  'press --role AXTabGroup --contains g2-uc36 --action AXShowMenu')
    log "uidrive $*"
    many
    ;;
  'press --role AXTabGroup --contains g2-uc36 --outer --action AXShowMenu')
    log "uidrive $*"
    [ "$mode" != g2-press-many ] || many
    : > "$dir/g2-menu"
    echo 'uidrive: AXError -25204' >&2 # As on G3: the bubble opens all the same.
    exit 1
    ;;
  'list --role AXButton --name Close group')
    [ -e "$dir/g2-menu" ] || miss
    echo '[0] role=AXButton depth=7 AXTitle="Close group ⌃⌘W"'
    ;;
  'press --role AXButton --name Close group')
    log "uidrive $*"
    [ -e "$dir/g2-menu" ] || miss
    rm -f "$dir/g2-menu"
    [ "$mode" != g2-route-fails ] || exit 0
    : > "$dir/g2-closed"
    end_wait
    ;;
  'list --role AXTabGroup --contains g2-uc36')
    [ ! -e "$dir/g2-closed" ] || miss
    echo '[0] role=AXTabGroup depth=5 AXDescription=" group agent · g2-uc36 - 1 Tab" frame=10,20,30,40'
    echo '[1] role=AXTabGroup depth=6 AXDescription=" group agent · g2-uc36 - 1 Tab" frame=14,25,22,30'
    ;;
  'list --role AXRadioButton --name LBA empty' | 'list --role AXTab --name LBA empty')
    [ ! -e "$dir/g2-closed" ] || miss
    echo '[0] role=AXRadioButton depth=6 AXTitle="LBA empty" frame=50,20,200,30'
    ;;
  *) exec "$dir/m1/uidrive" "$@" ;;
esac

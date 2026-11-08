#!/bin/bash
# awake.sh holds the display awake while one process lives, so the screen does not lock
# in a live gate run (issue 91). caffeinate -w ends the hold when that pid ends, so a
# SIGKILL of the pid ends it too. test/gate/README.md, "Display hold", has the target
# that runs this and what is verified of the hold.
#
# Usage: test/gate/awake.sh <pid>
#
# The one output line: HOLD display awake: caffeinate pid <C> ends with pid <P>. It exits
# 1 if the pid does not run, or if caffeinate does not start or ends at once, and 2 on bad
# usage.

set -u

CAFFEINATE=/usr/bin/caffeinate

case $# in
  1) ;;
  *)
    printf 'usage: awake.sh <pid>\n' >&2
    exit 2
    ;;
esac
pid=$1
case $pid in
  '' | 0* | *[!0-9]*)
    printf 'awake.sh: %s is no pid\n' "$pid" >&2
    exit 2
    ;;
esac
if ! kill -0 "$pid" 2> /dev/null; then
  printf 'awake.sh: pid %s does not run\n' "$pid" >&2
  exit 1
fi
if [ ! -x "$CAFFEINATE" ]; then
  printf 'FAIL display hold: no %s\n' "$CAFFEINATE" >&2
  exit 1
fi

# -d keeps the display and -i the system from idle sleep. No stdio, so the hold keeps no
# pipe of make open.
"$CAFFEINATE" -d -i -w "$pid" < /dev/null > /dev/null 2>&1 &
hold=$!
# A bad flag or pid ends caffeinate at once. Signal 0 sends nothing.
sleep 0.2
if ! kill -0 "$hold" 2> /dev/null; then
  printf 'FAIL display hold: caffeinate pid %s ended at once\n' "$hold" >&2
  exit 1
fi
printf 'HOLD display awake: caffeinate pid %s ends with pid %s\n' "$hold" "$pid"

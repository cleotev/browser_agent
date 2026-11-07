#!/bin/bash
# awake.sh holds the display awake while one process lives, so the screen does not lock
# in a live gate run (issue 91). The target gate-awake of the Makefile runs it once for
# each make, with the pid of that make, so the hold lasts through the builds and the run
# and ends with make. caffeinate -w ends the hold when that pid ends: at a normal end, a
# failure, a SIGTERM, and a SIGKILL of make alike.
#
# Usage: test/gate/awake.sh <pid>
#
# -d keeps the display from its idle sleep, and -i keeps the system from its idle sleep.
# caffeinate(8) names no screen saver and no lock, so test/gate/README.md, "Display
# hold", says what is verified. A person can still lock the screen, so the scripts read
# the lock when a step fails.
#
# The one output line: HOLD display awake: caffeinate pid <C> ends with pid <P>. It exits
# 1 if caffeinate does not start or ends at once, and 2 on bad usage.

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

# No stdio, so the hold keeps no pipe of make open.
"$CAFFEINATE" -d -i -w "$pid" < /dev/null > /dev/null 2>&1 &
hold=$!
# A bad flag or pid ends caffeinate at once. Signal 0 sends nothing.
sleep 0.2
if ! kill -0 "$hold" 2> /dev/null; then
  printf 'FAIL display hold: caffeinate pid %s ended at once\n' "$hold" >&2
  exit 1
fi
printf 'HOLD display awake: caffeinate pid %s ends with pid %s\n' "$hold" "$pid"

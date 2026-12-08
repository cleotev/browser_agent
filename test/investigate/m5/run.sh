#!/bin/sh
# The stub of the M5 investigation kit (#481). #482 puts the kit of the rows K1 to K14 in
# its place (plan D25). make investigate-m5 runs it.
#
# Usage: test/investigate/m5/run.sh [--dry-run]
#
# It prints one line. With --dry-run it exits 0. With no flag it exits 1, because no row
# ran. Another argument is bad usage, exit 2.

set -eu

case $# in
  0) dry=0 ;;
  1)
    [ "$1" = --dry-run ] || {
      printf 'usage: run.sh [--dry-run]\n' >&2
      exit 2
    }
    dry=1
    ;;
  *)
    printf 'usage: run.sh [--dry-run]\n' >&2
    exit 2
    ;;
esac

printf 'INV5 no rows yet (#482)\n'
[ "$dry" -eq 1 ] || exit 1

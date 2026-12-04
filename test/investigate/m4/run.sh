#!/bin/bash
# The M4 investigation kit (gate step INV, spec 17.5, item 4): the rows J1 to J10 on
# scratch Chromes. #400 writes the kit. Until then this stub runs no row.
#
# Usage: test/investigate/m4/run.sh [--dry-run]
#
# --dry-run prints one line and exits 0. With no flag it prints the same line and exits
# 1, so a live make investigate-m4 cannot pass before #400.
set -eu
case "$#:${1-}" in
0:) echo "INV4 no rows yet (#400)"; exit 1 ;;
1:--dry-run) echo "INV4 no rows yet (#400)"; exit 0 ;;
*) echo "usage: test/investigate/m4/run.sh [--dry-run]" >&2; exit 2 ;;
esac

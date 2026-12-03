#!/bin/sh
# Harness only (#352, ruling R4). It keeps a copy of what lba mcp writes to its client.
"$LBA_BIN" "$@" | tee -a "$LBA_OUT_LOG"

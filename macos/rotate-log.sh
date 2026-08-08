#!/usr/bin/env bash
# Copy-truncate the work tailscaled log after 5 MiB, retaining one compressed archive.
set -euo pipefail

LOG="${TAILSCALE_WORK_LOG:-$HOME/.config/tailscale-work/tailscaled.log}"
MAX_BYTES="${TAILSCALE_WORK_LOG_MAX_BYTES:-5242880}"
FORCE=false

if [ "${1:-}" = "--force" ]; then
  FORCE=true
fi

[ -f "$LOG" ] || exit 0

if SIZE=$(/usr/bin/stat -f '%z' "$LOG" 2>/dev/null); then
  :
else
  SIZE=$(/usr/bin/stat -c '%s' "$LOG")
fi

if [ "$FORCE" != true ] && [ "$SIZE" -le "$MAX_BYTES" ]; then
  exit 0
fi

if [ "$SIZE" -eq 0 ]; then
  exit 0
fi

ARCHIVE="$LOG.1.gz"
TMP="$ARCHIVE.tmp"

/usr/bin/gzip -c "$LOG" > "$TMP"
/bin/mv -f "$TMP" "$ARCHIVE"
: > "$LOG"
/bin/chmod 600 "$LOG" "$ARCHIVE"

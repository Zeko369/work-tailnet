#!/usr/bin/env bash
# Shared paths and rendering helpers for work-tailnet.

if [ -z "${BASH_VERSION:-}" ]; then
  echo "macos/lib.sh must be sourced by Bash" >&2
  return 1 2>/dev/null || exit 1
fi

MACOS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "$MACOS_DIR/.." && pwd -P)"
WORK_DIR="${WORK_TAILNET_RUNTIME_DIR:-$HOME/.config/tailscale-work}"
WORK_TAILNET_CONFIG="${WORK_TAILNET_CONFIG:-$HOME/.config/work-tailnet/config.json}"
PAC_FILE="$WORK_DIR/proxy.pac"
PAC_URL="http://127.0.0.1:1057/proxy.pac"
MCP_GATEWAY_URL="http://127.0.0.1:54239"

DAEMON_LABEL="io.github.zeko369.work-tailnet"
ROTATE_LABEL="io.github.zeko369.work-tailnet-logrotate"
PAC_LABEL="io.github.zeko369.work-tailnet-pac"
MCP_LABEL="io.github.zeko369.work-tailnet-mcp"

render_work_pac() {
  [ -f "$WORK_TAILNET_CONFIG" ] || {
    echo "Missing private config: $WORK_TAILNET_CONFIG" >&2
    return 1
  }

  mkdir -p "$WORK_DIR"
  chmod 700 "$WORK_DIR"
  WORK_TAILNET_HOSTNAME="$(/usr/bin/python3 "$MACOS_DIR/render-pac.py" \
    --config "$WORK_TAILNET_CONFIG" \
    --output "$PAC_FILE" \
    --proxy "127.0.0.1:1056")"
  chmod 600 "$PAC_FILE"
}

render_work_plist() {
  local source=$1
  local destination=$2
  local tailscale_prefix=${3:-}
  local temporary="${destination}.tmp"

  # Escape XML paths correctly, including private config paths containing '&'.
  /usr/bin/python3 - "$source" "$temporary" "$HOME" "$tailscale_prefix" \
    "$REPO_ROOT" "$WORK_DIR" "$WORK_TAILNET_CONFIG" <<'PY'
import sys
from pathlib import Path
from xml.sax.saxutils import escape
source, destination, *values = sys.argv[1:]
keys = ["__HOME__", "__TAILSCALE_PREFIX__", "__REPO_ROOT__", "__WORK_DIR__", "__WORK_TAILNET_CONFIG__"]
text = Path(source).read_text()
for key, value in zip(keys, values):
    text = text.replace(key, escape(value))
Path(destination).write_text(text)
PY
  if ! plutil -lint "$temporary" >/dev/null; then
    rm -f "$temporary"
    return 1
  fi
  install -m 0644 "$temporary" "$destination"
  rm -f "$temporary"
}

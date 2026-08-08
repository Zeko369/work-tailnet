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

DAEMON_LABEL="io.github.zeko369.work-tailnet"
ROTATE_LABEL="io.github.zeko369.work-tailnet-logrotate"
PAC_LABEL="io.github.zeko369.work-tailnet-pac"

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

  sed \
    -e "s|__HOME__|$HOME|g" \
    -e "s|__TAILSCALE_PREFIX__|$tailscale_prefix|g" \
    -e "s|__REPO_ROOT__|$REPO_ROOT|g" \
    -e "s|__WORK_DIR__|$WORK_DIR|g" \
    "$source" > "$temporary"
  if ! plutil -lint "$temporary" >/dev/null; then
    rm -f "$temporary"
    return 1
  fi
  install -m 0644 "$temporary" "$destination"
  rm -f "$temporary"
}

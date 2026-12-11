#!/usr/bin/env bash
# Remove launch agents. Pass --purge to also remove state and the formula.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source=lib.sh
source "$SCRIPT_DIR/lib.sh"

LAUNCH_AGENTS="$HOME/Library/LaunchAgents"
UID_VALUE="$(id -u)"

if [ "${1:-}" = "--purge" ] && command -v brew >/dev/null 2>&1 && \
  brew list --formula tailscale >/dev/null 2>&1; then
  TS="$(brew --prefix tailscale)/bin/tailscale"
  "$TS" --socket="$WORK_DIR/tailscaled.sock" logout 2>/dev/null || true
fi

if [ -f "$WORK_DIR/macos-proxy-backup.tsv" ]; then
  "$REPO_ROOT/bin/tswork-pac" restore-all
fi

for label in "$DAEMON_LABEL" "$ROTATE_LABEL" "$PAC_LABEL" "$MCP_LABEL"; do
  launchctl bootout "gui/$UID_VALUE/$label" 2>/dev/null || true
  rm -f "$LAUNCH_AGENTS/$label.plist"
done

echo "Stopped and removed work-tailnet launch agents."
if [ "${1:-}" = "--purge" ]; then
  rm -rf "$WORK_DIR"
  brew uninstall tailscale 2>/dev/null || true
  echo "Purged runtime state and the Homebrew formula."
else
  echo "Runtime state, private config, and the Homebrew formula were retained."
fi

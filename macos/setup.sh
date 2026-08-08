#!/usr/bin/env bash
# Install/restart the second userspace Tailscale daemon and supporting launch agents.
set -euo pipefail
umask 077

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source=lib.sh
source "$SCRIPT_DIR/lib.sh"

SOCK="$WORK_DIR/tailscaled.sock"
LOG="$WORK_DIR/tailscaled.log"
LAUNCH_AGENTS="$HOME/Library/LaunchAgents"
DAEMON_PLIST="$LAUNCH_AGENTS/$DAEMON_LABEL.plist"
ROTATE_PLIST="$LAUNCH_AGENTS/$ROTATE_LABEL.plist"
PAC_PLIST="$LAUNCH_AGENTS/$PAC_LABEL.plist"
UID_VALUE="$(id -u)"

if ! command -v brew >/dev/null 2>&1; then
  echo "Homebrew is required." >&2
  exit 1
fi
if ! brew list --formula tailscale >/dev/null 2>&1; then
  echo "==> Installing the standalone Tailscale formula"
  brew install tailscale
fi

# The personal Tailscale app must keep ownership of the ordinary `tailscale` command.
brew unlink tailscale >/dev/null 2>&1 || true
TAILSCALE_PREFIX="$(brew --prefix tailscale)"
TS="$TAILSCALE_PREFIX/bin/tailscale"

mkdir -p "$WORK_DIR" "$LAUNCH_AGENTS"
chmod 700 "$WORK_DIR"
touch "$LOG"
chmod 600 "$LOG"
render_work_pac

wait_for_bootout() {
  local label=$1
  local attempt
  for attempt in $(seq 1 50); do
    if ! launchctl print "gui/$UID_VALUE/$label" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.1
  done
  echo "Timed out waiting for launchd to remove $label" >&2
  return 1
}

echo "==> Refreshing launch agents"
for label in "$DAEMON_LABEL" "$ROTATE_LABEL" "$PAC_LABEL"; do
  launchctl bootout "gui/$UID_VALUE/$label" 2>/dev/null || true
done
for label in "$DAEMON_LABEL" "$ROTATE_LABEL" "$PAC_LABEL"; do
  wait_for_bootout "$label"
done

TAILSCALE_WORK_LOG="$LOG" "$SCRIPT_DIR/rotate-log.sh"
render_work_plist "$SCRIPT_DIR/launch-agents/$DAEMON_LABEL.plist" "$DAEMON_PLIST" "$TAILSCALE_PREFIX"
render_work_plist "$SCRIPT_DIR/launch-agents/$ROTATE_LABEL.plist" "$ROTATE_PLIST" "$TAILSCALE_PREFIX"
render_work_plist "$SCRIPT_DIR/launch-agents/$PAC_LABEL.plist" "$PAC_PLIST" "$TAILSCALE_PREFIX"

launchctl bootstrap "gui/$UID_VALUE" "$DAEMON_PLIST"
launchctl bootstrap "gui/$UID_VALUE" "$ROTATE_PLIST"
launchctl bootstrap "gui/$UID_VALUE" "$PAC_PLIST"

for _ in $(seq 1 40); do
  [ -S "$SOCK" ] && break
  sleep 0.25
done
[ -S "$SOCK" ] || { echo "The work daemon socket did not appear. Check $LOG" >&2; exit 1; }

echo "==> Connecting the second tailnet"
"$TS" --socket="$SOCK" up --accept-routes --hostname="$WORK_TAILNET_HOSTNAME"
"$TS" --socket="$SOCK" ip

echo "Work tailnet is connected."
echo "Private config: $WORK_TAILNET_CONFIG"
echo "Generated PAC: $PAC_FILE"

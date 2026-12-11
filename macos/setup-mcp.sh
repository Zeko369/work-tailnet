#!/usr/bin/env bash
# Install the MCP gateway only; never set application-wide proxy variables.
set -euo pipefail
umask 077
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$SCRIPT_DIR/lib.sh"
mkdir -p "$WORK_DIR" "$HOME/Library/LaunchAgents"
chmod 700 "$WORK_DIR"
GO="${WORK_TAILNET_GO:-go}"
"$GO" version >/dev/null || { echo "Go 1.25+ is required to build the gateway." >&2; exit 1; }
cd "$REPO_ROOT"
"$GO" build -trimpath -o "$WORK_DIR/mcp-gateway.new" ./cmd/tswork-mcp
"$WORK_DIR/mcp-gateway.new" --config "$WORK_TAILNET_CONFIG" --check
chmod 700 "$WORK_DIR/mcp-gateway.new"
mv -f "$WORK_DIR/mcp-gateway.new" "$WORK_DIR/mcp-gateway"
PLIST="$HOME/Library/LaunchAgents/$MCP_LABEL.plist"
render_work_plist "$SCRIPT_DIR/launch-agents/$MCP_LABEL.plist" "$PLIST"
DOMAIN="gui/$(id -u)"
if launchctl print "$DOMAIN/$MCP_LABEL" >/dev/null 2>&1; then
  launchctl bootout "$DOMAIN/$MCP_LABEL"
  for _ in $(seq 1 50); do
    launchctl print "$DOMAIN/$MCP_LABEL" >/dev/null 2>&1 || break
    sleep 0.1
  done
fi
launchctl bootstrap "$DOMAIN" "$PLIST"
for _ in $(seq 1 50); do
  if /usr/bin/curl --noproxy '*' --silent --fail --max-time 1 "$MCP_GATEWAY_URL/healthz" | grep -Fq '"service":"work-tailnet-mcp"'; then
    echo "MCP gateway is ready at $MCP_GATEWAY_URL"
    exit 0
  fi
  sleep 0.1
done
echo "Gateway did not become ready; check launchctl print $DOMAIN/$MCP_LABEL" >&2
exit 1

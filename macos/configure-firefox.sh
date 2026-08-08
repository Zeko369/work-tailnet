#!/usr/bin/env bash
# Point the active Firefox profile at the generated work-tailnet PAC server.
set -euo pipefail

FIREFOX_ROOT="$HOME/Library/Application Support/Firefox"
INSTALLS_INI="$FIREFOX_ROOT/installs.ini"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
SOURCE="$SCRIPT_DIR/firefox-user.js"

if pgrep -f '/Firefox.app/Contents/MacOS/firefox' >/dev/null 2>&1; then
  echo "Firefox is running. Quit it before applying managed profile preferences." >&2
  exit 1
fi

if [ ! -f "$INSTALLS_INI" ]; then
  echo "Firefox installs.ini was not found: $INSTALLS_INI" >&2
  exit 1
fi

PROFILE_RELATIVE=$(awk -F= '$1 == "Default" { print $2; exit }' "$INSTALLS_INI")
if [ -z "$PROFILE_RELATIVE" ]; then
  echo "No default Firefox profile was found in $INSTALLS_INI" >&2
  exit 1
fi

PROFILE="$FIREFOX_ROOT/$PROFILE_RELATIVE"
DESTINATION="$PROFILE/user.js"

if [ ! -d "$PROFILE" ]; then
  echo "The default Firefox profile does not exist: $PROFILE" >&2
  exit 1
fi

if [ -L "$DESTINATION" ]; then
  rm "$DESTINATION"
elif [ -e "$DESTINATION" ]; then
  BACKUP="$DESTINATION.backup.$(date +%Y%m%d_%H%M%S)"
  mv "$DESTINATION" "$BACKUP"
  echo "Backed up the existing user.js to $BACKUP"
fi

ln -s "$SOURCE" "$DESTINATION"
echo "Configured Firefox profile: $PROFILE"
echo "PAC URL: http://127.0.0.1:1057/proxy.pac"

#!/usr/bin/env bash
# Point a Gecko browser's active profile at the generated work-tailnet PAC server.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
SOURCE="$SCRIPT_DIR/firefox-user.js"
BROWSER="${1:-firefox}"

case "$BROWSER" in
  firefox)
    ROOT="$HOME/Library/Application Support/Firefox"
    PROCESS='/Firefox.app/Contents/MacOS/firefox'
    LABEL="Firefox"
    ;;
  zen)
    ROOT="$HOME/Library/Application Support/zen"
    PROCESS='/Zen.app/Contents/MacOS/zen'
    LABEL="Zen"
    ;;
  help|-h|--help)
    echo "Usage: configure-firefox.sh [firefox|zen]"
    exit 0
    ;;
  *)
    echo "Unsupported browser: $BROWSER (expected firefox or zen)" >&2
    exit 2
    ;;
esac

if pgrep -f "$PROCESS" >/dev/null 2>&1; then
  echo "$LABEL is running. Quit it before applying managed profile preferences." >&2
  exit 1
fi

if [ ! -d "$ROOT" ]; then
  echo "$LABEL profile root was not found: $ROOT" >&2
  exit 1
fi

# installs.ini names the profile the installed build actually opens. profiles.ini is the
# fallback for a profile root that has never recorded an install.
PROFILE_RELATIVE=""
if [ -f "$ROOT/installs.ini" ]; then
  PROFILE_RELATIVE=$(awk -F= '$1 == "Default" { print $2; exit }' "$ROOT/installs.ini")
fi
if [ -z "$PROFILE_RELATIVE" ] && [ -f "$ROOT/profiles.ini" ]; then
  PROFILE_RELATIVE=$(awk -F= '
    /^\[Profile/ { path = ""; next }
    $1 == "Path" { path = $2 }
    $1 == "Default" && $2 == "1" && path != "" { print path; exit }
  ' "$ROOT/profiles.ini")
fi
if [ -z "$PROFILE_RELATIVE" ]; then
  echo "No default $LABEL profile was found in $ROOT" >&2
  exit 1
fi

PROFILE="$ROOT/$PROFILE_RELATIVE"
DESTINATION="$PROFILE/user.js"

if [ ! -d "$PROFILE" ]; then
  echo "The default $LABEL profile does not exist: $PROFILE" >&2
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
echo "Configured $LABEL profile: $PROFILE"
echo "PAC URL: http://127.0.0.1:1057/proxy.pac"

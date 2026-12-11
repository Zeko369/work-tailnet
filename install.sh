#!/usr/bin/env bash
# Install stable CLI links and private configuration for work-tailnet.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
BIN_DIR="$HOME/.local/bin"
CONFIG_DIR="$HOME/.config/work-tailnet"
CONFIG_DEST="$CONFIG_DIR/config.json"
CONFIG_SOURCE=""

usage() {
  cat <<'EOF'
Usage: ./install.sh [--config-source /path/to/private-config.json]

Installs tswork, tswork-pac, tswork-run, and tswork-mcp under ~/.local/bin. With a config
source, ~/.config/work-tailnet/config.json becomes a symlink to that private
file. Without one, a safe empty config is created if no config exists yet.
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --config-source)
      [ "$#" -ge 2 ] || { echo "--config-source requires a path" >&2; exit 2; }
      CONFIG_SOURCE=$2
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

backup_path() {
  local path=$1
  local backup="${path}.backup.$(date +%Y%m%d_%H%M%S)"
  mv "$path" "$backup"
  echo "Backed up $path to $backup"
}

link_file() {
  local source=$1
  local destination=$2

  if [ -L "$destination" ]; then
    if [ "$(readlink "$destination")" = "$source" ]; then
      return
    fi
    rm "$destination"
  elif [ -e "$destination" ]; then
    backup_path "$destination"
  fi
  ln -s "$source" "$destination"
}

mkdir -p "$BIN_DIR" "$CONFIG_DIR"
chmod 700 "$CONFIG_DIR"

for command_name in tswork tswork-pac tswork-run tswork-mcp; do
  link_file "$REPO_ROOT/bin/$command_name" "$BIN_DIR/$command_name"
done

if [ -n "$CONFIG_SOURCE" ]; then
  [ -f "$CONFIG_SOURCE" ] || { echo "Config source does not exist: $CONFIG_SOURCE" >&2; exit 1; }
  CONFIG_SOURCE="$(cd "$(dirname "$CONFIG_SOURCE")" && pwd -P)/$(basename "$CONFIG_SOURCE")"
  chmod 600 "$CONFIG_SOURCE"
  link_file "$CONFIG_SOURCE" "$CONFIG_DEST"
elif [ ! -e "$CONFIG_DEST" ]; then
  cp "$REPO_ROOT/config.example.json" "$CONFIG_DEST"
  chmod 600 "$CONFIG_DEST"
  echo "Created empty private config: $CONFIG_DEST"
fi

echo "Installed work-tailnet CLI links in $BIN_DIR"
echo "Private config: $CONFIG_DEST"

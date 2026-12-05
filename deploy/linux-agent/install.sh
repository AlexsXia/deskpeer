#!/usr/bin/env bash
set -euo pipefail

# Install standalone DeskPeer Linux Agent (headless CLI + optional X11/Xvfb desktop).
# Usage:
#   sudo bash install.sh              # installs to /usr/local/bin + /usr/local/lib/deskpeer
#   PREFIX=$HOME/.local bash install.sh

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PREFIX="${PREFIX:-/usr/local}"
BIN_DIR="${PREFIX}/bin"
LIB_DIR="${PREFIX}/lib/deskpeer"

mkdir -p "$BIN_DIR" "$LIB_DIR"
install -m 0755 "$SRC_DIR/deskpeer-agent" "$LIB_DIR/deskpeer-agent"
ln -sf "$LIB_DIR/deskpeer-agent" "$BIN_DIR/deskpeer-agent"

if [[ -x "$SRC_DIR/ffmpeg/ffmpeg" ]]; then
  mkdir -p "$LIB_DIR/ffmpeg"
  cp -a "$SRC_DIR/ffmpeg/." "$LIB_DIR/ffmpeg/"
  chmod 0755 "$LIB_DIR/ffmpeg/ffmpeg"
fi

if [[ -f "$SRC_DIR/deskpeer-xvfb.sh" ]]; then
  install -m 0755 "$SRC_DIR/deskpeer-xvfb.sh" "$BIN_DIR/deskpeer-xvfb.sh"
fi

echo "Installed DeskPeer Agent to $BIN_DIR/deskpeer-agent"
echo
echo "Next steps:"
echo "  1. Sign in & enroll this host (prints your permanent 9-digit Device Code):"
echo "     deskpeer-agent login --url https://your-signal-server --email you@example.com"
echo "  2. (Optional) Enable a 6-digit unattended PIN for cross-account access:"
echo "     echo '123456' | deskpeer-agent unattended set"
echo "  3. Check status (Device Code & detected display/headless mode):"
echo "     deskpeer-agent status"
echo "  4. Start in foreground or install systemd user autostart:"
echo "     deskpeer-agent"
echo "     # or: deskpeer-agent autostart install"
echo "     # or (virtual X11 desktop): deskpeer-xvfb.sh"

#!/usr/bin/env bash
set -euo pipefail

# Launch deskpeer-agent inside a lightweight virtual X11 desktop (Xvfb + WM)
# for monitorless Linux servers where a full graphical desktop is desired.
# For pure CLI servers without X11, run `deskpeer-agent` directly instead —
# it automatically enters Headless Terminal + File Transfer mode.

DISPLAY_NUM="${DESKPEER_XVFB_DISPLAY:-:99}"
SCREEN_SPEC="${DESKPEER_XVFB_SCREEN:-1920x1080x24}"
AGENT_BIN="${DESKPEER_AGENT_BIN:-$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/deskpeer-agent}"
if [[ ! -x "$AGENT_BIN" ]]; then
  AGENT_BIN="$(command -v deskpeer-agent)"
fi

if ! command -v Xvfb >/dev/null 2>&1; then
  echo "deskpeer-xvfb: Xvfb is not installed. Install with: sudo apt install xvfb openbox" >&2
  exit 1
fi

Xvfb "$DISPLAY_NUM" -screen 0 "$SCREEN_SPEC" -nolisten tcp +extension RANDR >/dev/null 2>&1 &
XVFB_PID=$!
WM_PID=""
AGENT_PID=""

cleanup() {
  if [[ -n "$AGENT_PID" ]]; then
    kill "$AGENT_PID" >/dev/null 2>&1 || true
    wait "$AGENT_PID" >/dev/null 2>&1 || true
  fi
  if [[ -n "$WM_PID" ]]; then
    kill "$WM_PID" >/dev/null 2>&1 || true
    wait "$WM_PID" >/dev/null 2>&1 || true
  fi
  if [[ -n "$XVFB_PID" ]]; then
    kill "$XVFB_PID" >/dev/null 2>&1 || true
    wait "$XVFB_PID" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

export DISPLAY="$DISPLAY_NUM"
export DESKPEER_HEADLESS=0

# Wait briefly for Xvfb socket and verify Xvfb stayed alive
socket_ready=0
for _ in $(seq 1 50); do
  if ! kill -0 "$XVFB_PID" >/dev/null 2>&1; then
    echo "deskpeer-xvfb: Xvfb exited unexpectedly on display $DISPLAY_NUM" >&2
    exit 1
  fi
  if [[ -S "/tmp/.X11-unix/X${DISPLAY_NUM#:}" ]]; then
    socket_ready=1
    break
  fi
  sleep 0.1
done
if [[ "$socket_ready" -ne 1 ]]; then
  echo "deskpeer-xvfb: timed out waiting for Xvfb socket on display $DISPLAY_NUM" >&2
  exit 1
fi

# Start a lightweight window manager if installed
if [[ -n "${DESKPEER_XVFB_WM:-}" ]]; then
  read -r -a wm_cmd <<< "$DESKPEER_XVFB_WM"
  "${wm_cmd[@]}" >/dev/null 2>&1 &
  WM_PID=$!
elif command -v openbox >/dev/null 2>&1; then
  openbox >/dev/null 2>&1 &
  WM_PID=$!
elif command -v xfce4-session >/dev/null 2>&1; then
  xfce4-session >/dev/null 2>&1 &
  WM_PID=$!
elif command -v fluxbox >/dev/null 2>&1; then
  fluxbox >/dev/null 2>&1 &
  WM_PID=$!
fi

"$AGENT_BIN" "$@" &
AGENT_PID=$!
wait "$AGENT_PID"

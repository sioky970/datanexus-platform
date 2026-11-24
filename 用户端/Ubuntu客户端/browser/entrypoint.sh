#!/bin/bash
set -euo pipefail

VNC_PORT="${VNC_PORT:-6080}"
DISPLAY_NUM="${DISPLAY_NUM:-1}"
RESOLUTION="${RESOLUTION:-1280x800}"
CHROMIUM_PROFILE="${CHROMIUM_PROFILE:-/profile}"

export DISPLAY=":${DISPLAY_NUM}"
export VNC_PORT
export CHROMIUM_PROFILE

# A restarted container keeps its writable layer. Clear stale X and Chromium
# locks from the previous run before starting new processes.
rm -f "/tmp/.X${DISPLAY_NUM}-lock" "/tmp/.X11-unix/X${DISPLAY_NUM}"
rm -f "$CHROMIUM_PROFILE"/SingletonLock \
      "$CHROMIUM_PROFILE"/SingletonSocket \
      "$CHROMIUM_PROFILE"/SingletonCookie

Xvfb ":${DISPLAY_NUM}" -screen 0 "${RESOLUTION}x24" -nolisten tcp &

for _ in $(seq 1 50); do
  if xdpyinfo -display ":${DISPLAY_NUM}" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

fluxbox >/dev/null 2>&1 &
/opt/browser/start-chromium.sh &
x11vnc -display ":${DISPLAY_NUM}" \
  -rfbport 5901 \
  -localhost \
  -nopw \
  -forever \
  -shared \
  -noxdamage \
  -repeat \
  >/tmp/x11vnc.log 2>&1 &
websockify --web=/usr/share/novnc "${VNC_PORT}" 127.0.0.1:5901 >/tmp/websockify.log 2>&1 &

trap 'kill $(jobs -p) 2>/dev/null || true' TERM INT
wait -n

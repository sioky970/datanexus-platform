#!/bin/bash
set -euo pipefail

COMMON=(
  "--user-data-dir=${CHROMIUM_PROFILE}"
  --no-sandbox
  --disable-dev-shm-usage
  --disable-gpu
  --no-first-run
  --no-default-browser-check
  --password-store=basic
  --lang=zh-CN
  --window-size=1280,800
  --start-maximized
  --test-type
  --noerrdialogs
  --hide-crash-restore-bubble
  --disable-session-crashed-bubble
  --disable-infobars
)

# Chromium 156 binds DevTools to 127.0.0.1 even with
# --remote-debugging-address=0.0.0.0. Relay a container-facing port to the
# loopback DevTools port so Docker can publish it to the host.
socat TCP-LISTEN:9223,fork,reuseaddr,bind=0.0.0.0 TCP:127.0.0.1:9222 &

exec chromium "${COMMON[@]}" \
  --remote-debugging-port=9222 \
  --remote-allow-origins=* \
  about:blank

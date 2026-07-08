#!/usr/bin/env bash
set -euo pipefail

export DISPLAY="${DISPLAY:-:0}"
export HOME="${HOME:-/home/kiosk}"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

KIOSK_URL="${ORANGECORE_KIOSK_URL:-http://127.0.0.1:8080}"
USER_DATA_DIR="${ORANGECORE_CHROMIUM_PROFILE:-$HOME/.config/chromium-kiosk}"

mkdir -p "$USER_DATA_DIR"

if command -v xset >/dev/null 2>&1; then
  xset s off || true
  xset s noblank || true
  xset -dpms || true
fi

if command -v unclutter >/dev/null 2>&1; then
  unclutter -idle 0.5 -root >/tmp/orangecore-unclutter.log 2>&1 &
fi

CHROME_BIN=""
for candidate in chromium chromium-browser google-chrome; do
  if command -v "$candidate" >/dev/null 2>&1; then
    CHROME_BIN="$(command -v "$candidate")"
    break
  fi
done

if [ -z "$CHROME_BIN" ]; then
  echo "No Chromium-compatible browser found. Install chromium or chromium-browser." >&2
  exit 1
fi

exec "$CHROME_BIN" \
  --kiosk "$KIOSK_URL" \
  --user-data-dir="$USER_DATA_DIR" \
  --no-first-run \
  --disable-infobars \
  --disable-session-crashed-bubble \
  --disable-translate \
  --disable-pinch \
  --overscroll-history-navigation=0 \
  --autoplay-policy=no-user-gesture-required \
  --password-store=basic
